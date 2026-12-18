package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// platformRBACRepository implements interfaces.PlatformRBACRepository.
type platformRBACRepository struct {
	db *gorm.DB
}

// NewPlatformRBACRepository wires the repository into the dig container.
func NewPlatformRBACRepository(db *gorm.DB) interfaces.PlatformRBACRepository {
	return &platformRBACRepository{db: db}
}

// ListPermissions returns all permission points ordered by category/code.
func (r *platformRBACRepository) ListPermissions(
	ctx context.Context,
) ([]*types.PlatformPermission, error) {
	var rows []*types.PlatformPermission
	err := r.db.WithContext(ctx).Order("category ASC, code ASC").Find(&rows).Error
	return rows, err
}

// ListRoles returns roles ordered with built-ins first.
func (r *platformRBACRepository) ListRoles(ctx context.Context) ([]*types.PlatformRole, error) {
	var rows []*types.PlatformRole
	err := r.db.WithContext(ctx).Order("is_builtin DESC, code ASC").Find(&rows).Error
	return rows, err
}

// GetRoleByCode returns one role or nil when absent.
func (r *platformRBACRepository) GetRoleByCode(
	ctx context.Context, code string,
) (*types.PlatformRole, error) {
	var row types.PlatformRole
	err := r.db.WithContext(ctx).Where("code = ?", code).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// CreateRole inserts a role.
func (r *platformRBACRepository) CreateRole(ctx context.Context, role *types.PlatformRole) error {
	return r.db.WithContext(ctx).Create(role).Error
}

// UpdateRole writes the mutable columns (code is the natural key and is never
// changed by this method).
func (r *platformRBACRepository) UpdateRole(ctx context.Context, role *types.PlatformRole) error {
	return r.db.WithContext(ctx).Model(&types.PlatformRole{}).
		Where("code = ?", role.Code).
		Updates(map[string]any{
			"name":        role.Name,
			"description": role.Description,
			"updated_at":  time.Now(),
		}).Error
}

// DeleteRole removes a role together with its permission and user bindings so a
// deleted role cannot linger in access calculations.
func (r *platformRBACRepository) DeleteRole(ctx context.Context, code string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_code = ?", code).Delete(&types.PlatformRolePermission{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_code = ?", code).Delete(&types.PlatformUserRole{}).Error; err != nil {
			return err
		}
		return tx.Where("code = ?", code).Delete(&types.PlatformRole{}).Error
	})
}

// ListRolePermissions returns permission codes granted to a role.
func (r *platformRBACRepository) ListRolePermissions(
	ctx context.Context, roleCode string,
) ([]string, error) {
	var codes []string
	err := r.db.WithContext(ctx).Model(&types.PlatformRolePermission{}).
		Where("role_code = ?", roleCode).
		Order("permission_code ASC").
		Pluck("permission_code", &codes).Error
	return codes, err
}

// ReplaceRolePermissions rewrites the role's permission set atomically.
func (r *platformRBACRepository) ReplaceRolePermissions(
	ctx context.Context, roleCode string, permissionCodes []string,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_code = ?", roleCode).
			Delete(&types.PlatformRolePermission{}).Error; err != nil {
			return err
		}
		if len(permissionCodes) == 0 {
			return nil
		}
		rows := make([]types.PlatformRolePermission, 0, len(permissionCodes))
		for _, code := range permissionCodes {
			rows = append(rows, types.PlatformRolePermission{
				RoleCode:       roleCode,
				PermissionCode: code,
				CreatedAt:      time.Now(),
			})
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	})
}

// ListUserRoles returns role codes assigned to a user.
func (r *platformRBACRepository) ListUserRoles(ctx context.Context, userID string) ([]string, error) {
	var codes []string
	err := r.db.WithContext(ctx).Model(&types.PlatformUserRole{}).
		Where("user_id = ?", userID).
		Order("role_code ASC").
		Pluck("role_code", &codes).Error
	return codes, err
}

// ReplaceUserRoles rewrites a user's platform role set atomically.
func (r *platformRBACRepository) ReplaceUserRoles(
	ctx context.Context, userID string, roleCodes []string, grantedBy string,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&types.PlatformUserRole{}).Error; err != nil {
			return err
		}
		if len(roleCodes) == 0 {
			return nil
		}
		now := time.Now()
		rows := make([]types.PlatformUserRole, 0, len(roleCodes))
		for _, code := range roleCodes {
			rows = append(rows, types.PlatformUserRole{
				ID:        uuid.New().String(),
				UserID:    userID,
				RoleCode:  code,
				GrantedBy: grantedBy,
				CreatedAt: now,
				UpdatedAt: now,
			})
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	})
}

