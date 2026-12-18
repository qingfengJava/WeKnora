package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

// AdminResourceQuery filters the cross-tenant resource inventories exposed
// to system admins. TenantID == 0 means "all workspaces".
type AdminResourceQuery struct {
	TenantID uint64
	Keyword  string
	Page     int
	PageSize int
}

func (q AdminResourceQuery) normalized() AdminResourceQuery {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = 20
	}
	// Same hard cap convention as the audit repository (limit <= 100).
	if q.PageSize > 100 {
		q.PageSize = 100
	}
	q.Keyword = strings.TrimSpace(q.Keyword)
	return q
}

// AdminKBItem is one knowledge base row in the platform inventory.
// Deliberately a whitelist DTO: no storage/vector/model credentials leak.
type AdminKBItem struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	TenantID       uint64    `json:"tenant_id"`
	TenantName     string    `json:"tenant_name"`
	CreatorID      string    `json:"creator_id"`
	CreatorName    string    `json:"creator_name"`
	KnowledgeCount int64     `json:"knowledge_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// AdminAgentItem is one agent row in the platform inventory. Source
// distinguishes registry built-ins never persisted ("builtin"), built-ins
// customized into the DB ("customized") and user-created agents ("custom").
type AdminAgentItem struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	TenantID        uint64    `json:"tenant_id"`
	TenantName      string    `json:"tenant_name"`
	CreatorID       string    `json:"creator_id"`
	CreatorName     string    `json:"creator_name"`
	Source          string    `json:"source"`
	IsBuiltin       bool      `json:"is_builtin"`
	AgentMode       string    `json:"agent_mode"`
	KBSelectionMode string    `json:"kb_selection_mode"`
	KBCount         int       `json:"kb_count"`
	SkillCount      int       `json:"skill_count"`
	SandboxConfigID string    `json:"sandbox_config_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// AdminSkillItem is one installed skill row in the platform inventory.
