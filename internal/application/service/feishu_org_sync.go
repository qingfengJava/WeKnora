package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/WeKnora/internal/feishuapi"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	secutils "github.com/Tencent/WeKnora/internal/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrFeishuSyncRunning 表示已有一次同步在执行（单实例内存标记或 DB running 行）。
var ErrFeishuSyncRunning = errors.New("feishu org sync is already running")

// staleRunThreshold 超过这个时长的 running 行视为进程崩溃遗留，允许抢占。
const staleRunThreshold = 2 * time.Hour

// FeishuOrgSyncService 执行飞书通讯录全量同步：
//
//	部门树 → 员工快照 → 本地账号补齐 → 离职比对停用 → 写同步记录
//
// 同步是“全量 + 差集”模型：每次都以飞书为准重写镜像，再对本次未出现的
// 员工做停用。这样不需要维护增量游标，也不会因为漏事件导致账号长期悬挂。
type FeishuOrgSyncService struct {
	settings interfaces.SystemSettingService
	repo     interfaces.FeishuRepository
	users    interfaces.UserService
	orgRepo  interfaces.OrganizationRepository
	db       *gorm.DB
	audit    interfaces.AuditLogService

	mu      sync.Mutex
	running bool
}

// NewFeishuOrgSyncService wires the sync service into the dig container.
func NewFeishuOrgSyncService(
	settings interfaces.SystemSettingService,
	repo interfaces.FeishuRepository,
	users interfaces.UserService,
	orgRepo interfaces.OrganizationRepository,
	db *gorm.DB,
	audit interfaces.AuditLogService,
) *FeishuOrgSyncService {
	return &FeishuOrgSyncService{
		settings: settings, repo: repo, users: users,
		orgRepo: orgRepo, db: db, audit: audit,
	}
}

// RunSync 同步执行一次同步，供定时任务与手动触发共用。
func (s *FeishuOrgSyncService) RunSync(
	ctx context.Context, trigger, operatorID string,
) (*types.FeishuSyncRun, error) {
	cfg := loadFeishuRuntimeConfig(ctx, s.settings)
	if !cfg.configured() {
		return nil, ErrFeishuNotConfigured
	}

	run, err := s.prepareRun(ctx, trigger, operatorID)
	if err != nil {
		return nil, err
	}

	s.execute(ctx, cfg, run)
	s.finishLocalRun()
	return run, nil
}

// StartAsyncSync 先落库运行记录再后台执行，接口可以立即返回 202。
func (s *FeishuOrgSyncService) StartAsyncSync(
	ctx context.Context, trigger, operatorID string,
) (*types.FeishuSyncRun, error) {
	cfg := loadFeishuRuntimeConfig(ctx, s.settings)
	if !cfg.configured() {
		return nil, ErrFeishuNotConfigured
	}

	run, err := s.prepareRun(ctx, trigger, operatorID)
	if err != nil {
		return nil, err
	}

	go func() {
		defer s.finishLocalRun()
		// 脱离请求上下文：前端关页面不应中断一次已开始的同步。
		runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		s.execute(runCtx, cfg, run)
	}()

	return run, nil
}

// prepareRun 处理单飞与陈旧行回收，然后插入 running 记录。
func (s *FeishuOrgSyncService) prepareRun(
	ctx context.Context, trigger, operatorID string,
) (*types.FeishuSyncRun, error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil, ErrFeishuSyncRunning
	}
	s.running = true
	s.mu.Unlock()

	if err := s.reclaimStaleRun(ctx); err != nil {
		s.finishLocalRun()
		return nil, err
	}

	running, err := s.repo.HasRunningSyncRun(ctx)
	if err != nil {
		s.finishLocalRun()
		return nil, err
	}
	if running {
		s.finishLocalRun()
		return nil, ErrFeishuSyncRunning
	}

	now := time.Now()
	run := &types.FeishuSyncRun{
		ID:         uuid.New().String(),
		Trigger:    trigger,
		Status:     types.FeishuSyncStatusRunning,
		OperatorID: operatorID,
		StartedAt:  now,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.repo.CreateSyncRun(ctx, run); err != nil {
		s.finishLocalRun()
		return nil, err
	}
	return run, nil
}

