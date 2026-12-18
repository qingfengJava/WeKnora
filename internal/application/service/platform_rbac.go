package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/google/uuid"
)

// PlatformRBACService 的错误语义，handler 据此映射 HTTP 状态码。
var (
	ErrPlatformRoleNotFound  = errors.New("platform role not found")
	ErrPlatformRoleDuplicate = errors.New("platform role code already exists")
	ErrPlatformRoleBuiltin   = errors.New("built-in platform role cannot be deleted")
	ErrPlatformRoleInUse     = errors.New("platform role is still assigned to users")
	ErrPlatformRoleInvalid   = errors.New("invalid platform role payload")
	ErrPlatformLastSuperAdmin = errors.New("不能移除最后一位平台超级管理员，请先将该角色授予其他成员")
)

// platformRoleCodePattern 限制角色 code 形态，避免与权限点命名空间混淆。
var platformRoleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

// BuiltinPlatformSuperAdminCode 拥有全部权限点，且不可删除。
const BuiltinPlatformSuperAdminCode = "platform_super_admin"

type platformRBACService struct {
	repo interfaces.PlatformRBACRepository
}

// NewPlatformRBACService wires the service into the dig container.
func NewPlatformRBACService(repo interfaces.PlatformRBACRepository) interfaces.PlatformRBACService {
	return &platformRBACService{repo: repo}
}

// ListPermissions returns every permission point for the console's picker.
func (s *platformRBACService) ListPermissions(
	ctx context.Context,
) ([]*types.PlatformPermission, error) {
	items, err := s.repo.ListPermissions(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		item.CategoryName = permissionCategoryNames[item.Category]
		item.CategoryGroup = permissionCategoryGroups[item.Category]
	}
	sort.SliceStable(items, func(i, j int) bool {
		ri, okI := permissionCategoryRanks[items[i].Category]
		rj, okJ := permissionCategoryRanks[items[j].Category]
		if okI != okJ {
			return okI
		}
		if okI && okJ && ri != rj {
			return ri < rj
		}
		if items[i].Category != items[j].Category {
			return items[i].Category < items[j].Category
		}
		return items[i].Code < items[j].Code
	})
	return items, nil
}

// permissionCategoryNames 是权限域中文显示名，与 migrations/000143 与 000146 种子的
// category 取值同步；前端文案一律经目录接口下发，不在前端硬编码。
var permissionCategoryNames = map[string]string{
	"overview": "平台总览",
	"resource": "资源治理",
	"binding":  "绑定治理",
	"tenant":   "空间治理",
	"user":     "用户与组织",
	"audit":    "审计中心",
	"setting":  "平台设置",
	"rbac":     "角色权限",
	"feishu":   "飞书接入",
	"model":    "模型中心",
}

// permissionCategoryGroups 把权限域归属到后台菜单一级分组，供权限页签分区展示。
var permissionCategoryGroups = map[string]string{
	"overview": "平台",
	"model":    "平台",
	"user":     "身份与权限",
	"rbac":     "身份与权限",
	"feishu":   "身份与权限",
	"resource": "治理与审计",
	"binding":  "治理与审计",
	"tenant":   "治理与审计",
	"audit":    "治理与审计",
	"setting":  "系统",
}

// permissionCategoryOrder 是权限域的固定展示顺序，与后台菜单分组一致；
// 未登记的新域排在末尾，仍按 category、code 稳定排序。
var permissionCategoryOrder = []string{
	"overview", "model",
	"user", "rbac", "feishu",
	"resource", "binding", "tenant", "audit",
	"setting",
}

var permissionCategoryRanks = func() map[string]int {
	ranks := make(map[string]int, len(permissionCategoryOrder))
	for i, category := range permissionCategoryOrder {
		ranks[category] = i
	}
	return ranks
}()

// ListRoles returns roles with their permission codes and assignment counts.
func (s *platformRBACService) ListRoles(ctx context.Context) ([]*types.PlatformRole, error) {
	roles, err := s.repo.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	for _, role := range roles {
		permissions, pErr := s.repo.ListRolePermissions(ctx, role.Code)
		if pErr != nil {
			return nil, pErr
		}
		role.Permissions = permissions
		count, cErr := s.repo.CountUsersByRole(ctx, role.Code)
		if cErr != nil {
			return nil, cErr
		}
		role.UserCount = count
	}
	return roles, nil
}

// CreateRole creates a custom platform role.
func (s *platformRBACService) CreateRole(
	ctx context.Context, req *types.PlatformRoleRequest,
) (*types.PlatformRole, error) {
	if req == nil {
		return nil, ErrPlatformRoleInvalid
	}
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name 不能为空", ErrPlatformRoleInvalid)
	}
	if code == "" {
		generated, err := s.generateRoleCode(ctx)
		if err != nil {
			return nil, err
		}
		code = generated
	} else {
		if !platformRoleCodePattern.MatchString(code) {
			return nil, fmt.Errorf("%w: code 必须是小写字母开头的字母/数字/下划线组合", ErrPlatformRoleInvalid)
		}
		existing, err := s.repo.GetRoleByCode(ctx, code)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, ErrPlatformRoleDuplicate
		}
	}

	now := time.Now()
	role := &types.PlatformRole{
		ID:          uuid.New().String(),
		Code:        code,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		IsBuiltin:   false,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.CreateRole(ctx, role); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceRolePermissions(ctx, code, normaliseCodes(req.Permissions)); err != nil {
		return nil, err
	}
	role.Permissions = normaliseCodes(req.Permissions)
	return role, nil
}