type AdminSkillItem struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Version         string    `json:"version"`
	TenantID        uint64    `json:"tenant_id"`
	TenantName      string    `json:"tenant_name"`
	SandboxConfigID string    `json:"sandbox_config_id"`
	Status          string    `json:"status"`
	Enabled         bool      `json:"enabled"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// AdminPage is the shared pagination envelope for admin inventories.
type AdminPage struct {
	Items    interface{} `json:"items"`
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

// AdminResourceService serves cross-tenant read-only inventories for the
// platform admin console. Follows the DocumentProgressService precedent:
// holds *gorm.DB directly and issues queries WITHOUT a tenant filter,
// because every route exposing it is gated by RequireSystemAdmin.
type AdminResourceService struct {
	db         *gorm.DB
	audit      interfaces.AuditLogService
	kbShare    interfaces.KBShareService
	agentShare interfaces.AgentShareService
	tenantSvc  interfaces.TenantService
	memberSvc  interfaces.TenantMemberService
	modelSvc   interfaces.ModelService
}

// NewAdminResourceService wires the inventory service (dig-provided db).
// Optional services may be nil in read-only tests; governance writes then
// skip the audit row or fail closed, matching the best-effort invariant.
func NewAdminResourceService(
	db *gorm.DB,
	audit interfaces.AuditLogService,
	kbShare interfaces.KBShareService,
	agentShare interfaces.AgentShareService,
	tenantSvc interfaces.TenantService,
	memberSvc interfaces.TenantMemberService,
	modelSvc interfaces.ModelService,
) *AdminResourceService {
	return &AdminResourceService{
		db: db, audit: audit, kbShare: kbShare, agentShare: agentShare,
		tenantSvc: tenantSvc, memberSvc: memberSvc, modelSvc: modelSvc,
	}
}

// Governance write sentinels (phase 2 idempotency contract): repeating a
// freeze returns ErrTenantAlreadySuspended (409), resuming a live tenant
// returns ErrTenantNotSuspended (409).
var (
	ErrTenantAlreadySuspended = errors.New("tenant is already suspended")
	ErrTenantNotSuspended     = errors.New("tenant is not suspended")
)

// SetTenantQuota adjusts one workspace's storage_quota with a column-level
// write (phase 2 D8). Quota below current usage is allowed: the existing
// upload quota check naturally blocks new uploads, no extra validation.
// Audit is best-effort.
func (s *AdminResourceService) SetTenantQuota(
	ctx context.Context, id uint64, quotaBytes int64, reason, actor string,
) error {
	if quotaBytes <= 0 {
		return errors.New("quota must be positive")
	}
	var t types.Tenant
	if err := s.db.WithContext(ctx).Select("id", "storage_quota").First(&t, id).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Model(&types.Tenant{}).Where("id = ?", id).
		Update("storage_quota", quotaBytes).Error; err != nil {
		return err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"reason": reason, "old_quota": t.StorageQuota, "new_quota": quotaBytes,
		}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    id,
			ActorUserID: actor,
			Action:      types.AuditActionTenantQuotaChanged,
			TargetType:  "tenant",
			TargetID:    strconv.FormatUint(id, 10),
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return nil
}

// CreateEnterpriseSpace provisions a platform-maintained workspace (phase 3
// S15) through the regular tenant service so storage backends and quotas
// are initialized exactly like any other workspace; the actor becomes owner.
func (s *AdminResourceService) CreateEnterpriseSpace(ctx context.Context, name, reason, actor string) (*types.Tenant, error) {
	if s.tenantSvc == nil {
		return nil, errors.New("tenant service unavailable")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	t, err := s.tenantSvc.CreateTenant(ctx, &types.Tenant{
		Name:        name,
		Description: "Enterprise space maintained by designated staff",
		Category:    types.TenantCategoryEnterprise,
	})
	if err != nil {
		return nil, err
	}
	if s.memberSvc != nil && actor != "" {
		_, _ = s.memberSvc.EnsureOwner(ctx, actor, t.ID)
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{"reason": reason, "name": name}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    t.ID,
			ActorUserID: actor,
			Action:      types.AuditActionSpaceEnterpriseCreated,
			TargetType:  "tenant",
			TargetID:    strconv.FormatUint(t.ID, 10),
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return t, nil
}

// SetTenantMaintainers replaces the owner/admin roster of an enterprise
// space (phase 3 S15). Existing contributor memberships of the same users
// are promoted in place; owners/admins outside the new roster are removed.
func (s *AdminResourceService) SetTenantMaintainers(ctx context.Context, tenantID uint64, userIDs []string, reason, actor string) error {
	var t types.Tenant
	if err := s.db.WithContext(ctx).Select("id", "category").First(&t, tenantID).Error; err != nil {
		return err
	}
	if t.Category != types.TenantCategoryEnterprise {
		return ErrNotEnterpriseSpace
	}
	if len(userIDs) == 0 {
		return ErrMaintainersRequired
	}
	roles := []string{string(types.TenantRoleOwner), string(types.TenantRoleAdmin)}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id = ? AND role IN ? AND user_id NOT IN ?", tenantID, roles, userIDs).
			Delete(&types.TenantMember{}).Error; err != nil {
			return err
		}
		now := time.Now()
		for i, uid := range userIDs {
			role := types.TenantRoleAdmin
			if i == 0 {
				role = types.TenantRoleOwner
			}
			var m types.TenantMember
			err := tx.Where("tenant_id = ? AND user_id = ?", tenantID, uid).First(&m).Error
			switch {
			case err == nil:
				if err := tx.Model(&m).Update("role", role).Error; err != nil {
					return err
				}
			case errors.Is(err, gorm.ErrRecordNotFound):
				if err := tx.Create(&types.TenantMember{
					UserID: uid, TenantID: tenantID, Role: role,
					Status: types.TenantMemberStatusActive, JoinedAt: now, CreatedAt: now, UpdatedAt: now,
				}).Error; err != nil {
					return err
				}
			default:
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{"reason": reason, "user_ids": userIDs}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    tenantID,
			ActorUserID: actor,
			Action:      types.AuditActionSpaceMaintainerAssigned,
			TargetType:  "tenant",
			TargetID:    strconv.FormatUint(tenantID, 10),
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return nil
}

// SetTenantCategory corrects the governance class of a workspace (phase 3
// S15), e.g. fixing the backfill heuristic. Column-level write + audit.
func (s *AdminResourceService) SetTenantCategory(ctx context.Context, tenantID uint64, category, reason, actor string) error {
	switch category {
	case types.TenantCategoryPersonal, types.TenantCategoryShared, types.TenantCategoryEnterprise:
	default:
		return ErrInvalidTenantCategory
	}
	var t types.Tenant
	if err := s.db.WithContext(ctx).Select("id", "category").First(&t, tenantID).Error; err != nil {
		return err
	}
	if t.Category == category {
		return nil
	}
	if err := s.db.WithContext(ctx).Model(&types.Tenant{}).Where("id = ?", tenantID).
		Update("category", category).Error; err != nil {
		return err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"reason": reason, "old_category": t.Category, "new_category": category,
		}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    tenantID,
			ActorUserID: actor,
			Action:      types.AuditActionSpaceCategoryChanged,
			TargetType:  "tenant",
			TargetID:    strconv.FormatUint(tenantID, 10),
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return nil
}

// Channel governance sentinels (phase 2 S13 idempotency): toggling to the
// current state returns 409 instead of a no-op write.
var (
	ErrChannelAlreadyEnabled  = errors.New("channel is already enabled")
	ErrChannelAlreadyDisabled = errors.New("channel is already disabled")
)

// Space governance sentinels (phase 3 S15) mapped to 400 by the handler.
var (
	ErrInvalidTenantCategory = errors.New("invalid category")
	ErrNotEnterpriseSpace    = errors.New("maintainers can only be assigned to enterprise spaces")
	ErrMaintainersRequired   = errors.New("at least one maintainer is required")
)

// AdminChannelItem is one embed/MCP exposure row. DTO whitelist: no publish
// tokens, token hashes or webhook secrets ever leave the service.
type AdminChannelItem struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	TenantID   uint64 `json:"tenant_id"`
	TenantName string `json:"tenant_name"`
	Name       string `json:"name"`
	Enabled    bool   `json:"enabled"`
	AgentID    string `json:"agent_id,omitempty"`
	TokenHint  string `json:"token_hint,omitempty"`
	ToolCount  int    `json:"tool_count,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// AdminChannels is the cross-tenant exposure inventory (phase 2 S13).