// reclaimStaleRun 把超时的 running 行标记为失败，避免进程重启后永久锁死。
func (s *FeishuOrgSyncService) reclaimStaleRun(ctx context.Context) error {
	latest, err := s.repo.LatestSyncRun(ctx)
	if err != nil || latest == nil {
		return err
	}
	if latest.Status != types.FeishuSyncStatusRunning {
		return nil
	}
	if time.Since(latest.StartedAt) < staleRunThreshold {
		return nil
	}

	finished := time.Now()
	latest.Status = types.FeishuSyncStatusFailed
	latest.ErrorMessage = "同步进程中断，已自动释放运行锁"
	latest.FinishedAt = &finished
	latest.UpdatedAt = finished
	if err := s.repo.UpdateSyncRun(ctx, latest); err != nil {
		return err
	}
	logger.Warnf(ctx, "[feishu] reclaimed stale sync run %s started at %s",
		latest.ID, latest.StartedAt.Format(time.RFC3339))
	return nil
}

func (s *FeishuOrgSyncService) finishLocalRun() {
	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
}

// execute 是同步主体。任何一步失败都写入 run.ErrorMessage 并保留已完成计数，
// 便于运营判断“同步到哪一步断了”。
func (s *FeishuOrgSyncService) execute(
	ctx context.Context, cfg *feishuRuntimeConfig, run *types.FeishuSyncRun,
) {
	client := feishuapi.New(cfg.AppID, cfg.AppSecret, cfg.Region)

	syncErr := s.syncDepartmentsAndEmployees(ctx, cfg, client, run)
	if syncErr != nil {
		run.Status = types.FeishuSyncStatusFailed
		run.ErrorMessage = syncErr.Error()
		logger.Errorf(ctx, "[feishu] sync run %s failed: %v", run.ID, syncErr)
	} else {
		run.Status = types.FeishuSyncStatusSucceeded
	}

	finished := time.Now()
	run.FinishedAt = &finished
	run.UpdatedAt = finished
	if err := s.repo.UpdateSyncRun(ctx, run); err != nil {
		logger.Errorf(ctx, "[feishu] failed to persist sync run %s: %v", run.ID, err)
	}
}

// syncDepartmentsAndEmployees 完成一次全量拉取与对账。
func (s *FeishuOrgSyncService) syncDepartmentsAndEmployees(
	ctx context.Context, cfg *feishuRuntimeConfig, client *feishuapi.Client, run *types.FeishuSyncRun,
) error {
	departments, err := client.ListDepartments(ctx)
	if err != nil {
		return fmt.Errorf("拉取飞书部门失败: %w", err)
	}
	run.DepartmentCount = len(departments)

	deptByID := make(map[string]*feishuapi.Department, len(departments))
	for _, dept := range departments {
		deptByID[dept.DepartmentID] = dept
	}

	now := time.Now()
	for _, dept := range departments {
		if err := s.repo.UpsertDepartment(ctx, &types.FeishuDepartment{
			DepartmentID: dept.DepartmentID,
			ParentID:     dept.ParentDepartment,
			Name:         dept.Name,
			Path:         departmentPath(dept, deptByID),
			Depth:        departmentDepth(dept, deptByID),
			MemberCount:  dept.MemberCount,
			SyncedAt:     now,
			CreatedAt:    now,
			UpdatedAt:    now,
		}); err != nil {
			return fmt.Errorf("写入部门 %s 失败: %w", dept.DepartmentID, err)
		}
	}

	// 根部门 "0" 的直属员工也必须抓取，否则总部直属人员会漏同步。
	seen := make(map[string]*feishuapi.User, 256)
	rootUsers, err := client.ListDepartmentUsers(ctx, "0")
	if err != nil {
		return fmt.Errorf("拉取根部门员工失败: %w", err)
	}
	mergeUsers(seen, rootUsers, "0")

	for _, dept := range departments {
		users, listErr := client.ListDepartmentUsers(ctx, dept.DepartmentID)
		if listErr != nil {
			return fmt.Errorf("拉取部门 %s 员工失败: %w", dept.Name, listErr)
		}
		mergeUsers(seen, users, dept.DepartmentID)
	}
	run.EmployeeCount = len(seen)

	seenOpenIDs := make([]string, 0, len(seen))
	for openID, user := range seen {
		seenOpenIDs = append(seenOpenIDs, openID)
		if err := s.upsertEmployee(ctx, cfg, user, now, run); err != nil {
			return err
		}
	}

	missing, err := s.repo.MarkMissingExcept(ctx, seenOpenIDs, now)
	if err != nil {
		return fmt.Errorf("比对离职员工失败: %w", err)
	}
	if cfg.AutoDisable {
		for _, employee := range missing {
			s.disableMissingAccount(ctx, employee, run)
		}
	}

	// 部门协作组织 provisioning（phase 3 S16）：best-effort，失败不阻断身份同步。
	s.provisionDepartmentOrgs(ctx, run)
	return nil
}

