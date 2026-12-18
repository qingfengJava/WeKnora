-- SQLite mirror of versioned/000143. Types are simplified (TEXT instead of
-- JSONB, no COMMENT / NOTICE) but table and column names must match exactly:
-- internal/database/migration_sqlite_versioned_schema_test.go compares both
-- tracks.

CREATE TABLE IF NOT EXISTS user_identities (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL,
    provider       TEXT NOT NULL,
    external_id    TEXT NOT NULL,
    union_id       TEXT NOT NULL DEFAULT '',
    employee_no    TEXT NOT NULL DEFAULT '',
    email          TEXT NOT NULL DEFAULT '',
    mobile         TEXT NOT NULL DEFAULT '',
    display_name   TEXT NOT NULL DEFAULT '',
    department_ids TEXT NOT NULL DEFAULT '[]',
    raw            TEXT NOT NULL DEFAULT '{}',
    last_login_at  DATETIME,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_user_identities_provider_external
    ON user_identities (provider, external_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_identities_user_provider
    ON user_identities (user_id, provider);
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_identities_provider_employee_no
    ON user_identities (provider, employee_no)
    WHERE employee_no <> '';
CREATE INDEX IF NOT EXISTS idx_user_identities_union_id ON user_identities (union_id);

CREATE TABLE IF NOT EXISTS feishu_departments (
    department_id TEXT PRIMARY KEY,
    parent_id     TEXT NOT NULL DEFAULT '0',
    name          TEXT NOT NULL DEFAULT '',
    path          TEXT NOT NULL DEFAULT '',
    depth         INTEGER NOT NULL DEFAULT 0,
    member_count  INTEGER NOT NULL DEFAULT 0,
    raw           TEXT NOT NULL DEFAULT '{}',
    synced_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_feishu_departments_parent ON feishu_departments (parent_id);

CREATE TABLE IF NOT EXISTS feishu_employees (
    id             TEXT PRIMARY KEY,
    open_id        TEXT NOT NULL,
    union_id       TEXT NOT NULL DEFAULT '',
    feishu_user_id TEXT NOT NULL DEFAULT '',
    employee_no    TEXT NOT NULL DEFAULT '',
    name           TEXT NOT NULL DEFAULT '',
    en_name        TEXT NOT NULL DEFAULT '',
    email          TEXT NOT NULL DEFAULT '',
    mobile         TEXT NOT NULL DEFAULT '',
    avatar_url     TEXT NOT NULL DEFAULT '',
    department_ids TEXT NOT NULL DEFAULT '[]',
    leader_user_id TEXT NOT NULL DEFAULT '',
    job_title      TEXT NOT NULL DEFAULT '',
    is_activated   BOOLEAN NOT NULL DEFAULT TRUE,
    is_resigned    BOOLEAN NOT NULL DEFAULT FALSE,
    local_user_id  TEXT NOT NULL DEFAULT '',
    missing_at     DATETIME,
    synced_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_feishu_employees_open_id ON feishu_employees (open_id);
CREATE INDEX IF NOT EXISTS idx_feishu_employees_employee_no ON feishu_employees (employee_no);
CREATE INDEX IF NOT EXISTS idx_feishu_employees_local_user ON feishu_employees (local_user_id);
CREATE INDEX IF NOT EXISTS idx_feishu_employees_missing_at ON feishu_employees (missing_at);

CREATE TABLE IF NOT EXISTS feishu_sync_runs (
    id               TEXT PRIMARY KEY,
    trigger          TEXT NOT NULL DEFAULT 'manual',
    status           TEXT NOT NULL DEFAULT 'running',
    operator_id      TEXT NOT NULL DEFAULT '',
    department_count INTEGER NOT NULL DEFAULT 0,
    employee_count   INTEGER NOT NULL DEFAULT 0,
    created_count    INTEGER NOT NULL DEFAULT 0,
    updated_count    INTEGER NOT NULL DEFAULT 0,
    disabled_count   INTEGER NOT NULL DEFAULT 0,
    skipped_count    INTEGER NOT NULL DEFAULT 0,
    error_message    TEXT NOT NULL DEFAULT '',
    started_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at      DATETIME,
    created_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_feishu_sync_runs_status ON feishu_sync_runs (status);

CREATE TABLE IF NOT EXISTS platform_permissions (
    code        TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    category    TEXT NOT NULL DEFAULT 'general',
    description TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS platform_roles (
    id          TEXT PRIMARY KEY,
    code        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS platform_role_permissions (
    role_code       TEXT NOT NULL,
    permission_code TEXT NOT NULL,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_code, permission_code)
);

CREATE TABLE IF NOT EXISTS platform_user_roles (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    role_code  TEXT NOT NULL,
    granted_by TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_platform_user_roles_user_role
    ON platform_user_roles (user_id, role_code);
CREATE INDEX IF NOT EXISTS idx_platform_user_roles_role ON platform_user_roles (role_code);

INSERT OR IGNORE INTO platform_permissions (code, name, category, description) VALUES
    ('admin.overview.read',  '查看平台总览', 'overview', '总览页统计卡片'),
    ('admin.resource.read',  '查看资源治理', 'resource', '跨空间知识库/智能体/技能清单'),
    ('admin.resource.write', '管理资源治理', 'resource', '跨空间资源写操作'),
    ('admin.binding.read',   '查看绑定治理', 'binding',  '知识库与智能体绑定关系'),
    ('admin.binding.write',  '管理绑定治理', 'binding',  '解绑、修复绑定'),
    ('admin.tenant.read',    '查看空间治理', 'tenant',   '空间清单、用量与配额'),
    ('admin.tenant.write',   '管理空间治理', 'tenant',   '调整配额、停用空间'),
    ('admin.user.read',      '查看用户与组织', 'user',   '本地用户、飞书通讯录、同步记录'),
    ('admin.user.write',     '管理用户与组织', 'user',   '停用账号、分配空间、触发同步'),
    ('admin.audit.read',     '查看审计中心', 'audit',    '平台级审计日志'),
    ('admin.setting.read',   '查看平台设置', 'setting',  '只读查看系统配置'),
    ('admin.setting.write',  '修改平台设置', 'setting',  '修改系统配置与飞书应用凭据'),
    ('admin.rbac.read',      '查看角色权限', 'rbac',     '角色、权限点与授权关系'),
    ('admin.rbac.write',     '管理角色权限', 'rbac',     '新增角色、调整权限、分配角色'),
    ('admin.feishu.read',    '查看飞书接入', 'feishu',   '飞书应用配置与同步状态'),
    ('admin.feishu.write',   '管理飞书接入', 'feishu',   '保存飞书凭据、立即同步');

INSERT OR IGNORE INTO platform_roles (id, code, name, description, is_builtin) VALUES
    ('role-plat-superadmin', 'platform_super_admin', '平台超级管理员', '拥有平台全部权限，与 is_system_admin 等效', TRUE),
    ('role-plat-operator',   'platform_operator',    '平台运营',       '可治理资源、空间与用户，不可改动角色与全局配置', TRUE),
    ('role-plat-auditor',    'platform_auditor',     '平台审计员',     '全部只读，用于合规巡检', TRUE);

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_super_admin', code FROM platform_permissions;

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_operator', code FROM platform_permissions
WHERE code NOT IN ('admin.rbac.write', 'admin.setting.write');

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_auditor', code FROM platform_permissions
WHERE code LIKE '%.read';
