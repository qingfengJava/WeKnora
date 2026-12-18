-- Phase 3 S17: platform model open/close switch (sqlite mirror of 000146).
ALTER TABLE models ADD COLUMN platform_enabled BOOLEAN NOT NULL DEFAULT 1;

INSERT OR IGNORE INTO platform_permissions (code, name, category, description) VALUES
    ('admin.model.read',  '查看模型中心', 'model', '平台模型目录与个人接入盘点'),
    ('admin.model.write', '管理模型中心', 'model', '平台模型增改与开放/关闭（仅超管）');

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_super_admin', code FROM platform_permissions
WHERE code IN ('admin.model.read', 'admin.model.write');

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_operator', 'admin.model.read';

INSERT OR IGNORE INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_auditor', 'admin.model.read';