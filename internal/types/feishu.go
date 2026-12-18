package types

import "time"

// 飞书身份提供方标识。lark 与 feishu 使用不同的 API 域名，但身份语义一致，
// 因此只区分记录来源，不区分账号体系。
const (
	IdentityProviderFeishu = "feishu"
	IdentityProviderLark   = "lark"
)

// 飞书同步任务状态与触发方式。
const (
	FeishuSyncStatusRunning   = "running"
	FeishuSyncStatusSucceeded = "succeeded"
	FeishuSyncStatusFailed    = "failed"

	FeishuSyncTriggerManual   = "manual"
	FeishuSyncTriggerSchedule = "schedule"
)

// UserIdentity 是本地账号与外部身份（飞书 open_id / union_id / 工号 / 邮箱）的
// 映射表。一个本地账号在同一 provider 下最多一条身份记录；飞书登录先按
// (provider, open_id) 查找，再退到工号与邮箱，命中后直接签发本地 JWT。
type UserIdentity struct {
	ID            string      `json:"id"             gorm:"type:varchar(36);primaryKey"`
	UserID        string      `json:"user_id"        gorm:"type:varchar(36);not null;index"`
	Provider      string      `json:"provider"       gorm:"type:varchar(32);not null"`
	ExternalID    string      `json:"external_id"    gorm:"type:varchar(128);not null"`
	UnionID       string      `json:"union_id"       gorm:"type:varchar(128);not null;default:''"`
	EmployeeNo    string      `json:"employee_no"    gorm:"type:varchar(64);not null;default:''"`
	Email         string      `json:"email"          gorm:"type:varchar(255);not null;default:''"`
	Mobile        string      `json:"mobile"         gorm:"type:varchar(64);not null;default:''"`
	DisplayName   string      `json:"display_name"   gorm:"type:varchar(128);not null;default:''"`
	DepartmentIDs StringArray `json:"department_ids" gorm:"type:jsonb;not null;default:'[]'"`
	Raw           JSONMap     `json:"raw"            gorm:"type:jsonb;not null;default:'{}'"`
	LastLoginAt   *time.Time  `json:"last_login_at"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

// TableName pins the identity table name; GORM would otherwise pluralise to
// user_identities anyway, but being explicit keeps migrations and code aligned.
func (UserIdentity) TableName() string {
	return "user_identities"
}

// FeishuDepartment is the mirrored node of the Feishu department tree.
// DepartmentID is Feishu's open_department_id (stable across app reinstalls
// of the same tenant), parent "0" is the tenant root.
type FeishuDepartment struct {
	DepartmentID string    `json:"department_id" gorm:"column:department_id;type:varchar(64);primaryKey"`
	ParentID     string    `json:"parent_id"     gorm:"type:varchar(64);not null;default:'0'"`
	Name         string    `json:"name"          gorm:"type:varchar(255);not null;default:''"`
	Path         string    `json:"path"          gorm:"type:varchar(1024);not null;default:''"`
	Depth        int       `json:"depth"         gorm:"not null;default:0"`
	MemberCount  int       `json:"member_count"  gorm:"not null;default:0"`
	Raw          JSONMap   `json:"raw,omitempty" gorm:"type:jsonb;not null;default:'{}'"`
	SyncedAt     time.Time `json:"synced_at"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TableName returns the physical table for the department mirror.
func (FeishuDepartment) TableName() string {
	return "feishu_departments"
}

// FeishuEmployee is the authoritative address-book snapshot. The row exists
// even when the person never logged in, so the console can show "已同步未登录"
// and the sync job can disable accounts that disappear from the roster.
type FeishuEmployee struct {
	ID            string      `json:"id"             gorm:"type:varchar(36);primaryKey"`
	OpenID        string      `json:"open_id"        gorm:"type:varchar(128);not null"`
	UnionID       string      `json:"union_id"       gorm:"type:varchar(128);not null;default:''"`
	FeishuUserID  string      `json:"feishu_user_id" gorm:"type:varchar(64);not null;default:''"`
	EmployeeNo    string      `json:"employee_no"    gorm:"type:varchar(64);not null;default:''"`
	Name          string      `json:"name"           gorm:"type:varchar(128);not null;default:''"`
	EnName        string      `json:"en_name"        gorm:"type:varchar(128);not null;default:''"`
	Email         string      `json:"email"          gorm:"type:varchar(255);not null;default:''"`
	Mobile        string      `json:"mobile"         gorm:"type:varchar(64);not null;default:''"`
	AvatarURL     string      `json:"avatar_url"     gorm:"type:varchar(500);not null;default:''"`
	DepartmentIDs StringArray `json:"department_ids" gorm:"type:jsonb;not null;default:'[]'"`
	LeaderUserID  string      `json:"leader_user_id" gorm:"type:varchar(64);not null;default:''"`
	JobTitle      string      `json:"job_title"      gorm:"type:varchar(128);not null;default:''"`
	IsActivated   bool        `json:"is_activated"   gorm:"not null;default:true"`
	IsResigned    bool        `json:"is_resigned"    gorm:"not null;default:false"`
	LocalUserID   string      `json:"local_user_id"  gorm:"type:varchar(36);not null;default:''"`
	// LocalIsActive 是本地账号启用状态的只读投影，不落库，由控制台列表按需批量填充。
	LocalIsActive *bool      `json:"local_is_active,omitempty" gorm:"-"`
	// LocalRoles 是本地账号平台角色的只读投影，不落库，由控制台列表批量填充。
	LocalRoles    []string   `json:"local_roles,omitempty" gorm:"-"`
	MissingAt     *time.Time `json:"missing_at"`
	SyncedAt      time.Time  `json:"synced_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// TableName returns the physical table for the employee mirror.
func (FeishuEmployee) TableName() string {
	return "feishu_employees"
}

// FeishuEmployeeQuery filters the console roster listing.
type FeishuEmployeeQuery struct {
	Keyword      string
	DepartmentID string
	OnlyMissing  bool
	Page         int
	PageSize     int
}

// FeishuSyncRun is one execution of the roster sync. It doubles as the
// single-flight guard (status=running) and the console's history feed.
type FeishuSyncRun struct {
	ID              string     `json:"id"               gorm:"type:varchar(36);primaryKey"`
	Trigger         string     `json:"trigger"          gorm:"type:varchar(32);not null;default:'manual'"`
	Status          string     `json:"status"           gorm:"type:varchar(32);not null;default:'running'"`
	OperatorID      string     `json:"operator_id"      gorm:"type:varchar(36);not null;default:''"`
	DepartmentCount int        `json:"department_count" gorm:"not null;default:0"`
	EmployeeCount   int        `json:"employee_count"   gorm:"not null;default:0"`
	CreatedCount    int        `json:"created_count"    gorm:"not null;default:0"`
	UpdatedCount    int        `json:"updated_count"    gorm:"not null;default:0"`
	DisabledCount   int        `json:"disabled_count"   gorm:"not null;default:0"`
	SkippedCount    int        `json:"skipped_count"    gorm:"not null;default:0"`
	ErrorMessage    string     `json:"error_message"    gorm:"type:text;not null;default:''"`
	StartedAt       time.Time  `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// TableName returns the physical table for sync runs.
func (FeishuSyncRun) TableName() string {
	return "feishu_sync_runs"
}

// FeishuConfigResponse tells the login page whether the Feishu entry should be
// rendered. AppSecret is never returned here — only the settings API exposes
// it, and only in masked form.
type FeishuConfigResponse struct {
	Success             bool   `json:"success"`
	Enabled             bool   `json:"enabled"`
	ProviderDisplayName string `json:"provider_display_name,omitempty"`
	Region              string `json:"region,omitempty"`
	SyncEnabled         bool   `json:"sync_enabled"`
	AutoProvision       bool   `json:"auto_provision"`
}

// FeishuUserProfile is the normalised result of authen/v1/user_info plus an
// optional contact lookup for the employee number.
type FeishuUserProfile struct {
	OpenID        string   `json:"open_id"`
	UnionID       string   `json:"union_id"`
	FeishuUserID  string   `json:"user_id"`
	Name          string   `json:"name"`
	EnName        string   `json:"en_name"`
	Email         string   `json:"email"`
	EmployeeNo    string   `json:"employee_no"`
	Mobile        string   `json:"mobile"`
	AvatarURL     string   `json:"avatar_url"`
	DepartmentIDs []string `json:"department_ids"`
}

// FeishuSyncStatusResponse is the console header payload: whether the
// integration is configured, the cron expression, and the latest run.
type FeishuSyncStatusResponse struct {
	Configured     bool           `json:"configured"`
	Enabled        bool           `json:"enabled"`
	Schedule       string         `json:"schedule"`
	Region         string         `json:"region"`
	AutoProvision  bool           `json:"auto_provision"`
	AutoDisable    bool           `json:"auto_disable"`
	Running        bool           `json:"running"`
	LastRun        *FeishuSyncRun `json:"last_run,omitempty"`
	DepartmentSize int            `json:"department_size"`
	EmployeeSize   int            `json:"employee_size"`
	MissingSize    int            `json:"missing_size"`
}

// FeishuOrgOverview is the console's user & organisation landing payload.
type FeishuOrgOverview struct {
	Departments []*FeishuDepartment `json:"departments"`
	Employees   []*FeishuEmployee   `json:"employees"`
	Total       int64               `json:"total"`
	Page        int                 `json:"page"`
	PageSize    int                 `json:"page_size"`
}
