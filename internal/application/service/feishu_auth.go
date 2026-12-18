package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/feishuapi"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	secutils "github.com/Tencent/WeKnora/internal/utils"
	"github.com/google/uuid"
)

// ErrFeishuNotConfigured 表示飞书应用凭据或登录开关未就绪。登录页据此隐藏入口。
var ErrFeishuNotConfigured = errors.New("feishu sso is not configured")

// feishuRuntimeConfig 是每次登录/同步前从 system_settings 解析出的运行期配置。
// 不做进程级缓存，保证运营在控制台改完立即生效。
type feishuRuntimeConfig struct {
	AppID         string
	AppSecret     string
	Region        string
	LoginEnabled  bool
	DisplayName   string
	SyncEnabled   bool
	SyncSchedule  string
	AutoProvision bool
	AutoDisable   bool
}

// feishuAuthService 复用 userService 的租户解析与 JWT 签发，避免复制登录态逻辑；
// 两种登录方式产出的 token 结构必须一致，否则中间件行为会分叉。
type feishuAuthService struct {
	users *userService
	repo  interfaces.FeishuRepository
}

// NewFeishuAuthService 在容器装配时把 interfaces.UserService 收窄成具体实现。
// 只有本包能拿到 userService 的未导出方法（generateTokensForTenant 等）。
func NewFeishuAuthService(
	users interfaces.UserService, repo interfaces.FeishuRepository,
) interfaces.FeishuAuthService {
	concrete, ok := users.(*userService)
	if !ok {
		panic("feishu auth service requires the concrete userService implementation")
	}
	return &feishuAuthService{users: concrete, repo: repo}
}

// loadFeishuConfig 读取飞书相关 system_settings。读取失败时按“未配置”处理，
// 让登录页隐藏入口而不是把 500 抛给用户。
func (s *feishuAuthService) loadFeishuConfig(ctx context.Context) *feishuRuntimeConfig {
	return loadFeishuRuntimeConfig(ctx, s.users.systemSettingSvc)
}

// loadFeishuRuntimeConfig 是登录与同步共用的配置解析入口，避免两处默认值漂移。
func loadFeishuRuntimeConfig(
	ctx context.Context, settings interfaces.SystemSettingService,
) *feishuRuntimeConfig {
	if settings == nil {
		return &feishuRuntimeConfig{Region: feishuapi.RegionFeishu, DisplayName: "飞书"}
	}

	cfg := &feishuRuntimeConfig{
		AppID:         strings.TrimSpace(settings.GetString(ctx, "feishu.app_id", "FEISHU_APP_ID", "")),
		AppSecret:     strings.TrimSpace(settings.GetString(ctx, "feishu.app_secret", "FEISHU_APP_SECRET", "")),
		Region:        strings.TrimSpace(settings.GetString(ctx, "feishu.region", "FEISHU_REGION", feishuapi.RegionFeishu)),
		LoginEnabled:  settings.GetBool(ctx, "feishu.login_enabled", "FEISHU_LOGIN_ENABLED", false),
		DisplayName:   strings.TrimSpace(settings.GetString(ctx, "feishu.provider_display_name", "FEISHU_PROVIDER_DISPLAY_NAME", "飞书")),
		SyncEnabled:   settings.GetBool(ctx, "feishu.sync_enabled", "FEISHU_SYNC_ENABLED", true),
		SyncSchedule:  strings.TrimSpace(settings.GetString(ctx, "feishu.sync_schedule", "FEISHU_SYNC_SCHEDULE", "0 0 3 * * *")),
		AutoProvision: settings.GetBool(ctx, "feishu.sync_auto_provision", "FEISHU_SYNC_AUTO_PROVISION", true),
		AutoDisable:   settings.GetBool(ctx, "feishu.sync_auto_disable", "FEISHU_SYNC_AUTO_DISABLE", true),
	}
	if cfg.Region == "" {
		cfg.Region = feishuapi.RegionFeishu
	}
	if cfg.DisplayName == "" {
		cfg.DisplayName = "飞书"
	}
	if !cfg.SyncEnabled && cfg.SyncSchedule == "" {
		cfg.SyncSchedule = "0 0 3 * * *"
	}
	return cfg
}

// configured 判断凭据是否齐全；登录开关与凭据是“与”的关系。
func (c *feishuRuntimeConfig) configured() bool {
	return c.AppID != "" && c.AppSecret != ""
}

// Config 返回登录页需要的开关信息（不含任何密钥）。
func (s *feishuAuthService) Config(ctx context.Context) (*types.FeishuConfigResponse, error) {
	cfg := s.loadFeishuConfig(ctx)
	return &types.FeishuConfigResponse{
		Success:             true,
		Enabled:             cfg.LoginEnabled && cfg.configured(),
		ProviderDisplayName: cfg.DisplayName,
		Region:              cfg.Region,
		SyncEnabled:         cfg.SyncEnabled,
		AutoProvision:       cfg.AutoProvision,
	}, nil
}

