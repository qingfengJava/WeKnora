package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// kbGovFixture wires the governance service with a real share service so
// the platform branch is exercised end-to-end (not mocked).
type kbGovFixture struct {
	db  *gorm.DB
	svc *AdminResourceService
}

func setupKBGovFixture(t *testing.T) *kbGovFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(
		&types.Tenant{}, &types.User{}, &types.KnowledgeBase{}, &types.Knowledge{},
		&types.Organization{}, &types.OrganizationTenantMember{}, &types.KnowledgeBaseShare{},
		&types.CustomAgent{}, &types.AuditLog{}, &types.ResourceUsageDaily{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now()
	seed := []interface{}{
		&types.Tenant{ID: 10, Name: "企业公共空间", Category: types.TenantCategoryEnterprise},
		&types.Tenant{ID: 11, Name: "张三个人空间", Category: types.TenantCategoryPersonal},
		&types.User{ID: "u-admin", Username: "admin", Email: "admin@x.com", TenantID: 10, IsSystemAdmin: true},
		&types.User{ID: "u-zhang", Username: "zhangsan", Email: "zhang@x.com", TenantID: 11},
		&types.KnowledgeBase{ID: "kb-ent", Name: "客服知识库", TenantID: 10, CreatorID: "u-admin", Type: "document"},
		&types.KnowledgeBase{ID: "kb-personal", Name: "个人笔记", TenantID: 11, CreatorID: "u-zhang", Type: "document"},
		&types.Knowledge{ID: "k1", TenantID: 10, KnowledgeBaseID: "kb-ent", Type: "document", Title: "文档1"},
		&types.Knowledge{ID: "k2", TenantID: 10, KnowledgeBaseID: "kb-ent", Type: "document", Title: "文档2"},
		&types.Knowledge{ID: "k3", TenantID: 11, KnowledgeBaseID: "kb-personal", Type: "document", Title: "笔记1"},
		&types.Organization{ID: "org-dept", Name: "客服部", OwnerID: "u-admin", OwnerTenantID: 10, DepartmentID: "d1", InviteCode: "deptcode"},
		&types.Organization{ID: "org-manual", Name: "手动组织", OwnerID: "u-admin", OwnerTenantID: 10, InviteCode: "manualcode"},
		&types.CustomAgent{
			ID: "ag-1", Name: "客服助手", TenantID: 10, CreatedBy: "u-admin",
			Config: types.CustomAgentConfig{KBSelectionMode: "selected", KnowledgeBases: []string{"kb-ent"}},
		},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if err := db.Create(&types.ResourceUsageDaily{
		StatDate: day, ResourceKind: types.ResourceUsageKindKB, ResourceID: "kb-ent", TenantID: 10,
		SessionCount: 2, MessageCount: 4, ReferenceCount: 7,
	}).Error; err != nil {
		t.Fatalf("seed usage: %v", err)
	}

	audit := NewAuditLogService(repository.NewAuditLogRepository(db))
	kbShare := NewKBShareService(
		repository.NewKBShareRepository(db),
		repository.NewOrganizationRepository(db),
		repository.NewKnowledgeBaseRepository(db),
		repository.NewKnowledgeRepository(db),
		repository.NewChunkRepository(db),
		audit,
	)
	svc := NewAdminResourceService(db, audit, kbShare, nil, nil, nil, nil)
	return &kbGovFixture{db: db, svc: svc}
}

func kbGovAdminCtx() context.Context {
	return context.WithValue(context.Background(), types.SystemAdminContextKey, true)
}

func TestGrantKBToDepartment(t *testing.T) {
	f := setupKBGovFixture(t)
	ctx := kbGovAdminCtx()

	share, err := f.svc.GrantKBToDepartment(ctx, "kb-ent", "org-dept", "viewer", "客服部需要查阅", "u-admin")
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	if share.SourceTenantID != 10 || share.Permission != types.OrgRoleViewer {
		t.Fatalf("share must keep owning tenant + requested permission: %+v", share)
	}
	var auditRows []types.AuditLog
	f.db.Where("action = ?", types.AuditActionKBDeptGranted).Find(&auditRows)
	if len(auditRows) != 1 || auditRows[0].TargetID != "kb-ent" || auditRows[0].TenantID != 10 {
		t.Fatalf("expected one kb.dept_granted audit row, got %+v", auditRows)
	}

	// Re-granting updates the permission in place (idempotent share path).
	again, err := f.svc.GrantKBToDepartment(ctx, "kb-ent", "org-dept", "editor", "升级为可编辑", "u-admin")
	if err != nil {
		t.Fatalf("re-grant: %v", err)
	}
	if again.ID != share.ID || again.Permission != types.OrgRoleEditor {
		t.Fatalf("re-grant must update in place: %+v vs %+v", again, share)
	}

	// Personal KBs are read-only for the console (D8 fail-closed).
	if _, err := f.svc.GrantKBToDepartment(ctx, "kb-personal", "org-dept", "viewer", "越权", "u-admin"); !errors.Is(err, ErrKBNotEnterprise) {
		t.Fatalf("personal KB must be rejected, got %v", err)
	}
	// Manual orgs are not department orgs.
	if _, err := f.svc.GrantKBToDepartment(ctx, "kb-ent", "org-manual", "viewer", "手动组织", "u-admin"); !errors.Is(err, ErrNotDepartmentOrg) {
		t.Fatalf("manual org must be rejected, got %v", err)
	}
	// Only viewer/editor grants are allowed.
	if _, err := f.svc.GrantKBToDepartment(ctx, "kb-ent", "org-dept", "admin", "提权", "u-admin"); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("admin permission must be rejected, got %v", err)
	}
	// Without the system-admin ctx flag the write fails closed.
	if _, err := f.svc.GrantKBToDepartment(context.Background(), "kb-ent", "org-dept", "viewer", "无旗标", "u-admin"); !errors.Is(err, ErrSharePermissionDenied) {
		t.Fatalf("non-admin ctx must be rejected, got %v", err)
	}
}

// The platform branch must not change ordinary business sharing: ownership
// and org-membership checks still apply without the system-admin flag.
func TestShareKnowledgeBaseBusinessPathUnchanged(t *testing.T) {
	f := setupKBGovFixture(t)
	ctx := context.Background()
	kbShare := f.svc.kbShare

	if _, err := kbShare.ShareKnowledgeBase(ctx, "kb-ent", "org-dept", "u-zhang", 11, types.OrgRoleViewer); !errors.Is(err, ErrNotKBOwner) {
		t.Fatalf("foreign tenant must still be rejected, got %v", err)
	}
	if _, err := kbShare.ShareKnowledgeBase(ctx, "kb-ent", "org-dept", "u-admin", 10, types.OrgRoleViewer); !errors.Is(err, ErrTenantNotInOrg) {
		t.Fatalf("owner tenant outside the org must still be rejected, got %v", err)
	}

	// Owner tenant joins the org as viewer: still cannot share (editor+).
	if err := f.db.Create(&types.OrganizationTenantMember{
		ID: "m-viewer", OrganizationID: "org-dept", TenantID: 10, Role: types.OrgRoleViewer,
	}).Error; err != nil {
		t.Fatalf("seed member: %v", err)
	}
	if _, err := kbShare.ShareKnowledgeBase(ctx, "kb-ent", "org-dept", "u-admin", 10, types.OrgRoleViewer); !errors.Is(err, ErrOrgRoleCannotShare) {
		t.Fatalf("viewer member must still be rejected, got %v", err)
	}

	// Promote to editor: the regular path succeeds and keeps SourceTenantID.
	if err := f.db.Model(&types.OrganizationTenantMember{}).Where("id = ?", "m-viewer").
		Update("role", types.OrgRoleEditor).Error; err != nil {
		t.Fatalf("promote: %v", err)
	}
	share, err := kbShare.ShareKnowledgeBase(ctx, "kb-ent", "org-dept", "u-admin", 10, types.OrgRoleViewer)
	if err != nil {
		t.Fatalf("editor member share: %v", err)
	}
	if share.SourceTenantID != 10 {
		t.Fatalf("business share source tenant changed: %+v", share)
	}
}

func TestListKBGovernance(t *testing.T) {
	f := setupKBGovFixture(t)
	ctx := kbGovAdminCtx()
	if _, err := f.svc.GrantKBToDepartment(ctx, "kb-ent", "org-dept", "viewer", "授权", "u-admin"); err != nil {
		t.Fatalf("grant: %v", err)
	}

	page, err := f.svc.ListKBGovernance(ctx, AdminKBQuery{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("expected both KBs, got total=%d items=%d", page.Total, len(page.Items))
	}
	var ent *AdminKBGovernanceItem
	for i := range page.Items {
		if page.Items[i].ID == "kb-ent" {
			ent = &page.Items[i]
		}
	}
	if ent == nil {
		t.Fatalf("kb-ent missing from page")
	}
	if ent.Category != types.TenantCategoryEnterprise || ent.TenantName != "企业公共空间" || ent.CreatorName != "admin" {
		t.Fatalf("attribution wrong: %+v", ent)
	}
	if ent.KnowledgeCount != 2 || len(ent.Departments) != 1 || ent.Departments[0].Name != "客服部" || ent.Departments[0].Permission != "viewer" {
		t.Fatalf("documents/departments wrong: %+v", ent)
	}
	if ent.AgentCount < 1 {
		t.Fatalf("explicit agent binding must be counted: %+v", ent)
	}
	if ent.Usage30d.ReferenceCount != 7 || ent.Usage30d.SessionCount != 2 {
		t.Fatalf("usage batch wrong: %+v", ent.Usage30d)
	}
	if page.Summary.EnterpriseCount != 1 || page.Summary.PersonalCount != 1 ||
		page.Summary.KnowledgeCount != 3 || page.Summary.ReferenceCount30d != 7 {
		t.Fatalf("summary wrong: %+v", page.Summary)
	}

	personal, err := f.svc.ListKBGovernance(ctx, AdminKBQuery{Category: types.TenantCategoryPersonal})
	if err != nil || personal.Total != 1 || personal.Items[0].ID != "kb-personal" || len(personal.Items[0].Departments) != 0 {
		t.Fatalf("category filter broken: %+v err=%v", personal, err)
	}
	dept, err := f.svc.ListKBGovernance(ctx, AdminKBQuery{DepartmentID: "d1"})
	if err != nil || dept.Total != 1 || dept.Items[0].ID != "kb-ent" {
		t.Fatalf("department filter broken: %+v err=%v", dept, err)
	}
	ws, err := f.svc.ListKBGovernance(ctx, AdminKBQuery{TenantID: 11})
	if err != nil || ws.Total != 1 || ws.Items[0].ID != "kb-personal" {
		t.Fatalf("tenant filter broken: %+v err=%v", ws, err)
	}
}

func TestGetKBGovernanceDetail(t *testing.T) {
	f := setupKBGovFixture(t)
	ctx := kbGovAdminCtx()
	if _, err := f.svc.GrantKBToDepartment(ctx, "kb-ent", "org-dept", "viewer", "授权", "u-admin"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	detail, err := f.svc.GetKBGovernanceDetail(ctx, "kb-ent")
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if detail.Item.ID != "kb-ent" || detail.Bindings == nil || len(detail.Bindings.DirectShares) != 1 {
		t.Fatalf("detail shape wrong: %+v", detail)
	}
	foundAgent := false
	for _, a := range detail.Bindings.ReferencingAgents {
		if a.AgentID == "ag-1" && a.Binding == "explicit" {
			foundAgent = true
		}
	}
	if !foundAgent {
		t.Fatalf("explicit agent missing from bindings: %+v", detail.Bindings.ReferencingAgents)
	}
	if len(detail.UsageTrend) != 1 || detail.UsageTrend[0].ReferenceCount != 7 {
		t.Fatalf("usage trend wrong: %+v", detail.UsageTrend)
	}
	if _, err := f.svc.GetKBGovernanceDetail(ctx, "no-such"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unknown KB must 404, got %v", err)
	}
}