type AdminChannels struct {
	Embed []AdminChannelItem `json:"embed"`
	MCP   []AdminChannelItem `json:"mcp"`
}

// ListChannels enumerates embed channels and MCP endpoints across tenants.
func (s *AdminResourceService) ListChannels(ctx context.Context) (*AdminChannels, error) {
	names := s.tenantNames(ctx)
	out := &AdminChannels{Embed: []AdminChannelItem{}, MCP: []AdminChannelItem{}}
	var embeds []types.EmbedChannel
	if err := s.db.WithContext(ctx).Order("created_at DESC").Find(&embeds).Error; err != nil {
		return nil, err
	}
	for _, ch := range embeds {
		out.Embed = append(out.Embed, AdminChannelItem{
			ID: ch.ID, Kind: "embed", TenantID: ch.TenantID, TenantName: names[ch.TenantID],
			Name: ch.Name, Enabled: ch.Enabled, AgentID: ch.AgentID,
			CreatedAt: ch.CreatedAt.Format(time.RFC3339),
		})
	}
	var mcps []types.MCPEndpoint
	if err := s.db.WithContext(ctx).Order("created_at DESC").Find(&mcps).Error; err != nil {
		return nil, err
	}
	for _, ep := range mcps {
		out.MCP = append(out.MCP, AdminChannelItem{
			ID: ep.ID, Kind: "mcp", TenantID: ep.TenantID, TenantName: names[ep.TenantID],
			Name: ep.Name, Enabled: ep.Enabled, TokenHint: ep.TokenHint, ToolCount: len(ep.Tools),
			CreatedAt: ep.CreatedAt.Format(time.RFC3339),
		})
	}
	return out, nil
}

