-- 下线平台配置策略（配置与锁定）与策略变更单：sqlite mirror of 000153。
DROP TABLE IF EXISTS quality_policy_changes;
DROP TABLE IF EXISTS platform_config_policies;

DELETE FROM platform_role_permissions
WHERE permission_code IN ('admin.policy.read', 'admin.policy.write');

DELETE FROM platform_permissions
WHERE code IN ('admin.policy.read', 'admin.policy.write');
