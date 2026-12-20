package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// GovernanceService backs the S22-S27 workspace governance features: platform
// skill catalog, workspace detail/artifacts aggregation, retrieval quality
// observability, persistent evaluation and quality issue tickets.
//
// It holds the root *gorm.DB directly (same read-only cross-tenant pattern as
// admin_*.go) so platform-wide governance reads never bypass tenant scoping
// on the regular repositories.
type GovernanceService struct {
	db             *gorm.DB
	audit          interfaces.AuditLogService
	sessionService interfaces.SessionService
	cfg            *config.Config
}

// NewGovernanceService wires the governance service and registers the
// retrieval trace sink so the QA pipeline can report traces without importing
// this package.
func NewGovernanceService(
	db *gorm.DB,
	audit interfaces.AuditLogService,
	sessionService interfaces.SessionService,
	cfg *config.Config,
) *GovernanceService {
	svc := &GovernanceService{db: db, audit: audit, sessionService: sessionService, cfg: cfg}
	RegisterRetrievalTraceSink(svc.persistTraceAsync)
	return svc
}

// ---------- shared helpers ----------

func governanceJSON(v any) types.JSON {
	if v == nil {
		return types.JSON("null")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return types.JSON("null")
	}
	return types.JSON(b)
}

func governanceJSONStrings(raw types.JSON) []string {
	out := []string{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return []string{}
	}
	return out
}

func governanceJSONMapArray(raw types.JSON) []map[string]any {
	out := []map[string]any{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return []map[string]any{}
	}
	return out
}

func governanceRound2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func governanceDivide(num, den float64) float64 {
	if den == 0 {
		return 0
	}
	return num / den
}

// recordAudit writes one platform governance audit entry (best-effort).
func (s *GovernanceService) recordAudit(
	ctx context.Context, action types.AuditAction, tenantID uint64, actor, targetType, targetID, targetName, reason string,
	extra map[string]any,
) {
	payload := map[string]any{"reason": reason, "name": targetName, "target_id": targetID}
	for k, v := range extra {
		payload[k] = v
	}
	raw, _ := json.Marshal(payload)
	entry := &types.AuditLog{
		TenantID:    tenantID,
		ActorUserID: actor,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		Outcome:     types.AuditOutcomeSuccess,
		Details:     types.JSON(raw),
		CreatedAt:   time.Now(),
	}
	if s.audit != nil {
		_ = s.audit.Log(ctx, entry)
		return
	}
	_ = s.db.WithContext(ctx).Create(entry).Error
}

// ---------- S22: platform skill catalog ----------

// PlatformSkillInput is the admin payload for creating/updating one platform
// skill catalog entry. SourceCatalogID optionally copies bundle fields from an
// existing workspace skill catalog row (publish an existing skill upward).
type PlatformSkillInput struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	Category        string `json:"category"`
	Description     string `json:"description"`
	Instructions    string `json:"instructions"`
	BundleRef       string `json:"bundle_ref"`
	BundleSHA256    string `json:"bundle_sha256"`
	SourceCatalogID string `json:"source_catalog_id"`
}

// ListPlatformSkillCatalog returns all platform skill entries (admin view).
func (s *GovernanceService) ListPlatformSkillCatalog(ctx context.Context, keyword string) ([]types.PlatformSkillCatalog, error) {
	q := s.db.WithContext(ctx).Model(&types.PlatformSkillCatalog{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("LOWER(name) LIKE ?", "%"+strings.ToLower(kw)+"%")
	}
	out := make([]types.PlatformSkillCatalog, 0)
	if err := q.Order("updated_at DESC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (s *GovernanceService) applyPlatformSkillSource(ctx context.Context, in *PlatformSkillInput) error {
	if strings.TrimSpace(in.SourceCatalogID) == "" {
		return nil
	}
	var src types.TenantSkillCatalogEntity
	if err := s.db.WithContext(ctx).Where("id = ?", in.SourceCatalogID).First(&src).Error; err != nil {
		return errors.New("source skill catalog entry not found")
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = src.Name
	}
	if strings.TrimSpace(in.Version) == "" {
		in.Version = src.Version
	}
	if strings.TrimSpace(in.Description) == "" {
		in.Description = src.Description
	}
	if strings.TrimSpace(in.Instructions) == "" {
		in.Instructions = src.Instructions
	}
	if strings.TrimSpace(in.BundleRef) == "" {
		in.BundleRef = src.BundleRef
	}
	if strings.TrimSpace(in.BundleSHA256) == "" {
		in.BundleSHA256 = src.BundleSHA256
	}
	return nil
}

// CreatePlatformSkillCatalog publishes one platform skill entry.
func (s *GovernanceService) CreatePlatformSkillCatalog(ctx context.Context, in PlatformSkillInput, actor string) (*types.PlatformSkillCatalog, error) {
	if err := s.applyPlatformSkillSource(ctx, &in); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, errors.New("name is required")
	}
	if strings.TrimSpace(in.Version) == "" {
		in.Version = "1.0.0"
	}
	var dup int64
	if err := s.db.WithContext(ctx).Model(&types.PlatformSkillCatalog{}).
		Where("name = ? AND version = ?", in.Name, in.Version).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, errors.New("a platform skill with the same name and version already exists")
	}
	row := &types.PlatformSkillCatalog{
		ID:           uuid.NewString(),
		Name:         in.Name,
		Version:      strings.TrimSpace(in.Version),
		Category:     strings.TrimSpace(in.Category),
		Description:  in.Description,
		Instructions: in.Instructions,
		BundleRef:    strings.TrimSpace(in.BundleRef),
		BundleSHA256: strings.TrimSpace(in.BundleSHA256),
		Enabled:      true,
		CreatedBy:    actor,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	s.recordAudit(ctx, types.AuditActionSkillCatalogPublished, 0, actor, "platform_skill", row.ID, row.Name, "", map[string]any{
		"version": row.Version,
	})
	return row, nil
}

// UpdatePlatformSkillCatalog edits one platform skill entry.
func (s *GovernanceService) UpdatePlatformSkillCatalog(ctx context.Context, id string, in PlatformSkillInput, actor string) (*types.PlatformSkillCatalog, error) {
	var row types.PlatformSkillCatalog
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return nil, err
	}
	if err := s.applyPlatformSkillSource(ctx, &in); err != nil {
		return nil, err
	}
	if v := strings.TrimSpace(in.Name); v != "" {
		row.Name = v
	}
	if v := strings.TrimSpace(in.Version); v != "" {
		row.Version = v
	}
	row.Category = strings.TrimSpace(in.Category)
	row.Description = in.Description
	row.Instructions = in.Instructions
	if v := strings.TrimSpace(in.BundleRef); v != "" {
		row.BundleRef = v
	}
	if v := strings.TrimSpace(in.BundleSHA256); v != "" {
		row.BundleSHA256 = v
	}
	if err := s.db.WithContext(ctx).Save(&row).Error; err != nil {
		return nil, err
	}
	s.recordAudit(ctx, types.AuditActionSkillCatalogUpdated, 0, actor, "platform_skill", row.ID, row.Name, "", map[string]any{
		"version": row.Version,
	})
	return &row, nil
}

