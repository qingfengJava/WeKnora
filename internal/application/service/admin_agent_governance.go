package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// ErrAgentNotEnterprise is the D8 fail-closed sentinel for agent department
// grants: only agents living in enterprise workspaces accept grants.
var ErrAgentNotEnterprise = errors.New("only enterprise agents can be granted to departments")

// ErrAgentResetNotBuiltin is returned when a reset-default request targets a
// workspace-built agent instead of a built-in one.
var ErrAgentResetNotBuiltin = errors.New("only built-in agents can be reset to platform defaults")

// AdminAgentQuery filters the agent governance list.
type AdminAgentQuery struct {
	TenantID     uint64
	Keyword      string
	Category     string
	DepartmentID string
	Page         int
	PageSize     int
}

func (q AdminAgentQuery) normalized() AdminAgentQuery {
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

// AdminAgentGovernanceItem is the governance row: merged agent whitelist
// plus attribution, department grants and 30-day usage.
type AdminAgentGovernanceItem struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Description     string              `json:"description"`
	Avatar          string              `json:"avatar"`
	TenantID        uint64              `json:"tenant_id"`
	TenantName      string              `json:"tenant_name"`
	Category        string              `json:"category"`
	CreatorID       string              `json:"creator_id"`
	CreatorName     string              `json:"creator_name"`
	Source          string              `json:"source"`
	IsBuiltin       bool                `json:"is_builtin"`
	AgentMode       string              `json:"agent_mode"`
	KBSelectionMode string              `json:"kb_selection_mode"`
	KBCount         int                 `json:"kb_count"`
	SkillCount      int                 `json:"skill_count"`
	ModelID         string              `json:"model_id"`
	ModelName       string              `json:"model_name"`
	Departments     []AdminDeptGrantTag `json:"departments" gorm:"-"`
	Usage30d        UsageTotals         `json:"usage_30d" gorm:"-"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}

// AdminAgentGovernanceSummary carries the global KPI cards.
type AdminAgentGovernanceSummary struct {
	EnterpriseCount int64 `json:"enterprise_count"`
	PersonalCount   int64 `json:"personal_count"`
	SkillCount      int64 `json:"skill_count"`
	SessionCount30d int64 `json:"session_count_30d"`
}

// AdminAgentGovernancePage is the list envelope with KPI summary.
type AdminAgentGovernancePage struct {
	Items    []AdminAgentGovernanceItem  `json:"items"`
	Total    int64                       `json:"total"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"page_size"`
	Summary  AdminAgentGovernanceSummary `json:"summary"`
}

// AdminAgentDetail is the drawer payload: governance row + forward
// bindings (KB scope / skills / shares) + usage trend + system prompt.
type AdminAgentDetail struct {
	Item         AdminAgentGovernanceItem `json:"item"`
	Bindings     *AdminAgentBindings      `json:"bindings"`
	UsageTrend   []UsagePoint             `json:"usage_trend"`
	SystemPrompt string                   `json:"system_prompt"`
}

type agentTenantInfo struct {
	Name     string
	Category string
}

// ListAgentGovernance merges registry built-ins with DB rows (same
// convention as ListAgents), then filters / paginates / enriches in Go.
func (s *AdminResourceService) ListAgentGovernance(ctx context.Context, q AdminAgentQuery) (*AdminAgentGovernancePage, error) {
	q = q.normalized()

	dbQ := s.db.WithContext(ctx).Model(&types.CustomAgent{})
	if q.TenantID != 0 {
		dbQ = dbQ.Where("tenant_id = ?", q.TenantID)
	}
	var rows []types.CustomAgent
	if err := dbQ.Find(&rows).Error; err != nil {
		return nil, err
	}
	// Built-in rows are seeded with the locale active at first run; overlay
	// the current request locale before keyword filtering and display so the
	// admin console shows the same localized names as the workspace UI.
	for i := range rows {
		if types.IsBuiltinAgentID(rows[i].ID) {
			types.ApplyBuiltinAgentLocalization(ctx, &rows[i])
		}
	}

	tenantInfo := s.agentTenantInfoMap(ctx)
	inScope := make(map[uint64]bool)
	if q.TenantID != 0 {
		inScope[q.TenantID] = true
	} else {
		for tid := range tenantInfo {
			inScope[tid] = true
		}
	}

	inDB := make(map[string]bool, len(rows))
	for i := range rows {
		inDB[builtinAgentKey(rows[i].TenantID, rows[i].ID)] = true
	}

	// Department filter: resolve the granted (tenant, agent) keys once.
	deptKeys := map[string]bool{}
	if q.DepartmentID != "" {
		var granted []struct {
			AgentID        string
			SourceTenantID uint64
		}
		if err := s.db.WithContext(ctx).Table("agent_shares AS s").
			Select("s.agent_id, s.source_tenant_id").
			Joins("JOIN organizations o ON o.id = s.organization_id").
			Where("s.deleted_at IS NULL AND o.deleted_at IS NULL AND o.department_id = ?", q.DepartmentID).
			Scan(&granted).Error; err != nil {
			return nil, err
		}
		for _, g := range granted {
			deptKeys[builtinAgentKey(g.SourceTenantID, g.AgentID)] = true
		}
	}

	matches := func(a *types.CustomAgent, source string) bool {
		info := tenantInfo[a.TenantID]
		if q.Category != "" && agentGovernanceScope(source, info.Category) != q.Category {
			return false
		}
		if q.DepartmentID != "" && !deptKeys[builtinAgentKey(a.TenantID, a.ID)] {
			return false
		}
		if q.Keyword != "" && !strings.Contains(strings.ToLower(a.Name), strings.ToLower(q.Keyword)) {
			return false
		}
		return true
	}

	// Built-ins first in registry order (matching ListAgents), then custom
	// rows most recently updated first.
	items := make([]AdminAgentGovernanceItem, 0, len(rows)+len(inScope)*len(types.GetBuiltinAgentIDs()))
	for _, builtinID := range types.GetBuiltinAgentIDs() {
		for tid := range inScope {
			if inDB[builtinAgentKey(tid, builtinID)] {
				continue
			}
			a := types.GetBuiltinAgentWithContext(ctx, builtinID, tid)
			if a == nil {
				continue
			}
			a.EnsureDefaults()
			if !matches(a, "builtin") {
				continue
			}
			items = append(items, agentGovernanceItem(a, "builtin", tenantInfo))
		}
	}
	custom := make([]types.CustomAgent, 0, len(rows))
	customSources := make(map[string]string, len(rows))
	for _, a := range rows {
		source := "custom"
		if types.IsBuiltinAgentID(a.ID) {
			source = "customized"
		}
		if !matches(&a, source) {
			continue
		}
		custom = append(custom, a)
		customSources[builtinAgentKey(a.TenantID, a.ID)] = source
	}
	sort.Slice(custom, func(i, j int) bool { return custom[i].UpdatedAt.After(custom[j].UpdatedAt) })
	for i := range custom {
		a := &custom[i]
		source := customSources[builtinAgentKey(a.TenantID, a.ID)]
		if source == "" {
			source = "custom"
		}
		items = append(items, agentGovernanceItem(a, source, tenantInfo))
	}

	summary, err := s.agentGovernanceSummary(ctx, tenantInfo)
	if err != nil {
		return nil, err
	}

	total := int64(len(items))
	start := (q.Page - 1) * q.PageSize
	if start > len(items) {
		start = len(items)
	}
	end := start + q.PageSize
	if end > len(items) {
		end = len(items)
	}
	pageItems := items[start:end]
	if err := s.enrichAgentGovernanceItems(ctx, pageItems); err != nil {
		return nil, err
	}
	return &AdminAgentGovernancePage{Items: pageItems, Total: total, Page: q.Page, PageSize: q.PageSize, Summary: summary}, nil
}

// agentGovernanceScope decides which console tab owns an agent:
// built-in templates and customized built-ins are enterprise-governed assets
// even when instantiated inside a personal workspace; only agents created by
// personal-workspace members count as personal custom agents.
func agentGovernanceScope(source, tenantCategory string) string {
	if source == "builtin" || source == "customized" {
		return types.TenantCategoryEnterprise
	}
	if tenantCategory == types.TenantCategoryPersonal {
		return types.TenantCategoryPersonal
	}
	return types.TenantCategoryEnterprise
}

func agentGovernanceItem(a *types.CustomAgent, source string, tenantInfo map[uint64]agentTenantInfo) AdminAgentGovernanceItem {
	info := tenantInfo[a.TenantID]
	return AdminAgentGovernanceItem{
		ID: a.ID, Name: a.Name, Description: a.Description, Avatar: a.Avatar, TenantID: a.TenantID,
		TenantName: info.Name, Category: info.Category,
		CreatorID: a.CreatedBy, Source: source, IsBuiltin: types.IsBuiltinAgentID(a.ID),
		AgentMode: string(a.Config.AgentMode), KBSelectionMode: a.Config.KBSelectionMode,
		KBCount: len(a.Config.KnowledgeBases), SkillCount: len(a.Config.SelectedSkills),
		ModelID:   a.Config.ModelID,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
		Departments: []AdminDeptGrantTag{},
	}
}

func (s *AdminResourceService) agentTenantInfoMap(ctx context.Context) map[uint64]agentTenantInfo {
	var tenants []types.Tenant
	s.db.WithContext(ctx).Select("id", "name", "category").Find(&tenants)
	out := make(map[uint64]agentTenantInfo, len(tenants))
	for _, t := range tenants {
		out[t.ID] = agentTenantInfo{Name: t.Name, Category: t.Category}
	}
	return out
}

// enrichAgentGovernanceItems fills departments / model name / 30-day usage
// with three batch queries (no N+1).
func (s *AdminResourceService) enrichAgentGovernanceItems(ctx context.Context, items []AdminAgentGovernanceItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, 0, len(items))
	modelIDs := make([]string, 0, len(items))
	seenModel := make(map[string]bool)
	for _, it := range items {
		ids = append(ids, it.ID)
		if it.ModelID != "" && !seenModel[it.ModelID] {
			seenModel[it.ModelID] = true
			modelIDs = append(modelIDs, it.ModelID)
		}
	}

	var deptRows []struct {
		AgentID        string
		SourceTenantID uint64
		ShareID        string
		OrganizationID string
		OrgName        string
		DepartmentID   string
		Permission     string
	}
	if err := s.db.WithContext(ctx).Table("agent_shares AS s").
		Select("s.agent_id, s.source_tenant_id, s.id AS share_id, s.organization_id, o.name AS org_name, o.department_id, s.permission").
		Joins("JOIN organizations o ON o.id = s.organization_id").
		Where("s.agent_id IN ? AND s.deleted_at IS NULL AND o.deleted_at IS NULL AND o.department_id <> ''", ids).
		Scan(&deptRows).Error; err != nil {
		return err
	}
	deptByKey := make(map[string][]AdminDeptGrantTag, len(items))
	for _, r := range deptRows {
		key := builtinAgentKey(r.SourceTenantID, r.AgentID)
		deptByKey[key] = append(deptByKey[key], AdminDeptGrantTag{
			ShareID: r.ShareID, OrganizationID: r.OrganizationID, DepartmentID: r.DepartmentID,
			Name: r.OrgName, Permission: r.Permission,
		})
	}

	modelNames := make(map[string]string, len(modelIDs))
	if len(modelIDs) > 0 {
		var models []types.Model
		if err := s.db.WithContext(ctx).Select("id", "name", "display_name").
			Where("id IN ?", modelIDs).Find(&models).Error; err != nil {
			return err
		}
		for _, m := range models {
			name := m.DisplayName
			if name == "" {
				name = m.Name
			}
			modelNames[m.ID] = name
		}
	}

	usage, err := s.BatchUsageCountsByTenant(ctx, types.ResourceUsageKindAgent, ids, 30)
	if err != nil {
		return err
	}
	for i := range items {
		it := &items[i]
		key := builtinAgentKey(it.TenantID, it.ID)
		if tags := deptByKey[key]; tags != nil {
			it.Departments = tags
		}
		it.ModelName = modelNames[it.ModelID]
		it.Usage30d = usage[key]
	}
	return nil
}

// agentGovernanceSummary computes the KPI cards: merged counts per category
// (built-ins included, same convention as the list), installed skills and
// 30-day agent sessions.
func (s *AdminResourceService) agentGovernanceSummary(ctx context.Context, tenantInfo map[uint64]agentTenantInfo) (AdminAgentGovernanceSummary, error) {
	var out AdminAgentGovernanceSummary
	var rows []types.CustomAgent
	if err := s.db.WithContext(ctx).Select("id", "tenant_id").Find(&rows).Error; err != nil {
		return out, err
	}
	inDB := make(map[string]bool, len(rows))
	for _, a := range rows {
		inDB[builtinAgentKey(a.TenantID, a.ID)] = true
		source := "custom"
		if types.IsBuiltinAgentID(a.ID) {
			source = "customized"
		}
		if agentGovernanceScope(source, tenantInfo[a.TenantID].Category) == types.TenantCategoryPersonal {
			out.PersonalCount++
		} else {
			out.EnterpriseCount++
		}
	}
	for tid := range tenantInfo {
		for _, builtinID := range types.GetBuiltinAgentIDs() {
			if inDB[builtinAgentKey(tid, builtinID)] {
				continue
			}
			// Same existence check as the list merge: only registry-loaded
			// built-ins count (keeps KPI and rows on one convention).
			if types.GetBuiltinAgent(builtinID, tid) == nil {
				continue
			}
			// Virtual built-ins are enterprise-governed assets regardless of
			// which workspace category they appear in.
			out.EnterpriseCount++
		}
	}
	if err := s.db.WithContext(ctx).Model(&types.TenantSkillEntity{}).Count(&out.SkillCount).Error; err != nil {
		return out, err
	}
	totals, err := s.GetUsageTotals(ctx, types.ResourceUsageKindAgent, 30)
	if err != nil {
		return out, err
	}
	out.SessionCount30d = totals.SessionCount
	return out, nil
}

// GetAgentGovernanceDetail assembles the drawer for one (tenant, agent).
func (s *AdminResourceService) GetAgentGovernanceDetail(ctx context.Context, tenantID uint64, agentID string) (*AdminAgentDetail, error) {
	var agent types.CustomAgent
	err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", agentID, tenantID).First(&agent).Error
	source := "custom"
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) || !types.IsBuiltinAgentID(agentID) {
			return nil, err
		}
		virtual := types.GetBuiltinAgentWithContext(ctx, agentID, tenantID)
		if virtual == nil {
			return nil, gorm.ErrRecordNotFound
		}
		virtual.EnsureDefaults()
		agent = *virtual
		source = "builtin"
	} else if types.IsBuiltinAgentID(agent.ID) {
		types.ApplyBuiltinAgentLocalization(ctx, &agent)
		source = "customized"
	}
	tenantInfo := s.agentTenantInfoMap(ctx)
	item := agentGovernanceItem(&agent, source, tenantInfo)
	items := []AdminAgentGovernanceItem{item}
	if err := s.enrichAgentGovernanceItems(ctx, items); err != nil {
		return nil, err
	}
	bindings, err := s.GetAgentBindings(ctx, tenantID, agentID)
	if err != nil {
		return nil, err
	}
	trend, err := s.GetUsageTrend(ctx, types.ResourceUsageKindAgent, agentID, tenantID, 30)
	if err != nil {
		return nil, err
	}
	if trend == nil {
		trend = []UsagePoint{}
	}
	return &AdminAgentDetail{Item: items[0], Bindings: bindings, UsageTrend: trend, SystemPrompt: agent.Config.SystemPrompt}, nil
}

// ResetAgentToDefault removes the workspace's customized configuration record
// for a built-in agent so the registry default takes effect again. The delete
// is hard-deleted and scoped by tenant because built-in agent ids repeat
// across workspaces; the built-in agent itself stays available virtually.
func (s *AdminResourceService) ResetAgentToDefault(
	ctx context.Context, tenantID uint64, agentID, reason, actor string,
) error {
	if !types.IsBuiltinAgentID(agentID) {
		return ErrAgentResetNotBuiltin
	}
	var agent types.CustomAgent
	if err := s.db.WithContext(ctx).
		Where("id = ? AND tenant_id = ?", agentID, tenantID).
		First(&agent).Error; err != nil {
		return err
	}
	if !agent.IsBuiltin {
		return ErrAgentResetNotBuiltin
	}
	if err := s.db.WithContext(ctx).Unscoped().
		Where("id = ? AND tenant_id = ? AND is_builtin = ?", agentID, tenantID, true).
		Delete(&types.CustomAgent{}).Error; err != nil {
		return err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"name": agent.Name, "builtin": true, "reset_to_default": true,
			"reason": reason, "via": "platform_admin",
		}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    tenantID,
			ActorUserID: actor,
			Action:      types.AuditActionAgentUpdated,
			TargetType:  "agent",
			TargetID:    agentID,
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return nil
}

// GrantAgentToDepartment shares an enterprise agent into a department org
// (read-only, the only agent share permission). Composite key: tenantID is
// mandatory because built-in agent ids repeat across workspaces.
func (s *AdminResourceService) GrantAgentToDepartment(
	ctx context.Context, tenantID uint64, agentID, orgID, reason, actor string,
) (*types.AgentShare, error) {
	if !types.IsSystemAdminFromContext(ctx) {
		return nil, ErrAgentSharePermission
	}
	if s.agentShare == nil {
		return nil, errors.New("agent share service unavailable")
	}
	var agent types.CustomAgent
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", agentID, tenantID).First(&agent).Error; err != nil {
		return nil, err
	}
	var t types.Tenant
	if err := s.db.WithContext(ctx).Select("id", "category").First(&t, tenantID).Error; err != nil {
		return nil, err
	}
	if t.Category != types.TenantCategoryEnterprise {
		return nil, ErrAgentNotEnterprise
	}
	var org types.Organization
	if err := s.db.WithContext(ctx).Where("id = ?", orgID).First(&org).Error; err != nil {
		return nil, err
	}
	if org.DepartmentID == "" {
		return nil, ErrNotDepartmentOrg
	}
	share, err := s.agentShare.ShareAgent(ctx, agentID, orgID, actor, tenantID, types.OrgRoleViewer)
	if err != nil {
		return nil, err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"reason": reason, "organization_id": orgID, "department_id": org.DepartmentID,
			"permission": string(types.OrgRoleViewer), "share_id": share.ID,
		}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    tenantID,
			ActorUserID: actor,
			Action:      types.AuditActionAgentDeptGranted,
			TargetType:  "agent",
			TargetID:    agentID,
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return share, nil
}
