import type { TenantRole } from '@/api/tenant/members'

/**
 * 空间（工作台 / 前台）角色能力矩阵，是两处展示的唯一来源：
 * - 工作台「成员」页的角色权限说明浮层；
 * - 管理后台角色权限页签的「前台权限」只读参考表。
 * 服务端强执行点在路由守卫与资源归属校验，本表仅描述展示口径。
 */
export type TenantRolePermissionKey =
  | 'manageMembers'
  | 'manageTenantConfig'
  | 'manageInfra'
  | 'createOwnKB'
  | 'readAll'

export interface TenantRoleMatrixEntry {
  key: TenantRolePermissionKey
  has: boolean
}

export const TENANT_ROLE_ORDER: TenantRole[] = ['owner', 'admin', 'contributor', 'viewer']

export const TENANT_ROLE_MATRIX: Record<TenantRole, TenantRoleMatrixEntry[]> = {
  owner: [
    { key: 'manageMembers', has: true },
    { key: 'manageTenantConfig', has: true },
    { key: 'manageInfra', has: true },
    { key: 'createOwnKB', has: true },
    { key: 'readAll', has: true },
  ],
  admin: [
    { key: 'manageMembers', has: false },
    { key: 'manageTenantConfig', has: false },
    { key: 'manageInfra', has: true },
    { key: 'createOwnKB', has: true },
    { key: 'readAll', has: true },
  ],
  contributor: [
    { key: 'manageMembers', has: false },
    { key: 'manageTenantConfig', has: false },
    { key: 'manageInfra', has: false },
    { key: 'createOwnKB', has: true },
    { key: 'readAll', has: true },
  ],
  viewer: [
    { key: 'manageMembers', has: false },
    { key: 'manageTenantConfig', has: false },
    { key: 'manageInfra', has: false },
    { key: 'createOwnKB', has: false },
    { key: 'readAll', has: true },
  ],
}

export function tenantRoleIcon(role: TenantRole): string {
  switch (role) {
    case 'owner':
      return 'user-vip-filled'
    case 'admin':
      return 'user-safety'
    case 'contributor':
      return 'edit'
    default:
      return 'browse'
  }
}
