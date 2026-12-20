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

type agentGovFixture struct {
	db  *gorm.DB
	svc *AdminResourceService
}

func setupAgentGovFixture(t *testing.T) *agentGovFixture {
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
		&types.AgentShare{}, &types.TenantDisabledSharedAgent{}, &types.CustomAgent{},
		&types.TenantSkillEntity{}, &types.Model{}, &types.AuditLog{}, &types.ResourceUsageDaily{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// The registry is YAML-loaded at startup; unit tests register one
	// built-in factory manually (same convention as admin_binding_test).
	previous, had := types.BuiltinAgentRegistry[types.BuiltinQuickAnswerID]
	types.BuiltinAgentRegistry[types.BuiltinQuickAnswerID] = func(tenantID uint64) *types.CustomAgent {
		return &types.CustomAgent{
			ID: types.BuiltinQuickAnswerID, Name: "快速问答", TenantID: tenantID, IsBuiltin: true,
			Config: types.CustomAgentConfig{AgentMode: "quick-answer", KBSelectionMode: "all"},
		}
	}
	t.Cleanup(func() {
		if had {
			types.BuiltinAgentRegistry[types.BuiltinQuickAnswerID] = previous
		} else {
			delete(types.BuiltinAgentRegistry, types.BuiltinQuickAnswerID)
		}
	})

	seed := []interface{}{
		&types.Tenant{ID: 10, Name: "企业公共空间", Category: types.TenantCategoryEnterprise},
		&types.Tenant{ID: 11, Name: "张三个人空间", Category: types.TenantCategoryPersonal},
		&types.User{ID: "u-admin", Username: "admin", Email: "admin@x.com", TenantID: 10, IsSystemAdmin: true},
		&types.User{ID: "u-zhang", Username: "zhangsan", Email: "zhang@x.com", TenantID: 11},
		&types.KnowledgeBase{ID: "kb-ent", Name: "客服知识库", TenantID: 10, CreatorID: "u-admin", Type: "document"},
		&types.Model{ID: "m-1", TenantID: 10, Name: "qwen-chat", DisplayName: "通义千问", Type: "chat", Source: "remote"},
		&types.Model{ID: "m-rerank", TenantID: 10, Name: "bge-reranker", Type: "rerank", Source: "remote"},
		&types.Organization{ID: "org-dept", Name: "客服部", OwnerID: "u-admin", OwnerTenantID: 10, DepartmentID: "d1", InviteCode: "deptcode"},
		&types.Organization{ID: "org-manual", Name: "手动组织", OwnerID: "u-admin", OwnerTenantID: 10, InviteCode: "manualcode"},
		&types.CustomAgent{
			ID: "ag-ent", Name: "客服助手", TenantID: 10, CreatedBy: "u-admin",
			Config: types.CustomAgentConfig{
				ModelID: "m-1", RerankModelID: "m-rerank",
				KBSelectionMode: "selected", KnowledgeBases: []string{"kb-ent"},
				SystemPrompt: "你是客服助手",
			},
		},
		&types.CustomAgent{
			ID: "ag-all", Name: "全域助手", TenantID: 10, CreatedBy: "u-admin",
			Config: types.CustomAgentConfig{ModelID: "m-1", RerankModelID: "m-rerank", KBSelectionMode: "all"},
		},
		&types.CustomAgent{
			ID: "ag-nomodel", Name: "未配置助手", TenantID: 10, CreatedBy: "u-admin",
			Config: types.CustomAgentConfig{KBSelectionMode: "none"},
		},
		&types.CustomAgent{
			ID: "ag-personal", Name: "个人助手", TenantID: 11, CreatedBy: "u-zhang",
			Config: types.CustomAgentConfig{ModelID: "m-1", KBSelectionMode: "none"},
		},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if err := db.Create(&types.ResourceUsageDaily{
		StatDate: day, ResourceKind: types.ResourceUsageKindAgent, ResourceID: "ag-ent", TenantID: 10,
		SessionCount: 3, MessageCount: 6,
	}).Error; err != nil {
		t.Fatalf("seed usage: %v", err)
	}

	audit := NewAuditLogService(repository.NewAuditLogRepository(db))
	agentShare := NewAgentShareService(
		repository.NewAgentShareRepository(db),
		repository.NewTenantDisabledSharedAgentRepository(db),
		repository.NewOrganizationRepository(db),
		repository.NewCustomAgentRepository(db),
		repository.NewUserRepository(db),
		repository.NewWebSearchProviderRepository(db),
		repository.NewKnowledgeBaseRepository(db),
		audit,
	)
	svc := NewAdminResourceService(db, audit, nil, agentShare, nil, nil, nil)
	return &agentGovFixture{db: db, svc: svc}
}

func TestGrantAgentToDepartment(t *testing.T) {
	f := setupAgentGovFixture(t)
	ctx := kbGovAdminCtx()

	share, err := f.svc.GrantAgentToDepartment(ctx, 10, "ag-ent", "org-dept", "客服部使用", "u-admin")
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	if share.SourceTenantID != 10 || share.Permission != types.OrgRoleViewer {
		t.Fatalf("agent share must stay read-only with owning tenant: %+v", share)
	}
	var auditRows []types.AuditLog
	f.db.Where("action = ?", types.AuditActionAgentDeptGranted).Find(&auditRows)
	if len(auditRows) != 1 || auditRows[0].TargetID != "ag-ent" {
		t.Fatalf("expected one agent.dept_granted audit row, got %+v", auditRows)
	}

	// "all" KB scope is shareable for the platform flag (canShareAnyKB).
	if _, err := f.svc.GrantAgentToDepartment(ctx, 10, "ag-all", "org-dept", "全域", "u-admin"); err != nil {
		t.Fatalf("all-scope agent grant: %v", err)
	}

	if _, err := f.svc.GrantAgentToDepartment(ctx, 11, "ag-personal", "org-dept", "越权", "u-admin"); !errors.Is(err, ErrAgentNotEnterprise) {
		t.Fatalf("personal agent must be rejected, got %v", err)
	}
	if _, err := f.svc.GrantAgentToDepartment(ctx, 10, "ag-ent", "org-manual", "手动组织", "u-admin"); !errors.Is(err, ErrNotDepartmentOrg) {
		t.Fatalf("manual org must be rejected, got %v", err)
	}
	if _, err := f.svc.GrantAgentToDepartment(ctx, 10, "ag-nomodel", "org-dept", "未配置", "u-admin"); !errors.Is(err, ErrAgentNotConfigured) {
		t.Fatalf("unconfigured agent must be rejected, got %v", err)
	}
	if _, err := f.svc.GrantAgentToDepartment(context.Background(), 10, "ag-ent", "org-dept", "无旗标", "u-admin"); !errors.Is(err, ErrAgentSharePermission) {
		t.Fatalf("non-admin ctx must be rejected, got %v", err)
	}
	// Virtual built-ins have no DB row and cannot be granted.
	if _, err := f.svc.GrantAgentToDepartment(ctx, 10, types.BuiltinQuickAnswerID, "org-dept", "内置", "u-admin"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("virtual builtin must be not found, got %v", err)
	}

	// Business path unchanged: owner tenant outside the org still rejected.
	if _, err := f.svc.agentShare.ShareAgent(context.Background(), "ag-ent", "org-dept", "u-admin", 10, types.OrgRoleViewer); !errors.Is(err, ErrTenantNotInOrg) {
		t.Fatalf("business share must keep org membership check, got %v", err)
	}
}

func TestListAgentGovernance(t *testing.T) {
	f := setupAgentGovFixture(t)
	ctx := kbGovAdminCtx()
	if _, err := f.svc.GrantAgentToDepartment(ctx, 10, "ag-ent", "org-dept", "授权", "u-admin"); err != nil {
		t.Fatalf("grant: %v", err)
	}

	page, err := f.svc.ListAgentGovernance(ctx, AdminAgentQuery{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var ent *AdminAgentGovernanceItem
	for i := range page.Items {
		if page.Items[i].ID == "ag-ent" && page.Items[i].TenantID == 10 {
			ent = &page.Items[i]
		}
	}
	if ent == nil {
		t.Fatalf("ag-ent missing from page")
	}
	if ent.Category != types.TenantCategoryEnterprise || ent.TenantName != "企业公共空间" || ent.Source != "custom" {
		t.Fatalf("attribution wrong: %+v", ent)
	}
	if len(ent.Departments) != 1 || ent.Departments[0].Name != "客服部" || ent.Departments[0].Permission != "viewer" {
		t.Fatalf("department tags wrong: %+v", ent.Departments)
	}
	if ent.ModelName != "通义千问" || ent.KBCount != 1 || ent.Usage30d.SessionCount != 3 {
		t.Fatalf("model/kb/usage wrong: %+v", ent)
	}

	builtinN := int64(0)
	for _, id := range types.GetBuiltinAgentIDs() {
		if types.IsBuiltinAgentID(id) {
			builtinN++
		}
	}
	if page.Summary.EnterpriseCount != 3+builtinN || page.Summary.PersonalCount != 1+builtinN {
		t.Fatalf("summary counts wrong (builtins merged?): %+v", page.Summary)
	}
	if page.Summary.SessionCount30d != 3 {
		t.Fatalf("summary sessions wrong: %+v", page.Summary)
	}

	entOnly, err := f.svc.ListAgentGovernance(ctx, AdminAgentQuery{Category: types.TenantCategoryEnterprise})
	if err != nil {
		t.Fatalf("category filter: %v", err)
	}
	for _, it := range entOnly.Items {
		if it.Category != types.TenantCategoryEnterprise {
			t.Fatalf("category filter leaked: %+v", it)
		}
	}
	dept, err := f.svc.ListAgentGovernance(ctx, AdminAgentQuery{DepartmentID: "d1"})
	if err != nil || dept.Total != 1 || dept.Items[0].ID != "ag-ent" {
		t.Fatalf("department filter broken: %+v err=%v", dept, err)
	}
	kw, err := f.svc.ListAgentGovernance(ctx, AdminAgentQuery{Keyword: "客服助手"})
	if err != nil || kw.Total != 1 || kw.Items[0].ID != "ag-ent" {
		t.Fatalf("keyword filter broken: %+v err=%v", kw, err)
	}
}

func TestGetAgentGovernanceDetail(t *testing.T) {
	f := setupAgentGovFixture(t)
	ctx := kbGovAdminCtx()
	if _, err := f.svc.GrantAgentToDepartment(ctx, 10, "ag-ent", "org-dept", "授权", "u-admin"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	detail, err := f.svc.GetAgentGovernanceDetail(ctx, 10, "ag-ent")
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if detail.Item.ID != "ag-ent" || detail.Bindings == nil || detail.SystemPrompt != "你是客服助手" {
		t.Fatalf("detail shape wrong: %+v", detail)
	}
	if len(detail.UsageTrend) != 1 || detail.UsageTrend[0].SessionCount != 3 {
		t.Fatalf("usage trend wrong: %+v", detail.UsageTrend)
	}

	// Virtual built-in resolves without a DB row.
	bDetail, err := f.svc.GetAgentGovernanceDetail(ctx, 10, types.BuiltinQuickAnswerID)
	if err != nil || bDetail.Item.Source != "builtin" {
		t.Fatalf("builtin detail failed: %+v err=%v", bDetail, err)
	}
	if _, err := f.svc.GetAgentGovernanceDetail(ctx, 999, "ag-ent"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("wrong tenant must 404, got %v", err)
	}
}

func TestAgentGovernanceLocalizesBuiltinNames(t *testing.T) {
	f := setupAgentGovFixture(t)
	restore := types.OverrideBuiltinAgentEntriesForTest(map[string]*types.BuiltinAgentEntry{
		types.BuiltinQuickAnswerID: {
			ID:        types.BuiltinQuickAnswerID,
			IsBuiltin: true,
			I18n: map[string]types.BuiltinAgentI18n{
				"zh-CN": {Name: "快速问答", Description: "中文描述"},
				"en-US": {Name: "Quick Answer", Description: "English description"},
			},
			Config: types.CustomAgentConfig{AgentMode: "quick-answer", KBSelectionMode: "all"},
		},
	})
	defer restore()

	// A persisted built-in row keeps the locale active at seed time; the
	// console must overlay the request locale just like the workspace UI.
	if err := f.db.Create(&types.CustomAgent{
		ID: types.BuiltinQuickAnswerID, Name: "Quick Answer", TenantID: 10,
		IsBuiltin: true, Config: types.CustomAgentConfig{AgentMode: "quick-answer", KBSelectionMode: "all"},
	}).Error; err != nil {
		t.Fatalf("seed customized builtin: %v", err)
	}

	zhCtx := context.WithValue(kbGovAdminCtx(), types.LanguageContextKey, "zh-CN")
	enCtx := context.WithValue(kbGovAdminCtx(), types.LanguageContextKey, "en-US")

	zhDetail, err := f.svc.GetAgentGovernanceDetail(zhCtx, 10, types.BuiltinQuickAnswerID)
	if err != nil {
		t.Fatalf("zh detail: %v", err)
	}
	if zhDetail.Item.Name != "快速问答" || zhDetail.Item.Source != "customized" {
		t.Fatalf("zh detail not localized: %+v", zhDetail.Item)
	}
	enDetail, err := f.svc.GetAgentGovernanceDetail(enCtx, 10, types.BuiltinQuickAnswerID)
	if err != nil {
		t.Fatalf("en detail: %v", err)
	}
	if enDetail.Item.Name != "Quick Answer" {
		t.Fatalf("en detail = %q", enDetail.Item.Name)
	}

	// Virtual built-in in another workspace with no DB row must localize too.
	virtualDetail, err := f.svc.GetAgentGovernanceDetail(zhCtx, 11, types.BuiltinQuickAnswerID)
	if err != nil {
		t.Fatalf("virtual detail: %v", err)
	}
	if virtualDetail.Item.Name != "快速问答" || virtualDetail.Item.Source != "builtin" {
		t.Fatalf("virtual detail not localized: %+v", virtualDetail.Item)
	}

	page, err := f.svc.ListAgentGovernance(zhCtx, AdminAgentQuery{TenantID: 10, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var listed *AdminAgentGovernanceItem
	for i := range page.Items {
		if page.Items[i].ID == types.BuiltinQuickAnswerID && page.Items[i].TenantID == 10 {
			listed = &page.Items[i]
		}
	}
	if listed == nil || listed.Name != "快速问答" {
		t.Fatalf("list not localized: %+v", page.Items)
	}

	// Keyword search matches the localized display name, not the stale DB name.
	kw, err := f.svc.ListAgentGovernance(zhCtx, AdminAgentQuery{
		TenantID: 10, Keyword: "快速问答", Page: 1, PageSize: 50,
	})
	if err != nil || len(kw.Items) != 1 {
		t.Fatalf("localized keyword filter broken: %+v err=%v", kw, err)
	}
	enKw, err := f.svc.ListAgentGovernance(enCtx, AdminAgentQuery{
		TenantID: 10, Keyword: "quick", Page: 1, PageSize: 50,
	})
	if err != nil || len(enKw.Items) != 1 {
		t.Fatalf("english keyword filter broken: %+v err=%v", enKw, err)
	}
}