// AuthorizationURL 生成飞书授权地址。state 复用 OIDC 的签名载荷，回调侧
// 用同一个校验函数即可，避免再维护一套 state 格式。
func (s *feishuAuthService) AuthorizationURL(
	ctx context.Context, redirectURI string,
) (*types.OIDCAuthURLResponse, error) {
	cfg := s.loadFeishuConfig(ctx)
	if !cfg.configured() || !cfg.LoginEnabled {
		return nil, ErrFeishuNotConfigured
	}
	if strings.TrimSpace(redirectURI) == "" {
		return nil, errors.New("redirect_uri is required")
	}

	nonce, err := generateRandomString(24)
	if err != nil {
		return nil, fmt.Errorf("failed to generate state nonce: %w", err)
	}
	state, err := secutils.SignOIDCState(&secutils.OIDCStatePayload{
		Nonce:       nonce,
		RedirectURI: strings.TrimSpace(redirectURI),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to encode feishu state: %w", err)
	}

	query := url.Values{}
	query.Set("app_id", cfg.AppID)
	query.Set("redirect_uri", redirectURI)
	query.Set("state", state)

	authURL := feishuBaseURL(cfg.Region) + "/open-apis/authen/v1/index?" + query.Encode()

	return &types.OIDCAuthURLResponse{
		Success:             true,
		ProviderDisplayName: cfg.DisplayName,
		AuthorizationURL:    authURL,
		State:               state,
		Nonce:               nonce,
	}, nil
}

// feishuBaseURL 与 feishuapi.baseURL 保持一致；授权页需要同域，故在此重复一次。
func feishuBaseURL(region string) string {
	if strings.EqualFold(region, feishuapi.RegionLark) {
		return "https://open.larksuite.com"
	}
	return "https://open.feishu.cn"
}

// Login 完成授权码换身份 → 找本地账号（或按配置建号）→ 签发本地 JWT。
// 返回 Success=false 表示业务上拒绝（未开通、已停用），而非系统错误。
func (s *feishuAuthService) Login(
	ctx context.Context, code, redirectURI string,
) (*types.OIDCCallbackResponse, error) {
	cfg := s.loadFeishuConfig(ctx)
	if !cfg.configured() || !cfg.LoginEnabled {
		return nil, ErrFeishuNotConfigured
	}
	if strings.TrimSpace(code) == "" {
		return nil, errors.New("code is required")
	}

	client := feishuapi.New(cfg.AppID, cfg.AppSecret, cfg.Region)
	token, err := client.ExchangeCode(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange feishu code: %w", err)
	}

	profile, err := client.UserInfo(ctx, token.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to load feishu profile: %w", err)
	}
	if profile.OpenID == "" {
		profile.OpenID = token.OpenID
	}
	if profile.UnionID == "" {
		profile.UnionID = token.UnionID
	}
	// user_info 在部分授权范围下不返回工号；补一次通讯录查询，失败不阻断登录。
	if profile.EmployeeNo == "" {
		if employeeNo, lookupErr := client.FetchEmployeeNo(ctx, profile.OpenID); lookupErr == nil {
			profile.EmployeeNo = employeeNo
		} else {
			logger.Warnf(ctx, "[feishu] employee_no lookup failed for open_id=%s: %v",
				secutils.SanitizeForLog(profile.OpenID), lookupErr)
		}
	}
	if profile.Email == "" {
		profile.Email = profile.EnterpriseMail
	}

	user, err := s.resolveLocalUser(ctx, cfg, profile)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return &types.OIDCCallbackResponse{
			Success: false,
			Message: "当前飞书账号尚未开通，请联系管理员在管理后台完成通讯录同步",
		}, nil
	}
	if !user.IsActive {
		return &types.OIDCCallbackResponse{Success: false, Message: "账号已停用，请联系管理员"}, nil
	}

	s.persistIdentity(ctx, user, profile)

	resolvedTenantID := s.users.resolveLoginTenantID(ctx, user)
	accessToken, refreshToken, err := s.users.generateTokensForTenant(ctx, user, resolvedTenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate local tokens: %w", err)
	}

	var tenant *types.Tenant
	if resolvedTenantID > 0 {
		if t, terr := s.users.tenantService.GetTenantByID(ctx, resolvedTenantID); terr == nil {
			tenant = t
		} else {
			logger.Warnf(ctx, "[feishu] failed to load tenant %d for user %s: %v",
				resolvedTenantID, user.ID, terr)
		}
	}
	memberships := s.users.buildMembershipsForUser(ctx, user, tenant)

	return &types.OIDCCallbackResponse{
		Success:      true,
		Message:      "登录成功",
		User:         user,
		Tenant:       tenant,
		Memberships:  memberships,
		Token:        accessToken,
		RefreshToken: refreshToken,
	}, nil
}