// generateRoleCode 为未填写 code 的新建角色生成 custom_ 前缀的随机标识，冲突时重试。
func (s *platformRBACService) generateRoleCode(ctx context.Context) (string, error) {
	for i := 0; i < 5; i++ {
		suffix := strings.ReplaceAll(uuid.New().String(), "-", "")
		code := "custom_" + suffix[:10]
		existing, err := s.repo.GetRoleByCode(ctx, code)
		if err != nil {
			return "", err
		}
		if existing == nil {
			return code, nil
		}
	}
	return "", ErrPlatformRoleDuplicate
}

// UpdateRole rewrites name/description/permissions. super_admin 的权限点保持
// 全集，避免运营误操作把自己锁在门外。
func (s *platformRBACService) UpdateRole(
	ctx context.Context, code string, req *types.PlatformRoleRequest,
) (*types.PlatformRole, error) {
	role, err := s.repo.GetRoleByCode(ctx, strings.TrimSpace(code))
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, ErrPlatformRoleNotFound
	}
	if req == nil {
		return nil, ErrPlatformRoleInvalid
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		role.Name = name
	}
	role.Description = strings.TrimSpace(req.Description)
	role.UpdatedAt = time.Now()
	if err := s.repo.UpdateRole(ctx, role); err != nil {
		return nil, err
	}

	if role.Code != BuiltinPlatformSuperAdminCode {
		codes := normaliseCodes(req.Permissions)
		if err := s.repo.ReplaceRolePermissions(ctx, role.Code, codes); err != nil {
			return nil, err
		}
		role.Permissions = codes
	} else {
		permissions, pErr := s.repo.ListRolePermissions(ctx, role.Code)
		if pErr != nil {
			return nil, pErr
		}
		role.Permissions = permissions
	}
	return role, nil
}

// DeleteRole refuses built-ins and roles still in use.
func (s *platformRBACService) DeleteRole(ctx context.Context, code string) error {
	role, err := s.repo.GetRoleByCode(ctx, strings.TrimSpace(code))
	if err != nil {
		return err
	}
	if role == nil {
		return ErrPlatformRoleNotFound
	}
	if role.IsBuiltin {
		return ErrPlatformRoleBuiltin
	}
	count, err := s.repo.CountUsersByRole(ctx, role.Code)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w: %d 个用户仍持有该角色", ErrPlatformRoleInUse, count)
	}
	return s.repo.DeleteRole(ctx, role.Code)
}

