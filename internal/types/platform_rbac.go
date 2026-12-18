package types

import "time"

// PlatformPermission 是平台级权限点。code 同时被后端守卫与前端菜单使用，
// 命名规范 admin.<domain>.<action>，避免与租户角色（owner/admin/...）混淆。
type PlatformPermission struct {
	Code        string    `json:"code"        gorm:"type:varchar(128);primaryKey"`
	Name        string    `json:"name"        gorm:"type:varchar(128);not null"`
	Category    string    `json:"category"    gorm:"type:varchar(64);not null;default:'general'"`
	Description string    `json:"description" gorm:"type:text;not null;default:''"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	// CategoryName 是权限域中文显示名，只读投影，不落库，由目录接口填充。
	CategoryName string `json:"category_name" gorm:"-"`
	// CategoryGroup 是权限域所属的后台菜单一级分组，只读投影，不落库。
	CategoryGroup string `json:"category_group" gorm:"-"`
}

// TableName pins the permission table.
func (PlatformPermission) TableName() string {
	return "platform_permissions"
}

// PlatformRole 是平台级角色。内置角色不可删除，但权限可调整（超管除外，
// 它始终等于全部权限点）。
type PlatformRole struct {
	ID          string    `json:"id"          gorm:"type:varchar(36);primaryKey"`
	Code        string    `json:"code"        gorm:"type:varchar(64);not null;uniqueIndex"`
	Name        string    `json:"name"        gorm:"type:varchar(128);not null"`
	Description string    `json:"description" gorm:"type:text;not null;default:''"`
	IsBuiltin   bool      `json:"is_builtin"  gorm:"not null;default:false"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// Permissions 与 UserCount 是投影字段，不落 platform_roles 表。
	Permissions []string `json:"permissions" gorm:"-"`
	UserCount   int64    `json:"user_count"  gorm:"-"`
}

// TableName pins the role table.
func (PlatformRole) TableName() string {
	return "platform_roles"
}

// PlatformRolePermission 是角色-权限关联行。
type PlatformRolePermission struct {
	RoleCode       string    `json:"role_code"       gorm:"column:role_code;type:varchar(64);primaryKey"`
	PermissionCode string    `json:"permission_code" gorm:"column:permission_code;type:varchar(128);primaryKey"`
	CreatedAt      time.Time `json:"created_at"`
}

// TableName pins the role-permission table.
func (PlatformRolePermission) TableName() string {
	return "platform_role_permissions"
}

// PlatformUserRole 是用户-平台角色关联行。同一用户可有多个平台角色，
// 权限取并集；is_system_admin 仍然是无条件绕过。
type PlatformUserRole struct {
	ID        string    `json:"id"         gorm:"type:varchar(36);primaryKey"`
	UserID    string    `json:"user_id"    gorm:"type:varchar(36);not null;index"`
	RoleCode  string    `json:"role_code"  gorm:"type:varchar(64);not null"`
	GrantedBy string    `json:"granted_by" gorm:"type:varchar(36);not null;default:''"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName pins the user-role table.
func (PlatformUserRole) TableName() string {
	return "platform_user_roles"
}

// PlatformAccess 是登录后给前端的权限快照，用于菜单与按钮渲染。
// 服务端仍以守卫为准，前端可见性只是体验层。
type PlatformAccess struct {
	IsSystemAdmin bool     `json:"is_system_admin"`
	Roles         []string `json:"roles"`
	Permissions   []string `json:"permissions"`
}

// PlatformUserSummary 是角色分配页面的一行：本地用户 + 已授予的平台角色。
type PlatformUserSummary struct {
	UserID        string   `json:"user_id"`
	Username      string   `json:"username"`
	Email         string   `json:"email"`
	IsActive      bool     `json:"is_active"`
	IsSystemAdmin bool     `json:"is_system_admin"`
	EmployeeNo    string   `json:"employee_no"`
	Roles         []string `json:"roles"`
}

// PlatformRoleRequest 是创建/更新角色的载荷。Code 创建后不可改。
type PlatformRoleRequest struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// PlatformUserRolesRequest 是全量覆盖某用户的平台角色集合。
type PlatformUserRolesRequest struct {
	UserID    string   `json:"user_id" binding:"required"`
	RoleCodes []string `json:"role_codes"`
}

// PlatformDepartmentRef 是成员行上的部门投影：ID + 名称，
// 前端渲染部门 chip 时无需再查一次通讯录。
type PlatformDepartmentRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PlatformRoleMember 是角色视角成员列表的一行：本地账号 + 通讯录投影
// （姓名 / 工号 / 部门）+ 该用户持有的全部平台角色。
type PlatformRoleMember struct {
	UserID        string                  `json:"user_id"`
	Username      string                  `json:"username"`
	Email         string                  `json:"email"`
	IsActive      bool                    `json:"is_active"`
	IsSystemAdmin bool                    `json:"is_system_admin"`
	EmployeeNo    string                  `json:"employee_no"`
	Name          string                  `json:"name"`
	Departments   []PlatformDepartmentRef `json:"departments"`
	Roles         []string                `json:"roles"`
}

// PlatformRoleMembersRequest 是角色成员批量添加 / 批量移出的载荷。
type PlatformRoleMembersRequest struct {
	UserIDs []string `json:"user_ids" binding:"required,min=1"`
}
