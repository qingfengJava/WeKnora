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
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// spaceFakeTenantService only serves CreateTenant; the rest stays nil.
type spaceFakeTenantService struct {
	interfaces.TenantService
	db *gorm.DB
}

func (f *spaceFakeTenantService) CreateTenant(ctx context.Context, t *types.Tenant) (*types.Tenant, error) {
	if t.Category == "" {
		t.Category = types.TenantCategoryPersonal
	}
	t.Status = types.TenantStatusActive
	if err := f.db.Create(t).Error; err != nil {
		return nil, err
	}
	return t, nil
}

// spaceFakeMemberService only serves EnsureOwner.
type spaceFakeMemberService struct {
	interfaces.TenantMemberService
	db *gorm.DB
}

func (f *spaceFakeMemberService) EnsureOwner(ctx context.Context, userID string, tenantID uint64) (*types.TenantMember, error) {
	m := &types.TenantMember{
		UserID: userID, TenantID: tenantID, Role: types.TenantRoleOwner,
		Status: types.TenantMemberStatusActive,
	}
	if err := f.db.Create(m).Error; err != nil {
		return nil, err
	}
	return m, nil
}

func setupSpaceRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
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

	if err := db.AutoMigrate(&types.Tenant{}, &types.TenantMember{}, &types.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []interface{}{
		&types.Tenant{ID: 1, Name: "personal-ws", Category: types.TenantCategoryPersonal},
		&types.Tenant{ID: 2, Name: "ent-ws", Category: types.TenantCategoryEnterprise},
		&types.TenantMember{UserID: "old-admin", TenantID: 2, Role: types.TenantRoleAdmin, Status: types.TenantMemberStatusActive},
		&types.TenantMember{UserID: "tech-1", TenantID: 2, Role: types.TenantRoleContributor, Status: types.TenantMemberStatusActive},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}

	audit := service.NewAuditLogService(repository.NewAuditLogRepository(db))
	h := NewAdminConsoleHandler(service.NewAdminResourceService(
		db, audit, nil, nil,
		&spaceFakeTenantService{db: db}, &spaceFakeMemberService{db: db}, nil,
	))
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
	r.POST("/system/admin/tenants/enterprise", h.CreateAdminEnterpriseSpace)
	r.PUT("/system/admin/tenants/:id/maintainers", h.SetAdminTenantMaintainers)
	r.PUT("/system/admin/tenants/:id/category", h.SetAdminTenantCategory)
	return r, db
}

func spaceJSON(t *testing.T, r *gin.Engine, method, path string, body interface{}, want int) map[string]interface{} {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s: expected %d, got %d body=%s", method, path, want, w.Code, w.Body.String())
	}
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func TestEnterpriseSpaceLifecycle(t *testing.T) {
	r, db := setupSpaceRouter(t)

	out := spaceJSON(t, r, http.MethodPost, "/system/admin/tenants/enterprise",
		map[string]string{"name": "企业公共空间", "reason": "技术部统一维护"}, http.StatusOK)
	if out["category"] != types.TenantCategoryEnterprise {
		t.Fatalf("expected enterprise category: %v", out)
	}
	newID := uint64(out["id"].(float64))
	var owner types.TenantMember
	if err := db.Where("tenant_id = ? AND user_id = ?", newID, "admin-1").First(&owner).Error; err != nil {
		t.Fatalf("actor must become owner: %v", err)
	}

	// Maintainers: promote contributor, drop old admin, first becomes owner.
	spaceJSON(t, r, http.MethodPut, "/system/admin/tenants/2/maintainers",
		map[string]interface{}{"user_ids": []string{"tech-1", "tech-2"}, "reason": "指派维护者"}, http.StatusOK)
	var members []types.TenantMember
	db.Where("tenant_id = ?", 2).Order("user_id").Find(&members)
	if len(members) != 2 {
		t.Fatalf("expected 2 maintainers, got %d: %+v", len(members), members)
	}
	byUser := map[string]types.TenantRole{}
	for _, m := range members {
		byUser[m.UserID] = m.Role
	}
	if byUser["tech-1"] != types.TenantRoleOwner || byUser["tech-2"] != types.TenantRoleAdmin {
		t.Fatalf("unexpected roster: %v", byUser)
	}

	// Personal spaces reject maintainer assignment.
	spaceJSON(t, r, http.MethodPut, "/system/admin/tenants/1/maintainers",
		map[string]interface{}{"user_ids": []string{"tech-1"}, "reason": "非法"}, http.StatusBadRequest)

	// Category correction is column-level + audited.
	spaceJSON(t, r, http.MethodPut, "/system/admin/tenants/1/category",
		map[string]string{"category": types.TenantCategoryShared, "reason": "回填纠正"}, http.StatusOK)
	var t1 types.Tenant
	db.First(&t1, 1)
	if t1.Category != types.TenantCategoryShared || t1.Name != "personal-ws" {
		t.Fatalf("category correction clobbered row: %+v", t1)
	}
	spaceJSON(t, r, http.MethodPut, "/system/admin/tenants/1/category",
		map[string]string{"category": "bogus", "reason": "非法"}, http.StatusBadRequest)

	var n int64
	db.Model(&types.AuditLog{}).Where("action IN ?", []types.AuditAction{
		types.AuditActionSpaceEnterpriseCreated, types.AuditActionSpaceMaintainerAssigned, types.AuditActionSpaceCategoryChanged,
	}).Count(&n)
	if n != 3 {
		t.Fatalf("expected 3 space audit rows, got %d", n)
	}
}