// GetAccess 返回前端渲染菜单所需的角色与权限快照。
func (s *platformRBACService) GetAccess(
	ctx context.Context, user *types.User,
) (*types.PlatformAccess, error) {
	if user == nil {
		return nil, errors.New("user is required")
	}

	roles, err := s.repo.ListUserRoles(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if roles == nil {
		roles = []string{}
	}

	permissions, err := s.repo.ListPermissionsByUserID(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if permissions == nil {
		permissions = []string{}
	}

	// 系统管理员在 API 层是无条件绕过，前端也应展示全部菜单，否则会出现
	// “能调接口但看不到入口”的分裂体验。
	if user.IsSystemAdmin {
		all, listErr := s.repo.ListPermissions(ctx)
		if listErr != nil {
			return nil, listErr
		}
		permissions = make([]string, 0, len(all))
		for _, permission := range all {
			permissions = append(permissions, permission.Code)
		}
	}

	return &types.PlatformAccess{
		IsSystemAdmin: user.IsSystemAdmin,
		Roles:         roles,
		Permissions:   permissions,
	}, nil
}

// HasPermission 是守卫入口。系统管理员直接放行。
func (s *platformRBACService) HasPermission(
	ctx context.Context, userID string, isSystemAdmin bool, code string,
) (bool, error) {
	if isSystemAdmin {
		return true, nil
	}
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(code) == "" {
		return false, nil
	}
	permissions, err := s.repo.ListPermissionsByUserID(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, granted := range permissions {
		if granted == code {
			return true, nil
		}
	}
	return false, nil
}

// SetUserRoles 全量覆盖用户的平台角色；空列表等于撤销全部平台权限。
// 撤销最后一位超管角色持有者时，若已无活跃系统管理员兜底则拒绝。
func (s *platformRBACService) SetUserRoles(
	ctx context.Context, userID string, roleCodes []string, grantedBy string,
) error {
	if strings.TrimSpace(userID) == "" {
		return ErrPlatformRoleInvalid
	}
	codes := normaliseCodes(roleCodes)
	for _, code := range codes {
		role, err := s.repo.GetRoleByCode(ctx, code)
		if err != nil {
			return err
		}
		if role == nil {
			return fmt.Errorf("%w: %s", ErrPlatformRoleNotFound, code)
		}
	}
	current, err := s.repo.ListUserRoles(ctx, userID)
	if err != nil {
		return err
	}
	if hasCode(current, BuiltinPlatformSuperAdminCode) && !hasCode(codes, BuiltinPlatformSuperAdminCode) {
		if guardErr := s.guardSuperAdminRemoval(ctx, BuiltinPlatformSuperAdminCode, []string{userID}); guardErr != nil {
			return guardErr
		}
	}
	return s.repo.ReplaceUserRoles(ctx, userID, codes, grantedBy)
}

// ListUsers 分页返回用户及其平台角色。
func (s *platformRBACService) ListUsers(
	ctx context.Context, keyword string, page, pageSize int,
) ([]*types.PlatformUserSummary, int64, error) {
	return s.repo.ListUsersWithRoles(ctx, strings.TrimSpace(keyword), page, pageSize)
}

// normaliseCodes 去空白、去重并保持稳定顺序。
func normaliseCodes(codes []string) []string {
	seen := make(map[string]bool, len(codes))
	result := make([]string, 0, len(codes))
	for _, code := range codes {
		trimmed := strings.TrimSpace(code)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		result = append(result, trimmed)
	}
	return result
}

// ListRoleMembers 返回持有该角色的一页成员，通讯录投影由仓库层填充。
func (s *platformRBACService) ListRoleMembers(
	ctx context.Context, roleCode, keyword, departmentID string, page, pageSize int,
) ([]*types.PlatformRoleMember, int64, error) {
	role, err := s.repo.GetRoleByCode(ctx, strings.TrimSpace(roleCode))
	if err != nil {
		return nil, 0, err
	}
	if role == nil {
		return nil, 0, ErrPlatformRoleNotFound
	}
	return s.repo.ListRoleMembers(ctx, role.Code, strings.TrimSpace(keyword), strings.TrimSpace(departmentID), page, pageSize)
}

// AddRoleMembers 批量把角色授予已存在的本地账号；未知用户整批拒绝，不静默跳过。
func (s *platformRBACService) AddRoleMembers(
	ctx context.Context, roleCode string, userIDs []string, grantedBy string,
) error {
	role, err := s.repo.GetRoleByCode(ctx, strings.TrimSpace(roleCode))
	if err != nil {
		return err
	}
	if role == nil {
		return ErrPlatformRoleNotFound
	}
	ids := normaliseCodes(userIDs)
	if len(ids) == 0 {
		return fmt.Errorf("%w: user_ids 不能为空", ErrPlatformRoleInvalid)
	}
	existing, err := s.repo.ExistingUserIDs(ctx, ids)
	if err != nil {
		return err
	}
	if len(existing) != len(ids) {
		return fmt.Errorf("%w: 部分用户不存在", ErrPlatformRoleInvalid)
	}
	return s.repo.AddRoleMembers(ctx, role.Code, ids, grantedBy)
}

// RemoveRoleMembers 批量移出成员，先过末位超管保护。
func (s *platformRBACService) RemoveRoleMembers(ctx context.Context, roleCode string, userIDs []string) error {
	role, err := s.repo.GetRoleByCode(ctx, strings.TrimSpace(roleCode))
	if err != nil {
		return err
	}
	if role == nil {
		return ErrPlatformRoleNotFound
	}
	ids := normaliseCodes(userIDs)
	if len(ids) == 0 {
		return fmt.Errorf("%w: user_ids 不能为空", ErrPlatformRoleInvalid)
	}
	if err := s.guardSuperAdminRemoval(ctx, role.Code, ids); err != nil {
		return err
	}
	return s.repo.RemoveRoleMembers(ctx, role.Code, ids)
}

// guardSuperAdminRemoval 在已无活跃系统管理员兜底时，拒绝清空超管角色，
// 与账号启停的末位管理员保护同一口径。
func (s *platformRBACService) guardSuperAdminRemoval(ctx context.Context, roleCode string, userIDs []string) error {
	if roleCode != BuiltinPlatformSuperAdminCode {
		return nil
	}
	holders, err := s.repo.CountUsersByRole(ctx, roleCode)
	if err != nil {
		return err
	}
	among, err := s.repo.CountRoleHoldersAmong(ctx, roleCode, userIDs)
	if err != nil {
		return err
	}
	if holders-among > 0 {
		return nil
	}
	admins, err := s.repo.CountActiveSystemAdmins(ctx)
	if err != nil {
		return err
	}
	if admins == 0 {
		return ErrPlatformLastSuperAdmin
	}
	return nil
}

// MapUserRoles 批量返回用户→平台角色列表，供通讯录页投影角色列。
func (s *platformRBACService) MapUserRoles(ctx context.Context, userIDs []string) (map[string][]string, error) {
	result := make(map[string][]string, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	rows, err := s.repo.ListUserRolesByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UserID] = append(result[row.UserID], row.RoleCode)
	}
	return result, nil
}

// hasCode 判断代码列表是否包含指定代码。
func hasCode(list []string, code string) bool {
	for _, item := range list {
		if item == code {
			return true
		}
	}
	return false
}
