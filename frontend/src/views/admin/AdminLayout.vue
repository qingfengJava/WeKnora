<template>
  <div class="admin-console" :class="{ 'is-nav-open': mobileNavOpen }">
    <aside class="admin-sidebar" :aria-label="$t('admin.consoleTitle')">
      <div class="admin-brand">
        <img class="admin-brand__logo" src="@/assets/img/weknora.png" alt="WeKnora" />
      </div>
      <nav class="admin-nav">
        <div
          v-for="group in visibleGroups"
          :key="group.key"
          class="admin-nav-group"
          :class="{ 'is-open': isGroupOpen(group.key), 'is-active': activeGroupKey === group.key }"
        >
          <button
            type="button"
            class="admin-nav-group__trigger"
            :aria-expanded="isGroupOpen(group.key)"
            @click="toggleGroup(group.key)"
          >
            <t-icon :name="group.icon" size="18px" class="admin-nav-group__icon" />
            <span class="admin-nav-group__label">{{ $t(group.label) }}</span>
            <t-icon name="chevron-down" size="14px" class="admin-nav-group__arrow" />
          </button>
          <div class="admin-nav-group__items" :inert="!isGroupOpen(group.key)">
            <div class="admin-nav-group__list">
              <router-link
                v-for="item in group.items"
                :key="item.path"
                :to="item.path"
                class="admin-nav-item"
                active-class="active"
                :title="$t(item.label)"
                @click="closeMobileNav"
              >
                <span>{{ $t(item.label) }}</span>
              </router-link>
            </div>
          </div>
        </div>
      </nav>
      <div class="admin-sidebar-footer">
        <div class="admin-sidebar-card">
          <div class="admin-readonly-tip">
            {{ access.isSystemAdmin ? $t('admin.roleSystemAdmin') : roleLabel }}
          </div>
          <a href="/platform/knowledge-bases" class="admin-back" @click.prevent="backToWorkspace">
            <t-icon name="swap" size="14px" />
            <span>{{ $t('admin.backToWorkspace') }}</span>
          </a>
        </div>
      </div>
    </aside>

    <div v-if="mobileNavOpen" class="admin-scrim" aria-hidden="true" @click="mobileNavOpen = false" />

    <div class="admin-body">
      <header class="admin-topbar">
        <div class="admin-topbar__left">
          <button
            type="button"
            class="admin-nav-toggle"
            :aria-label="$t('admin.toggleNav')"
            :aria-expanded="mobileNavOpen"
            @click="mobileNavOpen = !mobileNavOpen"
          >
            <t-icon :name="mobileNavOpen ? 'menu-unfold' : 'menu-fold'" size="18px" />
          </button>
          <span class="admin-topbar__title">{{ currentTitle }}</span>
        </div>
        <div class="admin-topbar__right">
          <t-tag v-if="access.isSystemAdmin" theme="default" variant="light">
            {{ $t('admin.roleSystemAdmin') }}
          </t-tag>
          <t-tag v-for="role in access.roles" :key="role" theme="default" variant="light">
            {{ role }}
          </t-tag>
          <span v-if="accountLabel" class="admin-account" :title="accountLabel">{{ accountLabel }}</span>
          <t-button theme="default" variant="text" size="small" :loading="refreshing" @click="reloadAccess">
            <template #icon><t-icon name="refresh" /></template>
            {{ $t('admin.refresh') }}
          </t-button>
        </div>
      </header>

      <main class="admin-main">
        <div class="admin-container">
          <t-alert v-if="!access.loading && !access.hasConsoleAccess" theme="warning" class="admin-denied">
            {{ $t('admin.noPlatformAccess') }}
          </t-alert>
          <router-view v-else />
        </div>
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useAdminAccessStore } from '@/stores/adminAccess'
import { useAuthStore } from '@/stores/auth'

type AdminNavGroupKey =
  | 'overview'
  | 'capability'
  | 'identity'
  | 'governance'
  | 'workspace'
  | 'quality'

