package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// usageKey identifies one aggregate bucket.
type usageKey struct {
	kind     string
	id       string
	tenantID uint64
}

// usageSessionRow / usageMessageRow read JSON columns as raw strings so the
// aggregation works identically on PostgreSQL and sqlite (no JSONB SQL).
type usageSessionRow struct {
	ID              string
	TenantID        uint64
	KnowledgeBaseID string
	AgentConfig     string
}

type usageMessageRow struct {
	SessionID           string
	ModelID             string
	Usage               string
	KnowledgeReferences string
}

// sessionMeta is the parsed attribution of one session.
type sessionMeta struct {
	tenantID uint64
	agentID  string
	kbIDs    map[string]bool
}

// AggregateUsage recomputes one day's counters and replaces that day's rows
// inside a transaction (delete-then-insert ⇒ idempotent re-runs).
// Attribution rules (design D7):
//   - KB sessions: legacy sessions.knowledge_base_id plus the KB ids pinned
//     in sessions.agent_config (last request state).
//   - Agent sessions/messages: agent_config.agent_id.
//   - KB messages/references: assistant knowledge_references resolved to KBs
//     through knowledges.knowledge_base_id (batched, no N+1).
//   - Model messages/tokens: assistant messages.model_id + usage.total_tokens.
func (s *AdminResourceService) AggregateUsage(ctx context.Context, day time.Time) error {
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	dayEnd := dayStart.Add(24 * time.Hour)

	var messages []usageMessageRow
	if err := s.db.WithContext(ctx).Table("messages").
		Select("session_id, model_id, usage, knowledge_references").
		Where("created_at >= ? AND created_at < ? AND deleted_at IS NULL AND role = ?", dayStart, dayEnd, "assistant").
		Scan(&messages).Error; err != nil {
		return err
	}
	sessionIDs := make([]string, 0, len(messages))
	seen := make(map[string]bool, len(messages))
	for _, m := range messages {
		if m.SessionID != "" && !seen[m.SessionID] {
			seen[m.SessionID] = true
			sessionIDs = append(sessionIDs, m.SessionID)
		}
	}

	var sessions []usageSessionRow
	q := s.db.WithContext(ctx).Table("sessions").
		Select("id, tenant_id, knowledge_base_id, agent_config").
		Where("deleted_at IS NULL")
	if len(sessionIDs) > 0 {
		q = q.Where("(created_at >= ? AND created_at < ?) OR id IN ?", dayStart, dayEnd, sessionIDs)
	} else {
		q = q.Where("created_at >= ? AND created_at < ?", dayStart, dayEnd)
	}
	if err := q.Scan(&sessions).Error; err != nil {
		return err
	}

	metas := make(map[string]sessionMeta, len(sessions))
	counts := make(map[usageKey]*types.ResourceUsageDaily)
	bump := func(kind, id string, tenantID uint64) *types.ResourceUsageDaily {
		k := usageKey{kind, id, tenantID}
		row, ok := counts[k]
		if !ok {
			row = &types.ResourceUsageDaily{
				StatDate: dayStart, ResourceKind: kind, ResourceID: id, TenantID: tenantID,
			}
			counts[k] = row
		}
		return row
	}

	for _, sess := range sessions {
		meta := sessionMeta{tenantID: sess.TenantID, kbIDs: make(map[string]bool)}
		if sess.KnowledgeBaseID != "" {
			meta.kbIDs[sess.KnowledgeBaseID] = true
		}
		if sess.AgentConfig != "" {
			var state struct {
				AgentID          string   `json:"agent_id"`
				KnowledgeBaseIDs []string `json:"knowledge_base_ids"`
			}
			if err := json.Unmarshal([]byte(sess.AgentConfig), &state); err == nil {
				meta.agentID = state.AgentID
				for _, id := range state.KnowledgeBaseIDs {
					if id != "" {
						meta.kbIDs[id] = true
					}
				}
			}
		}
		metas[sess.ID] = meta
		for kbID := range meta.kbIDs {
			bump(types.ResourceUsageKindKB, kbID, sess.TenantID).SessionCount++
		}
		if meta.agentID != "" {
			bump(types.ResourceUsageKindAgent, meta.agentID, sess.TenantID).SessionCount++
		}
	}

	// Batch-resolve referenced knowledge ids to their KBs (single query).
	knowledgeIDs := make([]string, 0)
	kSeen := make(map[string]bool)
	type parsedMessage struct {
		row  usageMessageRow
		meta sessionMeta
		kids []string
	}
	parsed := make([]parsedMessage, 0, len(messages))
	for _, m := range messages {
		meta, ok := metas[m.SessionID]
		if !ok {
			continue
		}
		var refs []struct {
			KnowledgeID string `json:"knowledge_id"`
		}
		if m.KnowledgeReferences != "" {
			_ = json.Unmarshal([]byte(m.KnowledgeReferences), &refs)
		}
		kids := make([]string, 0, len(refs))
		for _, r := range refs {
			if r.KnowledgeID != "" && !kSeen[r.KnowledgeID] {
				kSeen[r.KnowledgeID] = true
				knowledgeIDs = append(knowledgeIDs, r.KnowledgeID)
			}
			if r.KnowledgeID != "" {
				kids = append(kids, r.KnowledgeID)
			}
		}
		parsed = append(parsed, parsedMessage{row: m, meta: meta, kids: kids})
	}
	kbByKnowledge := make(map[string]string, len(knowledgeIDs))
	if len(knowledgeIDs) > 0 {
		var rows []struct {
			ID              string
			KnowledgeBaseID string
		}
		s.db.WithContext(ctx).Table("knowledges").
			Select("id, knowledge_base_id").
			Where("id IN ?", knowledgeIDs).Scan(&rows)
		for _, r := range rows {
			kbByKnowledge[r.ID] = r.KnowledgeBaseID
		}
	}

	for _, p := range parsed {
		if p.meta.agentID != "" {
			bump(types.ResourceUsageKindAgent, p.meta.agentID, p.meta.tenantID).MessageCount++
		}
		if p.row.ModelID != "" {
			row := bump(types.ResourceUsageKindModel, p.row.ModelID, p.meta.tenantID)
			row.MessageCount++
			if p.row.Usage != "" {
				var usage struct {
					TotalTokens int64 `json:"total_tokens"`
				}
				if err := json.Unmarshal([]byte(p.row.Usage), &usage); err == nil {
					row.TokenCount += usage.TotalTokens
				}
			}
		}
		kbHits := make(map[string]int)
		for _, kid := range p.kids {
			if kbID := kbByKnowledge[kid]; kbID != "" {
				kbHits[kbID]++
			}
		}
		for kbID, n := range kbHits {
			row := bump(types.ResourceUsageKindKB, kbID, p.meta.tenantID)
			row.MessageCount++
			row.ReferenceCount += int64(n)
		}
	}

	rows := make([]types.ResourceUsageDaily, 0, len(counts))
	for _, row := range counts {
		rows = append(rows, *row)
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("stat_date = ?", dayStart).Delete(&types.ResourceUsageDaily{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.CreateInBatches(rows, 200).Error
	})
}

// BackfillUsage fills the last `days` days (first-start bootstrap).
func (s *AdminResourceService) BackfillUsage(ctx context.Context, days int) error {
	now := time.Now()
	for i := days; i >= 1; i-- {
		day := now.AddDate(0, 0, -i)
		if err := s.AggregateUsage(ctx, day); err != nil {
			return err
		}
	}
	if s.audit != nil {
		_ = s.audit.Log(ctx, &types.AuditLog{
			Action:     types.AuditActionUsageBackfilled,
			TargetType: "resource_usage_daily",
			Outcome:    types.AuditOutcomeSuccess,
		})
	}
	logger.Infof(ctx, "[usage] backfilled %d days", days)
	return nil
}

// UsagePoint is one day of a resource's trend.
type UsagePoint struct {
	Date           string `json:"date"`
	SessionCount   int64  `json:"session_count"`
	MessageCount   int64  `json:"message_count"`
	ReferenceCount int64  `json:"reference_count"`
	TokenCount     int64  `json:"token_count"`
}

// GetUsageTrend returns the last `days` days of counters for one resource.
// tenantID 0 sums across workspaces (KB/model ids are unique); agent trends
// must pass the owning tenant because built-in agent ids repeat per tenant.
func (s *AdminResourceService) GetUsageTrend(ctx context.Context, kind, resourceID string, tenantID uint64, days int) ([]UsagePoint, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	q := s.db.WithContext(ctx).Table("resource_usage_daily").
		Select("stat_date AS date, SUM(session_count) AS session_count, SUM(message_count) AS message_count, SUM(reference_count) AS reference_count, SUM(token_count) AS token_count").
		Where("resource_kind = ? AND resource_id = ? AND stat_date >= ?", kind, resourceID, since)
	if tenantID != 0 {
		q = q.Where("tenant_id = ?", tenantID)
	}
	var rows []UsagePoint
	err := q.Group("stat_date").Order("stat_date ASC").Scan(&rows).Error
	return rows, err
}

// UsageTotals aggregates counters across resources of one kind.
type UsageTotals struct {
	SessionCount   int64 `json:"session_count"`
	MessageCount   int64 `json:"message_count"`
	ReferenceCount int64 `json:"reference_count"`
	TokenCount     int64 `json:"token_count"`
}

// GetUsageTotals sums the last `days` days for one kind (overview KPIs).
func (s *AdminResourceService) GetUsageTotals(ctx context.Context, kind string, days int) (*UsageTotals, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	var out UsageTotals
	err := s.db.WithContext(ctx).Table("resource_usage_daily").
		Select("COALESCE(SUM(session_count),0) AS session_count, COALESCE(SUM(message_count),0) AS message_count, COALESCE(SUM(reference_count),0) AS reference_count, COALESCE(SUM(token_count),0) AS token_count").
		Where("resource_kind = ? AND stat_date >= ?", kind, since).Scan(&out).Error
	return &out, err
}

// BatchUsageCountsByTenant is the composite-key variant for agents: built-in
// agent IDs repeat across workspaces, so counters must be grouped by
// (tenant_id, resource_id). Keys are "tenantID|resourceID" (builtinAgentKey).
func (s *AdminResourceService) BatchUsageCountsByTenant(ctx context.Context, kind string, ids []string, days int) (map[string]UsageTotals, error) {
	out := make(map[string]UsageTotals, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	var rows []struct {
		TenantID       uint64
		ResourceID     string
		SessionCount   int64
		MessageCount   int64
		ReferenceCount int64
		TokenCount     int64
	}
	err := s.db.WithContext(ctx).Table("resource_usage_daily").
		Select("tenant_id, resource_id, SUM(session_count) AS session_count, SUM(message_count) AS message_count, SUM(reference_count) AS reference_count, SUM(token_count) AS token_count").
		Where("resource_kind = ? AND resource_id IN ? AND stat_date >= ?", kind, ids, since).
		Group("tenant_id, resource_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[builtinAgentKey(r.TenantID, r.ResourceID)] = UsageTotals{
			SessionCount: r.SessionCount, MessageCount: r.MessageCount,
			ReferenceCount: r.ReferenceCount, TokenCount: r.TokenCount,
		}
	}
	return out, nil
}

// BatchUsageCounts returns per-resource totals for list pages in ONE query
// (no N+1): kind + ids + window.
func (s *AdminResourceService) BatchUsageCounts(ctx context.Context, kind string, ids []string, days int) (map[string]UsageTotals, error) {
	out := make(map[string]UsageTotals, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	var rows []struct {
		ResourceID     string
		SessionCount   int64
		MessageCount   int64
		ReferenceCount int64
		TokenCount     int64
	}
	err := s.db.WithContext(ctx).Table("resource_usage_daily").
		Select("resource_id, SUM(session_count) AS session_count, SUM(message_count) AS message_count, SUM(reference_count) AS reference_count, SUM(token_count) AS token_count").
		Where("resource_kind = ? AND resource_id IN ? AND stat_date >= ?", kind, ids, since).
		Group("resource_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ResourceID] = UsageTotals{
			SessionCount: r.SessionCount, MessageCount: r.MessageCount,
			ReferenceCount: r.ReferenceCount, TokenCount: r.TokenCount,
		}
	}
	return out, nil
}