// resolveLocalUser 按优先级匹配本地账号：
// open_id → union_id → 工号 → 邮箱 → （可选）自动建号。
func (s *feishuAuthService) resolveLocalUser(
	ctx context.Context, cfg *feishuRuntimeConfig, profile *feishuapi.UserProfile,
) (*types.User, error) {
	provider := types.IdentityProviderFeishu

	candidates := make([]string, 0, 4)
	if profile.OpenID != "" {
		if identity, err := s.repo.GetIdentity(ctx, provider, profile.OpenID); err != nil {
			return nil, err
		} else if identity != nil {
			candidates = append(candidates, identity.UserID)
		}
	}
	if len(candidates) == 0 && profile.UnionID != "" {
		if identity, err := s.repo.GetIdentityByUnionID(ctx, provider, profile.UnionID); err != nil {
			return nil, err
		} else if identity != nil {
			candidates = append(candidates, identity.UserID)
		}
	}
	if len(candidates) == 0 && profile.EmployeeNo != "" {
		if identity, err := s.repo.GetIdentityByEmployeeNo(ctx, provider, profile.EmployeeNo); err != nil {
			return nil, err
		} else if identity != nil {
			candidates = append(candidates, identity.UserID)
		}
	}

	for _, userID := range candidates {
		user, err := s.users.userRepo.GetUserByID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if user != nil {
			return user, nil
		}
	}

	if email := strings.TrimSpace(profile.Email); email != "" {
		user, err := s.users.userRepo.GetUserByEmail(ctx, email)
		if err != nil && !isUserLookupNotFound(err) {
			return nil, err
		}
		if user != nil {
			return user, nil
		}
	}

	if !cfg.AutoProvision {
		return nil, nil
	}
	return s.provisionFeishuUser(ctx, profile)
}

// provisionFeishuUser 用飞书资料建号（含个人空间），并标记为仅 SSO 登录。
func (s *feishuAuthService) provisionFeishuUser(
	ctx context.Context, profile *feishuapi.UserProfile,
) (*types.User, error) {
	email := strings.TrimSpace(profile.Email)
	if email == "" {
		return nil, errors.New("飞书未返回邮箱，无法自动建号，请先在通讯录中补充邮箱")
	}

	preferred := strings.TrimSpace(profile.EmployeeNo)
	if preferred == "" {
		preferred = strings.TrimSpace(profile.Name)
	}
	username := s.users.generateOIDCUsername(ctx, &types.OIDCUserInfo{
		Username: preferred,
		Email:    email,
	})

	randomPassword, err := generateRandomString(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate password for feishu user: %w", err)
	}

	user, err := s.users.Register(ctx, &types.RegisterRequest{
		Username:           username,
		Email:              email,
		Password:           randomPassword,
		TenantProvisioning: types.TenantProvisioningCreatePersonal,
	})
	if err != nil {
		// 同步任务与登录可能并发建号：邮箱已存在时回查并继续登录。
		if errors.Is(err, ErrUserEmailExists) {
			existing, lookupErr := s.users.userRepo.GetUserByEmail(ctx, email)
			if lookupErr == nil && existing != nil {
				return existing, nil
			}
		}
		return nil, fmt.Errorf("failed to provision feishu user: %w", err)
	}

	ssoOnly := true
	user.Preferences.OidcOnlyLogin = &ssoOnly
	user.UpdatedAt = time.Now()
	if err := s.users.userRepo.UpdateUser(ctx, user); err != nil {
		logger.Warnf(ctx, "[feishu] failed to mark sso-only preference for user %s: %v", user.ID, err)
	}
	return user, nil
}

// persistIdentity 写入/刷新身份映射，并回填通讯录镜像的 local_user_id。
// 均为 best-effort：身份写失败不应让已经成立的登录失败。
func (s *feishuAuthService) persistIdentity(
	ctx context.Context, user *types.User, profile *feishuapi.UserProfile,
) {
	now := time.Now()
	deptIDs := types.StringArray(profile.DepartmentIDs)
	if deptIDs == nil {
		deptIDs = types.StringArray{}
	}
	identity := &types.UserIdentity{
		ID:            uuid.New().String(),
		UserID:        user.ID,
		Provider:      types.IdentityProviderFeishu,
		ExternalID:    profile.OpenID,
		UnionID:       profile.UnionID,
		EmployeeNo:    profile.EmployeeNo,
		Email:         profile.Email,
		Mobile:        profile.Mobile,
		DisplayName:   profile.Name,
		DepartmentIDs: deptIDs,
		Raw: types.JSONMap{
			"user_id":     profile.UserID,
			"tenant_key":  profile.TenantKey,
			"login_email": profile.Email,
		},
		LastLoginAt: &now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.UpsertIdentity(ctx, identity); err != nil {
		logger.Warnf(ctx, "[feishu] failed to persist identity for user %s: %v", user.ID, err)
	}
	if err := s.repo.BindEmployeeLocalUser(ctx, profile.OpenID, user.ID); err != nil {
		logger.Warnf(ctx, "[feishu] failed to bind employee %s to user %s: %v",
			secutils.SanitizeForLog(profile.OpenID), user.ID, err)
	}
}
