package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// provisionDepartmentOrgs keeps one collaboration org per Feishu department
// (phase 3 S16, design D3/D4). Membership is fully managed: employees'
// personal workspaces join as viewers and are removed when they leave the
// department or the company. Manual orgs (department_id='') are never
// touched, and the org owner row is never removed (migration 000046).
// Best-effort: any failure is logged and skipped, never failing the sync.
func (s *FeishuOrgSyncService) provisionDepartmentOrgs(ctx context.Context, run *types.FeishuSyncRun) {
	if s.orgRepo == nil || s.db == nil {
		return
	}
	depts, err := s.repo.ListDepartments(ctx)
	if err != nil {
		logger.Warnf(ctx, "[feishu] dept-org provisioning: list departments failed: %v", err)
		return
	}
	employees, err := s.repo.ListAllEmployees(ctx)
	if err != nil {
		logger.Warnf(ctx, "[feishu] dept-org provisioning: list employees failed: %v", err)
		return
	}

	// Batch-resolve local accounts to personal workspaces (no N+1).
	ids := make([]string, 0, len(employees))
	for _, e := range employees {
		if e.LocalUserID != "" {
			ids = append(ids, e.LocalUserID)
		}
	}
	users, err := s.users.GetUsersByIDs(ctx, ids)
	if err != nil {
		logger.Warnf(ctx, "[feishu] dept-org provisioning: resolve users failed: %v", err)
		return
	}
	deptTenants := make(map[string]map[uint64]string)
	for _, e := range employees {
		if e.LocalUserID == "" || e.IsResigned || e.MissingAt != nil {
			continue
		}
		u, ok := users[e.LocalUserID]
		if !ok || u == nil || !u.IsActive || u.TenantID == 0 {
			continue
		}
		for _, d := range e.DepartmentIDs {
			if d == "" || d == "0" {
				continue
			}
			if deptTenants[d] == nil {
				deptTenants[d] = make(map[uint64]string)
			}
			deptTenants[d][u.TenantID] = e.LocalUserID
		}
	}

	ownerID, ownerTenantID, ok := s.platformOwner(ctx)
	if !ok {
		logger.Warnf(ctx, "[feishu] dept-org provisioning: no system admin to own department orgs")
		return
	}

	created, updated, added, removed := 0, 0, 0, 0
	for _, dept := range depts {
		if dept.DepartmentID == "" || dept.DepartmentID == "0" {
			continue
		}
		org, err := s.orgRepo.GetByDepartmentID(ctx, dept.DepartmentID)
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Warnf(ctx, "[feishu] dept-org lookup %s failed: %v", dept.DepartmentID, err)
				continue
			}
			code, codeErr := generateRandomString(16)
			if codeErr != nil {
				continue
			}
			// Expired invite + approval + non-searchable: manual joins stay
			// closed; the sync is the only membership writer (D4).
			expired := time.Now().Add(-time.Hour)
			org = &types.Organization{
				ID:                  uuid.New().String(),
				Name:                dept.Name,
				Description:         "Auto-provisioned department collaboration org (Feishu sync)",
				OwnerID:             ownerID,
				OwnerTenantID:       ownerTenantID,
				InviteCode:          code,
				InviteCodeExpiresAt: &expired,
				RequireApproval:     true,
				Searchable:          false,
				MemberLimit:         0,
				DepartmentID:        dept.DepartmentID,
			}
			if err := s.orgRepo.Create(ctx, org); err != nil {
				logger.Warnf(ctx, "[feishu] dept-org create %s failed: %v", dept.DepartmentID, err)
				continue
			}
			// Owning-tenant membership row keeps the org un-orphanable
			// (migration 000046 semantics), like manual org creation.
			now := time.Now()
			_ = s.orgRepo.AddTenantMember(ctx, &types.OrganizationTenantMember{
				ID:                   uuid.New().String(),
				OrganizationID:       org.ID,
				TenantID:             ownerTenantID,
				Role:                 types.OrgRoleAdmin,
				RepresentativeUserID: ownerID,
				JoinedAt:             &now,
				CreatedAt:            now,
				UpdatedAt:            now,
			}, 0)
			created++
		} else if org.Name != dept.Name {
			// Column-level rename: a whole-row Updates would clobber the
			// invite code and expiry (phase 2 invariant 3).
			if err := s.db.WithContext(ctx).Model(&types.Organization{}).
				Where("id = ?", org.ID).Update("name", dept.Name).Error; err != nil {
				logger.Warnf(ctx, "[feishu] dept-org rename %s failed: %v", dept.DepartmentID, err)
			} else {
				updated++
			}
		}

		desired := deptTenants[dept.DepartmentID]
		// Raw tenant-id read: joined_at is *time.Time, which the sqlite
		// driver cannot scan; only the ids are needed for reconciliation.
		var memberRows []struct{ TenantID uint64 }
		if err := s.db.WithContext(ctx).Table("organization_tenant_members").
			Select("tenant_id").Where("organization_id = ?", org.ID).
			Scan(&memberRows).Error; err != nil {
			logger.Warnf(ctx, "[feishu] dept-org members %s failed: %v", org.ID, err)
			continue
		}
		current := make(map[uint64]bool, len(memberRows))
		for _, m := range memberRows {
			current[m.TenantID] = true
		}
		now := time.Now()
		for tenantID, rep := range desired {
			if current[tenantID] {
				continue
			}
			if err := s.orgRepo.AddTenantMember(ctx, &types.OrganizationTenantMember{
				ID:                   uuid.New().String(),
				OrganizationID:       org.ID,
				TenantID:             tenantID,
				Role:                 types.OrgRoleViewer,
				RepresentativeUserID: rep,
				JoinedAt:             &now,
				CreatedAt:            now,
				UpdatedAt:            now,
			}, 0); err != nil {
				logger.Warnf(ctx, "[feishu] dept-org add member %d failed: %v", tenantID, err)
			} else {
				added++
			}
		}
		for _, m := range memberRows {
			if desired[m.TenantID] != "" || m.TenantID == org.OwnerTenantID {
				continue
			}
			if err := s.orgRepo.RemoveTenantMember(ctx, org.ID, m.TenantID); err != nil {
				logger.Warnf(ctx, "[feishu] dept-org remove member %d failed: %v", m.TenantID, err)
			} else {
				removed++
			}
		}
	}

	if s.audit != nil {
		details := types.JSON(nil)
		if b, err := json.Marshal(map[string]any{
			"orgs_created": created, "orgs_renamed": updated,
			"members_added": added, "members_removed": removed,
		}); err == nil {
			details = types.JSON(b)
		}
		_ = s.audit.Log(ctx, &types.AuditLog{
			ActorUserID: run.OperatorID,
			Action:      types.AuditActionDeptOrgProvisioned,
			TargetType:  "organization",
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
		_ = s.audit.Log(ctx, &types.AuditLog{
			ActorUserID: run.OperatorID,
			Action:      types.AuditActionDeptOrgMembersSynced,
			TargetType:  "organization",
			Outcome:     types.AuditOutcomeSuccess,
			Details:     details,
		})
	}
	logger.Infof(ctx, "[feishu] dept-org provisioning: created=%d renamed=%d added=%d removed=%d",
		created, updated, added, removed)
}

// platformOwner picks the earliest system admin as the stable owner of
// auto-provisioned department orgs.
func (s *FeishuOrgSyncService) platformOwner(ctx context.Context) (string, uint64, bool) {
	var row struct {
		ID       string
		TenantID uint64
	}
	err := s.db.WithContext(ctx).
		Raw("SELECT id, tenant_id FROM users WHERE is_system_admin = ? ORDER BY created_at LIMIT 1", true).
		Scan(&row).Error
	if err != nil || row.ID == "" {
		return "", 0, false
	}
	return row.ID, row.TenantID, true
}