// ToggleChannel enables/disables one embed channel or MCP endpoint with a
// column-level write; the auth middlewares already honor Enabled, so the
// toggle takes effect on the next request without extra enforcement code.
func (s *AdminResourceService) ToggleChannel(
	ctx context.Context, kind, id string, enabled bool, reason, actor string,
) error {
	var (
		currentEnabled bool
		tenantID       uint64
		model          interface{}
	)
	switch kind {
	case "embed":
		var ch types.EmbedChannel
		if err := s.db.WithContext(ctx).Where("id = ?", id).First(&ch).Error; err != nil {
			return err
		}
		currentEnabled, tenantID, model = ch.Enabled, ch.TenantID, &types.EmbedChannel{}
	case "mcp":
		var ep types.MCPEndpoint
		if err := s.db.WithContext(ctx).Where("id = ?", id).First(&ep).Error; err != nil {
			return err
		}
		currentEnabled, tenantID, model = ep.Enabled, ep.TenantID, &types.MCPEndpoint{}
	default:
		return errors.New("unknown channel kind")
	}
	if enabled && currentEnabled {
		return ErrChannelAlreadyEnabled
	}
	if !enabled && !currentEnabled {
		return ErrChannelAlreadyDisabled
	}
	if err := s.db.WithContext(ctx).Model(model).Where("id = ?", id).
		Update("enabled", enabled).Error; err != nil {
		return err
	}
	if s.audit != nil {
		action := types.AuditActionChannelDisabled
		if enabled {
			action = types.AuditActionChannelEnabled
		}
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{"reason": reason, "kind": kind}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    tenantID,
			ActorUserID: actor,
			Action:      action,
			TargetType:  kind + "_channel",
			TargetID:    id,
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return nil
}

// AdminBindingRepair is the dry-run/apply result of pruning invalid agent
// bindings (phase 2 S12). Only "selected" scopes carry explicit entries;
// "all"/"none" modes have nothing to prune.
type AdminBindingRepair struct {
	AgentID           string   `json:"agent_id"`
	TenantID          uint64   `json:"tenant_id"`
	DryRun            bool     `json:"dry_run"`
	RemovedKBIDs      []string `json:"removed_kb_ids"`
	RemovedSkillNames []string `json:"removed_skill_names"`
}

// RepairAgentBindings prunes KB ids that no longer exist (or moved out of
// the tenant) and skill names no longer installed. dryRun=true only
// previews; apply writes the config column alone (never the whole row) and
// emits binding.repaired. Builtin virtual agents have no persisted config
// and return gorm.ErrRecordNotFound.
func (s *AdminResourceService) RepairAgentBindings(
	ctx context.Context, tenantID uint64, agentID string, dryRun bool, reason, actor string,
) (*AdminBindingRepair, error) {
	var agent types.CustomAgent
	if err := s.db.WithContext(ctx).
		Where("id = ? AND tenant_id = ?", agentID, tenantID).First(&agent).Error; err != nil {
		return nil, err
	}
	out := &AdminBindingRepair{
		AgentID: agentID, TenantID: tenantID, DryRun: dryRun,
		RemovedKBIDs: []string{}, RemovedSkillNames: []string{},
	}

	if agent.Config.KBSelectionMode == "selected" && len(agent.Config.KnowledgeBases) > 0 {
		var kbs []types.KnowledgeBase
		s.db.WithContext(ctx).Where("id IN ?", agent.Config.KnowledgeBases).Find(&kbs)
		valid := make(map[string]bool, len(kbs))
		for _, kb := range kbs {
			if kb.TenantID == tenantID {
				valid[kb.ID] = true
			}
		}
		keep := make([]string, 0, len(agent.Config.KnowledgeBases))
		for _, id := range agent.Config.KnowledgeBases {
			if valid[id] {
				keep = append(keep, id)
			} else {
				out.RemovedKBIDs = append(out.RemovedKBIDs, id)
			}
		}
		agent.Config.KnowledgeBases = keep
	}

	if agent.Config.SkillsSelectionMode == "selected" && len(agent.Config.SelectedSkills) > 0 {
		var skills []types.TenantSkillEntity
		s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Find(&skills)
		installed := make(map[string]bool, len(skills))
		for _, sk := range skills {
			installed[sk.Name] = true
		}
		keep := make([]string, 0, len(agent.Config.SelectedSkills))
		for _, name := range agent.Config.SelectedSkills {
			if installed[name] {
				keep = append(keep, name)
			} else {
				out.RemovedSkillNames = append(out.RemovedSkillNames, name)
			}
		}
		agent.Config.SelectedSkills = keep
	}

	if dryRun || (len(out.RemovedKBIDs) == 0 && len(out.RemovedSkillNames) == 0) {
		return out, nil
	}
	if err := s.db.WithContext(ctx).Model(&types.CustomAgent{}).
		Where("id = ? AND tenant_id = ?", agentID, tenantID).
		Update("config", agent.Config).Error; err != nil {
		return nil, err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"reason": reason, "removed_kb_ids": out.RemovedKBIDs, "removed_skill_names": out.RemovedSkillNames,
		}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    tenantID,
			ActorUserID: actor,
			Action:      types.AuditActionBindingRepaired,
			TargetType:  "custom_agent",
			TargetID:    agentID,
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return out, nil
}

// RevokeKBShare force-removes a cross-tenant KB share (phase 2 S11). The
// super-admin ctx flag (RequireSystemAdmin only) bypasses canManageShare's
// caller-identity checks; the business-path kb.share_removed row is still
// emitted by the share service, plus a platform share.revoked_kb row here.
func (s *AdminResourceService) RevokeKBShare(ctx context.Context, shareID, reason, actor string) error {
	if s.kbShare == nil {
		return errors.New("kb share service unavailable")
	}
	var share types.KnowledgeBaseShare
	if err := s.db.WithContext(ctx).Where("id = ?", shareID).First(&share).Error; err != nil {
		return err
	}
	if err := s.kbShare.RemoveShare(ctx, shareID, actor, 0); err != nil {
		return err
	}
	s.logShareRevoked(ctx, types.AuditActionShareRevokedKB, share.SourceTenantID,
		share.KnowledgeBaseID, "knowledge_base_share", shareID, share.OrganizationID, reason, actor)
	return nil
}

// RevokeAgentShare force-removes a cross-tenant agent share (phase 2 S11).
func (s *AdminResourceService) RevokeAgentShare(ctx context.Context, shareID, reason, actor string) error {
	if s.agentShare == nil {
		return errors.New("agent share service unavailable")
	}
	var share types.AgentShare
	if err := s.db.WithContext(ctx).Where("id = ?", shareID).First(&share).Error; err != nil {
		return err
	}
	if err := s.agentShare.RemoveShare(ctx, shareID, actor, 0); err != nil {
		return err
	}
	s.logShareRevoked(ctx, types.AuditActionShareRevokedAgent, share.SourceTenantID,
		share.AgentID, "agent_share", shareID, share.OrganizationID, reason, actor)
	return nil
}

// logShareRevoked writes the platform-level forced-revocation audit row.
func (s *AdminResourceService) logShareRevoked(
	ctx context.Context, action types.AuditAction, sourceTenantID uint64,
	resourceID, targetType, shareID, orgID, reason, actor string,
) {
	if s.audit == nil {
		return
	}
	details := types.JSON(nil)
	if b, err := json.Marshal(map[string]any{
		"reason": reason, "organization_id": orgID, "source_tenant_id": sourceTenantID,
	}); err == nil {
		details = types.JSON(b)
	}
	_ = s.audit.Log(ctx, &types.AuditLog{
		TenantID:    sourceTenantID,
		ActorUserID: actor,
		Action:      action,
		TargetType:  targetType,
		TargetID:    shareID,
		Outcome:     types.AuditOutcomeSuccess,
		Details:     details,
	})
}

// SetTenantSuspended freezes or resumes a workspace with a column-level
// status write. Never a whole-row Updates, so concurrent settings writes
// are not clobbered (phase 2 invariant 3). Audit is best-effort.
func (s *AdminResourceService) SetTenantSuspended(
	ctx context.Context, id uint64, suspended bool, reason, actor string,
) error {
	var t types.Tenant
	if err := s.db.WithContext(ctx).Select("id", "status").First(&t, id).Error; err != nil {
		return err
	}
	isSuspended := strings.EqualFold(t.Status, types.TenantStatusSuspended)
	if suspended && isSuspended {
		return ErrTenantAlreadySuspended
	}
	if !suspended && !isSuspended {
		return ErrTenantNotSuspended
	}
	status := types.TenantStatusActive
	action := types.AuditActionTenantResumed
	if suspended {
		status = types.TenantStatusSuspended
		action = types.AuditActionTenantSuspended
	}
	if err := s.db.WithContext(ctx).Model(&types.Tenant{}).Where("id = ?", id).
		Update("status", status).Error; err != nil {
		return err
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{"reason": reason, "status": status}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    id,
			ActorUserID: actor,
			Action:      action,
			TargetType:  "tenant",
			TargetID:    strconv.FormatUint(id, 10),
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return nil
}

func (s *AdminResourceService) tenantNames(ctx context.Context) map[uint64]string {
	var tenants []types.Tenant
	s.db.WithContext(ctx).Select("id", "name").Find(&tenants)
	names := make(map[uint64]string, len(tenants))
	for _, t := range tenants {
		names[t.ID] = t.Name
	}
	return names
}

func (s *AdminResourceService) userNames(ctx context.Context, ids []string) map[string]string {
	names := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return names
	}
	var users []types.User
	s.db.WithContext(ctx).Select("id", "username").Where("id IN ?", ids).Find(&users)
	for _, u := range users {
		names[u.ID] = u.Username
	}
	return names
}

func likePattern(keyword string) string {
	return "%" + strings.ToLower(keyword) + "%"
}

// builtinAgentKey identifies a built-in agent instance per workspace
// (built-in IDs repeat across tenants via the composite primary key).
func builtinAgentKey(tenantID uint64, agentID string) string {
	return strconv.FormatUint(tenantID, 10) + "|" + agentID
}

// ListKnowledgeBases returns every non-temporary KB across workspaces.
func (s *AdminResourceService) ListKnowledgeBases(ctx context.Context, q AdminResourceQuery) (*AdminPage, error) {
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
		return db
	}
	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, err
	}
	items := make([]AdminKBItem, 0)
	err := base().
		Select("kb.id, kb.name, kb.type, kb.tenant_id, t.name AS tenant_name, " +
			"kb.creator_id, u.username AS creator_name, " +
			"(SELECT COUNT(*) FROM knowledges k WHERE k.knowledge_base_id = kb.id AND k.deleted_at IS NULL) AS knowledge_count, " +
			"kb.created_at, kb.updated_at").
		Joins("LEFT JOIN users u ON u.id = kb.creator_id").
		Order("kb.updated_at DESC").
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Scan(&items).Error
	if err != nil {
		return nil, err
	}
	return &AdminPage{Items: items, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

// ListAgents merges DB agents with the built-in registry per workspace,
// mirroring customAgentService.ListAgents semantics: a built-in agent that
// was never customized lives only in config/builtin_agents.yaml, so a
// DB-only inventory would silently miss every workspace's default agents.
func (s *AdminResourceService) ListAgents(ctx context.Context, q AdminResourceQuery) (*AdminPage, error) {
	q = q.normalized()
	db := s.db.WithContext(ctx).Model(&types.CustomAgent{})
	if q.TenantID != 0 {
		db = db.Where("tenant_id = ?", q.TenantID)
	}
	if q.Keyword != "" {
		db = db.Where("LOWER(name) LIKE ?", likePattern(q.Keyword))
	}
	var dbAgents []types.CustomAgent
	if err := db.Find(&dbAgents).Error; err != nil {
		return nil, err
	}

	// Workspaces in scope: the filtered one, or every workspace.
	var tenantIDs []uint64
	if q.TenantID != 0 {
		tenantIDs = []uint64{q.TenantID}
	} else if err := s.db.WithContext(ctx).Model(&types.Tenant{}).Pluck("id", &tenantIDs).Error; err != nil {
		return nil, err
	}
	names := s.tenantNames(ctx)

	creatorIDs := make([]string, 0, len(dbAgents))
	seenBuiltin := make(map[string]bool, len(dbAgents))
	for _, a := range dbAgents {
		if a.CreatedBy != "" {
			creatorIDs = append(creatorIDs, a.CreatedBy)
		}
		if types.IsBuiltinAgentID(a.ID) {
			seenBuiltin[builtinAgentKey(a.TenantID, a.ID)] = true
		}
	}
	creators := s.userNames(ctx, creatorIDs)

	items := make([]AdminAgentItem, 0, len(dbAgents)+len(tenantIDs)*len(types.GetBuiltinAgentIDs()))
	// Built-ins first (registry order), DB customization wins over registry.
	for _, tid := range tenantIDs {
		for _, builtinID := range types.GetBuiltinAgentIDs() {
			if seenBuiltin[builtinAgentKey(tid, builtinID)] {
				continue
			}
			a := types.GetBuiltinAgent(builtinID, tid)
			if a == nil {
				continue
			}
			a.EnsureDefaults()
			if q.Keyword != "" && !strings.Contains(strings.ToLower(a.Name), strings.ToLower(q.Keyword)) {
				continue
			}
			items = append(items, adminAgentItem(a, names[tid], "", "builtin"))
		}
	}
	custom := make([]AdminAgentItem, 0, len(dbAgents))
	for i := range dbAgents {
		a := &dbAgents[i]
		source := "custom"
		if types.IsBuiltinAgentID(a.ID) {
			source = "customized"
		}
		custom = append(custom, adminAgentItem(a, names[a.TenantID], creators[a.CreatedBy], source))
	}
	sort.SliceStable(custom, func(i, j int) bool { return custom[i].UpdatedAt.After(custom[j].UpdatedAt) })
	items = append(items, custom...)

	total := int64(len(items))
	start := (q.Page - 1) * q.PageSize
	if start > len(items) {
		start = len(items)
	}
	end := start + q.PageSize
	if end > len(items) {
		end = len(items)
	}
	return &AdminPage{Items: items[start:end], Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

func adminAgentItem(a *types.CustomAgent, tenantName, creatorName, source string) AdminAgentItem {
	kbCount := 0
	if a.Config.KBSelectionMode == "selected" {
		kbCount = len(a.Config.KnowledgeBases)
	}
	skillCount := 0
	if a.Config.SkillsSelectionMode == "selected" {
		skillCount = len(a.Config.SelectedSkills)
	}
	return AdminAgentItem{
		ID:              a.ID,
		Name:            a.Name,
		TenantID:        a.TenantID,
		TenantName:      tenantName,
		CreatorID:       a.CreatedBy,
		CreatorName:     creatorName,
		Source:          source,
		IsBuiltin:       a.IsBuiltin,
		AgentMode:       a.Config.AgentMode,
		KBSelectionMode: a.Config.KBSelectionMode,
		KBCount:         kbCount,
		SkillCount:      skillCount,
		SandboxConfigID: a.Config.SandboxConfigID,
		CreatedAt:       a.CreatedAt,
		UpdatedAt:       a.UpdatedAt,
	}
}

// ListSkills returns installed skills across workspaces with readiness.
func (s *AdminResourceService) ListSkills(ctx context.Context, q AdminResourceQuery) (*AdminPage, error) {
	q = q.normalized()
	base := func() *gorm.DB {
		db := s.db.WithContext(ctx).Model(&types.TenantSkillEntity{})
		if q.TenantID != 0 {
			db = db.Where("tenant_id = ?", q.TenantID)
		}
		if q.Keyword != "" {
			db = db.Where("LOWER(name) LIKE ?", likePattern(q.Keyword))
		}
		return db
	}
	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, err
	}
	var rows []types.TenantSkillEntity
	if err := base().Order("updated_at DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	names := s.tenantNames(ctx)
	items := make([]AdminSkillItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, AdminSkillItem{
			ID:              r.ID,
			Name:            r.Name,
			Version:         r.Version,
			TenantID:        r.TenantID,
			TenantName:      names[r.TenantID],
			SandboxConfigID: r.SandboxConfigID,
			Status:          r.Status,
			Enabled:         r.Enabled,
			CreatedAt:       r.CreatedAt,
			UpdatedAt:       r.UpdatedAt,
		})
	}
	return &AdminPage{Items: items, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}