-- S22: sqlite mirror of 000149 (platform skill catalog + new permission points).
CREATE TABLE IF NOT EXISTS platform_skill_catalog (
    id            VARCHAR(36)  PRIMARY KEY,
    name          VARCHAR(255) NOT NULL,
    version       VARCHAR(64)  NOT NULL DEFAULT '',
    category      VARCHAR(64)  NOT NULL DEFAULT '',
    description   TEXT         NOT NULL DEFAULT '',
    instructions  TEXT         NOT NULL DEFAULT '',
    bundle_ref    VARCHAR(1024) NOT NULL DEFAULT '',
    bundle_sha256 VARCHAR(64)  NOT NULL DEFAULT '',
    enabled       BOOLEAN      NOT NULL DEFAULT 1,
    created_by    VARCHAR(64)  NOT NULL DEFAULT '',
    created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at    DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_platform_skill_catalog_name
    ON platform_skill_catalog (name, version) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_platform_skill_catalog_enabled
    ON platform_skill_catalog (enabled);

INSERT OR IGNORE INTO platform_permissions (code, name, category, description) VALUES
    ('admin.workspace.read', '查看空间与产物', 'workspace', '查看空间列表与空间详情产物聚合'),
    ('admin.quality.read',   '查看检索质量',   'quality',   '查看质量概览、失败样本、反馈与工单'),
    ('admin.quality.write',  '管理检索质量',   'quality',   '创建/处理质量问题工单并验证处置结果'),
    ('admin.eval.read',      '查看评估中心',   'quality',   '查看评估数据集、任务与对比结果'),
    ('admin.eval.write',     '管理评估中心',   'quality',   '维护评估数据集、用例并发起评估任务');

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_super_admin', code FROM platform_permissions
WHERE code IN ('admin.workspace.read', 'admin.quality.read', 'admin.quality.write', 'admin.eval.read', 'admin.eval.write');

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_operator', code FROM platform_permissions
WHERE code IN ('admin.workspace.read', 'admin.quality.read', 'admin.quality.write', 'admin.eval.read', 'admin.eval.write');

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_auditor', code FROM platform_permissions
WHERE code IN ('admin.workspace.read', 'admin.quality.read', 'admin.eval.read');
