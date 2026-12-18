package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupBindingRepairRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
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
		&types.Tenant{}, &types.KnowledgeBase{}, &types.CustomAgent{},
		&types.TenantSkillEntity{}, &types.AuditLog{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one"},
		&types.Tenant{ID: 2, Name: "ws-two"},
		&types.KnowledgeBase{ID: "kb-ok", Name: "有效库", TenantID: 1},
		&types.KnowledgeBase{ID: "kb-other", Name: "他空间库", TenantID: 2},
		&types.TenantSkillEntity{TenantID: 1, Name: "sk-ok", Version: "1.0", Status: "ready", Enabled: true},
		&types.CustomAgent{
			ID: "a1", Name: "智能体", TenantID: 1,
			Config: types.CustomAgentConfig{
				KBSelectionMode:     "selected",
				KnowledgeBases:      []string{"kb-ok", "kb-gone", "kb-other"},
				SkillsSelectionMode: "selected",
				SelectedSkills:      []string{"sk-ok", "sk-gone"},
			},
		},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}

	audit := service.NewAuditLogService(repository.NewAuditLogRepository(db))
	h := NewAdminConsoleHandler(service.NewAdminResourceService(db, audit, nil, nil, nil, nil, nil))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		ctx := context.WithValue(c.Request.Context(), types.UserIDContextKey, "admin-1")
		c.Request = c.Request.WithContext(ctx)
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
	r.POST("/system/admin/bindings/agents/:id/repair", h.RepairAdminAgentBindings)
	return r, db
}

func postRepair(t *testing.T, r *gin.Engine, path string, body interface{}, wantStatus int) map[string]interface{} {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(http.MethodPost, path, reader)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != wantStatus {
		t.Fatalf("POST %s: expected %d, got %d body=%s", path, wantStatus, w.Code, w.Body.String())
	}
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func TestBindingRepairDryRunThenApply(t *testing.T) {
	r, db := setupBindingRepairRouter(t)

	// Dry-run previews without writing.
	out := postRepair(t, r, "/system/admin/bindings/agents/a1/repair?tenant_id=1&dry_run=true", nil, http.StatusOK)
	if out["dry_run"] != true {
		t.Fatalf("expected dry_run true: %v", out)
	}
	kbIDs, _ := out["removed_kb_ids"].([]interface{})
	skills, _ := out["removed_skill_names"].([]interface{})
	if len(kbIDs) != 2 || len(skills) != 1 {
		t.Fatalf("unexpected removal preview: %v / %v", kbIDs, skills)
	}
	var agent types.CustomAgent
	if err := db.Where("id = ?", "a1").First(&agent).Error; err != nil {
		t.Fatalf("reload agent: %v", err)
	}
	if len(agent.Config.KnowledgeBases) != 3 {
		t.Fatalf("dry-run must not write config: %v", agent.Config.KnowledgeBases)
	}

	// Apply prunes and audits.
	postRepair(t, r, "/system/admin/bindings/agents/a1/repair?tenant_id=1&dry_run=false",
		map[string]string{"reason": "清理失效绑定"}, http.StatusOK)
	if err := db.Where("id = ?", "a1").First(&agent).Error; err != nil {
		t.Fatalf("reload agent: %v", err)
	}
	if len(agent.Config.KnowledgeBases) != 1 || agent.Config.KnowledgeBases[0] != "kb-ok" {
		t.Fatalf("kb bindings not pruned: %v", agent.Config.KnowledgeBases)
	}
	if len(agent.Config.SelectedSkills) != 1 || agent.Config.SelectedSkills[0] != "sk-ok" {
		t.Fatalf("skill bindings not pruned: %v", agent.Config.SelectedSkills)
	}
	var n int64
	db.Model(&types.AuditLog{}).Where("action = ?", types.AuditActionBindingRepaired).Count(&n)
	if n != 1 {
		t.Fatalf("expected 1 binding.repaired audit row, got %d", n)
	}

	// Apply without reason → 400; unknown agent → 404.
	postRepair(t, r, "/system/admin/bindings/agents/a1/repair?tenant_id=1&dry_run=false",
		map[string]string{"reason": ""}, http.StatusBadRequest)
	postRepair(t, r, "/system/admin/bindings/agents/no-such/repair?tenant_id=1&dry_run=true", nil, http.StatusNotFound)
}