// upsertEmployee 写镜像并按需补建本地账号。
func (s *FeishuOrgSyncService) upsertEmployee(
	ctx context.Context, cfg *feishuRuntimeConfig, user *feishuapi.User,
	now time.Time, run *types.FeishuSyncRun,
) error {
	existing, err := s.repo.GetEmployeeByOpenID(ctx, user.OpenID)
	if err != nil {
		return fmt.Errorf("查询员工 %s 失败: %w", user.OpenID, err)
	}

	departmentIDs := types.StringArray(user.DepartmentIDs)
	if len(departmentIDs) == 0 {
		departmentIDs = types.StringArray{}
	}

	localUserID := ""
	if existing != nil {
		localUserID = existing.LocalUserID
		run.UpdatedCount++
	} else {
		run.CreatedCount++
	}

	employee := &types.FeishuEmployee{
		ID:            uuid.New().String(),
		OpenID:        user.OpenID,
		UnionID:       user.UnionID,
		FeishuUserID:  user.UserID,
		EmployeeNo:    user.EmployeeNo,
		Name:          user.Name,
		EnName:        user.EnName,
		Email:         user.Email,
		Mobile:        user.Mobile,
		AvatarURL:     user.AvatarURL,
		DepartmentIDs: departmentIDs,
		LeaderUserID:  user.LeaderUserID,
		JobTitle:      user.JobTitle,
		IsActivated:   user.IsActivated,
		IsResigned:    user.IsResigned,
		LocalUserID:   localUserID,
		SyncedAt:      now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.repo.UpsertEmployee(ctx, employee); err != nil {
		return fmt.Errorf("写入员工 %s 失败: %w", user.OpenID, err)
	}

	if localUserID != "" || user.IsResigned {
		return nil
	}

	userID, created, err := s.ensureLocalAccount(ctx, cfg, user)
	if err != nil {
		// 单个账号建号失败不中断整批同步，计入 skipped 供人工处理。
		run.SkippedCount++
		logger.Warnf(ctx, "[feishu] provision skipped for %s: %v",
			secutils.SanitizeForLog(user.OpenID), err)
		return nil
	}
	if userID == "" {
		run.SkippedCount++
		return nil
	}
	if created {
		logger.Infof(ctx, "[feishu] provisioned local account for open_id=%s",
			secutils.SanitizeForLog(user.OpenID))
	}
	return s.repo.BindEmployeeLocalUser(ctx, user.OpenID, userID)
}

// ensureLocalAccount 按身份/邮箱匹配已有账号，未命中时按开关自动建号。
// 返回 (localUserID, 是否新建, error)；localUserID 为空表示未建号。
func (s *FeishuOrgSyncService) ensureLocalAccount(
	ctx context.Context, cfg *feishuRuntimeConfig, profile *feishuapi.User,
) (string, bool, error) {
	identity, err := s.repo.GetIdentity(ctx, types.IdentityProviderFeishu, profile.OpenID)
	if err != nil {
		return "", false, err
	}
	if identity != nil {
		if user, lookupErr := s.users.GetUserByID(ctx, identity.UserID); lookupErr == nil && user != nil {
			return user.ID, false, nil
		}
	}

	email := strings.TrimSpace(profile.Email)
	if email != "" {
		if user, lookupErr := s.users.GetUserByEmail(ctx, email); lookupErr == nil && user != nil {
			if err := s.upsertIdentity(ctx, user.ID, profile); err != nil {
				return "", false, err
			}
			return user.ID, false, nil
		}
	}

	if !cfg.AutoProvision {
		return "", false, nil
	}
	if email == "" {
		return "", false, errors.New("飞书员工缺少邮箱，无法自动建号")
	}

	base := strings.TrimSpace(profile.EmployeeNo)
	if base == "" {
		base = strings.TrimSpace(profile.Name)
	}
	username := s.uniqueUsername(ctx, base, email)

	password, err := generateRandomString(32)
	if err != nil {
		return "", false, err
	}
	user, err := s.users.Register(ctx, &types.RegisterRequest{
		Username:           username,
		Email:              email,
		Password:           password,
		TenantProvisioning: types.TenantProvisioningCreatePersonal,
	})
	if err != nil {
		if errors.Is(err, ErrUserEmailExists) {
			existing, lookupErr := s.users.GetUserByEmail(ctx, email)
			if lookupErr == nil && existing != nil {
				if bindErr := s.upsertIdentity(ctx, existing.ID, profile); bindErr != nil {
					return "", false, bindErr
				}
				return existing.ID, false, nil
			}
		}
		return "", false, err
	}

	ssoOnly := true
	user.Preferences.OidcOnlyLogin = &ssoOnly
	user.UpdatedAt = time.Now()
	if err := s.users.UpdateUser(ctx, user); err != nil {
		logger.Warnf(ctx, "[feishu] failed to mark sso-only preference for user %s: %v", user.ID, err)
	}
	if err := s.upsertIdentity(ctx, user.ID, profile); err != nil {
		return "", false, err
	}
	return user.ID, true, nil
}

// uniqueUsername 用 工号 → 姓名 → 邮箱前缀 作为候选，冲突时追加序号。
func (s *FeishuOrgSyncService) uniqueUsername(ctx context.Context, preferred, email string) string {
	base := sanitizeUsernameCandidate(preferred)
	if base == "" {
		base = sanitizeUsernameCandidate(strings.Split(email, "@")[0])
	}
	if base == "" {
		base = "feishu-user"
	}

	candidate := base
	for i := 0; i < 20; i++ {
		existing, err := s.users.GetUserByUsername(ctx, candidate)
		if isUserLookupNotFound(err) || (err == nil && existing == nil) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, i+1)
	}
	return fmt.Sprintf("%s-%d", base, time.Now().Unix())
}

