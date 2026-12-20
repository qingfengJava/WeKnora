package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// TenantQualityBrief is the per-workspace quality summary shown in the
// workspace list/detail (S24/S25).
type TenantQualityBrief struct {
	RetrievalRequests  int64   `json:"retrieval_requests"`
	HitRate            float64 `json:"hit_rate"`
	NoCitationRate     float64 `json:"no_citation_rate"`
	FallbackRate       float64 `json:"fallback_rate"`
	DownvoteRate       float64 `json:"downvote_rate"`
	EffectiveRate      float64 `json:"effective_rate"`
	TokensPerEffective float64 `json:"tokens_per_effective"`
}

// WorkspaceDetail is the aggregated workspace detail payload (S24).
type WorkspaceDetail struct {
	TenantID         uint64              `json:"tenant_id"`
	Name             string              `json:"name"`
	Description      string              `json:"description"`
	Status           string              `json:"status"`
	Category         string              `json:"category"`
	StorageUsed      int64               `json:"storage_used_bytes"`
	StorageQuota     int64               `json:"storage_quota"`
	CreatedAt        time.Time           `json:"created_at"`
	MemberCount      int64               `json:"member_count"`
	KBCount          int64               `json:"kb_count"`
	KnowledgeCount   int64               `json:"knowledge_count"`
	AgentCount       int64               `json:"agent_count"`
	SkillCount       int64               `json:"skill_count"`
	CustomModelCount int64               `json:"custom_model_count"`
	SessionCount     int64               `json:"session_count"`
	MessageCount     int64               `json:"message_count"`
	TokenCount       int64               `json:"token_count"`
	Quality          *TenantQualityBrief `json:"quality"`
	RiskFlags        []string            `json:"risk_flags"`
	LastActiveAt     *time.Time          `json:"last_active_at"`
}

