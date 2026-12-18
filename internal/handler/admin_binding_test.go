package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupAdminBindingRouter(t *testing.T) *gin.Engine {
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
		&types.Tenant{}, &types.User{}, &types.KnowledgeBase{}, &types.Knowledge{},
		&types.CustomAgent{}, &types.TenantSkillEntity{},
		&types.Organization{}, &types.KnowledgeBaseShare{}, &types.AgentShare{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now()
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one"},
		&types.User{ID: "u1", Username: "qingfeng", Email: "q@example.com"},
		&types.KnowledgeBase{ID: "kb1", Name: "Redis 知识库", TenantID: 1, CreatorID: "u1", CreatedAt: now, UpdatedAt: now},
		&types.CustomAgent{
			ID: "agent-1", Name: "自定义问答", TenantID: 1, CreatedBy: "u1", CreatedAt: now, UpdatedAt: now,
			Config: types.CustomAgentConfig{
				KBSelectionMode:     "selected",
				KnowledgeBases:      []string{"kb1", "kb-gone"},
				SkillsSelectionMode: "selected",
				SelectedSkills:      []string{"pdf-tools", "gone-skill"},
			},
		},
		&types.TenantSkillEntity{ID: "sk1", TenantID: 1, Name: "pdf-tools", Status: "ready", Enabled: true, CreatedAt: now, UpdatedAt: now},
		&types.Organization{ID: "org1", Name: "共享组织", OwnerID: "u1", OwnerTenantID: 1, InviteCode: "invite-1"},
		&types.KnowledgeBaseShare{ID: "sh1", KnowledgeBaseID: "kb1", OrganizationID: "org1", SharedByUserID: "u1", SourceTenantID: 1, Permission: types.OrgRoleViewer},
		&types.AgentShare{ID: "ash1", AgentID: "agent-1", OrganizationID: "org1", SharedByUserID: "u1", SourceTenantID: 1, Permission: types.OrgRoleViewer},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}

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

	h := NewAdminConsoleHandler(service.NewAdminResourceService(db, nil, nil, nil, nil, nil, nil))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// Mirror the production error middleware: handlers record AppError via
	// c.Error and the middleware renders the HTTP status.
	r.Use(func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		if ae, ok := c.Errors.Last().Err.(*apperrors.AppError); ok {
			c.JSON(ae.HTTPCode, gin.H{"error": ae.Message})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": c.Errors.Last().Error()})
	})
	r.GET("/system/admin/bindings/knowledge-bases/:id", h.GetAdminKBBindings)
	r.GET("/system/admin/bindings/agents/:id", h.GetAdminAgentBindings)
	return r
}

func getJSON(t *testing.T, r *gin.Engine, path string, wantStatus int) map[string]interface{} {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != wantStatus {
		t.Fatalf("GET %s: expected %d, got %d body=%s", path, wantStatus, w.Code, w.Body.String())
	}
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	return out
}

func TestKBBindingsReverseLookup(t *testing.T) {
	r := setupAdminBindingRouter(t)
	out := getJSON(t, r, "/system/admin/bindings/knowledge-bases/kb1", http.StatusOK)

	agents := out["referencing_agents"].([]interface{})
	if len(agents) != 2 {
		t.Fatalf("expected explicit agent + implicit builtin, got %v", agents)
	}
	bindings := map[string]string{}
	for _, a := range agents {
		row := a.(map[string]interface{})
		bindings[row["agent_id"].(string)] = row["binding"].(string)
	}
	if bindings["agent-1"] != "explicit" || bindings[types.BuiltinQuickAnswerID] != "implicit" {
		t.Fatalf("binding kinds wrong: %v", bindings)
	}

	direct := out["direct_shares"].([]interface{})
	if len(direct) != 1 || direct[0].(map[string]interface{})["organization_name"] != "共享组织" {
		t.Fatalf("direct shares wrong: %v", direct)
	}
	indirect := out["indirect_exposure"].([]interface{})
	if len(indirect) != 1 {
		t.Fatalf("expected 1 indirect exposure via shared agent, got %v", indirect)
	}
	if indirect[0].(map[string]interface{})["covers_future_kb"] != false {
		t.Fatalf("selected-scope share must not cover future KBs: %v", indirect[0])
	}

	getJSON(t, r, "/system/admin/bindings/knowledge-bases/nope", http.StatusNotFound)
}

func TestAgentBindingsForwardLookup(t *testing.T) {
	r := setupAdminBindingRouter(t)
	out := getJSON(t, r, "/system/admin/bindings/agents/agent-1?tenant_id=1", http.StatusOK)

	kbs := out["knowledge_bases"].([]interface{})
	if len(kbs) != 2 {
		t.Fatalf("expected 2 scoped KBs, got %v", kbs)
	}
	statusByID := map[string]string{}
	for _, k := range kbs {
		row := k.(map[string]interface{})
		statusByID[row["id"].(string)] = row["status"].(string)
	}
	if statusByID["kb1"] != "ok" || statusByID["kb-gone"] != "missing" {
		t.Fatalf("KB validity wrong: %v", statusByID)
	}

	skills := out["skills"].([]interface{})
	if len(skills) != 2 {
		t.Fatalf("expected 2 scoped skills, got %v", skills)
	}
	missingSeen := false
	for _, s := range skills {
		row := s.(map[string]interface{})
		if row["name"] == "gone-skill" && row["missing"] == true {
			missingSeen = true
		}
	}
	if !missingSeen {
		t.Fatalf("uninstalled selected skill must be flagged missing: %v", skills)
	}
	if len(out["shares"].([]interface{})) != 1 {
		t.Fatalf("agent shares wrong: %v", out["shares"])
	}

	// Built-in never persisted: registry fallback with implicit all-scope.
	out = getJSON(t, r, "/system/admin/bindings/agents/"+types.BuiltinQuickAnswerID+"?tenant_id=1", http.StatusOK)
	if out["source"] != "builtin" || out["kb_selection_mode"] != "all" {
		t.Fatalf("builtin fallback wrong: %v", out)
	}
	if len(out["knowledge_bases"].([]interface{})) != 1 {
		t.Fatalf("all-scope builtin must list tenant KBs: %v", out["knowledge_bases"])
	}

	getJSON(t, r, "/system/admin/bindings/agents/agent-1", http.StatusBadRequest)
	getJSON(t, r, "/system/admin/bindings/agents/nope?tenant_id=1", http.StatusNotFound)
}