interface AdminNavItem {
  path: string
  icon: string
  label: string
  permission: string
  group: AdminNavGroupKey
  hidden?: boolean
}

interface AdminNavGroup {
  key: AdminNavGroupKey
  label: string
  icon: string
}

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const access = useAdminAccessStore()
const authStore = useAuthStore()

const mobileNavOpen = ref(false)
const refreshing = ref(false)

// 一级菜单分组：图标用于父级折叠入口，顺序即侧栏顺序。
const navGroups: AdminNavGroup[] = [
  { key: 'overview', label: 'admin.navGroupOverview', icon: 'chart-bar' },
  { key: 'capability', label: 'admin.navGroupCapability', icon: 'view-module' },
  { key: 'workspace', label: 'gov.adminNav.workspaceGroup', icon: 'building' },
  { key: 'quality', label: 'gov.adminNav.qualityGroup', icon: 'chart-pie' },
  { key: 'identity', label: 'admin.navGroupIdentity', icon: 'usergroup' },
  { key: 'governance', label: 'admin.navGroupGovernance', icon: 'view-list' },
]

const navItems: AdminNavItem[] = [
  { path: '/admin/overview', icon: 'chart-bar', label: 'admin.navOverview', permission: 'admin.overview.read', group: 'overview' },
  // 能力中心：知识库 / 智能体 / 技能 / 模型
  { path: '/admin/knowledge-bases', icon: 'book', label: 'admin.menuKnowledgeBases', permission: 'admin.resource.read', group: 'capability' },
  { path: '/admin/agents', icon: 'app', label: 'admin.menuAgents', permission: 'admin.resource.read', group: 'capability' },
  { path: '/admin/skills', icon: 'link', label: 'admin.menuSkills', permission: 'admin.skill.read', group: 'capability' },
  { path: '/admin/models', icon: 'cpu', label: 'admin.menuModels', permission: 'admin.model.read', group: 'capability' },
  // 空间与产物：空间列表、空间详情、产物件
  { path: '/admin/tenants', icon: 'building', label: 'gov.adminNav.tenants', permission: 'admin.tenant.read', group: 'workspace' },
  { path: '/admin/tenants/:id', icon: 'view-list', label: 'gov.adminNav.tenantDetail', permission: 'admin.workspace.read', group: 'workspace', hidden: true },
  // 质量与评估：质量概览、失败样本、用户反馈、问题工单、评估数据集与任务
  { path: '/admin/quality/overview', icon: 'chart-pie', label: 'gov.adminNav.qualityOverview', permission: 'admin.quality.read', group: 'quality' },
  { path: '/admin/quality/samples', icon: 'error-circle', label: 'gov.adminNav.qualitySamples', permission: 'admin.quality.read', group: 'quality' },
  { path: '/admin/quality/feedback', icon: 'chat', label: 'gov.adminNav.qualityFeedback', permission: 'admin.quality.read', group: 'quality' },
  { path: '/admin/quality/issues', icon: 'view-list', label: 'gov.adminNav.qualityIssues', permission: 'admin.quality.read', group: 'quality' },
  { path: '/admin/evaluation/datasets', icon: 'folder', label: 'gov.adminNav.evalDatasets', permission: 'admin.eval.read', group: 'quality' },
  { path: '/admin/evaluation/tasks', icon: 'play-circle', label: 'gov.adminNav.evalTasks', permission: 'admin.eval.read', group: 'quality' },
  // 身份与组织：账号、角色、部门、飞书、空间
  { path: '/admin/users', icon: 'usergroup', label: 'admin.menuUsers', permission: 'admin.user.read', group: 'identity' },
  { path: '/admin/roles', icon: 'lock-on', label: 'admin.navRoles', permission: 'admin.rbac.read', group: 'identity' },
  { path: '/admin/departments', icon: 'building', label: 'admin.menuDepartments', permission: 'admin.feishu.read', group: 'identity' },
  { path: '/admin/feishu', icon: 'link', label: 'admin.navFeishu', permission: 'admin.feishu.read', group: 'identity' },
  // 审计与治理：降级保留
  { path: '/admin/bindings', icon: 'swap', label: 'admin.navBindings', permission: 'admin.binding.read', group: 'governance' },
  { path: '/admin/channels', icon: 'cloud', label: 'admin.navChannels', permission: 'admin.binding.read', group: 'governance' },
  { path: '/admin/audit', icon: 'history', label: 'admin.navAudit', permission: 'admin.audit.read', group: 'governance' },
  { path: '/admin/settings', icon: 'setting', label: 'admin.menuRuntime', permission: 'admin.setting.read', group: 'governance' },
]