// ListPermissionsByUserID returns the union of permissions from all roles the
// user holds. The join is done in SQL to keep the auth hot path at one query.
func (r *platformRBACRepository) ListPermissionsByUserID(
	ctx context.Context, userID string,
) ([]string, error) {
	var codes []string
	err := r.db.WithContext(ctx).
		Table("platform_user_roles AS ur").
		Joins("JOIN platform_role_permissions AS rp ON rp.role_code = ur.role_code").
		Where("ur.user_id = ?", userID).
		Distinct().
		Order("rp.permission_code ASC").
		Pluck("rp.permission_code", &codes).Error
	return codes, err
}

// CountUsersByRole returns how many users hold a role (delete guard + list UI).
func (r *platformRBACRepository) CountUsersByRole(ctx context.Context, roleCode string) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&types.PlatformUserRole{}).
		Where("role_code = ?", roleCode).Count(&total).Error
	return total, err
}

// ListUsersWithRoles powers the role-assignment page: a filtered user page plus
// the platform roles and Feishu employee number for each row.
func (r *platformRBACRepository) ListUsersWithRoles(
	ctx context.Context, keyword string, page, pageSize int,
) ([]*types.PlatformUserSummary, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}

	q := r.db.WithContext(ctx).Model(&types.User{})
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("username LIKE ? OR email LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []*types.User
	if err := q.Select("id", "username", "email", "is_active", "is_system_admin").
		Order("created_at ASC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&users).Error; err != nil {
		return nil, 0, err
	}
	if len(users) == 0 {
		return nil, total, nil
	}

	ids := make([]string, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.ID)
	}

	var roleRows []types.PlatformUserRole
	if err := r.db.WithContext(ctx).Where("user_id IN ?", ids).Find(&roleRows).Error; err != nil {
		return nil, 0, err
	}
	rolesByUser := make(map[string][]string, len(ids))
	for _, row := range roleRows {
		rolesByUser[row.UserID] = append(rolesByUser[row.UserID], row.RoleCode)
	}

	var identities []types.UserIdentity
	if err := r.db.WithContext(ctx).
		Where("user_id IN ? AND provider = ?", ids, types.IdentityProviderFeishu).
		Find(&identities).Error; err != nil {
		return nil, 0, err
	}
	employeeNoByUser := make(map[string]string, len(identities))
	for _, identity := range identities {
		employeeNoByUser[identity.UserID] = identity.EmployeeNo
	}

	summaries := make([]*types.PlatformUserSummary, 0, len(users))
	for _, user := range users {
		summaries = append(summaries, &types.PlatformUserSummary{
			UserID:        user.ID,
			Username:      user.Username,
			Email:         user.Email,
			IsActive:      user.IsActive,
			IsSystemAdmin: user.IsSystemAdmin,
			EmployeeNo:    employeeNoByUser[user.ID],
			Roles:         rolesByUser[user.ID],
		})
	}
	return summaries, total, nil
}

// roleMemberRow is the scan shape of ListRoleMembers' joined projection.
type roleMemberRow struct {
	UserID        string            `gorm:"column:user_id"`
	Username      string            `gorm:"column:username"`
	Email         string            `gorm:"column:email"`
	IsActive      bool              `gorm:"column:is_active"`
	IsSystemAdmin bool              `gorm:"column:is_system_admin"`
	EmployeeNo    string            `gorm:"column:employee_no"`
	Name          string            `gorm:"column:name"`
	DepartmentIDs types.StringArray `gorm:"column:department_ids"`
}

