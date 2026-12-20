-- S22: platform skill catalog (platform-published skills workspaces may adopt)
-- and the new admin permission points for workspace/quality/evaluation pages.
CREATE TABLE IF NOT EXISTS platform_skill_catalog (
    id            VARCHAR(36)  PRIMARY KEY,
    name          VARCHAR(255) NOT NULL,
    version       VARCHAR(64)  NOT NULL DEFAULT '',
    category      VARCHAR(64)  NOT NULL DEFAULT '',
    description   TEXT         NOT NULL DEFAULT '',
    instructions  TEXT         NOT NULL DEFAULT '',
    bundle_ref    VARCHAR(1024) NOT NULL DEFAULT '',
    bundle_sha256 VARCHAR(64)  NOT NULL DEFAULT '',
    enabled       BOOLEAN      NOT NULL DEFAULT TRUE,
    created_by    VARCHAR(64)  NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at    TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_platform_skill_catalog_name
    ON platform_skill_catalog (name, version) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_platform_skill_catalog_enabled
    ON platform_skill_catalog (enabled);

COMMENT ON TABLE platform_skill_catalog IS 'Platform-published skills available to workspaces (S22).';
COMMENT ON COLUMN platform_skill_catalog.enabled IS 'Disabled skills stay listed for existing adopters but cannot be newly adopted.';

INSERT INTO platform_permissions (code, name, category, description) VALUES
    ('admin.workspace.read', '查看空间与产物', 'workspace', '查看空间列表与空间详情产物聚合'),
    ('admin.quality.read',   '查看检索质量',   'quality',   '查看质量概览、失败样本、反馈与工单'),
    ('admin.quality.write',  '管理检索质量',   'quality',   '创建/处理质量问题工单并验证处置结果'),
    ('admin.eval.read',      '查看评估中心',   'quality',   '查看评估数据集、任务与对比结果'),
    ('admin.eval.write',     '管理评估中心',   'quality',   '维护评估数据集、用例并发起评估任务')
ON CONFLICT (code) DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_super_admin', code FROM platform_permissions
WHERE code IN ('admin.workspace.read', 'admin.quality.read', 'admin.quality.write', 'admin.eval.read', 'admin.eval.write')
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_operator', code FROM platform_permissions
WHERE code IN ('admin.workspace.read', 'admin.quality.read', 'admin.quality.write', 'admin.eval.read', 'admin.eval.write')
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_auditor', code FROM platform_permissions
WHERE code IN ('admin.workspace.read', 'admin.quality.read', 'admin.eval.read')
ON CONFLICT DO NOTHING;
