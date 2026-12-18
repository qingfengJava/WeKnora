package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type deptOrgFakeUsers struct {
	interfaces.UserService
	m map[string]*types.User
}

func (f *deptOrgFakeUsers) GetUsersByIDs(_ context.Context, ids []string) (map[string]*types.User, error) {
	out := make(map[string]*types.User, len(ids))
	for _, id := range ids {
		if u, ok := f.m[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

func TestProvisionDepartmentOrgs(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(
		&types.User{}, &types.Tenant{}, &types.Organization{}, &types.OrganizationTenantMember{},
		&types.FeishuDepartment{}, &types.FeishuEmployee{}, &types.AuditLog{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := map[string]*types.User{
		"u-admin": {ID: "u-admin", Username: "admin", Email: "admin@x.com", TenantID: 100, IsActive: true, IsSystemAdmin: true},
		"u1":      {ID: "u1", Username: "e1", Email: "e1@x.com", TenantID: 11, IsActive: true},
		"u2":      {ID: "u2", Username: "e2", Email: "e2@x.com", TenantID: 12, IsActive: true},
	}
	seed := []interface{}{
		users["u-admin"], users["u1"], users["u2"],
		&types.FeishuDepartment{DepartmentID: "d1", Name: "客服部", Path: "/客服部", Depth: 1},
		&types.FeishuEmployee{ID: "e1", OpenID: "o1", Name: "员工1", LocalUserID: "u1", DepartmentIDs: types.StringArray{"d1"}},
		&types.FeishuEmployee{ID: "e2", OpenID: "o2", Name: "员工2", LocalUserID: "u2", DepartmentIDs: types.StringArray{"d1"}},
		&types.FeishuEmployee{ID: "e3", OpenID: "o3", Name: "离职", LocalUserID: "u3", DepartmentIDs: types.StringArray{"d1"}, IsResigned: true},
		&types.Organization{ID: "manual-org", Name: "手动组织", OwnerID: "u-admin", OwnerTenantID: 100, InviteCode: "manualcode"},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}

	svc := &FeishuOrgSyncService{
		repo:    repository.NewFeishuRepository(db),
		users:   &deptOrgFakeUsers{m: users},
		orgRepo: repository.NewOrganizationRepository(db),
		db:      db,
		audit:   NewAuditLogService(repository.NewAuditLogRepository(db)),
	}
	run := &types.FeishuSyncRun{ID: "run-1", OperatorID: "u-admin"}
	ctx := context.Background()

	svc.provisionDepartmentOrgs(ctx, run)

	// Raw read: sqlite stores timestamps as strings that *time.Time cannot scan.
	var org struct {
		ID              string
		Searchable      bool
		RequireApproval bool
		Expires         string `gorm:"column:invite_code_expires_at"`
	}
	if err := db.Raw(
		"SELECT id, searchable, require_approval, invite_code_expires_at FROM organizations WHERE department_id = 'd1'",
	).Scan(&org).Error; err != nil || org.ID == "" {
		t.Fatalf("department org must be created: %v", err)
	}
	if org.Searchable || !org.RequireApproval || org.Expires == "" {
		t.Fatalf("department org must be closed to manual joins: %+v", org)
	}
	type memberRow struct {
		TenantID uint64
		Role     string
	}
	readMembers := func() map[uint64]types.OrgMemberRole {
		var rows []memberRow
		db.Raw("SELECT tenant_id, role FROM organization_tenant_members WHERE organization_id = ?", org.ID).Scan(&rows)
		m := make(map[uint64]types.OrgMemberRole, len(rows))
		for _, r := range rows {
			m[r.TenantID] = types.OrgMemberRole(r.Role)
		}
		return m
	}
	got := readMembers()
	if len(got) != 3 || got[11] != types.OrgRoleViewer || got[12] != types.OrgRoleViewer || got[100] != types.OrgRoleAdmin {
		t.Fatalf("unexpected membership: %v", got)
	}

	// Employee leaves the department → next sync removes the membership.
	db.Model(&types.FeishuEmployee{}).Where("id = ?", "e2").Update("department_ids", types.StringArray{})
	svc.provisionDepartmentOrgs(ctx, run)
	if _, ok := readMembers()[12]; ok {
		t.Fatalf("left employee's tenant must be removed")
	}

	// Manual orgs are never touched.
	var manualCount int64
	db.Model(&types.OrganizationTenantMember{}).Where("organization_id = ?", "manual-org").Count(&manualCount)
	if manualCount != 0 {
		t.Fatalf("manual org membership must stay untouched, got %d", manualCount)
	}
	var orgCount int64
	db.Model(&types.Organization{}).Where("department_id <> ''").Count(&orgCount)
	if orgCount != 1 {
		t.Fatalf("exactly one department org expected, got %d", orgCount)
	}
}