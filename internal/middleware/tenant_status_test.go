package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// freezeFakeUserService only serves the synthetic-user lookup used by the
// API-key path; every other UserService method stays nil (never called).
type freezeFakeUserService struct{ interfaces.UserService }

func (f *freezeFakeUserService) GetUserByTenantID(context.Context, uint64) (*types.User, error) {
	return nil, nil
}

// freezeFakeAPIKeyService resolves any token to the seeded key.
type freezeFakeAPIKeyService struct {
	interfaces.TenantAPIKeyService
	key *types.TenantAPIKey
}

func (f *freezeFakeAPIKeyService) AuthenticateAPIKey(context.Context, string) (*types.TenantAPIKey, error) {
	return f.key, nil
}

func TestTenantFreezeExemptSurface(t *testing.T) {
	tests := []struct {
		method string
		path   string
		want   bool
	}{
		{http.MethodGet, "/api/v1/auth/me", true},
		{http.MethodPost, "/api/v1/auth/switch-tenant", true},
		{http.MethodGet, "/api/v1/tenants", true},
		{http.MethodGet, "/api/v1/tenants/all", true},
		{http.MethodGet, "/api/v1/system/admin/stats/overview", true},
		{http.MethodGet, "/api/v1/admin/overview", true},
		{http.MethodGet, "/api/v1/knowledge-bases", false},
		{http.MethodPost, "/api/v1/tenants", true},
		{http.MethodGet, "/api/v1/system/admin-foo", false},
	}
	for _, tt := range tests {
		if got := isTenantFreezeExemptAPI(tt.path, tt.method); got != tt.want {
			t.Errorf("isTenantFreezeExemptAPI(%s %s) = %v, want %v", tt.method, tt.path, got, tt.want)
		}
	}
}

func newFreezeTestContext(path string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, path, nil)
	return c, w
}

func TestJWTSuspendedTenantRejected(t *testing.T) {
	c, w := newFreezeTestContext("/api/v1/knowledge-bases")
	tenants := &fakeTenantService{tenant: &types.Tenant{ID: 1, Status: types.TenantStatusSuspended}}
	members := newFakeMemberService()
	members.seedActive("u1", 1, types.TenantRoleOwner)

	ok := authenticateJWTUser(c, tenants, members, &config.Config{}, &types.User{ID: "u1", TenantID: 1}, 1)
	if ok || w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 abort, got ok=%v code=%d body=%s", ok, w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "tenant_suspended") {
		t.Fatalf("missing tenant_suspended code: %s", w.Body.String())
	}
}

func TestJWTSuspendedTenantExemptAndActiveUnchanged(t *testing.T) {
	members := newFakeMemberService()
	members.seedActive("u1", 1, types.TenantRoleOwner)
	user := &types.User{ID: "u1", TenantID: 1}

	// Exempt surfaces keep working while frozen (leave / govern).
	for _, path := range []string{"/api/v1/tenants", "/api/v1/system/admin/stats/overview", "/api/v1/auth/me"} {
		c, w := newFreezeTestContext(path)
		tenants := &fakeTenantService{tenant: &types.Tenant{ID: 1, Status: types.TenantStatusSuspended}}
		if ok := authenticateJWTUser(c, tenants, members, &config.Config{}, user, 1); !ok {
			t.Fatalf("exempt %s must pass while frozen, code=%d body=%s", path, w.Code, w.Body.String())
		}
	}

	// Active tenant behavior unchanged on business routes.
	c, w := newFreezeTestContext("/api/v1/knowledge-bases")
	tenants := &fakeTenantService{tenant: &types.Tenant{ID: 1, Status: types.TenantStatusActive}}
	if ok := authenticateJWTUser(c, tenants, members, &config.Config{}, user, 1); !ok {
		t.Fatalf("active tenant must pass, code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAPIKeySuspendedTenantRejected(t *testing.T) {
	c, w := newFreezeTestContext("/api/v1/knowledge-bases")
	tenants := &fakeTenantService{tenant: &types.Tenant{ID: 1, Status: types.TenantStatusSuspended}}
	tid := uint64(1)
	key := &types.TenantAPIKey{TenantID: &tid, FullAccess: true}

	ok := authenticateAPIKeyRequest(c, tenants, &freezeFakeUserService{}, &freezeFakeAPIKeyService{key: key}, "k")
	if ok || w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 abort, got ok=%v code=%d body=%s", ok, w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "tenant_suspended") {
		t.Fatalf("missing tenant_suspended code: %s", w.Body.String())
	}
}

func TestEmbedSuspendedTenantRejected(t *testing.T) {
	const channelID = "ch-1"
	svc := &fakeEmbedChannelService{
		channels: map[string]*types.EmbedChannel{
			channelID: {
				ID: channelID, TenantID: 11, Enabled: true,
				PublishToken:   "em_t",
				AllowedOrigins: []byte(`["https://app.example.com"]`),
			},
		},
	}
	tenants := &fakeTenantService{tenant: &types.Tenant{ID: 11, Status: types.TenantStatusSuspended}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/embed/:channel_id/config", EmbedAuth(svc, tenants, nil), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/embed/"+channelID+"/config", nil)
	req.Header.Set("Authorization", "Embed em_t")
	req.Header.Set("Origin", "https://app.example.com")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "tenant_suspended") {
		t.Fatalf("expected 403 tenant_suspended, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestMCPSuspendedTenantRejected(t *testing.T) {
	svc := &fakeMCPEndpointService{
		ep:    &types.MCPEndpoint{ID: "ep-1", TenantID: 42, Enabled: true},
		token: "mcp_s",
	}
	tenants := &fakeTenantService{tenant: &types.Tenant{ID: 42, Status: types.TenantStatusSuspended}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/mcp/:endpoint_id", MCPEndpointAuth(svc, tenants), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "/mcp/ep-1", nil)
	req.Header.Set("Authorization", "Bearer mcp_s")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "tenant_suspended") {
		t.Fatalf("expected 403 tenant_suspended, got %d body=%s", w.Code, w.Body.String())
	}
}