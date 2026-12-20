package service

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

// AdminOverview is the platform dashboard counter set. AgentCount includes
// registry built-ins merged per workspace, matching the inventory view.
// Usage*30d are the T+1 usage KPIs (phase 3 S18): sessions counted at the
// source for exactness, replies/tokens summed from the model-kind aggregate.
type AdminOverview struct {
	TenantCount      int64 `json:"tenant_count"`
	UserCount        int64 `json:"user_count"`
	KBCount          int64 `json:"kb_count"`
	AgentCount       int64 `json:"agent_count"`
	SkillCount       int64 `json:"skill_count"`
	StorageUsedBytes int64 `json:"storage_used_bytes"`
	UsageSessions30d int64 `json:"usage_sessions_30d"`
	UsageMessages30d int64 `json:"usage_messages_30d"`
	UsageTokens30d   int64 `json:"usage_tokens_30d"`
	// Phase 3 S20 dashboard extras (best-effort, zero when the source
	// tables are absent): department usage ranking + anomaly side panel.
	DeptUsageTop5       []AdminDeptUsageRank `json:"dept_usage_top5"`
	InvalidBindingCount int64                `json:"invalid_binding_count"`
	ResignedActiveCount int64                `json:"resigned_active_count"`
}

// AdminDeptUsageRank is one bar of the department usage TOP5 chart.
type AdminDeptUsageRank struct {
	DepartmentID string `json:"department_id"`
	Name         string `json:"name"`
	SessionCount int64  `json:"session_count"`
}

// AdminTenantUsage is one workspace row of the tenant governance table.
// S24 adds member/session/model/quality summaries, risk flags and activity so
// the workspace list answers "what is inside each workspace and how is it
// used" without opening every workspace.
type AdminTenantUsage struct {
	TenantID         uint64              `json:"tenant_id"`
	Name             string              `json:"name"`
	Status           string              `json:"status"`
	Category         string              `json:"category"`
	KBCount          int64               `json:"kb_count"`
	KnowledgeCount   int64               `json:"knowledge_count"`
	AgentCount       int64               `json:"agent_count"`
	SkillCount       int64               `json:"skill_count"`
	StorageUsedBytes int64               `json:"storage_used_bytes"`
	StorageQuota     int64               `json:"storage_quota"`
	MemberCount      int64               `json:"member_count"`
	CustomModelCount int64               `json:"custom_model_count"`
	SessionCount     int64               `json:"session_count"`
	TokenCount       int64               `json:"token_count"`
	Quality          *TenantQualityBrief `json:"quality,omitempty"`
	RiskFlags        []string            `json:"risk_flags"`
	LastActiveAt     *time.Time          `json:"last_active_at"`
}

func (s *AdminResourceService) count(ctx context.Context, model interface{}, where ...interface{}) int64 {
	var n int64
	db := s.db.WithContext(ctx).Model(model)
	if len(where) > 0 {
		db = db.Where(where[0], where[1:]...)
	}
	db.Count(&n)
	return n
}

