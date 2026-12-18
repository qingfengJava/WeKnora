package feishuapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newTestClient 用本地假服务替换开放平台域名，避免测试依赖外网。
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := New("cli_test", "secret_test", RegionFeishu)
	client.base = server.URL
	client.httpClient = server.Client()
	return client
}

func TestTenantAccessTokenReadsTopLevelField(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/auth/v3/tenant_access_token/internal" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":                0,
			"msg":                 "ok",
			"tenant_access_token": "t-top-level",
			"expire":              7200,
		})
	})

	token, err := client.TenantAccessToken(context.Background())
	if err != nil {
		t.Fatalf("TenantAccessToken() error = %v", err)
	}
	if token != "t-top-level" {
		t.Fatalf("TenantAccessToken() = %q, want %q", token, "t-top-level")
	}
}

func TestAppAccessTokenReadsTopLevelField(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/auth/v3/app_access_token/internal" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":             0,
			"msg":              "ok",
			"app_access_token": "a-top-level",
			"expire":           7200,
		})
	})

	token, err := client.AppAccessToken(context.Background())
	if err != nil {
		t.Fatalf("AppAccessToken() error = %v", err)
	}
	if token != "a-top-level" {
		t.Fatalf("AppAccessToken() = %q, want %q", token, "a-top-level")
	}
}

func TestDoStillUnwrapsDataEnvelope(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/authen/v1/user_info" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer user-token" {
			t.Errorf("Authorization = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"msg":  "ok",
			"data": map[string]any{
				"open_id": "ou_data",
				"name":    "张三",
			},
		})
	})

	profile, err := client.UserInfo(context.Background(), "user-token")
	if err != nil {
		t.Fatalf("UserInfo() error = %v", err)
	}
	if profile.OpenID != "ou_data" || profile.Name != "张三" {
		t.Fatalf("UserInfo() = %+v", profile)
	}
}

func TestDoReturnsAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 10003,
			"msg":  "invalid app_secret",
		})
	})

	if _, err := client.TenantAccessToken(context.Background()); err == nil {
		t.Fatal("TenantAccessToken() expected error, got nil")
	}
}
