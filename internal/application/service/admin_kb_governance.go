package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// KB governance sentinels (phase 3 S19). D8 fail-closed: only enterprise
// KBs accept department grants; personal/shared content stays read-only.
var (
	ErrKBNotEnterprise  = errors.New("only enterprise knowledge bases can be granted to departments")
	ErrNotDepartmentOrg = errors.New("target organization is not a department collaboration org")
)

// AdminKBQuery filters the KB governance list. Category empty means all;
// DepartmentID restricts to KBs granted to that department's org.
type AdminKBQuery struct {
	TenantID     uint64
	Keyword      string
	Category     string
	DepartmentID string
	Page         int
	PageSize     int
}

func (q AdminKBQuery) normalized() AdminKBQuery {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = 20
	}
	if q.PageSize > 100 {
		q.PageSize = 100
	}
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.Category = strings.TrimSpace(q.Category)
	q.DepartmentID = strings.TrimSpace(q.DepartmentID)
	return q
}

// AdminDeptGrantTag is one department grant on a KB or agent row (shared
// shape, phase 3 S19/S20). ShareID enables the phase 2 S11 forced
// revocation endpoint.
type AdminDeptGrantTag struct {
	ShareID        string `json:"share_id"`
	OrganizationID string `json:"organization_id"`
	DepartmentID   string `json:"department_id"`
	Name           string `json:"name"`
	Permission     string `json:"permission"`
}