const visibleGroups = computed(() =>
  navGroups
    .map((group) => ({
      ...group,
      items: navItems.filter((item) => item.group === group.key && !item.hidden && access.has(item.permission)),
    }))
    .filter((group) => group.items.length > 0),
)

const visibleNavItems = computed(() => visibleGroups.value.flatMap((group) => group.items))

const activeGroupKey = computed<AdminNavGroupKey | ''>(() => {
  const matched = navItems.find((item) => route.path.startsWith(item.path))
  return matched ? matched.group : ''
})

// 手风琴式展开：默认只展开当前页面所在分组，点击其他一级时自动收起上一个分组。
const openGroupKey = ref<AdminNavGroupKey | ''>(activeGroupKey.value)

const currentTitle = computed(() => {
  const matched = navItems.find((item) => route.path.startsWith(item.path))
  if (matched) return t(matched.label)
  return t('admin.consoleTitle')
})

const accountLabel = computed(() => authStore.user?.email || authStore.user?.username || '')

const roleLabel = computed(() => (access.roles.length ? access.roles.join(' / ') : t('admin.noPlatformAccess')))

// 第一个有权限的菜单。用于“当前页面无权限时”兜底跳转，避免停在空白页。
const firstAllowedPath = computed(() => visibleNavItems.value[0]?.path || '')

function isGroupOpen(key: AdminNavGroupKey) {
  return openGroupKey.value === key
}

function toggleGroup(key: AdminNavGroupKey) {
  openGroupKey.value = openGroupKey.value === key ? '' : key
}

function closeMobileNav() {
  mobileNavOpen.value = false
}

async function reloadAccess() {
  refreshing.value = true
  try {
    await access.load(true)
    ensureRouteAllowed()
  } finally {
    refreshing.value = false
  }
}

function ensureRouteAllowed() {
  if (access.loading) return
  if (!access.hasConsoleAccess) return
  if (route.path === '/admin' || route.path === '/admin/') {
    if (firstAllowedPath.value) router.replace(firstAllowedPath.value)
    return
  }
  const matched = navItems.find((item) => route.path.startsWith(item.path))
  if (matched && !access.has(matched.permission) && firstAllowedPath.value) {
    router.replace(firstAllowedPath.value)
  }
}

// 后台通常由工作台入口以 window.open 唤起：这种窗口带着 opener，直接关窗就回到
// 原工作台页面（用户原本停在哪还在哪）。手动输网址打开的窗口没有 opener，关不掉
// 自己，就退回同窗口跳转。
const backToWorkspace = () => {
  if (window.opener) {
    window.close()
    return
  }
  router.push('/platform/knowledge-bases')
}

onMounted(async () => {
  document.documentElement.classList.add('admin-console-active')
  await access.load()
  ensureRouteAllowed()
})

onBeforeUnmount(() => {
  document.documentElement.classList.remove('admin-console-active')
})

watch(
  () => route.path,
  () => {
    mobileNavOpen.value = false
    if (activeGroupKey.value) {
      openGroupKey.value = activeGroupKey.value
    }
  },
  { immediate: true },
)

watch(() => access.loaded, ensureRouteAllowed)
</script>

<style src="./admin.css"></style>
