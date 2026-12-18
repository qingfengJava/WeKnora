package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// feishuRepository implements interfaces.FeishuRepository. All tables are
// platform-scoped; there is deliberately no tenant filter here.
type feishuRepository struct {
	db *gorm.DB
}

// NewFeishuRepository wires the repository into the dig container.
func NewFeishuRepository(db *gorm.DB) interfaces.FeishuRepository {
	return &feishuRepository{db: db}
}

// UpsertDepartment writes the department mirror row keyed by department_id.
// raw/created_at are preserved on conflict so operator annotations survive.
func (r *feishuRepository) UpsertDepartment(ctx context.Context, dept *types.FeishuDepartment) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "department_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"parent_id", "name", "path", "depth", "member_count", "raw", "synced_at", "updated_at",
		}),
	}).Create(dept).Error
}

// ListDepartments returns the whole mirrored tree ordered for stable rendering.
func (r *feishuRepository) ListDepartments(ctx context.Context) ([]*types.FeishuDepartment, error) {
	var rows []*types.FeishuDepartment
	err := r.db.WithContext(ctx).Order("depth ASC, department_id ASC").Find(&rows).Error
	return rows, err
}

// CountDepartments returns the mirrored department count.
func (r *feishuRepository) CountDepartments(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&types.FeishuDepartment{}).Count(&total).Error
	return total, err
}

// UpsertEmployee writes the roster snapshot keyed by open_id. missing_at is
// cleared here (not in the assignment list) by the caller when the person is
// seen again, so a returning employee becomes active on the next run.
func (r *feishuRepository) UpsertEmployee(ctx context.Context, employee *types.FeishuEmployee) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "open_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"union_id", "feishu_user_id", "employee_no", "name", "en_name", "email",
			"mobile", "avatar_url", "department_ids", "leader_user_id", "job_title",
			"is_activated", "is_resigned", "missing_at", "synced_at", "updated_at",
		}),
	}).Create(employee).Error
}

// GetEmployeeByOpenID fetches one roster row by Feishu open_id.
func (r *feishuRepository) GetEmployeeByOpenID(ctx context.Context, openID string) (*types.FeishuEmployee, error) {
	var row types.FeishuEmployee
	err := r.db.WithContext(ctx).Where("open_id = ?", openID).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// ListEmployees applies the console filters. Department filtering uses a text
// LIKE on the JSON array so the same SQL runs on Postgres and SQLite.
func (r *feishuRepository) ListAllEmployees(ctx context.Context) ([]*types.FeishuEmployee, error) {
	var rows []*types.FeishuEmployee
	err := r.db.WithContext(ctx).Order("open_id ASC").Find(&rows).Error
	return rows, err
}

func (r *feishuRepository) ListEmployees(
	ctx context.Context, query *types.FeishuEmployeeQuery,
) ([]*types.FeishuEmployee, int64, error) {
	page, pageSize := 1, 20
	if query != nil {
		if query.Page > 0 {
			page = query.Page
		}
		if query.PageSize > 0 && query.PageSize <= 200 {
			pageSize = query.PageSize
		}
	}

	q := r.db.WithContext(ctx).Model(&types.FeishuEmployee{})
	if query != nil {
		if keyword := query.Keyword; keyword != "" {
			like := "%" + keyword + "%"
			q = q.Where("name LIKE ? OR employee_no LIKE ? OR email LIKE ? OR mobile LIKE ?",
				like, like, like, like)
		}
		if query.DepartmentID != "" {
			q = q.Where("CAST(department_ids AS TEXT) LIKE ?", "%\""+query.DepartmentID+"\"%")
		}
		if query.OnlyMissing {
			q = q.Where("missing_at IS NOT NULL")
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []*types.FeishuEmployee
	err := q.Order("missing_at IS NULL DESC, employee_no ASC, name ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error
	return rows, total, err
}

// CountEmployees returns the roster size.
func (r *feishuRepository) CountEmployees(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&types.FeishuEmployee{}).Count(&total).Error
	return total, err
}

// CountMissingEmployees counts roster rows that disappeared from Feishu.
func (r *feishuRepository) CountMissingEmployees(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&types.FeishuEmployee{}).
		Where("missing_at IS NOT NULL").Count(&total).Error
	return total, err
}

// MarkMissingExcept flags every roster row that was not seen in this run.
// Returns only the newly flagged rows so the caller can disable their local
// accounts exactly once (rows already flagged are left untouched).
func (r *feishuRepository) MarkMissingExcept(
	ctx context.Context, seenOpenIDs []string, now time.Time,
) ([]*types.FeishuEmployee, error) {
	q := r.db.WithContext(ctx).Model(&types.FeishuEmployee{}).Where("missing_at IS NULL")
	if len(seenOpenIDs) > 0 {
		q = q.Where("open_id NOT IN ?", seenOpenIDs)
	}

	var pending []*types.FeishuEmployee
	if err := q.Find(&pending).Error; err != nil {
		return nil, err
	}
	if len(pending) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(pending))
	for _, row := range pending {
		ids = append(ids, row.ID)
	}
	if err := r.db.WithContext(ctx).Model(&types.FeishuEmployee{}).
		Where("id IN ?", ids).
		Updates(map[string]any{"missing_at": now, "updated_at": now}).Error; err != nil {
		return nil, err
	}
	for _, row := range pending {
		row.MissingAt = &now
		row.UpdatedAt = now
	}
	return pending, nil
}

// BindEmployeeLocalUser links a roster row to its provisioned local account.
func (r *feishuRepository) BindEmployeeLocalUser(ctx context.Context, openID, userID string) error {
	return r.db.WithContext(ctx).Model(&types.FeishuEmployee{}).
		Where("open_id = ?", openID).
		Updates(map[string]any{"local_user_id": userID, "updated_at": time.Now()}).Error
}

// UpsertIdentity writes the identity mapping keyed by (provider, external_id).
func (r *feishuRepository) UpsertIdentity(ctx context.Context, identity *types.UserIdentity) error {
	if identity.DepartmentIDs == nil {
		identity.DepartmentIDs = types.StringArray{}
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "provider"}, {Name: "external_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"user_id", "union_id", "employee_no", "email", "mobile",
			"display_name", "department_ids", "raw", "updated_at",
		}),
	}).Create(identity).Error
}

