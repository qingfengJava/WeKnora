package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

type fakeAdminTenantService struct {
	interfaces.TenantService
	tenant *types.Tenant
}

func (f *fakeAdminTenantService) GetTenantByID(_ context.Context, _ uint64) (*types.Tenant, error) {
	return f.tenant, nil
}

type fakePlatformRBAC struct {
	interfaces.PlatformRBACService
	grants map[string]bool
}

func (f *fakePlatformRBAC) HasPermission(
	_ context.Context, _ string, _ bool, code string,
) (bool, error) {
	return f.grants[code], nil
}

func TestAdminTenantScopeAllows(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		want   bool
	}{
		{"agent read", http.MethodGet, "/api/v1/agents/builtin-quick-answer", true},
		{"agent update", http.MethodPut, "/api/v1/agents/builtin-quick-answer", true},
		{"agent patch", http.MethodPatch, "/api/v1/agents/agent-1", true},
		{"agent create blocked", http.MethodPost, "/api/v1/agents", false},
		{"agent delete blocked", http.MethodDelete, "/api/v1/agents/agent-1", false},
		{"agent share create", http.MethodPost, "/api/v1/agents/agent-1/shares", true},
		{"agent share update", http.MethodPut, "/api/v1/agents/agent-1/shares/share-1", true},
		{"agent share delete", http.MethodDelete, "/api/v1/agents/agent-1/shares/share-1", true},
		{"models read", http.MethodGet, "/api/v1/models", true},
		{"knowledge bases read", http.MethodGet, "/api/v1/knowledge-bases", true},
		{"knowledge base write blocked", http.MethodDelete, "/api/v1/knowledge-bases/kb-1", false},
		{"shared agents read", http.MethodGet, "/api/v1/shared-agents", true},
		{"organization read", http.MethodGet, "/api/v1/organizations/org-1/shared-agents", true},
		{"mcp read", http.MethodGet, "/api/v1/mcp-services", true},
		{"skill catalog install", http.MethodPost, "/api/v1/skills/catalog/skill-1/install", true},
		{"skill upload blocked", http.MethodPost, "/api/v1/skills/catalog", false},
		{"sandbox config read", http.MethodGet, "/api/v1/sandbox-configs", true},
		{"sandbox skill install", http.MethodPost, "/api/v1/sandbox-configs/cfg-1/skills", true},
		{"tenant kv read", http.MethodGet, "/api/v1/tenants/kv/prompt-templates", true},
		{"tenant kv write blocked", http.MethodPut, "/api/v1/tenants/kv/prompt-templates", false},
		{"tenant config locks read blocked", http.MethodGet, "/api/v1/tenant/config-locks", false},
		{"system capabilities read", http.MethodGet, "/api/v1/system/capabilities", true},
		{"parser engines read", http.MethodGet, "/api/v1/system/parser-engines", true},
		{"admin api blocked", http.MethodGet, "/api/v1/admin/agents/agent-1", false},
		{"system admin api blocked", http.MethodPost, "/api/v1/system/admin/agents/agent-1/dept-share", false},
		{"unrelated workspace resource blocked", http.MethodGet, "/api/v1/knowledge-content/kb-1", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := adminTenantScopeAllows(tc.method, tc.path); got != tc.want {
				t.Fatalf("adminTenantScopeAllows(%s %s) = %v, want %v", tc.method, tc.path, got, tc.want)
			}
		})
	}
}

func TestAdminTenantScopeMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	targetTenant := &types.Tenant{ID: 7, Name: "target", Status: types.TenantStatusActive}

	run := func(t *testing.T, method, path string, grants map[string]bool, authSource string) (int, context.Context) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set(AdminTenantHeader, "7")
		ctx := context.WithValue(req.Context(), types.UserIDContextKey, "platform-admin-1")
		ctx = types.WithPrincipalAuthSource(ctx, authSource)
		req = req.WithContext(ctx)
		c.Request = req

		mw := AdminTenantScope(
			&fakeAdminTenantService{tenant: targetTenant},
			&fakePlatformRBAC{grants: grants},
		)
		called := false
		mw(c)
		if !c.IsAborted() && !c.Writer.Written() {
			called = true
			c.Next()
		}
		if called {
			return http.StatusOK, c.Request.Context()
		}
		return w.Code, c.Request.Context()
	}

	t.Run("write override rewrites tenant, role and audit marker", func(t *testing.T) {
		status, ctx := run(t, http.MethodPut, "/api/v1/agents/agent-1", map[string]bool{
			platformAdminWritePermission: true,
		}, types.AuthSourceWeb)
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
		if got, ok := types.TenantIDFromContext(ctx); !ok || got != 7 {
			t.Fatalf("tenant = %d (ok=%v), want 7", got, ok)
		}
		if got := types.TenantRoleFromContext(ctx); got != types.TenantRoleAdmin {
			t.Fatalf("role = %q, want %q", got, types.TenantRoleAdmin)
		}
		if !types.IsAdminTenantOverrideFromContext(ctx) {
			t.Fatal("expected admin override marker in context")
		}
		if caller := types.CallerFromContext(ctx); caller.TenantID != 7 {
			t.Fatalf("caller = %+v, want tenant 7", caller)
		}
	})

	t.Run("read-only permission cannot write agent", func(t *testing.T) {
		status, _ := run(t, http.MethodPut, "/api/v1/agents/agent-1", map[string]bool{
			platformAdminReadPermission: true,
		}, types.AuthSourceWeb)
		if status != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", status)
		}
	})

	t.Run("read permission allows dependency reads", func(t *testing.T) {
		status, _ := run(t, http.MethodGet, "/api/v1/models", map[string]bool{
			platformAdminReadPermission: true,
		}, types.AuthSourceWeb)
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
	})

	t.Run("non-web sessions are rejected", func(t *testing.T) {
		status, _ := run(t, http.MethodGet, "/api/v1/models", map[string]bool{
			platformAdminReadPermission: true,
		}, types.AuthSourceAPIPlatformKey)
		if status != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", status)
		}
	})

	t.Run("non-whitelisted path is rejected", func(t *testing.T) {
		status, _ := run(t, http.MethodPost, "/api/v1/agents", map[string]bool{
			platformAdminWritePermission: true,
		}, types.AuthSourceWeb)
		if status != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", status)
		}
	})
}
