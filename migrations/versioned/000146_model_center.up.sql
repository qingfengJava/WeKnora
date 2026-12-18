-- Phase 3 S17: platform model open/close switch + model-center permission points.
-- Closing a builtin model only affects NEW selections; existing references
-- keep working (design D5/F9). The YAML loader upsert column list does not
-- include platform_enabled, so reconciles never reset the switch.
ALTER TABLE models ADD COLUMN IF NOT EXISTS platform_enabled BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN models.platform_enabled IS 'Platform open switch for builtin models; closed models disappear from tenant model pickers but keep serving existing references.';

INSERT INTO platform_permissions (code, name, category, description) VALUES
    ('admin.model.read',  '查看模型中心', 'model', '平台模型目录与个人接入盘点'),
    ('admin.model.write', '管理模型中心', 'model', '平台模型增改与开放/关闭（仅超管）')
ON CONFLICT (code) DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_super_admin', code FROM platform_permissions
WHERE code IN ('admin.model.read', 'admin.model.write')
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_operator', 'admin.model.read'
ON CONFLICT DO NOTHING;

INSERT INTO platform_role_permissions (role_code, permission_code)
SELECT 'platform_auditor', 'admin.model.read'
ON CONFLICT DO NOTHING;