// GetIdentity looks up an identity by provider + external id.
func (r *feishuRepository) GetIdentity(
	ctx context.Context, provider, externalID string,
) (*types.UserIdentity, error) {
	var row types.UserIdentity
	err := r.db.WithContext(ctx).
		Where("provider = ? AND external_id = ?", provider, externalID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// GetIdentityByUnionID looks up an identity by Feishu union_id.
func (r *feishuRepository) GetIdentityByUnionID(
	ctx context.Context, provider, unionID string,
) (*types.UserIdentity, error) {
	if unionID == "" {
		return nil, nil
	}
	var row types.UserIdentity
	err := r.db.WithContext(ctx).
		Where("provider = ? AND union_id = ?", provider, unionID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// GetIdentityByEmployeeNo looks up an identity by provider + employee number.
func (r *feishuRepository) GetIdentityByEmployeeNo(
	ctx context.Context, provider, employeeNo string,
) (*types.UserIdentity, error) {
	if employeeNo == "" {
		return nil, nil
	}
	var row types.UserIdentity
	err := r.db.WithContext(ctx).
		Where("provider = ? AND employee_no = ?", provider, employeeNo).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// GetIdentityByUserID returns a user's identity for one provider.
func (r *feishuRepository) GetIdentityByUserID(
	ctx context.Context, provider, userID string,
) (*types.UserIdentity, error) {
	var row types.UserIdentity
	err := r.db.WithContext(ctx).
		Where("provider = ? AND user_id = ?", provider, userID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// TouchIdentityLogin records the successful SSO login timestamp.
func (r *feishuRepository) TouchIdentityLogin(ctx context.Context, id string, at time.Time) error {
	return r.db.WithContext(ctx).Model(&types.UserIdentity{}).
		Where("id = ?", id).
		Updates(map[string]any{"last_login_at": at, "updated_at": at}).Error
}

// CreateSyncRun inserts a new run row (status is set by the caller).
func (r *feishuRepository) CreateSyncRun(ctx context.Context, run *types.FeishuSyncRun) error {
	return r.db.WithContext(ctx).Create(run).Error
}

// UpdateSyncRun persists counters/status changes for an existing run.
func (r *feishuRepository) UpdateSyncRun(ctx context.Context, run *types.FeishuSyncRun) error {
	return r.db.WithContext(ctx).Model(&types.FeishuSyncRun{}).
		Where("id = ?", run.ID).
		Select("status", "department_count", "employee_count", "created_count",
			"updated_count", "disabled_count", "skipped_count", "error_message",
			"finished_at", "updated_at").
		Updates(run).Error
}

// HasRunningSyncRun reports whether a run is currently in flight. Used as the
// single-flight guard so a manual click cannot race the nightly job.
func (r *feishuRepository) HasRunningSyncRun(ctx context.Context) (bool, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&types.FeishuSyncRun{}).
		Where("status = ?", types.FeishuSyncStatusRunning).Count(&total).Error
	return total > 0, err
}

// LatestSyncRun returns the most recent run (nil when none exists yet).
func (r *feishuRepository) LatestSyncRun(ctx context.Context) (*types.FeishuSyncRun, error) {
	var row types.FeishuSyncRun
	err := r.db.WithContext(ctx).Order("started_at DESC").First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// ListSyncRuns returns the newest runs for the console history table.
func (r *feishuRepository) ListSyncRuns(ctx context.Context, limit int) ([]*types.FeishuSyncRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var rows []*types.FeishuSyncRun
	err := r.db.WithContext(ctx).Order("started_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}
