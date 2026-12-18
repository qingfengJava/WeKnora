package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// maskedSecretValue 是 app_secret 的读回占位符。控制台从不回显明文；
// 前端提交该值表示“未修改”，空串同样视为不修改。
const maskedSecretValue = "********"

// PlatformAdminHandler 承载平台管理后台的写操作与飞书接入配置。
// 所有路由都由 middleware.RequirePlatformPermission 按权限点守卫，
// handler 内部不再做权限判断（单一口径，避免两套规则打架）。
type PlatformAdminHandler struct {
	rbacSvc   interfaces.PlatformRBACService
	feishuSvc interfaces.FeishuOrgSyncService
	settings  interfaces.SystemSettingService
	userSvc   interfaces.UserService
}

// NewPlatformAdminHandler wires the handler (dig).
func NewPlatformAdminHandler(
	rbacSvc interfaces.PlatformRBACService,
	feishuSvc interfaces.FeishuOrgSyncService,
	settings interfaces.SystemSettingService,
	userSvc interfaces.UserService,
) *PlatformAdminHandler {
	return &PlatformAdminHandler{
		rbacSvc:   rbacSvc,
		feishuSvc: feishuSvc,
		settings:  settings,
		userSvc:   userSvc,
	}
}

// GetAccess returns the caller's platform roles and permission codes.
// The frontend uses it to filter the console navigation; it is intentionally
// reachable by any authenticated user and returns an empty access object for
// callers without platform roles.
func (h *PlatformAdminHandler) GetAccess(c *gin.Context) {
	ctx := c.Request.Context()
	user, err := h.userSvc.GetCurrentUser(ctx)
	if err != nil || user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "Unauthorized"})
		return
	}
	access, err := h.rbacSvc.GetAccess(ctx, user)
	if err != nil {
		logger.Errorf(ctx, "Failed to resolve platform access for user %s: %v", user.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加载平台权限失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": access})
}

// ListPermissions returns all permission points.
func (h *PlatformAdminHandler) ListPermissions(c *gin.Context) {
	ctx := c.Request.Context()
	permissions, err := h.rbacSvc.ListPermissions(ctx)
	if err != nil {
		logger.Errorf(ctx, "Failed to list platform permissions: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加载权限点失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": permissions})
}

// ListRoles returns roles with permission codes and user counts.
func (h *PlatformAdminHandler) ListRoles(c *gin.Context) {
	ctx := c.Request.Context()
	roles, err := h.rbacSvc.ListRoles(ctx)
	if err != nil {
		logger.Errorf(ctx, "Failed to list platform roles: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加载角色失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": roles})
}

// CreateRole creates a custom platform role.
func (h *PlatformAdminHandler) CreateRole(c *gin.Context) {
	ctx := c.Request.Context()
	var req types.PlatformRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数格式错误"})
		return
	}
	role, err := h.rbacSvc.CreateRole(ctx, &req)
	if err != nil {
		h.writeRoleError(c, err, "创建角色失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": role})
}

// UpdateRole rewrites a role's name/description/permissions.
func (h *PlatformAdminHandler) UpdateRole(c *gin.Context) {
	ctx := c.Request.Context()
	code := strings.TrimSpace(c.Param("code"))
	var req types.PlatformRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数格式错误"})
		return
	}
	role, err := h.rbacSvc.UpdateRole(ctx, code, &req)
	if err != nil {
		h.writeRoleError(c, err, "更新角色失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": role})
}

// DeleteRole deletes a custom role that has no assignees.
func (h *PlatformAdminHandler) DeleteRole(c *gin.Context) {
	ctx := c.Request.Context()
	if err := h.rbacSvc.DeleteRole(ctx, c.Param("code")); err != nil {
		h.writeRoleError(c, err, "删除角色失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// writeRoleError maps service sentinels to HTTP status codes.
func (h *PlatformAdminHandler) writeRoleError(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, service.ErrPlatformRoleNotFound):
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "角色不存在"})
	case errors.Is(err, service.ErrPlatformRoleDuplicate):
		c.JSON(http.StatusConflict, gin.H{"success": false, "message": "角色标识已存在"})
	case errors.Is(err, service.ErrPlatformRoleBuiltin):
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "内置角色不可删除"})
	case errors.Is(err, service.ErrPlatformRoleInUse):
		c.JSON(http.StatusConflict, gin.H{"success": false, "message": err.Error()})
	case errors.Is(err, service.ErrPlatformLastSuperAdmin):
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
	case errors.Is(err, service.ErrPlatformRoleInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
	default:
		logger.Errorf(c.Request.Context(), "[platform-admin] %s: %v", fallback, err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": fallback})
	}
}

