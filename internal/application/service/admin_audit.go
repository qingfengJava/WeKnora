package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// AdminAuditQuery filters the cross-tenant audit center. TenantID == 0
// means "all workspaces including system-scope rows".
type AdminAuditQuery struct {
	TenantID uint64
	Action   string
	Outcome  string
	Actor    string
	From     time.Time
	To       time.Time
	Page     int
	PageSize int
}

// AdminAuditItem is one audit row enriched with workspace / actor names.
type AdminAuditItem struct {
	ID          uint64          `json:"id"`
	TenantID    uint64          `json:"tenant_id"`
	TenantName  string          `json:"tenant_name"`
	ActorUserID string          `json:"actor_user_id"`
	ActorName   string          `json:"actor_name"`
	Action      string          `json:"action"`
	ScopeType   string          `json:"scope_type"`
	TargetType  string          `json:"target_type"`
	TargetID    string          `json:"target_id"`
	Outcome     string          `json:"outcome"`
	Details     json.RawMessage `json:"details,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// ListAuditLogs reads audit_logs WITHOUT a tenant filter (system-admin
// route only), unlike AuditLogRepository.List which is tenant-scoped by
// contract. Same hard page-size cap as the tenant feed.
func (s *AdminResourceService) ListAuditLogs(ctx context.Context, q AdminAuditQuery) (*AdminPage, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = 20
	}
	if q.PageSize > 100 {
		q.PageSize = 100
	}
	base := func() *gorm.DB { return s.auditBase(ctx, q) }
	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, err
	}
	var rows []types.AuditLog
	if err := base().Order("id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	tenantNames := s.tenantNames(ctx)
	actorIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.ActorUserID != "" {
			actorIDs = append(actorIDs, r.ActorUserID)
		}
	}
	actorNames := s.userNames(ctx, actorIDs)
	items := make([]AdminAuditItem, 0, len(rows))
	for _, r := range rows {
		item := AdminAuditItem{
			ID:          r.ID,
			TenantID:    r.TenantID,
			TenantName:  tenantNames[r.TenantID],
			ActorUserID: r.ActorUserID,
			ActorName:   actorNames[r.ActorUserID],
			Action:      string(r.Action),
			ScopeType:   r.ScopeType,
			TargetType:  r.TargetType,
			TargetID:    r.TargetID,
			Outcome:     string(r.Outcome),
			CreatedAt:   r.CreatedAt,
		}
		if len(r.Details) > 0 {
			item.Details = json.RawMessage(r.Details)
		}
		items = append(items, item)
	}
	return &AdminPage{Items: items, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

// auditBase builds the shared cross-tenant audit filter (list + export).
func (s *AdminResourceService) auditBase(ctx context.Context, q AdminAuditQuery) *gorm.DB {
	db := s.db.WithContext(ctx).Model(&types.AuditLog{})
	if q.TenantID != 0 {
		db = db.Where("tenant_id = ?", q.TenantID)
	}
	if q.Action != "" {
		db = db.Where("action = ?", q.Action)
	}
	if q.Outcome != "" {
		db = db.Where("outcome = ?", q.Outcome)
	}
	if q.Actor != "" {
		db = db.Where("actor_user_id = ?", q.Actor)
	}
	if !q.From.IsZero() {
		db = db.Where("created_at >= ?", q.From)
	}
	if !q.To.IsZero() {
		db = db.Where("created_at <= ?", q.To)
	}
	return db
}

// auditExportCap bounds one export so a full-table dump cannot exhaust
// memory; the UI tells the operator to narrow filters when hit.
const auditExportCap = 10000

// ExportAuditLogs returns up to auditExportCap enriched rows matching the
// filters (phase 2 S14), newest first, for CSV serialization by the handler.
// It bypasses the interactive 100-row page cap on purpose.
func (s *AdminResourceService) ExportAuditLogs(ctx context.Context, q AdminAuditQuery) ([]AdminAuditItem, error) {
	var rows []types.AuditLog
	if err := s.auditBase(ctx, q).Order("id DESC").Limit(auditExportCap).Find(&rows).Error; err != nil {
		return nil, err
	}
	tenantNames := s.tenantNames(ctx)
	actorIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.ActorUserID != "" {
			actorIDs = append(actorIDs, r.ActorUserID)
		}
	}
	actorNames := s.userNames(ctx, actorIDs)
	items := make([]AdminAuditItem, 0, len(rows))
	for _, r := range rows {
		item := AdminAuditItem{
			ID:          r.ID,
			TenantID:    r.TenantID,
			TenantName:  tenantNames[r.TenantID],
			ActorUserID: r.ActorUserID,
			ActorName:   actorNames[r.ActorUserID],
			Action:      string(r.Action),
			ScopeType:   r.ScopeType,
			TargetType:  r.TargetType,
			TargetID:    r.TargetID,
			Outcome:     string(r.Outcome),
			CreatedAt:   r.CreatedAt,
		}
		if len(r.Details) > 0 {
			item.Details = json.RawMessage(r.Details)
		}
		items = append(items, item)
	}
	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"rows": len(items), "tenant_id": q.TenantID, "action": q.Action, "outcome": q.Outcome,
		}); err == nil {
			details = types.JSON(b)
		}
		actor, _ := types.UserIDFromContext(ctx)
		_ = s.audit.Log(ctx, &types.AuditLog{
			ActorUserID: actor,
			Action:      types.AuditActionAuditExported,
			TargetType:  "audit_log",
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	return items, nil
}