package interfaces

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

// FeishuRepository 持久化飞书身份、通讯录镜像与同步记录。
// 所有方法都是平台级（无 tenant_id），由平台权限守卫保护。
type FeishuRepository interface {
	// Departments.
	UpsertDepartment(ctx context.Context, dept *types.FeishuDepartment) error
	ListDepartments(ctx context.Context) ([]*types.FeishuDepartment, error)
	CountDepartments(ctx context.Context) (int64, error)

	// Employees.
	UpsertEmployee(ctx context.Context, employee *types.FeishuEmployee) error
	GetEmployeeByOpenID(ctx context.Context, openID string) (*types.FeishuEmployee, error)
	ListEmployees(ctx context.Context, query *types.FeishuEmployeeQuery) ([]*types.FeishuEmployee, int64, error)
	// ListAllEmployees returns the whole mirror without pagination, for
	// batch reconciliation (department org provisioning, phase 3 S16).
	ListAllEmployees(ctx context.Context) ([]*types.FeishuEmployee, error)
	CountEmployees(ctx context.Context) (int64, error)
	CountMissingEmployees(ctx context.Context) (int64, error)
	// MarkMissingExcept 把本次同步未出现的员工标记为 missing_at，返回受影响的记录。
	MarkMissingExcept(ctx context.Context, seenOpenIDs []string, now time.Time) ([]*types.FeishuEmployee, error)
	BindEmployeeLocalUser(ctx context.Context, openID, userID string) error

	// Identities.
	UpsertIdentity(ctx context.Context, identity *types.UserIdentity) error
	GetIdentity(ctx context.Context, provider, externalID string) (*types.UserIdentity, error)
	GetIdentityByUnionID(ctx context.Context, provider, unionID string) (*types.UserIdentity, error)
	GetIdentityByEmployeeNo(ctx context.Context, provider, employeeNo string) (*types.UserIdentity, error)
	GetIdentityByUserID(ctx context.Context, provider, userID string) (*types.UserIdentity, error)
	TouchIdentityLogin(ctx context.Context, id string, at time.Time) error

	// Sync runs.
	CreateSyncRun(ctx context.Context, run *types.FeishuSyncRun) error
	UpdateSyncRun(ctx context.Context, run *types.FeishuSyncRun) error
	HasRunningSyncRun(ctx context.Context) (bool, error)
	LatestSyncRun(ctx context.Context) (*types.FeishuSyncRun, error)
	ListSyncRuns(ctx context.Context, limit int) ([]*types.FeishuSyncRun, error)
}

// FeishuAuthService 负责飞书授权码登录：生成授权地址、回调换取身份、签发本地 JWT。
type FeishuAuthService interface {
	// Config 返回登录页需要的开关与展示名（绝不返回 app_secret）。
	Config(ctx context.Context) (*types.FeishuConfigResponse, error)
	// AuthorizationURL 生成带签名 state 的飞书授权地址。
	AuthorizationURL(ctx context.Context, redirectURI string) (*types.OIDCAuthURLResponse, error)
	// Login 用授权码换取飞书身份并签发本地登录态；未匹配到本地账号且未开启
	// 自动建号时返回业务错误（不建号）。
	Login(ctx context.Context, code, redirectURI string) (*types.OIDCCallbackResponse, error)
}

// FeishuOrgSyncService 负责通讯录全量同步、离职比对停用与后台状态查询。
type FeishuOrgSyncService interface {
	// RunSync 同步执行一次全量同步（定时任务直接调用）。
	RunSync(ctx context.Context, trigger, operatorID string) (*types.FeishuSyncRun, error)
	// StartAsyncSync 创建运行记录后在后台执行，供「立即同步」按钮使用。
	StartAsyncSync(ctx context.Context, trigger, operatorID string) (*types.FeishuSyncRun, error)
	Status(ctx context.Context) (*types.FeishuSyncStatusResponse, error)
	Overview(ctx context.Context, query *types.FeishuEmployeeQuery) (*types.FeishuOrgOverview, error)
	ListRuns(ctx context.Context, limit int) ([]*types.FeishuSyncRun, error)
}
