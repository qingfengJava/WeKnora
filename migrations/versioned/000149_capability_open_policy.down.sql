-- S22 down: drop platform skill catalog and the new permission points.
DELETE FROM platform_role_permissions
WHERE permission_code IN ('admin.workspace.read', 'admin.quality.read', 'admin.quality.write', 'admin.eval.read', 'admin.eval.write');

DELETE FROM platform_permissions
WHERE code IN ('admin.workspace.read', 'admin.quality.read', 'admin.quality.write', 'admin.eval.read', 'admin.eval.write');

DROP TABLE IF EXISTS platform_skill_catalog;
