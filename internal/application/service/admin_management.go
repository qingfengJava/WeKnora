package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// logAdminAction records one platform-level governance action. Best-effort:
// audit failures never fail the write.
func (s *AdminResourceService) logAdminAction(
	ctx context.Context, action types.AuditAction, tenantID uint64, actor, targetType, targetID, targetName, reason string,
	extra map[string]any,
) {
	if s.audit == nil {
		return
	}
	details := types.JSON(nil)
	payload := map[string]any{"reason": reason, "name": targetName, "target_id": targetID}
	for k, v := range extra {
		payload[k] = v
	}
	if b, err := json.Marshal(payload); err == nil {
		details = types.JSON(b)
	}
	_ = s.audit.Log(ctx, &types.AuditLog{
		TenantID: tenantID, ActorUserID: actor, Action: action,
		TargetType: targetType, TargetID: targetID,
		Outcome: types.AuditOutcomeSuccess, Details: details,
	})
}

// ---------- Efficiency metrics (S21) ----------

// EfficiencyDefinition documents how one KPI is computed.
type EfficiencyDefinition struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Formula string `json:"formula"`
	Source  string `json:"source"`
	Refresh string `json:"refresh"`
}

// EfficiencyPoint is one day of the efficiency trend.
type EfficiencyPoint struct {
	Date     string `json:"date"`
	Sessions int64  `json:"sessions"`
	Messages int64  `json:"messages"`
	Tokens   int64  `json:"tokens"`
}

// EfficiencyDepartment is one department row of the efficiency comparison.
type EfficiencyDepartment struct {
	DepartmentID     string  `json:"department_id"`
	Name             string  `json:"name"`
	Sessions         int64   `json:"sessions"`
	Messages         int64   `json:"messages"`
	Tokens           int64   `json:"tokens"`
	TokensPerSession float64 `json:"tokens_per_session"`
}

// AdminEfficiency is the overview efficiency payload: KPI + trend + dept
// breakdown + metric definitions (so the UI never invents formulas).
type AdminEfficiency struct {
	Days               int                    `json:"days"`
	Sessions           int64                  `json:"sessions"`
	Messages           int64                  `json:"messages"`
	Tokens             int64                  `json:"tokens"`
	TokensPerSession   float64                `json:"tokens_per_session"`
	RepliesPerKTokens  float64                `json:"replies_per_k_tokens"`
	MessagesPerSession float64                `json:"messages_per_session"`
	Trend              []EfficiencyPoint      `json:"trend"`
	Departments        []EfficiencyDepartment `json:"departments"`
	Definitions        []EfficiencyDefinition `json:"definitions"`
}

