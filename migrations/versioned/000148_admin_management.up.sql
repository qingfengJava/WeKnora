-- S21: platform config policies (defaults + field locks), skill department
-- shares and the new admin permission points for the redesigned console.
CREATE TABLE IF NOT EXISTS platform_config_policies (
    id            VARCHAR(64) PRIMARY KEY,
    config_key    VARCHAR(64) NOT NULL,
    scope_type    VARCHAR(16) NOT NULL DEFAULT 'platform',
    scope_id      VARCHAR(64) NOT NULL DEFAULT '',
    value         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    locked_fields JSONB       NOT NULL DEFAULT '[]'::jsonb,
    enabled       BOOLEAN     NOT NULL DEFAULT TRUE,
    updated_by    VARCHAR(64) NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_platform_config_policies_scope UNIQUE (config_key, scope_type, scope_id)
);

CREATE INDEX IF NOT EXISTS idx_platform_config_policies_key
    ON platform_config_policies (config_key);

COMMENT ON TABLE platform_config_policies IS 'Platform default config policies with field-level locks; scope_type platform/department/tenant.';
COMMENT ON COLUMN platform_config_policies.locked_fields IS 'Fields locked against tenant edits; ["*"] locks the whole block.';

CREATE TABLE IF NOT EXISTS skill_shares (
    id              VARCHAR(64) PRIMARY KEY,
    tenant_id       BIGINT      NOT NULL,
    skill_name      VARCHAR(255) NOT NULL,
    organization_id VARCHAR(64) NOT NULL,
    permission      VARCHAR(16) NOT NULL DEFAULT 'viewer',
    shared_by       VARCHAR(64) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_skill_shares_active
    ON skill_shares (tenant_id, skill_name, organization_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_skill_shares_org ON skill_shares (organization_id);

COMMENT ON TABLE skill_shares IS 'Department grants for workspace skill catalog entries (admin console S21).';

INSERT INTO platform_permissions (code, name, category, description) VALUES
    ('admin.policy.read',  '查看平台配置策略', 'policy', '查看平台默认配置下发与锁定策略'),
    ('admin.policy.write', '管理平台配置策略', 'policy', '下发/修改/删除平台默认配置与字段级锁定'),
    ('admin.skill.read',   '查看技能治理', 'skill', '跨空间技能目录、安装与使用盘点'),
    ('admin.skill.write',  '管理技能治理', 'skill', '技能启停、开放给部门、绑定到智能体')
ON CONFLICT (code) DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_super_admin', code FROM platform_permissions
WHERE code IN ('admin.policy.read', 'admin.policy.write', 'admin.skill.read', 'admin.skill.write')
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_operator', code FROM platform_permissions
WHERE code IN ('admin.policy.read', 'admin.skill.read', 'admin.skill.write')
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_auditor', code FROM platform_permissions
WHERE code IN ('admin.policy.read', 'admin.skill.read')
ON CONFLICT DO NOTHING;
