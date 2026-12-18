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

// The usage trend endpoint validates kind/resource_id and returns the daily
// points of one resource; unknown resources yield an empty list, not 404.
func TestAdminUsageTrendEndpoint(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&types.ResourceUsageDaily{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if err := db.Create(&types.ResourceUsageDaily{
		StatDate: day, ResourceKind: types.ResourceUsageKindKB, ResourceID: "kb-a", TenantID: 1,
		SessionCount: 2, MessageCount: 5, ReferenceCount: 3,
	}).Error; err != nil {
		t.Fatalf("seed counter: %v", err)
	}

	h := NewAdminConsoleHandler(service.NewAdminResourceService(db, nil, nil, nil, nil, nil, nil))
	gin.SetMode(gin.TestMode)
	r := gin.New()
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
	r.GET("/system/admin/stats/usage", h.GetAdminUsageTrend)

	get := func(query string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/system/admin/stats/usage?"+query, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	if w := get("kind=space&resource_id=kb-a"); w.Code != http.StatusBadRequest {
		t.Fatalf("bad kind: expected 400, got %d %s", w.Code, w.Body.String())
	}
	if w := get("kind=kb"); w.Code != http.StatusBadRequest {
		t.Fatalf("missing resource_id: expected 400, got %d %s", w.Code, w.Body.String())
	}

	w := get("kind=kb&resource_id=kb-a&days=30")
	if w.Code != http.StatusOK {
		t.Fatalf("trend: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Kind       string               `json:"kind"`
		ResourceID string               `json:"resource_id"`
		Days       int                  `json:"days"`
		Points     []service.UsagePoint `json:"points"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Kind != "kb" || body.ResourceID != "kb-a" || body.Days != 30 || len(body.Points) != 1 {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.Points[0].SessionCount != 2 || body.Points[0].MessageCount != 5 || body.Points[0].ReferenceCount != 3 {
		t.Fatalf("unexpected points: %+v", body.Points)
	}

	w = get("kind=agent&resource_id=no-such")
	if w.Code != http.StatusOK {
		t.Fatalf("unknown resource: %d %s", w.Code, w.Body.String())
	}
	var emptyBody struct {
		Points []service.UsagePoint `json:"points"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &emptyBody)
	if emptyBody.Points == nil || len(emptyBody.Points) != 0 {
		t.Fatalf("unknown resource must return an empty list: %s", w.Body.String())
	}
}
