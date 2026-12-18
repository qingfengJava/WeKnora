package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// The audit center must see every workspace's rows (unlike the tenant feed)
// and still honour tenant / action filters.
func TestAdminAuditCenterCrossTenant(t *testing.T) {
	dsn := "file:" + uuid.NewString() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(
		&types.AuditLog{}, &types.Tenant{}, &types.User{},
		&types.KnowledgeBase{}, &types.Knowledge{}, &types.CustomAgent{}, &types.TenantSkillEntity{},
		&types.Session{}, &types.ResourceUsageDaily{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now()
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one"},
		&types.Tenant{ID: 2, Name: "ws-two"},
		&types.User{ID: "u1", Username: "qingfeng", Email: "q@example.com"},
		&types.AuditLog{TenantID: 1, ActorUserID: "u1", Action: types.AuditActionAgentCreated, ScopeType: "agent", TargetID: "a1", Outcome: types.AuditOutcomeSuccess, CreatedAt: now},
		&types.AuditLog{TenantID: 2, ActorUserID: "u1", Action: types.AuditActionKBCreated, ScopeType: "knowledge_base", TargetID: "kb9", Outcome: types.AuditOutcomeSuccess, CreatedAt: now},
		&types.AuditLog{TenantID: 0, Action: types.AuditActionSystemSettingChanged, Outcome: types.AuditOutcomeSuccess, CreatedAt: now},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}

	h := NewAdminConsoleHandler(service.NewAdminResourceService(db, nil, nil, nil, nil, nil, nil))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/system/admin/audit-log/all", h.ListAdminAuditLog)
	r.GET("/system/admin/stats/overview", h.GetAdminOverview)
	r.GET("/system/admin/stats/tenants", h.ListAdminTenantUsage)

	page := getAdminPage(t, r, "/system/admin/audit-log/all")
	if page.Total != 3 {
		t.Fatalf("expected 3 cross-tenant rows, got %d", page.Total)
	}
	var agentRow map[string]interface{}
	for _, item := range page.Items.([]interface{}) {
		row := item.(map[string]interface{})
		if row["action"] == "agent.created" {
			agentRow = row
		}
	}
	if agentRow == nil || agentRow["actor_name"] != "qingfeng" || agentRow["tenant_name"] != "ws-one" {
		t.Fatalf("actor/tenant names not enriched: %v", page.Items)
	}
	page = getAdminPage(t, r, "/system/admin/audit-log/all?tenant_id=1")
	if page.Total != 1 {
		t.Fatalf("tenant filter broken: %d", page.Total)
	}
	page = getAdminPage(t, r, "/system/admin/audit-log/all?action=agent.created")
	if page.Total != 1 {
		t.Fatalf("action filter broken: %d", page.Total)
	}

	for _, path := range []string{"/system/admin/stats/overview", "/system/admin/stats/tenants"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
}