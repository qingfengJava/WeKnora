package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

// Model center sentinels (phase 3 S17) mapped to 409/400 by the handler.
var (
	ErrModelAlreadyOpen   = errors.New("model is already open")
	ErrModelAlreadyClosed = errors.New("model is already closed")
	ErrNotBuiltinModel    = errors.New("only builtin models can be governed here")
)

// AdminModelItem is the credential-free projection of one model row.
// Parameters (API keys / secrets) never leave the service.
type AdminModelItem struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	DisplayName     string `json:"display_name"`
	Type            string `json:"type"`
	Source          string `json:"source"`
	Description     string `json:"description"`
	IsBuiltin       bool   `json:"is_builtin"`
	ManagedBy       string `json:"managed_by"`
	PlatformEnabled bool   `json:"platform_enabled"`
	Status          string `json:"status"`
	TenantID        uint64 `json:"tenant_id"`
	TenantName      string `json:"tenant_name,omitempty"`
	CreatedAt       string `json:"created_at"`
}

// AdminModelsInventory splits the platform catalog from personal connections.
type AdminModelsInventory struct {
	Platform []AdminModelItem `json:"platform"`
	Personal []AdminModelItem `json:"personal"`
}

func adminModelItem(m *types.Model, tenantName string) AdminModelItem {
	return AdminModelItem{
		ID:              m.ID,
		Name:            m.Name,
		DisplayName:     m.DisplayName,
		Type:            string(m.Type),
		Source:          string(m.Source),
		Description:     m.Description,
		IsBuiltin:       m.IsBuiltin,
		ManagedBy:       m.ManagedBy,
		PlatformEnabled: m.PlatformEnabled,
		Status:          string(m.Status),
		TenantID:        m.TenantID,
		TenantName:      tenantName,
		CreatedAt:       m.CreatedAt.Format(time.RFC3339),
	}
}

// ListModelsInventory enumerates builtin platform models (open or closed)
// plus every personal connection, read-only for the latter (design D6).
func (s *AdminResourceService) ListModelsInventory(ctx context.Context) (*AdminModelsInventory, error) {
	var models []types.Model
	if err := s.db.WithContext(ctx).Order("is_builtin DESC, created_at DESC").Find(&models).Error; err != nil {
		return nil, err
	}
	names := s.tenantNames(ctx)
	out := &AdminModelsInventory{Platform: []AdminModelItem{}, Personal: []AdminModelItem{}}
	for i := range models {
		m := &models[i]
		if m.IsBuiltin {
			out.Platform = append(out.Platform, adminModelItem(m, ""))
		} else {
			out.Personal = append(out.Personal, adminModelItem(m, names[m.TenantID]))
		}
	}
	return out, nil
}

// SetModelOpen toggles the platform open switch of a builtin model with a
// column-level write. Closing only affects new selections; existing
// references keep working (design D5/F9). Audit is best-effort.
func (s *AdminResourceService) SetModelOpen(ctx context.Context, id string, enabled bool, reason, actor string) error {
	var m types.Model
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return err
	}
	if !m.IsBuiltin {
		return ErrNotBuiltinModel
	}
	if enabled && m.PlatformEnabled {
		return ErrModelAlreadyOpen
	}
	if !enabled && !m.PlatformEnabled {
		return ErrModelAlreadyClosed
	}
	if err := s.db.WithContext(ctx).Model(&types.Model{}).Where("id = ?", id).
		Update("platform_enabled", enabled).Error; err != nil {
		return err
	}
	if s.audit != nil {
		action := types.AuditActionModelClosed
		if enabled {
			action = types.AuditActionModelOpened
		}
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{"reason": reason, "name": m.Name}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			TenantID:    m.TenantID,
			ActorUserID: actor,
			Action:      action,
			TargetType:  "model",
			TargetID:    id,
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return nil
}

// platformModelContext scopes model-service calls to the builtin tenant with
// the system-admin flag, mirroring what RequireSystemAdmin provides on the
// legacy admin group. Only reachable from super-admin-guarded handlers.
func platformModelContext(ctx context.Context) context.Context {
	ctx = context.WithValue(ctx, types.TenantIDContextKey, types.DefaultBuiltinModelTenantID)
	return context.WithValue(ctx, types.SystemAdminContextKey, true)
}

// CreatePlatformModel provisions a builtin model through the regular model
// service (validation, local-download semantics) under the builtin tenant.
func (s *AdminResourceService) CreatePlatformModel(ctx context.Context, m *types.Model, reason, actor string) (*types.Model, error) {
	if s.modelSvc == nil {
		return nil, errors.New("model service unavailable")
	}
	m.TenantID = types.DefaultBuiltinModelTenantID
	m.IsBuiltin = true
	m.PlatformEnabled = true
	if err := s.modelSvc.CreateModel(platformModelContext(ctx), m); err != nil {
		return nil, err
	}
	s.logModelGovernance(ctx, types.AuditActionModelPlatformCreated, m.TenantID, m.ID, m.Name, reason, actor)
	return m, nil
}

// UpdatePlatformModel edits a builtin model's shared configuration. The
// merge is done here (not via modelService.UpdateModel) because the tenant
// visibility filter in repo.GetByID would hide CLOSED builtin models from
// the service path; admins must still be able to edit and re-open them.
// The open switch and YAML ownership follow the service's override rules.
func (s *AdminResourceService) UpdatePlatformModel(ctx context.Context, payload *types.Model, reason, actor string) error {
	var existing types.Model
	if err := s.db.WithContext(ctx).Where("id = ?", payload.ID).First(&existing).Error; err != nil {
		return err
	}
	if !existing.IsBuiltin {
		return ErrNotBuiltinModel
	}
	existing.Name = payload.Name
	existing.DisplayName = payload.DisplayName
	existing.Type = payload.Type
	existing.Source = payload.Source
	existing.Description = payload.Description
	if payload.Parameters.APIKey != "" || payload.Parameters.BaseURL != "" {
		existing.Parameters = payload.Parameters
	}
	// UI edit is an explicit runtime override of YAML-managed data.
	existing.ManagedBy = ""
	if err := s.db.WithContext(ctx).Model(&types.Model{}).
		Where("id = ? AND tenant_id = ?", existing.ID, existing.TenantID).
		Select("*").Updates(&existing).Error; err != nil {
		return err
	}
	s.logModelGovernance(ctx, types.AuditActionModelPlatformUpdated, existing.TenantID, existing.ID, existing.Name, reason, actor)
	return nil
}

func (s *AdminResourceService) logModelGovernance(ctx context.Context, action types.AuditAction, tenantID uint64, id, name, reason, actor string) {
	if s.audit == nil {
		return
	}
	details := types.JSON(nil)
	if b, err := json.Marshal(map[string]any{"reason": reason, "name": name}); err == nil {
		details = types.JSON(b)
	}
	_ = s.audit.Log(ctx, &types.AuditLog{
		TenantID:    tenantID,
		ActorUserID: actor,
		Action:      action,
		TargetType:  "model",
		TargetID:    id,
		Outcome:     types.AuditOutcomeSuccess,
		Details:     details,
	})
}

