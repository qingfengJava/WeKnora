package interfaces

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// PlatformRBACRepository 持久化平台级权限点、角色与授权关系。
type PlatformRBACRepository interface {
	ListPermissions(ctx context.Context) ([]*types.PlatformPermission, error)

	ListRoles(ctx context.Context) ([]*types.PlatformRole, error)
	GetRoleByCode(ctx context.Context, code string) (*types.PlatformRole, error)
	CreateRole(ctx context.Context, role *types.PlatformRole) error
	UpdateRole(ctx context.Context, role *types.PlatformRole) error
	DeleteRole(ctx context.Context, code string) error

	ListRolePermissions(ctx context.Context, roleCode string) ([]string, error)
	ReplaceRolePermissions(ctx context.Context, roleCode string, permissionCodes []string) error

	ListUserRoles(ctx context.Context, userID string) ([]string, error)
	ReplaceUserRoles(ctx context.Context, userID string, roleCodes []string, grantedBy string) error
	ListPermissionsByUserID(ctx context.Context, userID string) ([]string, error)
	CountUsersByRole(ctx context.Context, roleCode string) (int64, error)
	ListUsersWithRoles(ctx context.Context, keyword string, page, pageSize int) ([]*types.PlatformUserSummary, int64, error)

	ListRoleMembers(ctx context.Context, roleCode, keyword, departmentID string, page, pageSize int) ([]*types.PlatformRoleMember, int64, error)
	ExistingUserIDs(ctx context.Context, userIDs []string) ([]string, error)
	AddRoleMembers(ctx context.Context, roleCode string, userIDs []string, grantedBy string) error
	RemoveRoleMembers(ctx context.Context, roleCode string, userIDs []string) error
	CountRoleHoldersAmong(ctx context.Context, roleCode string, userIDs []string) (int64, error)
	CountActiveSystemAdmins(ctx context.Context) (int64, error)
	ListUserRolesByUserIDs(ctx context.Context, userIDs []string) ([]types.PlatformUserRole, error)
}

// PlatformRBACService 是平台权限的唯一判定入口。系统管理员（is_system_admin）
// 在 HasPermission 中无条件通过，保持既有超管语义不破。
type PlatformRBACService interface {
	ListPermissions(ctx context.Context) ([]*types.PlatformPermission, error)

	ListRoles(ctx context.Context) ([]*types.PlatformRole, error)
	CreateRole(ctx context.Context, req *types.PlatformRoleRequest) (*types.PlatformRole, error)
	UpdateRole(ctx context.Context, code string, req *types.PlatformRoleRequest) (*types.PlatformRole, error)
	DeleteRole(ctx context.Context, code string) error

	GetAccess(ctx context.Context, user *types.User) (*types.PlatformAccess, error)
	// HasPermission 是路由守卫的唯一判据。userID 来自 JWT；isSystemAdmin 来自
	// 认证中间件（避免守卫再查一次 users 表）。系统管理员无条件通过。
	HasPermission(ctx context.Context, userID string, isSystemAdmin bool, code string) (bool, error)

	SetUserRoles(ctx context.Context, userID string, roleCodes []string, grantedBy string) error
	ListUsers(ctx context.Context, keyword string, page, pageSize int) ([]*types.PlatformUserSummary, int64, error)

	ListRoleMembers(ctx context.Context, roleCode, keyword, departmentID string, page, pageSize int) ([]*types.PlatformRoleMember, int64, error)
	AddRoleMembers(ctx context.Context, roleCode string, userIDs []string, grantedBy string) error
	RemoveRoleMembers(ctx context.Context, roleCode string, userIDs []string) error
	MapUserRoles(ctx context.Context, userIDs []string) (map[string][]string, error)
}