// GetOverview aggregates platform counters in a handful of COUNT queries.
func (s *AdminResourceService) GetOverview(ctx context.Context) (*AdminOverview, error) {
	out := &AdminOverview{
		TenantCount: s.count(ctx, &types.Tenant{}),
		UserCount:   s.count(ctx, &types.User{}),
		KBCount:     s.count(ctx, &types.KnowledgeBase{}, "is_temporary = ?", false),
		SkillCount:  s.count(ctx, &types.TenantSkillEntity{}),
	}
	var agentRows []types.CustomAgent
	if err := s.db.WithContext(ctx).Select("id", "tenant_id").Find(&agentRows).Error; err != nil {
		return nil, err
	}
	out.AgentCount = int64(len(agentRows))
	inDB := make(map[string]bool, len(agentRows))
	for _, a := range agentRows {
		if types.IsBuiltinAgentID(a.ID) {
			inDB[builtinAgentKey(a.TenantID, a.ID)] = true
		}
	}
	var tenantIDs []uint64
	if err := s.db.WithContext(ctx).Model(&types.Tenant{}).Pluck("id", &tenantIDs).Error; err != nil {
		return nil, err
	}
	for _, tid := range tenantIDs {
		for _, builtinID := range types.GetBuiltinAgentIDs() {
			if !inDB[builtinAgentKey(tid, builtinID)] && types.GetBuiltinAgent(builtinID, tid) != nil {
				out.AgentCount++
			}
		}
	}
	var storage struct{ Total int64 }
	if err := s.db.WithContext(ctx).Model(&types.Tenant{}).
		Select("COALESCE(SUM(storage_used), 0) AS total").Scan(&storage).Error; err != nil {
		return nil, err
	}
	out.StorageUsedBytes = storage.Total

	// 30-day usage KPIs: sessions straight from the source table (one session
	// may touch several KBs, so the per-KB aggregate would double-count);
	// replies/tokens come from the T+1 model-kind counters.
	since := time.Now().AddDate(0, 0, -30)
	out.UsageSessions30d = s.count(ctx, &types.Session{}, "created_at >= ? AND deleted_at IS NULL", since)
	totals, err := s.GetUsageTotals(ctx, types.ResourceUsageKindModel, 30)
	if err != nil {
		return nil, err
	}
	out.UsageMessages30d = totals.MessageCount
	out.UsageTokens30d = totals.TokenCount

	// Dashboard extras are best-effort: missing tables (fresh installs /
	// partially migrated test DBs) degrade to zero instead of failing the
	// whole overview.
	out.DeptUsageTop5 = s.deptUsageTop5(ctx, since)
	out.InvalidBindingCount = s.invalidBindingCount(ctx)
	out.ResignedActiveCount = s.resignedActiveCount(ctx)
	return out, nil
}

// deptUsageTop5 ranks departments by 30-day agent sessions. Usage rows are
// attributed to personal workspaces; department membership comes from the
// fully-managed org members (phase 3 S16). Agent-kind only: summing kinds
// would double-count sessions that touch both a KB and an agent.
func (s *AdminResourceService) deptUsageTop5(ctx context.Context, since time.Time) []AdminDeptUsageRank {
	var rows []AdminDeptUsageRank
	err := s.db.WithContext(ctx).Table("resource_usage_daily AS u").
		Select("o.department_id, o.name, SUM(u.session_count) AS session_count").
		Joins("JOIN organization_tenant_members m ON m.tenant_id = u.tenant_id").
		Joins("JOIN organizations o ON o.id = m.organization_id").
		Where("u.resource_kind = ? AND u.stat_date >= ? AND o.department_id <> '' AND o.deleted_at IS NULL",
			types.ResourceUsageKindAgent, since).
		Group("o.department_id, o.name").
		Order("session_count DESC").
		Limit(5).Scan(&rows).Error
	if err != nil || rows == nil {
		return []AdminDeptUsageRank{}
	}
	return rows
}

// invalidBindingCount counts agents whose explicit KB selection references
// a missing knowledge base (the "repair invalid bindings" anomaly metric).
func (s *AdminResourceService) invalidBindingCount(ctx context.Context) int64 {
	var agents []types.CustomAgent
	if err := s.db.WithContext(ctx).Find(&agents).Error; err != nil {
		return 0
	}
	refIDs := make(map[string]bool)
	for i := range agents {
		if agents[i].Config.KBSelectionMode != "selected" {
			continue
		}
		for _, id := range agents[i].Config.KnowledgeBases {
			refIDs[id] = true
		}
	}
	if len(refIDs) == 0 {
		return 0
	}
	ids := make([]string, 0, len(refIDs))
	for id := range refIDs {
		ids = append(ids, id)
	}
	var existing []string
	if err := s.db.WithContext(ctx).Model(&types.KnowledgeBase{}).
		Where("id IN ?", ids).Pluck("id", &existing).Error; err != nil {
		return 0
	}
	alive := make(map[string]bool, len(existing))
	for _, id := range existing {
		alive[id] = true
	}
	var n int64
	for i := range agents {
		if agents[i].Config.KBSelectionMode != "selected" {
			continue
		}
		for _, id := range agents[i].Config.KnowledgeBases {
			if !alive[id] {
				n++
				break
			}
		}
	}
	return n
}

