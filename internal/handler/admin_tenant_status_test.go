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

func setupTenantStatusRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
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

	if err := db.AutoMigrate(&types.Tenant{}, &types.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one", Status: types.TenantStatusActive, StorageQuota: 10737418240},
		&types.Tenant{ID: 2, Name: "ws-two", Status: types.TenantStatusSuspended},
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
	r.POST("/system/admin/tenants/:id/suspend", h.SuspendAdminTenant)
	r.POST("/system/admin/tenants/:id/resume", h.ResumeAdminTenant)
	return r, db
}

func postReason(t *testing.T, r *gin.Engine, path, reason string, wantStatus int) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"reason": reason})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != wantStatus {
		t.Fatalf("POST %s: expected %d, got %d body=%s", path, wantStatus, w.Code, w.Body.String())
	}
}

func TestTenantSuspendResumeLifecycle(t *testing.T) {
	r, db := setupTenantStatusRouter(t)

	postReason(t, r, "/system/admin/tenants/1/suspend", "违规上传", http.StatusOK)
	var t1 types.Tenant
	if err := db.First(&t1, 1).Error; err != nil {
		t.Fatalf("reload tenant: %v", err)
	}
	if t1.Status != types.TenantStatusSuspended {
		t.Fatalf("status = %s, want suspended", t1.Status)
	}
	// Column-level write: unrelated columns untouched.
	if t1.Name != "ws-one" || t1.StorageQuota != 10737418240 {
		t.Fatalf("column-level write clobbered other fields: %+v", t1)
	}

	// Idempotency: repeat freeze → 409.
	postReason(t, r, "/system/admin/tenants/1/suspend", "再次冻结", http.StatusConflict)

	postReason(t, r, "/system/admin/tenants/2/resume", "整改完成", http.StatusOK)
	var t2 types.Tenant
	if err := db.First(&t2, 2).Error; err != nil {
		t.Fatalf("reload tenant: %v", err)
	}
	if t2.Status != types.TenantStatusActive {
		t.Fatalf("status = %s, want active", t2.Status)
	}
	postReason(t, r, "/system/admin/tenants/2/resume", "再次解冻", http.StatusConflict)

	// Audit rows carry action + reason + actor.
	var rows []types.AuditLog
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("load audit: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 audit rows, got %d", len(rows))
	}
	if rows[0].Action != types.AuditActionTenantSuspended || rows[0].ActorUserID != "admin-1" {
		t.Fatalf("unexpected suspend audit row: %+v", rows[0])
	}
	details, err := rows[0].Details.Map()
	if err != nil || details["reason"] != "违规上传" {
		t.Fatalf("audit details missing reason: %v err=%v", details, err)
	}
	if rows[1].Action != types.AuditActionTenantResumed {
		t.Fatalf("unexpected resume audit row: %+v", rows[1])
	}
}

func TestTenantStatusValidation(t *testing.T) {
	r, _ := setupTenantStatusRouter(t)
	postReason(t, r, "/system/admin/tenants/99/suspend", "不存在", http.StatusNotFound)
	postReason(t, r, "/system/admin/tenants/1/suspend", "", http.StatusBadRequest)
	postReason(t, r, "/system/admin/tenants/abc/suspend", "非法ID", http.StatusBadRequest)
}

func putQuota(t *testing.T, r *gin.Engine, path string, quotaBytes int64, reason string, wantStatus int) {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"quota_bytes": quotaBytes, "reason": reason})
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != wantStatus {
		t.Fatalf("PUT %s: expected %d, got %d body=%s", path, wantStatus, w.Code, w.Body.String())
	}
}

func TestTenantQuotaColumnLevelWrite(t *testing.T) {
	r, db := setupTenantStatusRouter(t)
	r.PUT("/system/admin/tenants/:id/quota", NewAdminConsoleHandler(service.NewAdminResourceService(db, nil, nil, nil, nil, nil, nil)).SetAdminTenantQuota)

	// Below current usage is allowed (D8): upload check blocks new uploads.
	putQuota(t, r, "/system/admin/tenants/1/quota", 1024, "缩容", http.StatusOK)
	var t1 types.Tenant
	if err := db.First(&t1, 1).Error; err != nil {
		t.Fatalf("reload tenant: %v", err)
	}
	if t1.StorageQuota != 1024 {
		t.Fatalf("quota = %d, want 1024", t1.StorageQuota)
	}
	if t1.Status != types.TenantStatusActive || t1.Name != "ws-one" {
		t.Fatalf("quota write clobbered other columns: %+v", t1)
	}
	putQuota(t, r, "/system/admin/tenants/1/quota", 0, "非法", http.StatusBadRequest)
	putQuota(t, r, "/system/admin/tenants/99/quota", 1024, "不存在", http.StatusNotFound)
}