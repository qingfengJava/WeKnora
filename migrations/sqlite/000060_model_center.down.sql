DELETE FROM platform_role_permissions WHERE permission_code IN ('admin.model.read', 'admin.model.write');
DELETE FROM platform_permissions WHERE code IN ('admin.model.read', 'admin.model.write');
ALTER TABLE models DROP COLUMN platform_enabled;