// WorkspaceArtifactPage is one paginated tab of workspace artifacts.
type WorkspaceArtifactPage struct {
	Tab      string           `json:"tab"`
	Items    []map[string]any `json:"items"`
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

type tenantTraceAgg struct {
	TenantID   uint64
	Requests   int64
	Hits       int64
	NoCitation int64
	Fallback   int64
	Effective  int64
	Tokens     int64
}

// enrichTenantUsageRows fills the S24 summary fields on workspace list rows
// using a fixed number of batch GROUP BY queries (no per-tenant queries).
func enrichTenantUsageRows(ctx context.Context, db *gorm.DB, items []AdminTenantUsage, since time.Time) {
	if len(items) == 0 {
		return
	}
	tenants := make([]uint64, 0, len(items))
	for _, it := range items {
		tenants = append(tenants, it.TenantID)
	}

	memberCounts := map[uint64]int64{}
	var memberRows []struct {
		TenantID uint64
		Cnt      int64
	}
	db.WithContext(ctx).Table("tenant_members").
		Select("tenant_id, COUNT(*) AS cnt").
		Where("deleted_at IS NULL AND tenant_id IN ?", tenants).
		Group("tenant_id").Scan(&memberRows)
	for _, r := range memberRows {
		memberCounts[r.TenantID] = r.Cnt
	}

	customModelCounts := map[uint64]int64{}
	var modelRows []struct {
		TenantID uint64
		Cnt      int64
	}
	db.WithContext(ctx).Table("models").
		Select("tenant_id, COUNT(*) AS cnt").
		Where("deleted_at IS NULL AND is_builtin = ? AND tenant_id IN ?", false, tenants).
		Group("tenant_id").Scan(&modelRows)
	for _, r := range modelRows {
		customModelCounts[r.TenantID] = r.Cnt
	}

	sessionRows := map[uint64]struct {
		Cnt int64
		Max *time.Time
	}{}
	var sess []struct {
		TenantID   uint64
		Cnt        int64
		LastActive *time.Time
	}
	db.WithContext(ctx).Table("sessions").
		Select("tenant_id, COUNT(*) AS cnt, MAX(updated_at) AS last_active").
		Where("deleted_at IS NULL AND tenant_id IN ?", tenants).
		Group("tenant_id").Scan(&sess)
	for _, r := range sess {
		sessionRows[r.TenantID] = struct {
			Cnt int64
			Max *time.Time
		}{Cnt: r.Cnt, Max: r.LastActive}
	}

	tokenCounts := map[uint64]int64{}
	var tokenRows []struct {
		TenantID uint64
		Tokens   int64
	}
	db.WithContext(ctx).Table("resource_usage_daily").
		Select("tenant_id, COALESCE(SUM(token_count),0) AS tokens").
		Where("stat_date >= ? AND tenant_id IN ?", since, tenants).
		Group("tenant_id").Scan(&tokenRows)
	for _, r := range tokenRows {
		tokenCounts[r.TenantID] = r.Tokens
	}

	traceAggs := map[uint64]tenantTraceAgg{}
	var traceRows []struct {
		TenantID   uint64
		Requests   int64
		Hits       int64
		NoCitation int64
		Fallback   int64
		Effective  int64
		Tokens     int64
	}
	db.WithContext(ctx).Table("retrieval_traces").
		Select("tenant_id, COUNT(*) AS requests, "+
			"SUM(CASE WHEN hit_count > 0 THEN 1 ELSE 0 END) AS hits, "+
			"SUM(CASE WHEN has_citation = ? THEN 1 ELSE 0 END) AS no_citation, "+
			"SUM(CASE WHEN is_fallback = ? THEN 1 ELSE 0 END) AS fallback, "+
			"SUM(CASE WHEN has_citation = ? AND is_fallback = ? THEN 1 ELSE 0 END) AS effective, "+
			"COALESCE(SUM(prompt_tokens + completion_tokens),0) AS tokens",
			false, true, true, false).
		Where("created_at >= ? AND tenant_id IN ?", since, tenants).
		Group("tenant_id").Scan(&traceRows)
	for _, r := range traceRows {
		traceAggs[r.TenantID] = tenantTraceAgg{
			TenantID: r.TenantID, Requests: r.Requests, Hits: r.Hits, NoCitation: r.NoCitation,
			Fallback: r.Fallback, Effective: r.Effective, Tokens: r.Tokens,
		}
	}

	feedbackAgg := map[uint64]struct{ Up, Down int64 }{}
	var fbRows []struct {
		TenantID uint64
		Ups      int64
		Downs    int64
	}
	db.WithContext(ctx).Table("message_feedback").
		Select("tenant_id, SUM(CASE WHEN rating = 'up' THEN 1 ELSE 0 END) AS ups, "+
			"SUM(CASE WHEN rating = 'down' THEN 1 ELSE 0 END) AS downs").
		Where("created_at >= ? AND tenant_id IN ?", since, tenants).
		Group("tenant_id").Scan(&fbRows)
	for _, r := range fbRows {
		feedbackAgg[r.TenantID] = struct{ Up, Down int64 }{Up: r.Ups, Down: r.Downs}
	}

	for i := range items {
		tid := items[i].TenantID
		items[i].MemberCount = memberCounts[tid]
		items[i].CustomModelCount = customModelCounts[tid]
		items[i].TokenCount = tokenCounts[tid]
		if s, ok := sessionRows[tid]; ok {
			items[i].SessionCount = s.Cnt
			items[i].LastActiveAt = s.Max
		}
		brief := buildQualityBrief(traceAggs[tid], feedbackAgg[tid].Up, feedbackAgg[tid].Down)
		items[i].Quality = brief
		items[i].RiskFlags = computeWorkspaceRiskFlags(items[i].StorageUsedBytes, items[i].StorageQuota, brief, feedbackAgg[tid].Down)
	}
}

func buildQualityBrief(agg tenantTraceAgg, up, down int64) *TenantQualityBrief {
	feedbackTotal := float64(up + down)
	return &TenantQualityBrief{
		RetrievalRequests:  agg.Requests,
		HitRate:            governanceRound2(governanceDivide(float64(agg.Hits), float64(agg.Requests))),
		NoCitationRate:     governanceRound2(governanceDivide(float64(agg.NoCitation), float64(agg.Requests))),
		FallbackRate:       governanceRound2(governanceDivide(float64(agg.Fallback), float64(agg.Requests))),
		DownvoteRate:       governanceRound2(governanceDivide(float64(down), feedbackTotal)),
		EffectiveRate:      governanceRound2(governanceDivide(float64(agg.Effective), float64(agg.Requests))),
		TokensPerEffective: governanceRound2(governanceDivide(float64(agg.Tokens), float64(agg.Effective))),
	}
}

func computeWorkspaceRiskFlags(storageUsed, storageQuota int64, q *TenantQualityBrief, downvotes int64) []string {
	flags := []string{}
	if storageQuota > 0 && float64(storageUsed)/float64(storageQuota) >= 0.8 {
		flags = append(flags, "quota_high")
	}
	if q != nil && q.RetrievalRequests >= 5 && q.HitRate < 0.6 {
		flags = append(flags, "low_hit_rate")
	}
	if downvotes >= 3 && q != nil && q.DownvoteRate >= 0.3 {
		flags = append(flags, "high_downvote")
	}
	return flags
}

// GetWorkspaceDetail aggregates one workspace's artifacts summary, quality
// brief and risk flags (S24).
func (s *GovernanceService) GetWorkspaceDetail(ctx context.Context, tenantID uint64) (*WorkspaceDetail, error) {
	var tenant types.Tenant
	if err := s.db.WithContext(ctx).Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		return nil, err
	}
	since := time.Now().AddDate(0, 0, -30)
	out := &WorkspaceDetail{
		TenantID: tenantID, Name: tenant.Name, Description: tenant.Description,
		Status: tenant.Status, Category: tenant.Category,
		StorageUsed: tenant.StorageUsed, StorageQuota: tenant.StorageQuota,
		CreatedAt: tenant.CreatedAt, RiskFlags: []string{},
	}
	s.db.WithContext(ctx).Table("tenant_members").Where("tenant_id = ? AND deleted_at IS NULL", tenantID).Count(&out.MemberCount)
	s.db.WithContext(ctx).Table("knowledge_bases").
		Where("tenant_id = ? AND deleted_at IS NULL AND is_temporary = ?", tenantID, false).Count(&out.KBCount)
	s.db.WithContext(ctx).Table("knowledges").Where("tenant_id = ? AND deleted_at IS NULL", tenantID).Count(&out.KnowledgeCount)
	s.db.WithContext(ctx).Table("custom_agents").Where("tenant_id = ? AND deleted_at IS NULL", tenantID).Count(&out.AgentCount)
	s.db.WithContext(ctx).Table("tenant_skills").Where("tenant_id = ? AND deleted_at IS NULL", tenantID).Count(&out.SkillCount)
	s.db.WithContext(ctx).Table("models").Where("tenant_id = ? AND is_builtin = ? AND deleted_at IS NULL", tenantID, false).Count(&out.CustomModelCount)
	s.db.WithContext(ctx).Table("sessions").Where("tenant_id = ? AND deleted_at IS NULL", tenantID).Count(&out.SessionCount)
	s.db.WithContext(ctx).Table("messages AS m").
		Joins("JOIN sessions s ON s.id = m.session_id").
		Where("s.tenant_id = ? AND m.deleted_at IS NULL", tenantID).Count(&out.MessageCount)

	var tokens struct {
		Total   int64
		LastAct *time.Time
	}
	s.db.WithContext(ctx).Table("resource_usage_daily").
		Select("COALESCE(SUM(token_count),0) AS total").
		Where("tenant_id = ? AND stat_date >= ?", tenantID, since).Scan(&tokens)
	out.TokenCount = tokens.Total

	var sessAgg struct {
		LastActive *time.Time
	}
	s.db.WithContext(ctx).Table("sessions").
		Select("MAX(updated_at) AS last_active").
		Where("tenant_id = ? AND deleted_at IS NULL", tenantID).Scan(&sessAgg)
	out.LastActiveAt = sessAgg.LastActive

	var traceAgg tenantTraceAgg
	var trow struct {
		Requests   int64
		Hits       int64
		NoCitation int64
		Fallback   int64
		Effective  int64
		Tokens     int64
	}
	s.db.WithContext(ctx).Table("retrieval_traces").
		Select("COUNT(*) AS requests, "+
			"SUM(CASE WHEN hit_count > 0 THEN 1 ELSE 0 END) AS hits, "+
			"SUM(CASE WHEN has_citation = ? THEN 1 ELSE 0 END) AS no_citation, "+
			"SUM(CASE WHEN is_fallback = ? THEN 1 ELSE 0 END) AS fallback, "+
			"SUM(CASE WHEN has_citation = ? AND is_fallback = ? THEN 1 ELSE 0 END) AS effective, "+
			"COALESCE(SUM(prompt_tokens + completion_tokens),0) AS tokens",
			false, true, true, false).
		Where("tenant_id = ? AND created_at >= ?", tenantID, since).Scan(&trow)
	traceAgg = tenantTraceAgg{Requests: trow.Requests, Hits: trow.Hits, NoCitation: trow.NoCitation,
		Fallback: trow.Fallback, Effective: trow.Effective, Tokens: trow.Tokens}
	var fb struct {
		Ups   int64
		Downs int64
	}
	s.db.WithContext(ctx).Table("message_feedback").
		Select("SUM(CASE WHEN rating = 'up' THEN 1 ELSE 0 END) AS ups, "+
			"SUM(CASE WHEN rating = 'down' THEN 1 ELSE 0 END) AS downs").
		Where("tenant_id = ? AND created_at >= ?", tenantID, since).Scan(&fb)
	out.Quality = buildQualityBrief(traceAgg, fb.Ups, fb.Downs)
	out.RiskFlags = computeWorkspaceRiskFlags(out.StorageUsed, out.StorageQuota, out.Quality, fb.Downs)
	return out, nil
}

