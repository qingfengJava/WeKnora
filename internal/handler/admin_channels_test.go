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

func setupChannelsRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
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

	if err := db.AutoMigrate(&types.Tenant{}, &types.EmbedChannel{}, &types.MCPEndpoint{}, &types.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one"},
		&types.EmbedChannel{ID: "em-1", TenantID: 1, Name: "官网组件", Enabled: true, AgentID: "builtin-quick-answer", PublishToken: "em_secret"},
		&types.MCPEndpoint{ID: "mcp-1", TenantID: 1, Name: "外部接入", Enabled: true, TokenHash: "hash", TokenHint: "mcp_ab12"},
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
	r.GET("/system/admin/channels", h.ListAdminChannels)
	r.POST("/system/admin/channels/:kind/:id/toggle", h.ToggleAdminChannel)
	return r, db
}

func TestChannelInventoryAndToggle(t *testing.T) {
	r, db := setupChannelsRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/system/admin/channels", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list channels: %d %s", w.Code, w.Body.String())
	}
	// DTO whitelist: secrets must never appear.
	if bytes.Contains(w.Body.Bytes(), []byte("em_secret")) || bytes.Contains(w.Body.Bytes(), []byte("hash")) {
		t.Fatalf("channel inventory leaked secrets: %s", w.Body.String())
	}
	var inv service.AdminChannels
	_ = json.Unmarshal(w.Body.Bytes(), &inv)
	if len(inv.Embed) != 1 || len(inv.MCP) != 1 {
		t.Fatalf("unexpected inventory: %+v", inv)
	}

	toggle := func(path string, body interface{}, want int) {
		t.Helper()
		b, _ := json.Marshal(body)
		rq := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		rq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		if rec.Code != want {
			t.Fatalf("POST %s: expected %d, got %d %s", path, want, rec.Code, rec.Body.String())
		}
	}
	toggle("/system/admin/channels/embed/em-1/toggle", map[string]interface{}{"enabled": false, "reason": "下线整改"}, http.StatusOK)
	var ch types.EmbedChannel
	if err := db.Where("id = ?", "em-1").First(&ch).Error; err != nil {
		t.Fatalf("reload channel: %v", err)
	}
	if ch.Enabled {
		t.Fatalf("channel must be disabled")
	}
	toggle("/system/admin/channels/embed/em-1/toggle", map[string]interface{}{"enabled": false, "reason": "重复"}, http.StatusConflict)
	toggle("/system/admin/channels/mcp/mcp-1/toggle", map[string]interface{}{"enabled": false, "reason": "下线"}, http.StatusOK)
	toggle("/system/admin/channels/xxx/em-1/toggle", map[string]interface{}{"enabled": false, "reason": "非法"}, http.StatusBadRequest)
	toggle("/system/admin/channels/embed/em-1/toggle", map[string]interface{}{"reason": "缺enabled"}, http.StatusBadRequest)

	var n int64
	db.Model(&types.AuditLog{}).Where("action = ?", types.AuditActionChannelDisabled).Count(&n)
	if n != 2 {
		t.Fatalf("expected 2 channel.disabled audit rows, got %d", n)
	}
}