// ListUsers lists local users together with their platform roles.
func (h *PlatformAdminHandler) ListUsers(c *gin.Context) {
	ctx := c.Request.Context()
	page, pageSize := parsePageParams(c)
	keyword := strings.TrimSpace(c.Query("keyword"))

	users, total, err := h.rbacSvc.ListUsers(ctx, keyword, page, pageSize)
	if err != nil {
		logger.Errorf(ctx, "Failed to list platform users: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加载用户失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"items":     users,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		},
	})
}

// SetUserRoles replaces a user's platform role set.
func (h *PlatformAdminHandler) SetUserRoles(c *gin.Context) {
	ctx := c.Request.Context()
	var req types.PlatformUserRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数格式错误"})
		return
	}
	operatorID, _ := types.UserIDFromContext(ctx)
	if err := h.rbacSvc.SetUserRoles(ctx, req.UserID, req.RoleCodes, operatorID); err != nil {
		h.writeRoleError(c, err, "保存用户角色失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ListRoleMembers returns one page of members holding the given role.
func (h *PlatformAdminHandler) ListRoleMembers(c *gin.Context) {
	ctx := c.Request.Context()
	page, pageSize := parsePageParams(c)
	members, total, err := h.rbacSvc.ListRoleMembers(
		ctx,
		strings.TrimSpace(c.Param("code")),
		strings.TrimSpace(c.Query("keyword")),
		strings.TrimSpace(c.Query("department_id")),
		page, pageSize,
	)
	if err != nil {
		h.writeRoleError(c, err, "加载角色成员失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"items":     members,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		},
	})
}

// AddRoleMembers grants the role to the submitted local accounts in bulk.
func (h *PlatformAdminHandler) AddRoleMembers(c *gin.Context) {
	ctx := c.Request.Context()
	var req types.PlatformRoleMembersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数格式错误"})
		return
	}
	operatorID, _ := types.UserIDFromContext(ctx)
	if err := h.rbacSvc.AddRoleMembers(ctx, c.Param("code"), req.UserIDs, operatorID); err != nil {
		h.writeRoleError(c, err, "添加角色成员失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// RemoveRoleMembers revokes the role from the submitted members in bulk.
func (h *PlatformAdminHandler) RemoveRoleMembers(c *gin.Context) {
	ctx := c.Request.Context()
	var req types.PlatformRoleMembersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数格式错误"})
		return
	}
	if err := h.rbacSvc.RemoveRoleMembers(ctx, c.Param("code"), req.UserIDs); err != nil {
		h.writeRoleError(c, err, "移出角色成员失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// PlatformUserStatusRequest 是控制台启用/禁用本地账号的入参。
type PlatformUserStatusRequest struct {
	UserID   string `json:"user_id" binding:"required"`
	IsActive *bool  `json:"is_active" binding:"required"`
}

// SetUserStatus 启用或禁用本地账号；禁用会立即撤销该账号的登录会话。
func (h *PlatformAdminHandler) SetUserStatus(c *gin.Context) {
	ctx := logger.CloneContext(c.Request.Context())
	var req PlatformUserStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数格式错误"})
		return
	}
	callerID, _ := types.UserIDFromContext(ctx)
	user, err := h.userSvc.SetUserActive(ctx, strings.TrimSpace(req.UserID), callerID, *req.IsActive)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "用户不存在"})
		case errors.Is(err, service.ErrCannotDisableSelf),
			errors.Is(err, service.ErrCannotDisableLastAdmin):
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		default:
			logger.Errorf(ctx, "[platform-admin] update user status failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "更新账号状态失败"})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"user_id":   user.ID,
			"is_active": user.IsActive,
		},
	})
}

// feishuConfigView 是控制台读取的飞书配置（密钥始终为掩码）。
type feishuConfigView struct {
	AppID               string `json:"app_id"`
	AppSecret           string `json:"app_secret"`
	AppSecretConfigured bool   `json:"app_secret_configured"`
	Region              string `json:"region"`
	LoginEnabled        bool   `json:"login_enabled"`
	ProviderDisplayName string `json:"provider_display_name"`
	SyncEnabled         bool   `json:"sync_enabled"`
	SyncSchedule        string `json:"sync_schedule"`
	AutoProvision       bool   `json:"auto_provision"`
	AutoDisable         bool   `json:"auto_disable"`
}

// feishuConfigUpdate 用指针区分“未提交”与“显式置空/关闭”。
type feishuConfigUpdate struct {
	AppID               *string `json:"app_id"`
	AppSecret           *string `json:"app_secret"`
	Region              *string `json:"region"`
	LoginEnabled        *bool   `json:"login_enabled"`
	ProviderDisplayName *string `json:"provider_display_name"`
	SyncEnabled         *bool   `json:"sync_enabled"`
	SyncSchedule        *string `json:"sync_schedule"`
	AutoProvision       *bool   `json:"auto_provision"`
	AutoDisable         *bool   `json:"auto_disable"`
}

// GetFeishuConfig returns the current Feishu integration settings.
func (h *PlatformAdminHandler) GetFeishuConfig(c *gin.Context) {
	ctx := c.Request.Context()
	secret := h.settings.GetString(ctx, "feishu.app_secret", "FEISHU_APP_SECRET", "")

	view := feishuConfigView{
		AppID:               h.settings.GetString(ctx, "feishu.app_id", "FEISHU_APP_ID", ""),
		Region:              h.settings.GetString(ctx, "feishu.region", "FEISHU_REGION", "feishu"),
		LoginEnabled:        h.settings.GetBool(ctx, "feishu.login_enabled", "FEISHU_LOGIN_ENABLED", false),
		ProviderDisplayName: h.settings.GetString(ctx, "feishu.provider_display_name", "FEISHU_PROVIDER_DISPLAY_NAME", "飞书"),
		SyncEnabled:         h.settings.GetBool(ctx, "feishu.sync_enabled", "FEISHU_SYNC_ENABLED", true),
		SyncSchedule:        h.settings.GetString(ctx, "feishu.sync_schedule", "FEISHU_SYNC_SCHEDULE", "0 0 3 * * *"),
		AutoProvision:       h.settings.GetBool(ctx, "feishu.sync_auto_provision", "FEISHU_SYNC_AUTO_PROVISION", true),
		AutoDisable:         h.settings.GetBool(ctx, "feishu.sync_auto_disable", "FEISHU_SYNC_AUTO_DISABLE", true),
		AppSecretConfigured: strings.TrimSpace(secret) != "",
	}
	if view.AppSecretConfigured {
		view.AppSecret = maskedSecretValue
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// UpdateFeishuConfig persists only the fields present in the request body.
func (h *PlatformAdminHandler) UpdateFeishuConfig(c *gin.Context) {
	ctx := c.Request.Context()
	var req feishuConfigUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数格式错误"})
		return
	}

	if req.AppID != nil {
		if err := h.updateSetting(ctx, "feishu.app_id", strings.TrimSpace(*req.AppID)); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}
	if req.AppSecret != nil {
		value := strings.TrimSpace(*req.AppSecret)
		// 掩码与空串都表示“保持原密钥不变”。
		if value != "" && value != maskedSecretValue {
			if err := h.updateSetting(ctx, "feishu.app_secret", value); err != nil {
				h.writeSettingError(c, err)
				return
			}
		}
	}
	if req.Region != nil {
		if err := h.updateSetting(ctx, "feishu.region", strings.TrimSpace(*req.Region)); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}
	if req.LoginEnabled != nil {
		if err := h.updateSetting(ctx, "feishu.login_enabled", *req.LoginEnabled); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}
	if req.ProviderDisplayName != nil {
		if err := h.updateSetting(ctx, "feishu.provider_display_name", strings.TrimSpace(*req.ProviderDisplayName)); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}
	if req.SyncEnabled != nil {
		if err := h.updateSetting(ctx, "feishu.sync_enabled", *req.SyncEnabled); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}
	if req.SyncSchedule != nil {
		if err := h.updateSetting(ctx, "feishu.sync_schedule", strings.TrimSpace(*req.SyncSchedule)); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}
	if req.AutoProvision != nil {
		if err := h.updateSetting(ctx, "feishu.sync_auto_provision", *req.AutoProvision); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}
	if req.AutoDisable != nil {
		if err := h.updateSetting(ctx, "feishu.sync_auto_disable", *req.AutoDisable); err != nil {
			h.writeSettingError(c, err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

// updateSetting 统一收敛 SystemSettingService.Update 的 (row, error) 返回值，
// 调用点只关心写入是否成功。
func (h *PlatformAdminHandler) updateSetting(ctx context.Context, key string, value any) error {
	_, err := h.settings.Update(ctx, key, value)
	return err
}

func (h *PlatformAdminHandler) writeSettingError(c *gin.Context, err error) {
	logger.Errorf(c.Request.Context(), "[platform-admin] setting update failed: %v", err)
	c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
}

// GetFeishuStatus returns integration status and the latest sync run.
func (h *PlatformAdminHandler) GetFeishuStatus(c *gin.Context) {
	ctx := c.Request.Context()
	status, err := h.feishuSvc.Status(ctx)
	if err != nil {
		logger.Errorf(ctx, "Failed to load feishu sync status: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加载同步状态失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": status})
}

// ListFeishuRuns returns recent sync runs.
func (h *PlatformAdminHandler) ListFeishuRuns(c *gin.Context) {
	ctx := c.Request.Context()
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	runs, err := h.feishuSvc.ListRuns(ctx, limit)
	if err != nil {
		logger.Errorf(ctx, "Failed to list feishu sync runs: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加载同步记录失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": runs})
}

// GetFeishuOverview returns the department tree plus one page of employees.
func (h *PlatformAdminHandler) GetFeishuOverview(c *gin.Context) {
	ctx := c.Request.Context()
	page, pageSize := parsePageParams(c)
	query := &types.FeishuEmployeeQuery{
		Keyword:      strings.TrimSpace(c.Query("keyword")),
		DepartmentID: strings.TrimSpace(c.Query("department_id")),
		OnlyMissing:  c.Query("only_missing") == "true",
		Page:         page,
		PageSize:     pageSize,
	}
	overview, err := h.feishuSvc.Overview(ctx, query)
	if err != nil {
		logger.Errorf(ctx, "Failed to load feishu roster: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加载通讯录失败"})
		return
	}

	// 批量投影本地账号的平台角色；投影失败不阻断通讯录主数据。
	ids := make([]string, 0, len(overview.Employees))
	for _, employee := range overview.Employees {
		if employee.LocalUserID != "" {
			ids = append(ids, employee.LocalUserID)
		}
	}
	if len(ids) > 0 {
		rolesByUser, roleErr := h.rbacSvc.MapUserRoles(ctx, ids)
		if roleErr != nil {
			logger.Errorf(ctx, "Failed to project platform roles onto roster: %v", roleErr)
		} else {
			for _, employee := range overview.Employees {
				employee.LocalRoles = rolesByUser[employee.LocalUserID]
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": overview})
}

// TriggerFeishuSync starts a manual full sync and returns 202 immediately.
func (h *PlatformAdminHandler) TriggerFeishuSync(c *gin.Context) {
	ctx := c.Request.Context()
	operatorID, _ := types.UserIDFromContext(ctx)

	run, err := h.feishuSvc.StartAsyncSync(ctx, types.FeishuSyncTriggerManual, operatorID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrFeishuSyncRunning):
			c.JSON(http.StatusConflict, gin.H{"success": false, "message": "已有同步任务在执行，请稍后再试"})
		case errors.Is(err, service.ErrFeishuNotConfigured):
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请先配置飞书 App ID 与 App Secret"})
		default:
			logger.Errorf(ctx, "Failed to start feishu sync: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "启动同步失败"})
		}
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"success": true, "data": run})
}

// parsePageParams normalises page/page_size query params.
func parsePageParams(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	return page, pageSize
}