// ListWorkspaceArtifacts returns one paginated tab of a workspace's artifacts.
// Every tab uses a single page query plus one COUNT query; enrichment lookups
// are batched (no per-row queries).
func (s *GovernanceService) ListWorkspaceArtifacts(
	ctx context.Context, tenantID uint64, tab string, page, pageSize int, keyword string,
) (*WorkspaceArtifactPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	kw := strings.TrimSpace(keyword)
	like := "%" + strings.ToLower(kw) + "%"
	db := s.db.WithContext(ctx)
	pageOut := &WorkspaceArtifactPage{Tab: tab, Items: []map[string]any{}, Page: page, PageSize: pageSize}

	switch tab {
	case "knowledge_bases":
		q := db.Table("knowledge_bases").
			Where("tenant_id = ? AND deleted_at IS NULL AND is_temporary = ?", tenantID, false)
		if kw != "" {
			q = q.Where("LOWER(name) LIKE ?", like)
		}
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("id, name, description, type, creator_id, created_at, updated_at").
			Order("updated_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		kbCounts := map[string]int64{}
		var cntRows []struct {
			KnowledgeBaseID string
			Cnt             int64
		}
		db.Table("knowledges").Select("knowledge_base_id, COUNT(*) AS cnt").
			Where("tenant_id = ? AND deleted_at IS NULL", tenantID).Group("knowledge_base_id").Scan(&cntRows)
		for _, r := range cntRows {
			kbCounts[r.KnowledgeBaseID] = r.Cnt
		}
		for _, row := range rows {
			if id, ok := row["id"].(string); ok {
				if cnt, exists := kbCounts[id]; exists {
					row["knowledge_count"] = cnt
				} else {
					row["knowledge_count"] = int64(0)
				}
			}
		}
		pageOut.Items = rows
	case "agents":
		q := db.Table("custom_agents").Where("tenant_id = ? AND deleted_at IS NULL", tenantID)
		if kw != "" {
			q = q.Where("LOWER(name) LIKE ?", like)
		}
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("id, name, description, is_builtin, created_at, updated_at").
			Order("updated_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	case "skills":
		q := db.Table("tenant_skills").Where("tenant_id = ? AND deleted_at IS NULL", tenantID)
		if kw != "" {
			q = q.Where("LOWER(name) LIKE ?", like)
		}
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("id, name, version, enabled, status, created_at").
			Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	case "models":
		q := db.Table("models").Where("deleted_at IS NULL").
			Where("(tenant_id = ? AND is_builtin = ?) OR (is_builtin = ? AND platform_enabled = ?)",
				tenantID, false, true, true)
		if kw != "" {
			q = q.Where("LOWER(name) LIKE ?", like)
		}
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("id, name, display_name, type, source, is_builtin, platform_enabled, created_at").
			Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			if isBuiltin, ok := row["is_builtin"].(bool); ok && isBuiltin {
				row["origin"] = "platform"
			} else {
				row["origin"] = "workspace"
			}
		}
		pageOut.Items = rows
	case "sessions":
		q := db.Table("sessions").Where("tenant_id = ? AND deleted_at IS NULL", tenantID)
		if kw != "" {
			q = q.Where("LOWER(COALESCE(title,'')) LIKE ?", like)
		}
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("id, title, knowledge_base_id, created_at, updated_at").
			Order("updated_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	case "artifacts":
		base := db.Table("message_artifacts AS ma").Joins("JOIN sessions s ON s.id = ma.session_id").
			Where("s.tenant_id = ? AND s.deleted_at IS NULL", tenantID)
		if kw != "" {
			base = base.Where("LOWER(ma.file_name) LIKE ?", like)
		}
		base.Count(&pageOut.Total)
		var rows []map[string]any
		if err := base.Select("ma.id, ma.session_id, ma.message_id, ma.file_name, ma.file_type, ma.file_size, ma.created_at").
			Order("ma.created_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	case "members":
		q := db.Table("tenant_members").Where("tenant_id = ? AND deleted_at IS NULL", tenantID)
		if kw != "" {
			q = q.Where("LOWER(user_id) LIKE ?", like)
		}
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("user_id, role, status, joined_at").
			Order("joined_at ASC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	case "usage":
		q := db.Table("resource_usage_daily").Where("tenant_id = ?", tenantID)
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("stat_date, resource_kind, resource_id, session_count, message_count, token_count, reference_count").
			Order("stat_date DESC, resource_kind ASC, resource_id ASC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	case "quality":
		q := db.Table("quality_issues").Where("tenant_id = ? AND deleted_at IS NULL", tenantID)
		if kw != "" {
			q = q.Where("LOWER(title) LIKE ? OR LOWER(query) LIKE ?", like, like)
		}
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("id, kb_id, type, severity, status, source_signal, query, title, assignee, created_at, updated_at").
			Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	case "audit":
		q := db.Table("audit_logs").Where("tenant_id = ?", tenantID)
		q.Count(&pageOut.Total)
		var rows []map[string]any
		if err := q.Select("id, actor_user_id, actor_role, action, target_type, target_id, outcome, created_at").
			Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, err
		}
		pageOut.Items = rows
	default:
		return nil, fmt.Errorf("unsupported tab: %s", tab)
	}
	return pageOut, nil
}

// resolveTenantIDOrError is a tiny shared guard for artifact handlers.
func resolveTenantIDOrError(raw string) (uint64, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("invalid workspace id")
	}
	return id, nil
}

// ExportResolveTenantID exposes tenant id parsing to the handler package.
func ExportResolveTenantID(raw string) (uint64, error) { return resolveTenantIDOrError(raw) }