// DeletePlatformSkillCatalog soft-deletes one platform skill entry.
func (s *GovernanceService) DeletePlatformSkillCatalog(ctx context.Context, id, actor string) error {
	var row types.PlatformSkillCatalog
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Delete(&row).Error; err != nil {
		return err
	}
	s.recordAudit(ctx, types.AuditActionSkillCatalogUnpublished, 0, actor, "platform_skill", row.ID, row.Name, "", nil)
	return nil
}

// SetPlatformSkillCatalogStatus enables or disables one platform skill entry.
func (s *GovernanceService) SetPlatformSkillCatalogStatus(ctx context.Context, id string, enabled bool, actor string) (*types.PlatformSkillCatalog, error) {
	var row types.PlatformSkillCatalog
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return nil, err
	}
	row.Enabled = enabled
	if err := s.db.WithContext(ctx).Save(&row).Error; err != nil {
		return nil, err
	}
	action := types.AuditActionSkillCatalogPublished
	if !enabled {
		action = types.AuditActionSkillCatalogUnpublished
	}
	s.recordAudit(ctx, action, 0, actor, "platform_skill", row.ID, row.Name, "", map[string]any{"enabled": enabled})
	return &row, nil
}

// SpacePlatformSkill is one platform skill as seen by a workspace, including
// whether the workspace already adopted it into its own skill catalog.
type SpacePlatformSkill struct {
	types.PlatformSkillCatalog
	Adopted         bool   `json:"adopted"`
	TenantCatalogID string `json:"tenant_catalog_id"`
}

// ListPlatformSkillsForSpace lists enabled platform skills for a workspace.
func (s *GovernanceService) ListPlatformSkillsForSpace(ctx context.Context, tenantID uint64) ([]SpacePlatformSkill, error) {
	rows := make([]types.PlatformSkillCatalog, 0)
	if err := s.db.WithContext(ctx).Where("enabled = ?", true).Order("updated_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	var tenantRows []types.TenantSkillCatalogEntity
	if err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Find(&tenantRows).Error; err != nil {
		return nil, err
	}
	adopted := make(map[string]string, len(tenantRows))
	for _, r := range tenantRows {
		adopted[r.Name] = r.ID
	}
	out := make([]SpacePlatformSkill, 0, len(rows))
	for _, r := range rows {
		id, ok := adopted[r.Name]
		out = append(out, SpacePlatformSkill{PlatformSkillCatalog: r, Adopted: ok, TenantCatalogID: id})
	}
	return out, nil
}

// AdoptPlatformSkill copies an enabled platform skill into the workspace's own
// skill catalog so the existing install flow can target it. Idempotent by
// workspace + skill name: an already adopted skill returns the existing row.
func (s *GovernanceService) AdoptPlatformSkill(ctx context.Context, tenantID uint64, id, actor string) (*types.TenantSkillCatalogEntity, error) {
	var src types.PlatformSkillCatalog
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&src).Error; err != nil {
		return nil, err
	}
	if !src.Enabled {
		return nil, errors.New("this platform skill has been unpublished")
	}
	var existing types.TenantSkillCatalogEntity
	err := s.db.WithContext(ctx).Where("tenant_id = ? AND name = ?", tenantID, src.Name).First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	row := &types.TenantSkillCatalogEntity{
		ID:           uuid.NewString(),
		TenantID:     tenantID,
		Name:         src.Name,
		Version:      src.Version,
		Description:  src.Description,
		Instructions: src.Instructions,
		BundleRef:    src.BundleRef,
		BundleSHA256: src.BundleSHA256,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	s.recordAudit(ctx, types.AuditActionSkillCatalogAdopted, tenantID, actor, "platform_skill", src.ID, src.Name, "", nil)
	return row, nil
}
