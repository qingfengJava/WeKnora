package handler

import (
	"net/http"
	"strings"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// FeishuAuthHandler 暴露飞书授权登录的三个公开端点：
//
//	GET /auth/feishu/config   前端据此决定是否展示飞书登录按钮
//	GET /auth/feishu/url      生成带签名 state 的授权地址
//	GET /auth/feishu/callback 接收授权码，成功后 302 回前端 hash
//
// 回调成功时复用 OIDC 的 `#oidc_result=<base64url>` 载体，前端 App.vue 无需
// 为飞书单独写一条消费分支。
type FeishuAuthHandler struct {
	configInfo *config.Config
	authSvc    interfaces.FeishuAuthService
}

// NewFeishuAuthHandler wires the handler (dig).
func NewFeishuAuthHandler(
	configInfo *config.Config, authSvc interfaces.FeishuAuthService,
) *FeishuAuthHandler {
	return &FeishuAuthHandler{configInfo: configInfo, authSvc: authSvc}
}

// GetConfig returns whether the Feishu login entry should be rendered.
func (h *FeishuAuthHandler) GetConfig(c *gin.Context) {
	ctx := c.Request.Context()
	resp, err := h.authSvc.Config(ctx)
	if err != nil {
		logger.Errorf(ctx, "Failed to load feishu config: %v", err)
		c.JSON(http.StatusOK, gin.H{"success": true, "enabled": false})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// AuthorizationURL returns the Feishu authorize URL and binds the state nonce
// to this browser via the same HttpOnly cookie used by the OIDC flow.
func (h *FeishuAuthHandler) AuthorizationURL(c *gin.Context) {
	ctx := c.Request.Context()
	redirectURI := strings.TrimSpace(c.Query("redirect_uri"))
	if redirectURI == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "redirect_uri is required"})
		return
	}

	resp, err := h.authSvc.AuthorizationURL(ctx, redirectURI)
	if err != nil {
		logger.Errorf(ctx, "Failed to build feishu authorization URL: %v", err)
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"message": "飞书登录未启用或应用凭据未配置",
		})
		return
	}

	setOIDCNonceCookie(c, resp.Nonce)
	c.JSON(http.StatusOK, resp)
}

// Callback completes the authorization-code exchange and redirects back to the
// SPA. Error/result payloads intentionally mirror the OIDC callback so the
// frontend has exactly one hash-consumer.
func (h *FeishuAuthHandler) Callback(c *gin.Context) {
	ctx := c.Request.Context()

	frontendBase := frontendBaseURLFor(h.configInfo)
	if frontendBase == "" {
		scheme := "http"
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		frontendBase = scheme + "://" + c.Request.Host
	}
	frontendRedirectURI := frontendBase + "/"

	if providerError := strings.TrimSpace(c.Query("error")); providerError != "" {
		redirectURL := frontendRedirectURI + "#oidc_error=" + urlQueryEscape(providerError)
		if description := strings.TrimSpace(c.Query("error_description")); description != "" {
			redirectURL += "&oidc_error_description=" + urlQueryEscape(description)
		}
		c.Redirect(http.StatusFound, redirectURL)
		return
	}

	state := strings.TrimSpace(c.Query("state"))
	decodedState, err := decodeOIDCState(state, c.Request)
	if err != nil {
		logger.Errorf(ctx, "Failed to decode feishu state: %v", err)
		c.Redirect(http.StatusFound, frontendRedirectURI+"#oidc_error="+urlQueryEscape("invalid_state"))
		return
	}
	// 一次性使用：校验完立即清掉绑定 cookie。
	c.SetCookie(oidcNonceCookieName, "", -1, "/", "", false, true)

	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		c.Redirect(http.StatusFound, frontendRedirectURI+"#oidc_error="+urlQueryEscape("missing_code"))
		return
	}

	resp, err := h.authSvc.Login(ctx, code, decodedState.RedirectURI)
	if err != nil {
		logger.Errorf(ctx, "Failed to complete feishu login: %v", err)
		c.Redirect(http.StatusFound,
			frontendRedirectURI+"#oidc_error="+urlQueryEscape("login_failed")+
				"&oidc_error_description="+urlQueryEscape(err.Error()))
		return
	}
	if !resp.Success {
		c.Redirect(http.StatusFound,
			frontendRedirectURI+"#oidc_error="+urlQueryEscape("login_failed")+
				"&oidc_error_description="+urlQueryEscape(resp.Message))
		return
	}

	payload, err := encodeOIDCCallbackPayload(resp)
	if err != nil {
		logger.Errorf(ctx, "Failed to encode feishu callback payload: %v", err)
		c.Redirect(http.StatusFound,
			frontendRedirectURI+"#oidc_error="+urlQueryEscape("payload_encode_failed"))
		return
	}
	c.Redirect(http.StatusFound, frontendRedirectURI+"#oidc_result="+urlQueryEscape(payload))
}
