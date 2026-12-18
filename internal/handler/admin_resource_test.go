package handler

import (
	"encoding/json"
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

func setupAdminResourceRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	dsn := "file:" + uuid.NewString() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sqlite handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(
		&types.Tenant{}, &types.User{}, &types.KnowledgeBase{},
		&types.Knowledge{}, &types.CustomAgent{}, &types.TenantSkillEntity{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now()
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one"},
		&types.Tenant{ID: 2, Name: "ws-two"},
		&types.User{ID: "u1", Username: "qingfeng", Email: "q@example.com"},
		&types.KnowledgeBase{ID: "kb1", Name: "Redis 知识库", TenantID: 1, CreatorID: "u1", CreatedAt: now, UpdatedAt: now},
		&types.Knowledge{ID: "k1", TenantID: 1, KnowledgeBaseID: "kb1"},
		&types.CustomAgent{ID: "agent-1", Name: "自定义问答", TenantID: 1, CreatedBy: "u1", CreatedAt: now, UpdatedAt: now},
		// Built-in customized into DB for tenant 2 → source=customized.
		&types.CustomAgent{ID: types.BuiltinQuickAnswerID, Name: "快速问答(定制)", TenantID: 2, IsBuiltin: true, CreatedAt: now, UpdatedAt: now},
		&types.TenantSkillEntity{ID: "sk1", TenantID: 1, Name: "pdf-tools", Status: "ready", Enabled: true, CreatedAt: now, UpdatedAt: now},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}

	// Tenant 1 never customized the built-in → must come from the registry.
	previous, had := types.BuiltinAgentRegistry[types.BuiltinQuickAnswerID]
	types.BuiltinAgentRegistry[types.BuiltinQuickAnswerID] = func(tenantID uint64) *types.CustomAgent {
		return &types.CustomAgent{
			ID:        types.BuiltinQuickAnswerID,
			Name:      "快速问答",
			TenantID:  tenantID,
			IsBuiltin: true,
			Config:    types.CustomAgentConfig{AgentMode: "quick-answer", KBSelectionMode: "all"},
		}
	}
	t.Cleanup(func() {
		if had {
			types.BuiltinAgentRegistry[types.BuiltinQuickAnswerID] = previous
		} else {
			delete(types.BuiltinAgentRegistry, types.BuiltinQuickAnswerID)
		}
	})

	h := NewAdminConsoleHandler(service.NewAdminResourceService(db, nil, nil, nil, nil, nil, nil))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/system/admin/resources/knowledge-bases", h.ListAdminKnowledgeBases)
	r.GET("/system/admin/resources/agents", h.ListAdminAgents)
	r.GET("/system/admin/resources/skills", h.ListAdminSkills)
	return r, db
}

func getAdminPage(t *testing.T, r *gin.Engine, path string) service.AdminPage {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: expected 200, got %d body=%s", path, w.Code, w.Body.String())
	}
	var page service.AdminPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	return page
}

func TestAdminKnowledgeBaseInventory(t *testing.T) {
	r, _ := setupAdminResourceRouter(t)
	page := getAdminPage(t, r, "/system/admin/resources/knowledge-bases")
	if page.Total != 1 {
		t.Fatalf("expected 1 KB, got %d", page.Total)
	}
	items := page.Items.([]interface{})
	row := items[0].(map[string]interface{})
	if row["tenant_name"] != "ws-one" || row["creator_name"] != "qingfeng" {
		t.Fatalf("missing join names: %v", row)
	}
	if row["knowledge_count"].(float64) != 1 {
		t.Fatalf("expected knowledge_count=1, got %v", row["knowledge_count"])
	}
	// Tenant filter excludes everything else.
	page = getAdminPage(t, r, "/system/admin/resources/knowledge-bases?tenant_id=2")
	if page.Total != 0 {
		t.Fatalf("expected 0 KBs in tenant 2, got %d", page.Total)
	}
}

func TestAdminAgentInventoryMergesRegistryBuiltins(t *testing.T) {
	r, _ := setupAdminResourceRouter(t)
	page := getAdminPage(t, r, "/system/admin/resources/agents?tenant_id=1")
	// custom agent + never-customized built-in from registry.
	if page.Total != 2 {
		t.Fatalf("expected 2 agents in tenant 1, got %d", page.Total)
	}
	items := page.Items.([]interface{})
	if items[0].(map[string]interface{})["source"] != "builtin" {
		t.Fatalf("built-in must come first with source=builtin: %v", items[0])
	}
	if items[0].(map[string]interface{})["kb_selection_mode"] != "all" {
		t.Fatalf("built-in implicit KB scope lost: %v", items[0])
	}

	page = getAdminPage(t, r, "/system/admin/resources/agents?tenant_id=2")
	if page.Total != 1 {
		t.Fatalf("expected 1 agent in tenant 2, got %d", page.Total)
	}
	row := page.Items.([]interface{})[0].(map[string]interface{})
	if row["source"] != "customized" {
		t.Fatalf("DB customization must win over registry: %v", row)
	}

	// Keyword + pagination over the merged set.
	page = getAdminPage(t, r, "/system/admin/resources/agents?keyword=%E5%BF%AB%E9%80%9F&page_size=1")
	if page.Total != 2 {
		t.Fatalf("keyword 快速 should match builtin in both tenants, got %d", page.Total)
	}
	if len(page.Items.([]interface{})) != 1 {
		t.Fatalf("page_size=1 must cap items")
	}
}

func TestAdminSkillInventory(t *testing.T) {
	r, _ := setupAdminResourceRouter(t)
	page := getAdminPage(t, r, "/system/admin/resources/skills")
	if page.Total != 1 {
		t.Fatalf("expected 1 skill, got %d", page.Total)
	}
	row := page.Items.([]interface{})[0].(map[string]interface{})
	if row["status"] != "ready" || row["tenant_name"] != "ws-one" {
		t.Fatalf("unexpected skill row: %v", row)
	}
}