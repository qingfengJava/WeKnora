package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// The console group must inherit RequireSystemAdmin: authenticated
// non-admins get 403, admins pass through to the handler.
func TestAdminConsoleRoutesRequireSystemAdmin(t *testing.T) {
	dsn := "file:" + uuid.NewString() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&types.Tenant{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	h := handler.NewAdminConsoleHandler(service.NewAdminResourceService(db, nil, nil, nil, nil, nil, nil))
	gin.SetMode(gin.TestMode)
	for _, admin := range []bool{false, true} {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := context.WithValue(c.Request.Context(), types.SystemAdminContextKey, admin)
			c.Request = c.Request.WithContext(ctx)
		})
		RegisterAdminConsoleRoutes(r.Group("/api/v1"), h, &rbacGuards{cfg: &config.Config{}})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/system/admin/resources/skills", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		want := http.StatusForbidden
		if admin {
			want = http.StatusOK
		}
		if w.Code != want {
			t.Fatalf("admin=%v: expected %d, got %d body=%s", admin, want, w.Code, w.Body.String())
		}
	}
}

// Nil handler (partially-wired env) must omit the surface, not panic.
func TestAdminConsoleRoutesNilHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	RegisterAdminConsoleRoutes(r.Group("/api/v1"), nil, &rbacGuards{cfg: &config.Config{}})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/admin/resources/skills", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 with nil handler, got %d", w.Code)
	}
}