// ListRoleMembers powers the role-centric member page: one page of local
// accounts holding the role, with the address-book projection (name / employee
// number / departments) and every platform role each member holds. Department
// filtering reuses the roster's JSON-array direct-membership semantics (no
// subtree expansion) so both console pages share one semantics.
func (r *platformRBACRepository) ListRoleMembers(
	ctx context.Context, roleCode, keyword, departmentID string, page, pageSize int,
) ([]*types.PlatformRoleMember, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}

	q := r.db.WithContext(ctx).
		Table("platform_user_roles AS ur").
		Joins("JOIN users AS u ON u.id = ur.user_id").
		Joins("LEFT JOIN feishu_employees AS fe ON fe.local_user_id = u.id").
		Where("ur.role_code = ?", roleCode)
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("u.username LIKE ? OR u.email LIKE ? OR fe.name LIKE ? OR fe.employee_no LIKE ?",
			like, like, like, like)
	}
	if departmentID != "" {
		q = q.Where("CAST(fe.department_ids AS TEXT) LIKE ?", "%\""+departmentID+"\"%")
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []roleMemberRow
	if err := q.Select("u.id AS user_id, u.username AS username, u.email AS email, " +
		"u.is_active AS is_active, u.is_system_admin AS is_system_admin, " +
		"fe.employee_no AS employee_no, fe.name AS name, " +
		"CAST(fe.department_ids AS TEXT) AS department_ids").
		Order("u.created_at ASC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return nil, total, nil
	}

	ids := make([]string, 0, len(rows))
	deptSeen := make(map[string]bool)
	deptIDs := make([]string, 0)
	for _, row := range rows {
		ids = append(ids, row.UserID)
		for _, deptID := range row.DepartmentIDs {
			if !deptSeen[deptID] {
				deptSeen[deptID] = true
				deptIDs = append(deptIDs, deptID)
			}
		}
	}

	// 部门名称一次批量查询，避免逐行 N+1。
	nameByDept := make(map[string]string, len(deptIDs))
	if len(deptIDs) > 0 {
		var depts []types.FeishuDepartment
		if err := r.db.WithContext(ctx).Where("department_id IN ?", deptIDs).Find(&depts).Error; err != nil {
			return nil, 0, err
		}
		for _, dept := range depts {
			nameByDept[dept.DepartmentID] = dept.Name
		}
	}

	var roleRows []types.PlatformUserRole
	if err := r.db.WithContext(ctx).Where("user_id IN ?", ids).Find(&roleRows).Error; err != nil {
		return nil, 0, err
	}
	rolesByUser := make(map[string][]string, len(ids))
	for _, row := range roleRows {
		rolesByUser[row.UserID] = append(rolesByUser[row.UserID], row.RoleCode)
	}

	members := make([]*types.PlatformRoleMember, 0, len(rows))
	for _, row := range rows {
		departments := make([]types.PlatformDepartmentRef, 0, len(row.DepartmentIDs))
		for _, deptID := range row.DepartmentIDs {
			departments = append(departments, types.PlatformDepartmentRef{
				ID:   deptID,
				Name: nameByDept[deptID],
			})
		}
		members = append(members, &types.PlatformRoleMember{
			UserID:        row.UserID,
			Username:      row.Username,
			Email:         row.Email,
			IsActive:      row.IsActive,
			IsSystemAdmin: row.IsSystemAdmin,
			EmployeeNo:    row.EmployeeNo,
			Name:          row.Name,
			Departments:   departments,
			Roles:         rolesByUser[row.UserID],
		})
	}
	return members, total, nil
}

// ExistingUserIDs filters the given IDs down to those present in users.
func (r *platformRBACRepository) ExistingUserIDs(ctx context.Context, userIDs []string) ([]string, error) {
	var ids []string
	err := r.db.WithContext(ctx).Model(&types.User{}).Where("id IN ?", userIDs).Pluck("id", &ids).Error
	return ids, err
}

// AddRoleMembers grants the role to the given users; pairs that already exist
// are skipped by the unique (user_id, role_code) conflict clause.
func (r *platformRBACRepository) AddRoleMembers(
	ctx context.Context, roleCode string, userIDs []string, grantedBy string,
) error {
	now := time.Now()
	rows := make([]types.PlatformUserRole, 0, len(userIDs))
	for _, userID := range userIDs {
		rows = append(rows, types.PlatformUserRole{
			ID:        uuid.New().String(),
			UserID:    userID,
			RoleCode:  roleCode,
			GrantedBy: grantedBy,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

// RemoveRoleMembers revokes the role from the given users in one statement.
func (r *platformRBACRepository) RemoveRoleMembers(ctx context.Context, roleCode string, userIDs []string) error {
	return r.db.WithContext(ctx).
		Where("role_code = ? AND user_id IN ?", roleCode, userIDs).
		Delete(&types.PlatformUserRole{}).Error
}

// CountRoleHoldersAmong counts how many of the given users hold the role.
func (r *platformRBACRepository) CountRoleHoldersAmong(
	ctx context.Context, roleCode string, userIDs []string,
) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&types.PlatformUserRole{}).
		Where("role_code = ? AND user_id IN ?", roleCode, userIDs).Count(&total).Error
	return total, err
}

// ListUserRolesByUserIDs batch-loads role bindings for the given users so the
// roster page can project platform roles without N+1.
func (r *platformRBACRepository) ListUserRolesByUserIDs(
	ctx context.Context, userIDs []string,
) ([]types.PlatformUserRole, error) {
	var rows []types.PlatformUserRole
	err := r.db.WithContext(ctx).Where("user_id IN ?", userIDs).Order("role_code ASC").Find(&rows).Error
	return rows, err
}

// CountActiveSystemAdmins counts active is_system_admin users, the recovery
// path that makes emptying the super-admin role safe.
func (r *platformRBACRepository) CountActiveSystemAdmins(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&types.User{}).
		Where("is_system_admin = ? AND is_active = ?", true, true).Count(&total).Error
	return total, err
}
