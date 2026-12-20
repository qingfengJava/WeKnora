package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// modelFakeService only serves CreateModel for platform provisioning tests.
type modelFakeService struct {
	interfaces.ModelService
	db *gorm.DB
}

func (f *modelFakeService) CreateModel(ctx context.Context, m *types.Model) error {
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	return f.db.Create(m).Error
}

func setupModelsRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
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

	if err := db.AutoMigrate(&types.Model{}, &types.Tenant{}, &types.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one"},
		&types.Model{ID: "m-open", Name: "open-model", TenantID: 10000, IsBuiltin: true, PlatformEnabled: true, Type: types.ModelTypeKnowledgeQA, Parameters: types.ModelParameters{APIKey: "super-secret"}},
		&types.Model{ID: "m-closed", Name: "closed-model", TenantID: 10000, IsBuiltin: true, PlatformEnabled: false, Type: types.ModelTypeKnowledgeQA},
		&types.Model{ID: "m-p", Name: "personal-model", TenantID: 1, Type: types.ModelTypeKnowledgeQA, Parameters: types.ModelParameters{APIKey: "personal-secret"}},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}
	// GORM omits zero-value bools with a default tag on INSERT, so the
	// closed state must be written explicitly (mirrors SetModelOpen).
	if err := db.Model(&types.Model{}).Where("id = ?", "m-closed").
		Update("platform_enabled", false).Error; err != nil {
		t.Fatalf("seed closed switch: %v", err)
	}

	audit := service.NewAuditLogService(repository.NewAuditLogRepository(db))
	h := NewAdminConsoleHandler(service.NewAdminResourceService(db, audit, nil, nil, nil, nil, &modelFakeService{db: db}))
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
	r.GET("/system/admin/models", h.ListAdminModels)
	r.POST("/system/admin/models", h.CreateAdminPlatformModel)
	r.PUT("/system/admin/models/:id", h.UpdateAdminPlatformModel)
	r.PUT("/system/admin/models/:id/open", h.ToggleAdminModelOpen)
	return r, db
}

func TestModelVisibilityAndInventory(t *testing.T) {
	r, db := setupModelsRouter(t)
	ctx := context.Background()

	// Tenant picker visibility: closed builtin models disappear.
	repo := repository.NewModelRepository(db)
	list, err := repo.List(ctx, 1, "", "")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	ids := map[string]bool{}
	for _, m := range list {
		ids[m.ID] = true
	}
	if !ids["m-open"] || !ids["m-p"] || ids["m-closed"] {
		t.Fatalf("unexpected visibility: %v", ids)
	}
	if got, _ := repo.GetByID(ctx, 1, "m-closed"); got != nil {
		t.Fatalf("closed builtin must be hidden from GetByID")
	}

	req := httptest.NewRequest(http.MethodGet, "/system/admin/models", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("inventory: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "super-secret") || strings.Contains(w.Body.String(), "personal-secret") {
		t.Fatalf("inventory leaked credentials: %s", w.Body.String())
	}
	var inv service.AdminModelsInventory
	_ = json.Unmarshal(w.Body.Bytes(), &inv)
	if len(inv.Platform) != 2 || len(inv.Personal) != 1 {
		t.Fatalf("unexpected inventory split: %+v", inv)
	}
}

func TestModelOpenToggleLifecycle(t *testing.T) {
	r, db := setupModelsRouter(t)
	toggle := func(id string, enabled bool, reason string, want int) {
		t.Helper()
		b, _ := json.Marshal(map[string]interface{}{"enabled": enabled, "reason": reason})
		rq := httptest.NewRequest(http.MethodPut, "/system/admin/models/"+id+"/open", bytes.NewReader(b))
		rq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		if rec.Code != want {
			t.Fatalf("toggle %s: expected %d, got %d %s", id, want, rec.Code, rec.Body.String())
		}
	}
	toggle("m-open", false, "下线", http.StatusOK)
	toggle("m-open", false, "重复", http.StatusConflict)
	toggle("m-p", false, "个人模型", http.StatusBadRequest)
	toggle("no-such", false, "不存在", http.StatusNotFound)

	// Closing must remove the model from tenant pickers.
	repo := repository.NewModelRepository(db)
	list, _ := repo.List(context.Background(), 1, "", "")
	for _, m := range list {
		if m.ID == "m-open" {
			t.Fatalf("closed model must disappear from picker")
		}
	}

	// Editing a CLOSED builtin model still works (admin merge path); reason is optional.
	b, _ := json.Marshal(map[string]interface{}{
		"model": map[string]interface{}{"name": "closed-renamed", "type": "KnowledgeQA", "source": "remote"},
	})
	rq := httptest.NewRequest(http.MethodPut, "/system/admin/models/m-closed", bytes.NewReader(b))
	rq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, rq)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit closed builtin: %d %s", rec.Code, rec.Body.String())
	}
	var m types.Model
	db.Where("id = ?", "m-closed").First(&m)
	if m.Name != "closed-renamed" || m.PlatformEnabled {
		t.Fatalf("edit must not re-open or clobber switch: %+v", m)
	}

	// Create forces builtin + builtin tenant + open; reason is optional.
	b, _ = json.Marshal(map[string]interface{}{
		"model": map[string]interface{}{"name": "new-platform", "type": "KnowledgeQA", "source": "remote"},
	})
	rq = httptest.NewRequest(http.MethodPost, "/system/admin/models", bytes.NewReader(b))
	rq.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, rq)
	if rec.Code != http.StatusOK {
		t.Fatalf("create platform model: %d %s", rec.Code, rec.Body.String())
	}
	var created types.Model
	db.Where("name = ?", "new-platform").First(&created)
	if !created.IsBuiltin || created.TenantID != 10000 || !created.PlatformEnabled {
		t.Fatalf("platform model defaults wrong: %+v", created)
	}
}