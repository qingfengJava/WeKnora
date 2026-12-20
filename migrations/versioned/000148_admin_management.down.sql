-- S21 down: drop skill_shares / platform_config_policies and the new
-- permission points.
DELETE FROM platform_role_permissions
WHERE permission_code IN ('admin.policy.read', 'admin.policy.write', 'admin.skill.read', 'admin.skill.write');

DELETE FROM platform_permissions
WHERE code IN ('admin.policy.read', 'admin.policy.write', 'admin.skill.read', 'admin.skill.write');

DROP TABLE IF EXISTS skill_shares;
DROP TABLE IF EXISTS platform_config_policies;
