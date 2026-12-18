package middleware

import (
	"net/http"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// RequirePlatformPermission 平台级权限守卫。
//
// 与租户角色守卫的区别：租户角色决定“在当前空间内能做什么”，平台权限决定
// “能否进入平台管理后台的某个模块”。两者正交，互不提升：
//
//	空间 Owner ≠ 平台运营；平台运营也不因此获得任何空间内的成员管理权。
//
// 系统管理员（users.is_system_admin）无条件通过，保持既有超管语义；
// 权限判定失败返回 503（而非 403），避免把数据库故障误报成权限问题。
func RequirePlatformPermission(
	svc interfaces.PlatformRBACService, code string,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		if svc == nil {
			logger.Warnf(ctx, "[platform-rbac] permission service unavailable, path=%s", c.Request.URL.Path)
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error": "platform permission service unavailable",
			})
			c.Abort()
			return
		}

		if types.IsSystemAdminFromContext(ctx) {
			c.Next()
			return
		}

		userID, ok := types.UserIDFromContext(ctx)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
			c.Abort()
			return
		}

		granted, err := svc.HasPermission(ctx, userID, false, code)
		if err != nil {
			logger.Errorf(ctx, "[platform-rbac] permission check failed user=%s code=%s: %v",
				userID, code, err)
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error": "platform permission check failed",
			})
			c.Abort()
			return
		}
		if !granted {
			logger.Warnf(ctx, "[platform-rbac] denied user=%s code=%s path=%s",
				userID, code, c.Request.URL.Path)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Forbidden: missing platform permission " + code,
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
