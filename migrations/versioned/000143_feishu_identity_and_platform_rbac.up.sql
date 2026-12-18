-- Migration: 000143_feishu_identity_and_platform_rbac
--
-- 两个绑定交付的能力：
--
--   1. 飞书（Lark）身份体系
--      - user_identities：本地账号与外部身份（open_id / union_id / 工号 / 邮箱）的映射。
--        登录时先按身份找回本地账号，未命中才走“同步建号”或拒绝，避免重复建号。
--      - feishu_departments / feishu_employees：通讯录镜像。employees 是权威快照，
--        未在本次同步出现的员工置 missing_at，用于“离职自动停用”比对。
--      - feishu_sync_runs：每次同步的执行记录（触发方式、计数、错误），
--        既做运维可观测，也做单实例防重入判据。
--
--   2. 平台级 RBAC（与租户 Owner/Admin/Contributor/Viewer 完全正交）
--      - platform_permissions：权限点（菜单 + 操作），前后端共用同一套 code。
--      - platform_roles / platform_role_permissions：角色与角色-权限。
--      - platform_user_roles：用户-角色。is_system_admin 仍保留为超级绕过。
--
-- 所有表均为平台级（无 tenant_id）；空间隔离继续由 tenant_members 承担。

DO $$ BEGIN RAISE NOTICE '[Migration 000143] Creating user_identities...'; END $$;