// resignedActiveCount counts resigned Feishu employees whose local account
// is still active (offboarding anomaly).
func (s *AdminResourceService) resignedActiveCount(ctx context.Context) int64 {
	var n int64
	err := s.db.WithContext(ctx).Table("feishu_employees AS e").
		Joins("JOIN users u ON u.id = e.local_user_id").
		Where("e.is_resigned = ? AND u.is_active = ? AND e.local_user_id <> ''", true, true).
		Count(&n).Error
	if err != nil {
		return 0
	}
	return n
}

type tenantCountRow struct {
	TenantID uint64
	N        int64
}

func (s *AdminResourceService) groupCount(ctx context.Context, model interface{}, extraWhere ...interface{}) map[uint64]int64 {
	var rows []tenantCountRow
	db := s.db.WithContext(ctx).Model(model).Select("tenant_id, COUNT(*) AS n").Group("tenant_id")
	if len(extraWhere) > 0 {
		db = db.Where(extraWhere[0], extraWhere[1:]...)
	}
	db.Scan(&rows)
	out := make(map[uint64]int64, len(rows))
	for _, r := range rows {
		out[r.TenantID] = r.N
	}
	return out
}

// ListTenantUsage joins per-tenant aggregates with quota/usage columns.
func (s *AdminResourceService) ListTenantUsage(ctx context.Context, q AdminResourceQuery) (*AdminPage, error) {
	q = q.normalized()
	var tenants []types.Tenant
	db := s.db.WithContext(ctx).Model(&types.Tenant{})
	if q.TenantID != 0 {
		db = db.Where("id = ?", q.TenantID)
	}
	if q.Keyword != "" {
		db = db.Where("LOWER(name) LIKE ?", likePattern(q.Keyword))
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	if err := db.Order("id ASC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).
		Find(&tenants).Error; err != nil {
		return nil, err
	}
	kbCounts := s.groupCount(ctx, &types.KnowledgeBase{}, "is_temporary = ?", false)
	knowledgeCounts := s.groupCount(ctx, &types.Knowledge{})
	agentCounts := s.groupCount(ctx, &types.CustomAgent{})
	skillCounts := s.groupCount(ctx, &types.TenantSkillEntity{})

	// Built-ins merged per workspace, same convention as the inventory.
	var builtinRows []types.CustomAgent
	s.db.WithContext(ctx).Select("id", "tenant_id").Where("is_builtin = ?", true).Find(&builtinRows)
	builtinInDB := make(map[string]bool, len(builtinRows))
	for _, a := range builtinRows {
		builtinInDB[builtinAgentKey(a.TenantID, a.ID)] = true
	}
	items := make([]AdminTenantUsage, 0, len(tenants))
	for _, t := range tenants {
		agents := agentCounts[t.ID]
		for _, builtinID := range types.GetBuiltinAgentIDs() {
			if !builtinInDB[builtinAgentKey(t.ID, builtinID)] && types.GetBuiltinAgent(builtinID, t.ID) != nil {
				agents++
			}
		}
		items = append(items, AdminTenantUsage{
			TenantID:         t.ID,
			Name:             t.Name,
			Status:           t.Status,
			Category:         t.Category,
			KBCount:          kbCounts[t.ID],
			KnowledgeCount:   knowledgeCounts[t.ID],
			AgentCount:       agents,
			SkillCount:       skillCounts[t.ID],
			StorageUsedBytes: t.StorageUsed,
			StorageQuota:     t.StorageQuota,
		})
	}
	// S24: batch-enrich member/session/model/quality summaries and risk flags.
	enrichTenantUsageRows(ctx, s.db, items, time.Now().AddDate(0, 0, -30))
	return &AdminPage{Items: items, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}
