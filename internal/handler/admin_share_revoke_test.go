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

func setupShareRevokeRouter(t *testing.T, systemAdmin bool) (*gin.Engine, *gorm.DB) {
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
		&types.Tenant{}, &types.Organization{}, &types.KnowledgeBase{},
		&types.KnowledgeBaseShare{}, &types.CustomAgent{}, &types.AgentShare{},
		&types.AuditLog{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "ws-one"},
		&types.Organization{ID: "org-1", Name: "协作组织"},
		&types.KnowledgeBase{ID: "kb1", Name: "KB", TenantID: 1},
		&types.KnowledgeBaseShare{ID: "sh-kb", KnowledgeBaseID: "kb1", OrganizationID: "org-1", SourceTenantID: 1, SharedByUserID: "u1"},
		&types.CustomAgent{ID: "agent-1", Name: "智能体", TenantID: 1},
		&types.AgentShare{ID: "sh-ag", AgentID: "agent-1", OrganizationID: "org-1", SourceTenantID: 1, SharedByUserID: "u1"},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}

	audit := service.NewAuditLogService(repository.NewAuditLogRepository(db))
	orgRepo := repository.NewOrganizationRepository(db)
	kbShareSvc := service.NewKBShareService(
		repository.NewKBShareRepository(db), orgRepo, repository.NewKnowledgeBaseRepository(db), nil, nil, audit,
	)
	agentShareSvc := service.NewAgentShareService(
		repository.NewAgentShareRepository(db),
		repository.NewTenantDisabledSharedAgentRepository(db),
		orgRepo,
		repository.NewCustomAgentRepository(db),
		nil, nil, repository.NewKnowledgeBaseRepository(db), audit,
	)
	h := NewAdminConsoleHandler(service.NewAdminResourceService(db, audit, kbShareSvc, agentShareSvc, nil, nil, nil))

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		ctx := context.WithValue(c.Request.Context(), types.SystemAdminContextKey, systemAdmin)
		ctx = context.WithValue(ctx, types.UserIDContextKey, "admin-1")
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
	r.DELETE("/system/admin/shares/kb/:share_id", h.RevokeAdminKBShare)
	r.DELETE("/system/admin/shares/agent/:share_id", h.RevokeAdminAgentShare)
	return r, db
}

func deleteReason(t *testing.T, r *gin.Engine, path, reason string, wantStatus int) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"reason": reason})
	req := httptest.NewRequest(http.MethodDelete, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != wantStatus {
		t.Fatalf("DELETE %s: expected %d, got %d body=%s", path, wantStatus, w.Code, w.Body.String())
	}
}

func TestForcedShareRevocationSuperAdmin(t *testing.T) {
	r, db := setupShareRevokeRouter(t, true)

	deleteReason(t, r, "/system/admin/shares/kb/sh-kb", "越权共享", http.StatusOK)
	deleteReason(t, r, "/system/admin/shares/agent/sh-ag", "越权共享", http.StatusOK)

	var n int64
	db.Model(&types.KnowledgeBaseShare{}).Where("id = ?", "sh-kb").Count(&n)
	if n != 0 {
		t.Fatalf("kb share must be removed")
	}
	db.Model(&types.AgentShare{}).Where("id = ?", "sh-ag").Count(&n)
	if n != 0 {
		t.Fatalf("agent share must be removed")
	}

	// Idempotent repeat → 404.
	deleteReason(t, r, "/system/admin/shares/kb/sh-kb", "重复", http.StatusNotFound)

	// Business + platform audit rows both present.
	var actions []string
	db.Model(&types.AuditLog{}).Order("id").Pluck("action", &actions)
	want := map[string]bool{
		"kb.share_removed": false, "share.revoked_kb": false,
		"agent.share_removed": false, "share.revoked_agent": false,
	}
	for _, a := range actions {
		if _, ok := want[a]; ok {
			want[a] = true
		}
	}
	for a, seen := range want {
		if !seen {
			t.Fatalf("missing audit action %s in %v", a, actions)
		}
	}
}

func TestForcedShareRevocationNonAdminDenied(t *testing.T) {
	r, _ := setupShareRevokeRouter(t, false)
	deleteReason(t, r, "/system/admin/shares/kb/sh-kb", "普通用户", http.StatusForbidden)
	deleteReason(t, r, "/system/admin/shares/agent/sh-ag", "普通用户", http.StatusForbidden)
}

func TestForcedShareRevocationReasonRequired(t *testing.T) {
	r, _ := setupShareRevokeRouter(t, true)
	deleteReason(t, r, "/system/admin/shares/kb/sh-kb", "", http.StatusBadRequest)
}