CREATE TABLE IF NOT EXISTS user_identities (
    id             VARCHAR(36) PRIMARY KEY,
    user_id        VARCHAR(36) NOT NULL,
    provider       VARCHAR(32) NOT NULL,
    external_id    VARCHAR(128) NOT NULL,
    union_id       VARCHAR(128) NOT NULL DEFAULT '',
    employee_no    VARCHAR(64) NOT NULL DEFAULT '',
    email          VARCHAR(255) NOT NULL DEFAULT '',
    mobile         VARCHAR(64) NOT NULL DEFAULT '',
    display_name   VARCHAR(128) NOT NULL DEFAULT '',
    department_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    raw            JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_login_at  TIMESTAMP WITH TIME ZONE,
    created_at     TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_user_identities_provider_external
    ON user_identities (provider, external_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_user_identities_user_provider
    ON user_identities (user_id, provider);

-- 工号允许为空（本地账号、测试账号），因此用部分唯一索引：空串不参与约束，
-- 与 users_email_key 这类裸 UNIQUE 的差异是这里必须允许大量空值。
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_identities_provider_employee_no
    ON user_identities (provider, employee_no)
    WHERE employee_no <> '';

CREATE INDEX IF NOT EXISTS idx_user_identities_union_id ON user_identities (union_id);

DO $$ BEGIN RAISE NOTICE '[Migration 000143] Creating feishu_departments / feishu_employees...'; END $$;

CREATE TABLE IF NOT EXISTS feishu_departments (
    department_id VARCHAR(64) PRIMARY KEY,
    parent_id     VARCHAR(64) NOT NULL DEFAULT '0',
    name          VARCHAR(255) NOT NULL DEFAULT '',
    path          VARCHAR(1024) NOT NULL DEFAULT '',
    depth         INTEGER NOT NULL DEFAULT 0,
    member_count  INTEGER NOT NULL DEFAULT 0,
    raw           JSONB NOT NULL DEFAULT '{}'::jsonb,
    synced_at     TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at    TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_feishu_departments_parent ON feishu_departments (parent_id);

CREATE TABLE IF NOT EXISTS feishu_employees (
    id                VARCHAR(36) PRIMARY KEY,
    open_id           VARCHAR(128) NOT NULL,
    union_id          VARCHAR(128) NOT NULL DEFAULT '',
    feishu_user_id    VARCHAR(64) NOT NULL DEFAULT '',
    employee_no       VARCHAR(64) NOT NULL DEFAULT '',
    name              VARCHAR(128) NOT NULL DEFAULT '',
    en_name           VARCHAR(128) NOT NULL DEFAULT '',
    email             VARCHAR(255) NOT NULL DEFAULT '',
    mobile            VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url        VARCHAR(500) NOT NULL DEFAULT '',
    department_ids    JSONB NOT NULL DEFAULT '[]'::jsonb,
    leader_user_id    VARCHAR(64) NOT NULL DEFAULT '',
    job_title         VARCHAR(128) NOT NULL DEFAULT '',
    is_activated      BOOLEAN NOT NULL DEFAULT TRUE,
    is_resigned       BOOLEAN NOT NULL DEFAULT FALSE,
    local_user_id     VARCHAR(36) NOT NULL DEFAULT '',
    -- 本次同步未出现时写入；再次出现则清空。只有非空的记录才参与离职停用。
    missing_at        TIMESTAMP WITH TIME ZONE,
    synced_at         TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at        TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_feishu_employees_open_id ON feishu_employees (open_id);
CREATE INDEX IF NOT EXISTS idx_feishu_employees_employee_no ON feishu_employees (employee_no);
CREATE INDEX IF NOT EXISTS idx_feishu_employees_local_user ON feishu_employees (local_user_id);
CREATE INDEX IF NOT EXISTS idx_feishu_employees_missing_at ON feishu_employees (missing_at);

DO $$ BEGIN RAISE NOTICE '[Migration 000143] Creating feishu_sync_runs...'; END $$;

CREATE TABLE IF NOT EXISTS feishu_sync_runs (
    id               VARCHAR(36) PRIMARY KEY,
    trigger          VARCHAR(32) NOT NULL DEFAULT 'manual',
    status           VARCHAR(32) NOT NULL DEFAULT 'running',
    operator_id      VARCHAR(36) NOT NULL DEFAULT '',
    department_count INTEGER NOT NULL DEFAULT 0,
    employee_count   INTEGER NOT NULL DEFAULT 0,
    created_count    INTEGER NOT NULL DEFAULT 0,
    updated_count    INTEGER NOT NULL DEFAULT 0,
    disabled_count   INTEGER NOT NULL DEFAULT 0,
    skipped_count    INTEGER NOT NULL DEFAULT 0,
    error_message    TEXT NOT NULL DEFAULT '',
    started_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at      TIMESTAMP WITH TIME ZONE,
    created_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_feishu_sync_runs_status ON feishu_sync_runs (status);

DO $$ BEGIN RAISE NOTICE '[Migration 000143] Creating platform RBAC tables...'; END $$;

CREATE TABLE IF NOT EXISTS platform_permissions (
    code        VARCHAR(128) PRIMARY KEY,
    name        VARCHAR(128) NOT NULL,
    category    VARCHAR(64) NOT NULL DEFAULT 'general',
    description TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS platform_roles (
    id          VARCHAR(36) PRIMARY KEY,
    code        VARCHAR(64) NOT NULL UNIQUE,
    name        VARCHAR(128) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS platform_role_permissions (
    role_code       VARCHAR(64) NOT NULL,
    permission_code VARCHAR(128) NOT NULL,
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_code, permission_code)
);

CREATE TABLE IF NOT EXISTS platform_user_roles (
    id         VARCHAR(36) PRIMARY KEY,
    user_id    VARCHAR(36) NOT NULL,
    role_code  VARCHAR(64) NOT NULL,
    granted_by VARCHAR(36) NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_platform_user_roles_user_role
    ON platform_user_roles (user_id, role_code);
CREATE INDEX IF NOT EXISTS idx_platform_user_roles_role ON platform_user_roles (role_code);

DO $$ BEGIN RAISE NOTICE '[Migration 000143] Seeding permissions and built-in roles...'; END $$;

INSERT INTO platform_permissions (code, name, category, description) VALUES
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
    ('admin.feishu.write',   '管理飞书接入', 'feishu',   '保存飞书凭据、立即同步')
ON CONFLICT (code) DO NOTHING;

INSERT INTO platform_roles (id, code, name, description, is_builtin) VALUES
    ('role-plat-superadmin', 'platform_super_admin', '平台超级管理员', '拥有平台全部权限，与 is_system_admin 等效', TRUE),
    ('role-plat-operator',   'platform_operator',    '平台运营',       '可治理资源、空间与用户，不可改动角色与全局配置', TRUE),
    ('role-plat-auditor',    'platform_auditor',     '平台审计员',     '全部只读，用于合规巡检', TRUE)
ON CONFLICT (code) DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_super_admin', code FROM platform_permissions
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_operator', code FROM platform_permissions
WHERE code NOT IN ('admin.rbac.write', 'admin.setting.write')
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_auditor', code FROM platform_permissions
WHERE code LIKE '%.read'
ON CONFLICT DO NOTHING;

DO $$ BEGIN RAISE NOTICE '[Migration 000143] Done.'; END $$;
