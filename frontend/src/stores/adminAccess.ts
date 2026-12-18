import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { getPlatformAccess } from '@/api/admin'

/**
 * 平台管理后台的权限快照。
 *
 * 与 auth store 的 isSystemAdmin 区别：那个是平台超管布尔值；这里承载
 * 「平台角色 + 权限点」，决定运营/审计员能看到哪些菜单。服务端每个接口
 * 仍按权限点校验，前端过滤只是体验层，不能当成安全边界。
 */
export const useAdminAccessStore = defineStore('adminAccess', () => {
  const loaded = ref(false)
  const loading = ref(false)
  const isSystemAdmin = ref(false)
  const roles = ref<string[]>([])
  const permissions = ref<string[]>([])

  /** 是否至少有一个平台权限（超管视为全量）。 */
  const hasConsoleAccess = computed(
    () => isSystemAdmin.value || permissions.value.length > 0,
  )

  /** 权限点判定；超管无条件通过，与后端语义保持一致。 */
  function has(code: string): boolean {
    return isSystemAdmin.value || permissions.value.includes(code)
  }

  async function load(force = false) {
    if (loaded.value && !force) return
    loading.value = true
    try {
      const access = await getPlatformAccess()
      isSystemAdmin.value = !!access.is_system_admin
      roles.value = access.roles || []
      permissions.value = access.permissions || []
    } catch {
      // 后台入口不能因为一次权限查询失败就崩掉；按“无权限”处理，
      // 布局层会给出明确提示而不是白屏。
      isSystemAdmin.value = false
      roles.value = []
      permissions.value = []
    } finally {
      loaded.value = true
      loading.value = false
    }
  }

  function reset() {
    loaded.value = false
    isSystemAdmin.value = false
    roles.value = []
    permissions.value = []
  }

  return { loaded, loading, isSystemAdmin, roles, permissions, hasConsoleAccess, has, load, reset }
})