func safeDivide(numerator, denominator float64) float64 {
	if denominator == 0 {
		return 0
	}
	return numerator / denominator
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

// GetOverviewEfficiency computes token efficiency KPIs from resource_usage_daily
// (model kind) plus 30-day trend and department breakdown. No new collection.
func (s *AdminResourceService) GetOverviewEfficiency(ctx context.Context, days int) (*AdminEfficiency, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	out := &AdminEfficiency{
		Days: days, Trend: []EfficiencyPoint{}, Departments: []EfficiencyDepartment{},
		Definitions: []EfficiencyDefinition{
			{Key: "tokens_per_session", Name: "每会话平均 Token", Formula: "Token 消耗 / 会话数", Source: "resource_usage_daily (kind=model)", Refresh: "T+1"},
			{Key: "replies_per_k_tokens", Name: "每千 Token 有效回复", Formula: "模型回复数 × 1000 / Token 消耗", Source: "resource_usage_daily (kind=model)", Refresh: "T+1"},
			{Key: "messages_per_session", Name: "回复 / 会话比", Formula: "模型回复数 / 会话数", Source: "resource_usage_daily (kind=model)", Refresh: "T+1"},
			{Key: "dept_breakdown", Name: "部门效率横比", Formula: "按部门组织聚合会话 / 回复 / Token", Source: "resource_usage_daily + organization_tenant_members", Refresh: "T+1"},
		},
	}
	var totals struct {
		Sessions int64
		Messages int64
		Tokens   int64
	}
	if err := s.db.WithContext(ctx).Table("resource_usage_daily").
		Select("COALESCE(SUM(session_count),0) AS sessions, COALESCE(SUM(message_count),0) AS messages, COALESCE(SUM(token_count),0) AS tokens").
		Where("resource_kind = ? AND stat_date >= ?", types.ResourceUsageKindModel, since).
		Scan(&totals).Error; err != nil {
		return nil, err
	}
	out.Sessions = totals.Sessions
	out.Messages = totals.Messages
	out.Tokens = totals.Tokens
	out.TokensPerSession = round2(safeDivide(float64(totals.Tokens), float64(totals.Sessions)))
	out.RepliesPerKTokens = round2(safeDivide(float64(totals.Messages)*1000, float64(totals.Tokens)))
	out.MessagesPerSession = round2(safeDivide(float64(totals.Messages), float64(totals.Sessions)))

	var trend []struct {
		Date     string
		Sessions int64
		Messages int64
		Tokens   int64
	}
	if err := s.db.WithContext(ctx).Table("resource_usage_daily").
		Select("stat_date AS date, COALESCE(SUM(session_count),0) AS sessions, COALESCE(SUM(message_count),0) AS messages, COALESCE(SUM(token_count),0) AS tokens").
		Where("resource_kind = ? AND stat_date >= ?", types.ResourceUsageKindModel, since).
		Group("stat_date").Order("stat_date ASC").Scan(&trend).Error; err != nil {
		return nil, err
	}
	for _, p := range trend {
		out.Trend = append(out.Trend, EfficiencyPoint{Date: p.Date, Sessions: p.Sessions, Messages: p.Messages, Tokens: p.Tokens})
	}

	var depts []EfficiencyDepartment
	if err := s.db.WithContext(ctx).Table("resource_usage_daily AS u").
		Select("o.department_id, o.name, COALESCE(SUM(u.session_count),0) AS sessions, COALESCE(SUM(u.message_count),0) AS messages, COALESCE(SUM(u.token_count),0) AS tokens").
		Joins("JOIN organization_tenant_members m ON m.tenant_id = u.tenant_id").
		Joins("JOIN organizations o ON o.id = m.organization_id").
		Where("u.resource_kind = ? AND u.stat_date >= ? AND o.department_id <> '' AND o.deleted_at IS NULL",
			types.ResourceUsageKindModel, since).
		Group("o.department_id, o.name").
		Order("tokens DESC").Limit(10).Scan(&depts).Error; err == nil {
		for i := range depts {
			depts[i].TokensPerSession = round2(safeDivide(float64(depts[i].Tokens), float64(depts[i].Sessions)))
		}
		if depts != nil {
			out.Departments = depts
		}
	}
	return out, nil
}

// ---------- Skill governance (S21) ----------

// AdminSkillAgentRef is one agent referencing a skill.
type AdminSkillAgentRef struct {
	AgentID   string `json:"agent_id"`
	AgentName string `json:"agent_name"`
	TenantID  uint64 `json:"tenant_id"`
	Missing   bool   `json:"missing"`
}

// AdminSkillGovernanceItem is one skill row (catalog/installed/name union).
type AdminSkillGovernanceItem struct {
	CatalogID      string               `json:"catalog_id"`
	SkillName      string               `json:"skill_name"`
	Version        string               `json:"version"`
	Description    string               `json:"description"`
	TenantID       uint64               `json:"tenant_id"`
	TenantName     string               `json:"tenant_name"`
	Category       string               `json:"category"`
	Installed      bool                 `json:"installed"`
	InstalledCount int64                `json:"installed_count"`
	Enabled        bool                 `json:"enabled"`
	AgentCount     int64                `json:"agent_count"`
	Missing        bool                 `json:"missing"`
	MissingCount   int64                `json:"missing_count"`
	AgentRefs      []AdminSkillAgentRef `json:"agent_refs"`
	Departments    []AdminDeptGrantTag  `json:"departments"`
	CreatedAt      time.Time            `json:"created_at"`
	UpdatedAt      time.Time            `json:"updated_at"`
}

// AdminSkillGovernanceSummary carries the KPI cards.
type AdminSkillGovernanceSummary struct {
	CatalogCount   int64 `json:"catalog_count"`
	InstalledCount int64 `json:"installed_count"`
	TenantCount    int64 `json:"tenant_count"`
	AgentBound     int64 `json:"agent_bound"`
	MissingCount   int64 `json:"missing_count"`
}

// AdminSkillGovernancePage is the list envelope.
type AdminSkillGovernancePage struct {
	Items    []AdminSkillGovernanceItem  `json:"items"`
	Total    int64                       `json:"total"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"page_size"`
	Summary  AdminSkillGovernanceSummary `json:"summary"`
}

// AdminSkillQuery filters the skill governance list.
type AdminSkillQuery struct {
	TenantID     uint64
	Keyword      string
	Category     string
	DepartmentID string
	Page         int
	PageSize     int
}

func (q AdminSkillQuery) normalized() AdminSkillQuery {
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

type adminSkillKey struct {
	TenantID uint64
	Name     string
}

// ListSkillGovernance merges catalog definitions, sandbox installs and agent
// references across workspaces. All enrichment is batched (no N+1).
func (s *AdminResourceService) ListSkillGovernance(ctx context.Context, q AdminSkillQuery) (*AdminSkillGovernancePage, error) {
	q = q.normalized()
	tenantInfo := s.agentTenantInfoMap(ctx)

	items := map[adminSkillKey]*AdminSkillGovernanceItem{}
	ensure := func(tenantID uint64, name string) *AdminSkillGovernanceItem {
		key := adminSkillKey{tenantID, name}
		if it, ok := items[key]; ok {
			return it
		}
		it := &AdminSkillGovernanceItem{
			SkillName: name, TenantID: tenantID,
			TenantName: tenantInfo[tenantID].Name, Category: tenantInfo[tenantID].Category,
			AgentRefs: []AdminSkillAgentRef{}, Departments: []AdminDeptGrantTag{},
		}
		items[key] = it
		return it
	}

	var catalogs []types.TenantSkillCatalogEntity
	if err := s.db.WithContext(ctx).Find(&catalogs).Error; err != nil {
		return nil, err
	}
	for i := range catalogs {
		c := &catalogs[i]
		it := ensure(c.TenantID, c.Name)
		it.CatalogID = c.ID
		if c.Version != "" {
			it.Version = c.Version
		}
		if c.Description != "" {
			it.Description = c.Description
		}
		it.CreatedAt, it.UpdatedAt = c.CreatedAt, c.UpdatedAt
	}

	var installed []types.TenantSkillEntity
	if err := s.db.WithContext(ctx).Find(&installed).Error; err != nil {
		return nil, err
	}
	for i := range installed {
		inst := &installed[i]
		it := ensure(inst.TenantID, inst.Name)
		it.Installed = true
		it.InstalledCount++
		if inst.Enabled {
			it.Enabled = true
		}
		if inst.Version != "" && it.Version == "" {
			it.Version = inst.Version
		}
		if it.CreatedAt.IsZero() {
			it.CreatedAt, it.UpdatedAt = inst.CreatedAt, inst.UpdatedAt
		}
	}

	// Department shares (skill_shares -> department orgs).
	var shareRows []struct {
		TenantID       uint64
		SkillName      string
		ShareID        string
		OrganizationID string
		OrgName        string
		DepartmentID   string
		Permission     string
	}
	if err := s.db.WithContext(ctx).Table("skill_shares AS s").
		Select("s.tenant_id, s.skill_name, s.id AS share_id, s.organization_id, o.name AS org_name, o.department_id, s.permission").
		Joins("JOIN organizations o ON o.id = s.organization_id").
		Where("s.deleted_at IS NULL AND o.deleted_at IS NULL AND o.department_id <> ''").
		Scan(&shareRows).Error; err == nil {
		for _, r := range shareRows {
			it := ensure(r.TenantID, r.SkillName)
			it.Departments = append(it.Departments, AdminDeptGrantTag{
				ShareID: r.ShareID, OrganizationID: r.OrganizationID,
				DepartmentID: r.DepartmentID, Name: r.OrgName, Permission: r.Permission,
			})
		}
	}

	// Agent references + missing dependency detection.
	var agents []types.CustomAgent
	if err := s.db.WithContext(ctx).Find(&agents).Error; err != nil {
		return nil, err
	}
	for i := range agents {
		a := &agents[i]
		mode := a.Config.SkillsSelectionMode
		switch mode {
		case "selected":
			for _, name := range a.Config.SelectedSkills {
				key := adminSkillKey{a.TenantID, name}
				it, exists := items[key]
				missing := !exists
				if !exists {
					it = ensure(a.TenantID, name)
					it.Missing = true
				}
				it.AgentCount++
				if missing {
					it.MissingCount++
				}
				it.AgentRefs = append(it.AgentRefs, AdminSkillAgentRef{
					AgentID: a.ID, AgentName: a.Name, TenantID: a.TenantID, Missing: missing,
				})
			}
		case "all":
			for key, it := range items {
				if key.TenantID != a.TenantID {
					continue
				}
				it.AgentCount++
				it.AgentRefs = append(it.AgentRefs, AdminSkillAgentRef{
					AgentID: a.ID, AgentName: a.Name, TenantID: a.TenantID,
				})
			}
		}
	}

	all := make([]AdminSkillGovernanceItem, 0, len(items))
	summary := AdminSkillGovernanceSummary{TenantCount: int64(len(tenantInfo))}
	for _, it := range items {
		if it.CatalogID != "" {
			summary.CatalogCount++
		}
		if it.Installed {
			summary.InstalledCount++
		}
		if it.AgentCount > 0 {
			summary.AgentBound++
		}
		if it.MissingCount > 0 {
			summary.MissingCount++
		}
		if q.TenantID != 0 && it.TenantID != q.TenantID {
			continue
		}
		if q.Category != "" && it.Category != q.Category {
			continue
		}
		if q.Keyword != "" && !strings.Contains(strings.ToLower(it.SkillName), strings.ToLower(q.Keyword)) {
			continue
		}
		if q.DepartmentID != "" {
			matched := false
			for _, d := range it.Departments {
				if d.DepartmentID == q.DepartmentID {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		sort.Slice(it.AgentRefs, func(a, b int) bool { return it.AgentRefs[a].AgentName < it.AgentRefs[b].AgentName })
		all = append(all, *it)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].TenantID != all[j].TenantID {
			return all[i].TenantID < all[j].TenantID
		}
		return all[i].SkillName < all[j].SkillName
	})

	total := int64(len(all))
	start := (q.Page - 1) * q.PageSize
	if start > len(all) {
		start = len(all)
	}
	end := start + q.PageSize
	if end > len(all) {
		end = len(all)
	}
	return &AdminSkillGovernancePage{
		Items: all[start:end], Total: total, Page: q.Page, PageSize: q.PageSize, Summary: summary,
	}, nil
}

// skillExists reports whether the workspace has a catalog or installed skill
// with the given name.
func (s *AdminResourceService) skillExists(ctx context.Context, tenantID uint64, name string) (bool, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&types.TenantSkillCatalogEntity{}).
		Where("tenant_id = ? AND name = ?", tenantID, name).Count(&n).Error; err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	if err := s.db.WithContext(ctx).Model(&types.TenantSkillEntity{}).
		Where("tenant_id = ? AND name = ?", tenantID, name).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// SetSkillEnabled flips the enabled flag of every install row of one skill in
// a workspace (visibility to agents only; files stay in the image).
func (s *AdminResourceService) SetSkillEnabled(
	ctx context.Context, tenantID uint64, skillName string, enabled bool, reason, actor string,
) error {
	res := s.db.WithContext(ctx).Model(&types.TenantSkillEntity{}).
		Where("tenant_id = ? AND name = ?", tenantID, skillName).
		Update("enabled", enabled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	s.logAdminAction(ctx, types.AuditActionSkillToggled, tenantID, actor, "skill", skillName, skillName, reason,
		map[string]any{"enabled": enabled, "skill_name": skillName})
	return nil
}

// GrantSkillToDepartment shares a workspace skill with a department org.
func (s *AdminResourceService) GrantSkillToDepartment(
	ctx context.Context, tenantID uint64, skillName, orgID, permission, reason, actor string,
) (*types.SkillShare, error) {
	var org types.Organization
	if err := s.db.WithContext(ctx).Where("id = ?", orgID).First(&org).Error; err != nil {
		return nil, err
	}
	if org.DepartmentID == "" {
		return nil, ErrNotDepartmentOrg
	}
	perm := strings.TrimSpace(permission)
	if perm == "" {
		perm = string(types.OrgRoleViewer)
	}
	if perm != string(types.OrgRoleViewer) && perm != string(types.OrgRoleEditor) {
		return nil, ErrInvalidRole
	}
	exists, err := s.skillExists(ctx, tenantID, skillName)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, gorm.ErrRecordNotFound
	}
	var share types.SkillShare
	err = s.db.WithContext(ctx).
		Where("tenant_id = ? AND skill_name = ? AND organization_id = ?", tenantID, skillName, orgID).
		First(&share).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		share = types.SkillShare{
			ID: uuid.NewString(), TenantID: tenantID, SkillName: skillName, OrganizationID: orgID,
			Permission: perm, SharedBy: actor,
		}
	} else if err != nil {
		return nil, err
	}
	share.Permission = perm
	if err := s.db.WithContext(ctx).Save(&share).Error; err != nil {
		return nil, err
	}
	s.logAdminAction(ctx, types.AuditActionSkillDeptGranted, tenantID, actor, "skill", skillName, skillName, reason,
		map[string]any{
			"organization_id": orgID, "department_id": org.DepartmentID,
			"permission": perm, "share_id": share.ID, "skill_name": skillName,
		})
	return &share, nil
}

// RevokeSkillShare soft-deletes one skill department share.
func (s *AdminResourceService) RevokeSkillShare(ctx context.Context, shareID, reason, actor string) error {
	var share types.SkillShare
	if err := s.db.WithContext(ctx).Where("id = ?", shareID).First(&share).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Delete(&share).Error; err != nil {
		return err
	}
	s.logAdminAction(ctx, types.AuditActionSkillDeptRevoked, share.TenantID, actor, "skill", share.SkillName, share.SkillName, reason,
		map[string]any{"share_id": shareID, "organization_id": share.OrganizationID, "skill_name": share.SkillName})
	return nil
}

// SetSkillAgentBinding adds/removes a skill name from an agent's selected
// skills. Binding validates that the skill exists in the agent's workspace.
func (s *AdminResourceService) SetSkillAgentBinding(
	ctx context.Context, tenantID uint64, agentID, skillName string, bind bool, reason, actor string,
) error {
	var agent types.CustomAgent
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", agentID, tenantID).First(&agent).Error; err != nil {
		return err
	}
	if bind {
		exists, err := s.skillExists(ctx, tenantID, skillName)
		if err != nil {
			return err
		}
		if !exists {
			return gorm.ErrRecordNotFound
		}
	}
	cfg := agent.Config
	next := make([]string, 0, len(cfg.SelectedSkills)+1)
	found := false
	for _, n := range cfg.SelectedSkills {
		if n == skillName {
			found = true
			if bind {
				next = append(next, n)
			}
			continue
		}
		next = append(next, n)
	}
	if bind && !found {
		next = append(next, skillName)
	}
	cfg.SelectedSkills = next
	if bind && cfg.SkillsSelectionMode != "all" {
		cfg.SkillsSelectionMode = "selected"
	}
	if err := s.db.WithContext(ctx).Model(&types.CustomAgent{}).
		Where("id = ? AND tenant_id = ?", agentID, tenantID).
		Update("config", cfg).Error; err != nil {
		return err
	}
	action := types.AuditActionSkillAgentUnbound
	if bind {
		action = types.AuditActionSkillAgentBound
	}
	s.logAdminAction(ctx, action, tenantID, actor, "agent", agentID, agent.Name, reason,
		map[string]any{"skill_name": skillName, "bound": bind})
	return nil
}

// SetAgentKBBinding attaches/detaches one knowledge base on an agent config.
func (s *AdminResourceService) SetAgentKBBinding(
	ctx context.Context, tenantID uint64, agentID, kbID string, bind bool, reason, actor string,
) error {
	var agent types.CustomAgent
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", agentID, tenantID).First(&agent).Error; err != nil {
		return err
	}
	if bind {
		var kb types.KnowledgeBase
		if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", kbID).First(&kb).Error; err != nil {
			return err
		}
	}
	cfg := agent.Config
	next := make([]string, 0, len(cfg.KnowledgeBases)+1)
	found := false
	for _, id := range cfg.KnowledgeBases {
		if id == kbID {
			found = true
			if bind {
				next = append(next, id)
			}
			continue
		}
		next = append(next, id)
	}
	if bind && !found {
		next = append(next, kbID)
	}
	cfg.KnowledgeBases = next
	if bind && cfg.KBSelectionMode != "all" {
		cfg.KBSelectionMode = "selected"
	}
	if err := s.db.WithContext(ctx).Model(&types.CustomAgent{}).
		Where("id = ? AND tenant_id = ?", agentID, tenantID).
		Update("config", cfg).Error; err != nil {
		return err
	}
	action := types.AuditActionAgentKBUnbound
	if bind {
		action = types.AuditActionAgentKBBound
	}
	s.logAdminAction(ctx, action, tenantID, actor, "agent", agentID, agent.Name, reason,
		map[string]any{"knowledge_base_id": kbID, "bound": bind})
	return nil
}