// AdminKBGovernanceItem is the governance list row: inventory whitelist
// plus attribution, department grants, binding count and 30-day usage.
type AdminKBGovernanceItem struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Type           string           `json:"type"`
	Description    string           `json:"description"`
	TenantID       uint64           `json:"tenant_id"`
	TenantName     string           `json:"tenant_name"`
	Category       string           `json:"category"`
	CreatorID      string           `json:"creator_id"`
	CreatorName    string           `json:"creator_name"`
	KnowledgeCount int64             `json:"knowledge_count"`
	AgentCount     int64             `json:"agent_count"`
	Departments    []AdminDeptGrantTag `json:"departments" gorm:"-"`
	Usage30d       UsageTotals       `json:"usage_30d" gorm:"-"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

// AdminKBGovernanceSummary carries the page-level KPIs (global, independent
// of the current filters so the four cards stay stable while filtering).
type AdminKBGovernanceSummary struct {
	EnterpriseCount   int64 `json:"enterprise_count"`
	PersonalCount     int64 `json:"personal_count"`
	SharedCount       int64 `json:"shared_count"`
	KnowledgeCount    int64 `json:"knowledge_count"`
	ReferenceCount30d int64 `json:"reference_count_30d"`
}

// AdminKBGovernancePage is the list envelope with KPI summary.
type AdminKBGovernancePage struct {
	Items    []AdminKBGovernanceItem  `json:"items"`
	Total    int64                    `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"page_size"`
	Summary  AdminKBGovernanceSummary `json:"summary"`
}

// AdminKBDetail is the drawer payload: governance row + reverse bindings +
// 30-day usage trend.
type AdminKBDetail struct {
	Item       AdminKBGovernanceItem `json:"item"`
	Bindings   *AdminKBBindings      `json:"bindings"`
	UsageTrend []UsagePoint          `json:"usage_trend"`
}

const kbGovernanceColumns = "kb.id, kb.name, kb.type, kb.description, kb.tenant_id, t.name AS tenant_name, t.category, " +
	"kb.creator_id, u.username AS creator_name, " +
	"(SELECT COUNT(*) FROM knowledges k WHERE k.knowledge_base_id = kb.id AND k.deleted_at IS NULL) AS knowledge_count, " +
	"kb.created_at, kb.updated_at"

// ListKBGovernance returns the filterable KB governance page. All batch
// enrichment (departments / agents / usage) is one query per dimension.
func (s *AdminResourceService) ListKBGovernance(ctx context.Context, q AdminKBQuery) (*AdminKBGovernancePage, error) {
	q = q.normalized()
	base := func() *gorm.DB {
		db := s.db.WithContext(ctx).Table("knowledge_bases AS kb").
			Joins("LEFT JOIN tenants t ON t.id = kb.tenant_id").
			Where("kb.deleted_at IS NULL").
			Where("kb.is_temporary = ?", false)
		if q.TenantID != 0 {
			db = db.Where("kb.tenant_id = ?", q.TenantID)
		}
		if q.Keyword != "" {
			db = db.Where("LOWER(kb.name) LIKE ?", likePattern(q.Keyword))
		}
		if q.Category != "" {
			db = db.Where("t.category = ?", q.Category)
		}
		if q.DepartmentID != "" {
			db = db.Where("EXISTS (SELECT 1 FROM kb_shares s JOIN organizations o ON o.id = s.organization_id "+
				"WHERE s.knowledge_base_id = kb.id AND s.deleted_at IS NULL AND o.deleted_at IS NULL AND o.department_id = ?)", q.DepartmentID)
		}
		return db
	}
	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, err
	}
	items := make([]AdminKBGovernanceItem, 0)
	err := base().
		Select(kbGovernanceColumns).
		Joins("LEFT JOIN users u ON u.id = kb.creator_id").
		Order("kb.updated_at DESC").
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Scan(&items).Error
	if err != nil {
		return nil, err
	}
	if err := s.enrichKBGovernanceItems(ctx, items); err != nil {
		return nil, err
	}
	summary, err := s.kbGovernanceSummary(ctx)
	if err != nil {
		return nil, err
	}
	return &AdminKBGovernancePage{Items: items, Total: total, Page: q.Page, PageSize: q.PageSize, Summary: summary}, nil
}

// enrichKBGovernanceItems fills departments / agent count / 30-day usage
// for one page of rows using exactly three batch queries (no N+1).
func (s *AdminResourceService) enrichKBGovernanceItems(ctx context.Context, items []AdminKBGovernanceItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}

	var deptRows []struct {
		KnowledgeBaseID string
		ShareID         string
		OrganizationID  string
		OrgName         string
		DepartmentID    string
		Permission      string
	}
	if err := s.db.WithContext(ctx).Table("kb_shares AS s").
		Select("s.knowledge_base_id, s.id AS share_id, s.organization_id, o.name AS org_name, o.department_id, s.permission").
		Joins("JOIN organizations o ON o.id = s.organization_id").
		Where("s.knowledge_base_id IN ? AND s.deleted_at IS NULL AND o.deleted_at IS NULL AND o.department_id <> ''", ids).
		Scan(&deptRows).Error; err != nil {
		return err
	}
	deptByKB := make(map[string][]AdminDeptGrantTag, len(items))
	for _, r := range deptRows {
		deptByKB[r.KnowledgeBaseID] = append(deptByKB[r.KnowledgeBaseID], AdminDeptGrantTag{
			ShareID: r.ShareID, OrganizationID: r.OrganizationID, DepartmentID: r.DepartmentID,
			Name: r.OrgName, Permission: r.Permission,
		})
	}

	agentsByTenant := s.agentsByTenantWithBuiltins(ctx)
	usage, err := s.BatchUsageCounts(ctx, types.ResourceUsageKindKB, ids, 30)
	if err != nil {
		return err
	}
	for i := range items {
		it := &items[i]
		it.Departments = deptByKB[it.ID]
		if it.Departments == nil {
			it.Departments = []AdminDeptGrantTag{}
		}
		for _, a := range agentsByTenant[it.TenantID] {
			if covers, _ := agentCoversKB(a, it.ID, it.TenantID); covers {
				it.AgentCount++
			}
		}
		it.Usage30d = usage[it.ID]
	}
	return nil
}

// agentsByTenantWithBuiltins loads every DB agent in ONE query and merges
// the registry built-ins per workspace in Go (same convention as the
// binding lookups, without a per-tenant query).
func (s *AdminResourceService) agentsByTenantWithBuiltins(ctx context.Context) map[uint64][]*types.CustomAgent {
	var rows []types.CustomAgent
	s.db.WithContext(ctx).Find(&rows)
	byTenant := make(map[uint64][]*types.CustomAgent, len(rows))
	inDB := make(map[string]bool, len(rows))
	for i := range rows {
		a := &rows[i]
		byTenant[a.TenantID] = append(byTenant[a.TenantID], a)
		if types.IsBuiltinAgentID(a.ID) {
			inDB[builtinAgentKey(a.TenantID, a.ID)] = true
		}
	}
	var tenantIDs []uint64
	s.db.WithContext(ctx).Model(&types.Tenant{}).Pluck("id", &tenantIDs)
	for _, tid := range tenantIDs {
		for _, builtinID := range types.GetBuiltinAgentIDs() {
			if inDB[builtinAgentKey(tid, builtinID)] {
				continue
			}
			if a := types.GetBuiltinAgent(builtinID, tid); a != nil {
				a.EnsureDefaults()
				byTenant[tid] = append(byTenant[tid], a)
			}
		}
	}
	return byTenant
}

// kbGovernanceSummary computes the four KPI cards with three aggregates.
func (s *AdminResourceService) kbGovernanceSummary(ctx context.Context) (AdminKBGovernanceSummary, error) {
	var out AdminKBGovernanceSummary
	var catRows []struct {
		Category string
		N        int64
	}
	if err := s.db.WithContext(ctx).Table("knowledge_bases AS kb").
		Select("t.category, COUNT(*) AS n").
		Joins("LEFT JOIN tenants t ON t.id = kb.tenant_id").
		Where("kb.deleted_at IS NULL AND kb.is_temporary = ?", false).
		Group("t.category").Scan(&catRows).Error; err != nil {
		return out, err
	}
	for _, r := range catRows {
		switch r.Category {
		case types.TenantCategoryEnterprise:
			out.EnterpriseCount = r.N
		case types.TenantCategoryShared:
			out.SharedCount = r.N
		default:
			out.PersonalCount += r.N
		}
	}
	if err := s.db.WithContext(ctx).Table("knowledges AS k").
		Joins("JOIN knowledge_bases kb ON kb.id = k.knowledge_base_id").
		Where("k.deleted_at IS NULL AND kb.deleted_at IS NULL AND kb.is_temporary = ?", false).
		Count(&out.KnowledgeCount).Error; err != nil {
		return out, err
	}
	totals, err := s.GetUsageTotals(ctx, types.ResourceUsageKindKB, 30)
	if err != nil {
		return out, err
	}
	out.ReferenceCount30d = totals.ReferenceCount
	return out, nil
}

// GetKBGovernanceDetail assembles the drawer: governance row, reverse
// bindings (agents / shares / indirect exposure) and the 30-day trend.
func (s *AdminResourceService) GetKBGovernanceDetail(ctx context.Context, kbID string) (*AdminKBDetail, error) {
	items := make([]AdminKBGovernanceItem, 0, 1)
	err := s.db.WithContext(ctx).Table("knowledge_bases AS kb").
		Select(kbGovernanceColumns).
		Joins("LEFT JOIN tenants t ON t.id = kb.tenant_id").
		Joins("LEFT JOIN users u ON u.id = kb.creator_id").
		Where("kb.id = ? AND kb.deleted_at IS NULL", kbID).
		Scan(&items).Error
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if err := s.enrichKBGovernanceItems(ctx, items); err != nil {
		return nil, err
	}
	bindings, err := s.GetKBBindings(ctx, kbID)
	if err != nil {
		return nil, err
	}
	trend, err := s.GetUsageTrend(ctx, types.ResourceUsageKindKB, kbID, 0, 30)
	if err != nil {
		return nil, err
	}
	if trend == nil {
		trend = []UsagePoint{}
	}
	return &AdminKBDetail{Item: items[0], Bindings: bindings, UsageTrend: trend}, nil
}

// GrantKBToDepartment shares an enterprise KB into a department org via
// the regular share path (phase 3 D3: zero new auth chain). The caller ctx
// must carry the system-admin flag; the share service's platform branch
// exempts caller identity only, the 3-D read cap stays intact (F11).
// Re-granting updates the permission in place (share service idempotency).
func (s *AdminResourceService) GrantKBToDepartment(
	ctx context.Context, kbID, orgID, permission, reason, actor string,
) (*types.KnowledgeBaseShare, error) {
	if !types.IsSystemAdminFromContext(ctx) {
		return nil, ErrSharePermissionDenied
	}
	if s.kbShare == nil {
		return nil, errors.New("kb share service unavailable")
	}
	var kb types.KnowledgeBase
	if err := s.db.WithContext(ctx).Where("id = ?", kbID).First(&kb).Error; err != nil {
		return nil, err
	}
	if kb.IsTemporary {
		return nil, ErrKBNotEnterprise
	}
	var t types.Tenant
	if err := s.db.WithContext(ctx).Select("id", "category").First(&t, kb.TenantID).Error; err != nil {
		return nil, err
	}
	if t.Category != types.TenantCategoryEnterprise {
		return nil, ErrKBNotEnterprise
	}
	var org types.Organization
	if err := s.db.WithContext(ctx).Where("id = ?", orgID).First(&org).Error; err != nil {
		return nil, err
	}
	if org.DepartmentID == "" {
		return nil, ErrNotDepartmentOrg
	}
	perm := types.OrgMemberRole(strings.TrimSpace(permission))
	if perm != types.OrgRoleViewer && perm != types.OrgRoleEditor {
		return nil, ErrInvalidRole
	}
	share, err := s.kbShare.ShareKnowledgeBase(ctx, kbID, orgID, actor, kb.TenantID, perm)
	if err != nil {
		return nil, err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"reason": reason, "organization_id": orgID, "department_id": org.DepartmentID,
			"permission": string(perm), "share_id": share.ID,
		}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    kb.TenantID,
			ActorUserID: actor,
			Action:      types.AuditActionKBDeptGranted,
			TargetType:  "knowledge_base",
			TargetID:    kbID,
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return share, nil
}