// upsertIdentity 维护 open_id → 本地账号映射。
func (s *FeishuOrgSyncService) upsertIdentity(
	ctx context.Context, userID string, profile *feishuapi.User,
) error {
	now := time.Now()
	deptIDs := types.StringArray(profile.DepartmentIDs)
	if deptIDs == nil {
		deptIDs = types.StringArray{}
	}
	return s.repo.UpsertIdentity(ctx, &types.UserIdentity{
		ID:            uuid.New().String(),
		UserID:        userID,
		Provider:      types.IdentityProviderFeishu,
		ExternalID:    profile.OpenID,
		UnionID:       profile.UnionID,
		EmployeeNo:    profile.EmployeeNo,
		Email:         profile.Email,
		Mobile:        profile.Mobile,
		DisplayName:   profile.Name,
		DepartmentIDs: deptIDs,
		Raw: types.JSONMap{
			"user_id": profile.UserID,
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
}

// disableMissingAccount 停用从通讯录消失的账号。系统管理员与跨空间超管不参与，
// 防止一次错误的同步范围把平台锁死。
func (s *FeishuOrgSyncService) disableMissingAccount(
	ctx context.Context, employee *types.FeishuEmployee, run *types.FeishuSyncRun,
) {
	userID := employee.LocalUserID
	if userID == "" {
		identity, err := s.repo.GetIdentity(ctx, types.IdentityProviderFeishu, employee.OpenID)
		if err != nil || identity == nil {
			run.SkippedCount++
			return
		}
		userID = identity.UserID
	}

	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil || user == nil {
		run.SkippedCount++
		return
	}
	if user.IsSystemAdmin || user.CanAccessAllTenants {
		logger.Warnf(ctx, "[feishu] skip disabling privileged user %s (system admin/cross-tenant)", user.ID)
		run.SkippedCount++
		return
	}
	if !user.IsActive {
		return
	}

	user.IsActive = false
	user.UpdatedAt = time.Now()
	if err := s.users.UpdateUser(ctx, user); err != nil {
		logger.Errorf(ctx, "[feishu] failed to disable user %s: %v", user.ID, err)
		run.SkippedCount++
		return
	}
	run.DisabledCount++
	logger.Infof(ctx, "[feishu] disabled user %s: missing from feishu roster", user.ID)
}

// Status 汇总控制台头部信息。
func (s *FeishuOrgSyncService) Status(ctx context.Context) (*types.FeishuSyncStatusResponse, error) {
	cfg := loadFeishuRuntimeConfig(ctx, s.settings)

	deptCount, err := s.repo.CountDepartments(ctx)
	if err != nil {
		return nil, err
	}
	empCount, err := s.repo.CountEmployees(ctx)
	if err != nil {
		return nil, err
	}
	missingCount, err := s.repo.CountMissingEmployees(ctx)
	if err != nil {
		return nil, err
	}
	latest, err := s.repo.LatestSyncRun(ctx)
	if err != nil {
		return nil, err
	}
	running, err := s.repo.HasRunningSyncRun(ctx)
	if err != nil {
		return nil, err
	}

	return &types.FeishuSyncStatusResponse{
		Configured:     cfg.configured(),
		Enabled:        cfg.SyncEnabled,
		Schedule:       cfg.SyncSchedule,
		Region:         cfg.Region,
		AutoProvision:  cfg.AutoProvision,
		AutoDisable:    cfg.AutoDisable,
		Running:        running,
		LastRun:        latest,
		DepartmentSize: int(deptCount),
		EmployeeSize:   int(empCount),
		MissingSize:    int(missingCount),
	}, nil
}

// Overview 返回部门树与分页员工列表。
func (s *FeishuOrgSyncService) Overview(
	ctx context.Context, query *types.FeishuEmployeeQuery,
) (*types.FeishuOrgOverview, error) {
	departments, err := s.repo.ListDepartments(ctx)
	if err != nil {
		return nil, err
	}
	employees, total, err := s.repo.ListEmployees(ctx, query)
	if err != nil {
		return nil, err
	}
	if err := s.attachLocalAccountState(ctx, employees); err != nil {
		return nil, err
	}

	page, pageSize := 1, 20
	if query != nil {
		if query.Page > 0 {
			page = query.Page
		}
		if query.PageSize > 0 {
			pageSize = query.PageSize
		}
	}
	return &types.FeishuOrgOverview{
		Departments: departments,
		Employees:   employees,
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
	}, nil
}

// attachLocalAccountState 为当前页员工批量补齐本地账号启用状态，避免逐行查询。
func (s *FeishuOrgSyncService) attachLocalAccountState(
	ctx context.Context, employees []*types.FeishuEmployee,
) error {
	ids := make([]string, 0, len(employees))
	seen := make(map[string]struct{}, len(employees))
	for _, employee := range employees {
		if employee.LocalUserID == "" {
			continue
		}
		if _, ok := seen[employee.LocalUserID]; ok {
			continue
		}
		seen[employee.LocalUserID] = struct{}{}
		ids = append(ids, employee.LocalUserID)
	}
	if len(ids) == 0 {
		return nil
	}

	users, err := s.users.GetUsersByIDs(ctx, ids)
	if err != nil {
		return err
	}
	for _, employee := range employees {
		user, ok := users[employee.LocalUserID]
		if !ok || user == nil {
			continue
		}
		active := user.IsActive
		employee.LocalIsActive = &active
	}
	return nil
}

// ListRuns 返回最近的同步记录。
func (s *FeishuOrgSyncService) ListRuns(ctx context.Context, limit int) ([]*types.FeishuSyncRun, error) {
	return s.repo.ListSyncRuns(ctx, limit)
}

// mergeUsers 把同一 open_id 在多个部门的记录合并，保留最完整的一份并合并部门集合。
func mergeUsers(target map[string]*feishuapi.User, users []*feishuapi.User, departmentID string) {
	for _, user := range users {
		if user == nil || user.OpenID == "" {
			continue
		}
		if existing, ok := target[user.OpenID]; ok {
			if !feishuContainsString(existing.DepartmentIDs, departmentID) {
				existing.DepartmentIDs = append(existing.DepartmentIDs, departmentID)
			}
			continue
		}
		if !feishuContainsString(user.DepartmentIDs, departmentID) {
			user.DepartmentIDs = append(user.DepartmentIDs, departmentID)
		}
		target[user.OpenID] = user
	}
}

func feishuContainsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// departmentPath 生成可读路径（形如 /总部/研发中心），缺失父节点时退化为自身名称。
func departmentPath(dept *feishuapi.Department, byID map[string]*feishuapi.Department) string {
	names := make([]string, 0, 4)
	current := dept
	for depth := 0; current != nil && depth < 16; depth++ {
		if current.Name != "" {
			names = append([]string{current.Name}, names...)
		}
		parentID := current.ParentDepartment
		if parentID == "" || parentID == "0" {
			break
		}
		current = byID[parentID]
	}
	return "/" + strings.Join(names, "/")
}

// departmentDepth 计算部门层级，根部门下的第一级为 1。
func departmentDepth(dept *feishuapi.Department, byID map[string]*feishuapi.Department) int {
	depth := 1
	current := dept
	for i := 0; i < 16; i++ {
		parentID := current.ParentDepartment
		if parentID == "" || parentID == "0" {
			break
		}
		parent, ok := byID[parentID]
		if !ok {
			break
		}
		depth++
		current = parent
	}
	return depth
}
