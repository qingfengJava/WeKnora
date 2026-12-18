<template>
  <div class="admin-users">
    <section class="admin-stat-grid">
      <article class="admin-stat-card">
        <span class="admin-stat-card__icon"><t-icon name="usergroup" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.feishuEmployeeCount') }}</div>
          <div class="admin-stat-card__value">{{ status?.employee_size ?? 0 }}</div>
        </div>
      </article>
      <article class="admin-stat-card">
        <span class="admin-stat-card__icon is-warn"><t-icon name="user-clear" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.feishuMissingCount') }}</div>
          <div class="admin-stat-card__value">{{ status?.missing_size ?? 0 }}</div>
        </div>
      </article>
      <article class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="building" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.feishuDepartmentCount') }}</div>
          <div class="admin-stat-card__value">{{ status?.department_size ?? 0 }}</div>
        </div>
      </article>
      <article class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="time" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.feishuLastSync') }}</div>
          <div class="admin-stat-card__value is-time">{{ lastSyncText }}</div>
          <span class="inline-state" :class="status?.running ? 'is-warning' : 'is-success'">
            <span class="status-dot" />
            {{ status?.running ? $t('admin.syncRunning') : $t('admin.syncIdle') }}
          </span>
        </div>
      </article>
    </section>

    <section class="admin-card directory-card">
      <t-tabs v-model="activeTab" class="directory-tabs">
        <t-tab-panel value="members" :label="$t('admin.directoryMembers')">
          <div class="directory-layout">
            <aside class="directory-side" :aria-label="$t('admin.orgTree')">
              <div class="side-head">
                <span class="side-title">{{ $t('admin.orgTree') }}</span>
                <span class="side-count">{{ departments.length }}</span>
              </div>
              <t-input
                v-model="deptKeyword"
                class="side-search"
                size="small"
                clearable
                :placeholder="$t('admin.searchDepartment')"
              >
                <template #prefix-icon><t-icon name="search" /></template>
              </t-input>
              <button
                type="button"
                class="tree-all"
                :class="{ 'is-active': !departmentId }"
                @click="selectAllMembers"
              >
                <span class="tree-all__label">
                  <t-icon name="usergroup" size="16px" />
                  {{ $t('admin.allMembers') }}
                </span>
                <span class="tree-all__count">{{ status?.employee_size ?? 0 }}</span>
              </button>
              <div class="tree-scroll">
                <t-tree
                  v-model:actived="activeDept"
                  :key="deptKeyword ? 'search' : 'default'"
                  :data="displayDepartments"
                  :keys="departmentTreeKeys"
                  :expand-level="deptKeyword ? 99 : 1"
                  :empty="$t('admin.empty')"
                  activable
                  hover
                />
              </div>
            </aside>

            <div class="directory-main">
              <div class="list-head">
                <div class="list-title">
                  <h2>{{ currentDeptName }}</h2>
                  <span class="list-count">{{ total }}</span>
                </div>
                <div class="list-actions">
                  <t-button variant="outline" :loading="loading" @click="reload">
                    <template #icon><t-icon name="refresh" /></template>
                    {{ $t('admin.refresh') }}
                  </t-button>
                  <t-button theme="primary" :loading="syncing" :disabled="status?.running" @click="syncNow">
                    {{ status?.running ? $t('admin.syncRunning') : $t('admin.syncNow') }}
                  </t-button>
                </div>
              </div>

              <div class="filter-bar">
                <t-input
                  v-model="keyword"
                  class="filter-search"
                  :placeholder="$t('admin.searchEmployee')"
                  clearable
                  @enter="reload"
                  @clear="reload"
                >
                  <template #prefix-icon><t-icon name="search" /></template>
                </t-input>
                <t-checkbox v-model="onlyMissing" class="filter-checkbox" @change="reload">
                  {{ $t('admin.onlyMissing') }}
                </t-checkbox>
                <t-button
                  variant="text"
                  class="filter-reset"
                  :disabled="!hasFilters"
                  @click="resetFilters"
                >
                  <template #icon><t-icon name="clear" /></template>
                  {{ $t('admin.resetFilters') }}
                </t-button>
              </div>

              <t-table
                class="member-table"
                :data="employees"
                :columns="columns"
                :loading="loading"
                row-key="id"
                size="medium"
                hover
                :empty="$t('admin.empty')"
              >
                <template #name="{ row }">
                  <div class="member-cell">
                    <div class="member-cell__inner">
                      <span class="member-avatar">{{ avatarInitial(row.name) }}</span>
                      <div class="member-meta">
                        <div class="member-name">{{ row.name || '-' }}</div>
                        <div class="member-sub">{{ row.job_title || '-' }}</div>
                      </div>
                    </div>
                  </div>
                </template>
                <template #employee_no="{ row }">
                  <span v-if="row.employee_no" class="cell-mono">{{ row.employee_no }}</span>
                  <span v-else class="cell-empty">-</span>
                </template>
                <template #contact="{ row }">
                  <div v-if="row.email || row.mobile" class="contact-cell">
                    <span v-if="row.email" class="contact-line">{{ row.email }}</span>
                    <span v-if="row.mobile" class="contact-line">{{ row.mobile }}</span>
                  </div>
                  <span v-else class="cell-empty">-</span>
                </template>
                <template #departments="{ row }">
                  <div v-if="row.department_ids?.length" class="dept-list">
                    <span
                      v-for="dept in previewDepartments(row.department_ids)"
                      :key="dept.id"
                      class="dept-chip"
                      :title="dept.name"
                    >
                      {{ dept.name }}
                    </span>
                    <t-tooltip
                      v-if="row.department_ids.length > MAX_VISIBLE_DEPARTMENTS"
                      :content="departmentNames(row.department_ids)"
                    >
                      <span class="dept-chip dept-chip--more">
                        +{{ row.department_ids.length - MAX_VISIBLE_DEPARTMENTS }}
                      </span>
                    </t-tooltip>
                  </div>
                  <span v-else class="cell-empty">-</span>
                </template>
                <template #account="{ row }">
                  <span v-if="!row.local_user_id" class="status-pill is-warning">
                    <span class="status-dot" />
                    {{ $t('admin.accountMissing') }}
                  </span>
                  <t-popconfirm
                    v-else-if="canManageAccount"
                    :content="accountConfirmText(row)"
                    placement="left"
                    theme="warning"
                    :confirm-btn="{
                      content: isAccountActive(row) ? t('admin.accountDisable') : t('admin.accountEnable'),
                      theme: isAccountActive(row) ? 'danger' : 'primary',
                      loading: statusBusyId === row.local_user_id,
                    }"
                    :cancel-btn="t('admin.cancel')"
                    @confirm="toggleAccountStatus(row)"
                  >
                    <button
                      type="button"
                      class="status-toggle"
                      :class="isAccountActive(row) ? 'is-success' : 'is-danger'"
                      :disabled="isAccountToggleDisabled(row)"
                      :aria-label="isAccountActive(row) ? $t('admin.accountDisable') : $t('admin.accountEnable')"
                      :title="isAccountActive(row) ? $t('admin.accountDisable') : $t('admin.accountEnable')"
                    >
                      <span class="status-dot" />
                      {{ isAccountActive(row) ? $t('admin.accountReady') : $t('admin.accountDisabled') }}
                    </button>
                  </t-popconfirm>
                  <span v-else class="status-pill" :class="isAccountActive(row) ? 'is-success' : 'is-danger'">
                    <span class="status-dot" />
                    {{ isAccountActive(row) ? $t('admin.accountReady') : $t('admin.accountDisabled') }}
                  </span>
                </template>
                <template #employment="{ row }">
                  <t-tooltip v-if="row.missing_at" :content="formatTime(row.missing_at)">
                    <span class="status-pill is-danger">
                      <span class="status-dot" />
                      {{ $t('admin.employeeMissing') }}
                    </span>
                  </t-tooltip>
                  <span v-else-if="row.is_resigned" class="status-pill is-warning">
                    <span class="status-dot" />
                    {{ $t('admin.employeeResigned') }}
                  </span>
                  <span v-else class="status-pill is-success">
                    <span class="status-dot" />
                    {{ $t('admin.employeeActive') }}
                  </span>
                </template>
                <template #platformRoles="{ row }">
                  <div v-if="row.local_roles?.length" class="role-tags">
                    <t-tag
                      v-for="code in row.local_roles"
                      :key="code"
                      theme="primary"
                      variant="light"
                      class="role-tag"
                      @click="goRole(code)"
                    >
                      {{ roleName(code) }}
                    </t-tag>
                  </div>
                  <span v-else class="cell-empty">{{ $t('admin.noRole') }}</span>
                </template>
                <template #actions="{ row }">
                  <t-button
                    v-if="canManageRbac && row.local_user_id"
                    theme="primary"
                    variant="text"
                    size="small"
                    @click="openAssign(row)"
                  >
                    {{ $t('admin.assignRoles') }}
                  </t-button>
                  <span v-else class="cell-empty">-</span>
                </template>
                </t-table>

                <div class="panel-footer">
                <t-pagination
                  v-model="page"
                  v-model:page-size="pageSize"
                  :total="total"
                  :page-size-options="[10, 20, 50, 100]"
                  @change="loadEmployees"
                />
                </div>
            </div>
          </div>
        </t-tab-panel>

        <t-tab-panel value="runs" :label="$t('admin.syncHistory')">
          <t-table
            class="run-table"
            :data="runs"
            :columns="runColumns"
            :loading="runsLoading"
            row-key="id"
            size="medium"
            hover
            :empty="$t('admin.empty')"
          >
            <template #runStatus="{ row }">
              <span class="status-pill" :class="runStatusClass(row.status)">
                <span class="status-dot" />
                {{ runStatusLabel(row.status) }}
              </span>
            </template>
            <template #runTrigger="{ row }">
              {{ row.trigger === 'schedule' ? $t('admin.syncTriggerSchedule') : $t('admin.syncTriggerManual') }}
            </template>
            <template #runTime="{ row }">{{ formatTime(row.started_at) }}</template>
            <template #error_message="{ row }">
              <t-tooltip v-if="row.error_message" :content="row.error_message">
                <span class="error-text">
                  <t-icon name="error-circle" />
                  {{ row.error_message }}
                </span>
              </t-tooltip>
              <span v-else class="cell-empty">-</span>
            </template>
          </t-table>
        </t-tab-panel>
      </t-tabs>
    </section>

    <RoleAssignDialog v-model:visible="assignVisible" :user="assignUser" @saved="loadEmployees" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  getFeishuOverview,
  getFeishuStatus,
  listFeishuRuns,
  listPlatformRoles,
  setPlatformUserStatus,
  triggerFeishuSync,
  type FeishuEmployee,
  type FeishuSyncRun,
  type FeishuSyncStatus,
  type FeishuDepartment,
  type PlatformRole,
  type RoleAssignUser,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'
import { useAuthStore } from '@/stores/auth'
import RoleAssignDialog from './components/RoleAssignDialog.vue'

const MAX_VISIBLE_DEPARTMENTS = 2

const { t } = useI18n()
const access = useAdminAccessStore()
const authStore = useAuthStore()
const route = useRoute()
const router = useRouter()

const activeTab = ref<'members' | 'runs'>('members')
const keyword = ref('')
const deptKeyword = ref('')
const activeDept = ref<string[]>([])
const departmentId = ref('')
const onlyMissing = ref(false)
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)
const employees = ref<FeishuEmployee[]>([])
const departments = ref<FeishuDepartment[]>([])
const runs = ref<FeishuSyncRun[]>([])
const status = ref<FeishuSyncStatus | null>(null)
const loading = ref(false)
const syncing = ref(false)
const runsLoading = ref(false)
const statusBusyId = ref<string | null>(null)

const hasFilters = computed(() => Boolean(keyword.value || departmentId.value || onlyMissing.value))
const currentUserId = computed(() => authStore.currentUserId)
const canManageAccount = computed(() => access.has('admin.user.write'))
const canManageRbac = computed(() => access.has('admin.rbac.write'))
const platformRoles = ref<PlatformRole[]>([])
const assignVisible = ref(false)
const assignUser = ref<RoleAssignUser | null>(null)

interface DepartmentTreeNode {
  value: string
  label: string
  children?: DepartmentTreeNode[]
}

const departmentTreeKeys = { value: 'value', label: 'label', children: 'children' }

const departmentTree = computed<DepartmentTreeNode[]>(() => {
  const nodes = new Map<string, DepartmentTreeNode>()
  for (const dept of departments.value) {
    nodes.set(dept.department_id, { value: dept.department_id, label: dept.name })
  }
  const roots: DepartmentTreeNode[] = []
  for (const dept of departments.value) {
    const node = nodes.get(dept.department_id)
    if (!node) continue
    const parent = dept.parent_id && dept.parent_id !== '0' ? nodes.get(dept.parent_id) : undefined
    if (parent) {
      parent.children = parent.children || []
      parent.children.push(node)
    } else {
      roots.push(node)
    }
  }
  const sortByLabel = (list: DepartmentTreeNode[]) => {
    list.sort((a, b) => a.label.localeCompare(b.label, 'zh-CN'))
    for (const item of list) {
      if (item.children?.length) sortByLabel(item.children)
    }
  }
  sortByLabel(roots)
  return roots
})

// 部门搜索仅按名称在已加载的树内做前端过滤，匹配节点保留整棵子树。
function filterTreeNodes(nodes: DepartmentTreeNode[], keywordText: string): DepartmentTreeNode[] {
  if (!keywordText) return nodes
  const lower = keywordText.toLowerCase()
  const result: DepartmentTreeNode[] = []
  for (const node of nodes) {
    const matched = node.label.toLowerCase().includes(lower)
    const children = node.children ? filterTreeNodes(node.children, keywordText) : []
    if (matched) {
      result.push(node)
    } else if (children.length) {
      result.push({ ...node, children })
    }
  }
  return result
}

const displayDepartments = computed(() =>
  filterTreeNodes(departmentTree.value, deptKeyword.value.trim()),
)

const departmentNameMap = computed(() => {
  const map = new Map<string, string>()
  for (const dept of departments.value) {
    map.set(dept.department_id, dept.name)
  }
  return map
})

const currentDeptName = computed(() => {
  if (!departmentId.value) return t('admin.allMembers')
  return departmentNameMap.value.get(departmentId.value) || t('admin.allDepartments')
})

const columns = computed(() => [
  { colKey: 'name', title: t('admin.employeeName'), width: 200, align: 'left' as const },
  { colKey: 'employee_no', title: t('admin.employeeNo'), width: 88, align: 'center' as const },
  {
    colKey: 'contact',
    title: `${t('admin.email')} / ${t('admin.mobile')}`,
    width: 190,
    align: 'center' as const,
  },
  { colKey: 'departments', title: t('admin.departments'), minWidth: 130, align: 'center' as const },
  { colKey: 'platformRoles', title: t('admin.platformRoles'), minWidth: 140, align: 'center' as const },
  { colKey: 'account', title: t('admin.accountState'), width: 116, align: 'center' as const },
  { colKey: 'employment', title: t('admin.employmentState'), width: 100, align: 'center' as const },
  ...(canManageRbac.value
    ? [{ colKey: 'actions', title: t('admin.actions'), width: 110, align: 'center' as const }]
    : []),
])

const runColumns = computed(() => [
  { colKey: 'runTime', title: t('admin.auditTime'), width: 180, align: 'center' as const },
  { colKey: 'runTrigger', title: t('admin.syncTrigger'), width: 100, align: 'center' as const },
  { colKey: 'runStatus', title: t('admin.status'), width: 110, align: 'center' as const },
  { colKey: 'employee_count', title: t('admin.feishuEmployeeCount'), width: 120, align: 'center' as const },
  { colKey: 'created_count', title: t('admin.syncCreated'), width: 110, align: 'center' as const },
  { colKey: 'disabled_count', title: t('admin.syncDisabled'), width: 110, align: 'center' as const },
  { colKey: 'error_message', title: t('admin.syncError'), minWidth: 240, align: 'center' as const },
])

const lastSyncText = computed(() => {
  const last = status.value?.last_run
  if (!last) return t('admin.neverSynced')
  return formatTime(last.started_at)
})

function formatTime(value?: string) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

function avatarInitial(name?: string) {
  return (name || '?').trim().slice(0, 1).toUpperCase()
}

function runStatusLabel(value: string) {
  if (value === 'succeeded') return t('admin.syncStatusSucceeded')
  if (value === 'failed') return t('admin.syncStatusFailed')
  if (value === 'running') return t('admin.syncRunning')
  return value
}

function runStatusClass(value: string) {
  if (value === 'succeeded') return 'is-success'
  if (value === 'failed') return 'is-danger'
  return 'is-warning'
}

function previewDepartments(ids: string[]) {
  if (!ids?.length) return []
  return ids.slice(0, MAX_VISIBLE_DEPARTMENTS).map((id) => ({
    id,
    name: departmentNameMap.value.get(id) || id,
  }))
}

function departmentNames(ids: string[]) {
  if (!ids?.length) return '-'
  return ids.map((id) => departmentNameMap.value.get(id) || id).join(' / ')
}

// 后端未返回启用状态时按已开通处理，避免误显示成已禁用。
function isAccountActive(row: FeishuEmployee) {
  return row.local_is_active !== false
}

// 当前登录账号禁止禁用自己，批量操作进行中也锁定，避免并发重复提交。
function isAccountToggleDisabled(row: FeishuEmployee) {
  return statusBusyId.value !== null || row.local_user_id === currentUserId.value
}

function accountConfirmText(row: FeishuEmployee) {
  const name = row.name || row.email || '-'
  return isAccountActive(row)
    ? t('admin.accountDisableConfirm', { name })
    : t('admin.accountEnableConfirm', { name })
}

async function toggleAccountStatus(row: FeishuEmployee) {
  if (!row.local_user_id) return
  const nextActive = !isAccountActive(row)
  statusBusyId.value = row.local_user_id
  try {
    await setPlatformUserStatus(row.local_user_id, nextActive)
    MessagePlugin.success(t(nextActive ? 'admin.accountEnableSuccess' : 'admin.accountDisableSuccess'))
    await loadEmployees()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    statusBusyId.value = null
  }
}

function roleName(code: string) {
  return platformRoles.value.find((role) => role.code === code)?.name || code
}

function goRole(code: string) {
  router.push({ name: 'adminRoles', query: { role: code } })
}

function openAssign(row: FeishuEmployee) {
  assignUser.value = {
    user_id: row.local_user_id,
    username: row.email || row.name,
    email: row.email,
    name: row.name,
    roles: row.local_roles || [],
  }
  assignVisible.value = true
}

async function loadPlatformRoles() {
  try {
    platformRoles.value = await listPlatformRoles()
  } catch {
    platformRoles.value = []
  }
}

async function loadEmployees() {
  loading.value = true
  try {
    const overview = await getFeishuOverview({
      keyword: keyword.value || undefined,
      department_id: departmentId.value || undefined,
      only_missing: onlyMissing.value || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    employees.value = overview.employees ?? []
    departments.value = overview.departments ?? []
    total.value = overview.total ?? 0
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function loadMeta() {
  runsLoading.value = true
  try {
    const [statusData, runsData] = await Promise.all([getFeishuStatus(), listFeishuRuns(10)])
    status.value = statusData
    runs.value = runsData
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    runsLoading.value = false
  }
}

function reload() {
  page.value = 1
  loadEmployees()
  loadMeta()
}

function selectAllMembers() {
  activeDept.value = []
  departmentId.value = ''
  page.value = 1
  loadEmployees()
}

function resetFilters() {
  keyword.value = ''
  departmentId.value = ''
  activeDept.value = []
  onlyMissing.value = false
  reload()
}

async function syncNow() {
  syncing.value = true
  try {
    await triggerFeishuSync()
    MessagePlugin.success(t('admin.syncStarted'))
    // 后台任务刚入队，稍等再刷新一次状态，让“运行中”即时可见。
    setTimeout(() => {
      loadMeta()
      loadEmployees()
    }, 1500)
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.syncFailed'))
  } finally {
    syncing.value = false
  }
}

watch(activeDept, (value) => {
  const next = value.length ? String(value[0]) : ''
  if (next === departmentId.value) return
  departmentId.value = next
  page.value = 1
  loadEmployees()
})

onMounted(() => {
  const queryKeyword = String(route.query.keyword || '')
  if (queryKeyword) keyword.value = queryKeyword
  loadEmployees()
  loadMeta()
  loadPlatformRoles()
})
</script>

<style scoped>
.inline-state {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
  font-size: var(--app-text-sm);
  white-space: nowrap;
}

.admin-stat-card__body .inline-state {
  margin-top: var(--app-space-1);
}

.inline-state.is-success {
  color: var(--wk-success);
}

.inline-state.is-warning {
  color: var(--wk-warn);
}

.status-dot {
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: 50%;
  background: currentColor;
}

.directory-card {
  margin-top: var(--app-space-4);
}

.directory-tabs {
  overflow: visible;
}

.directory-tabs :deep(.t-tab-panel) {
  padding-top: var(--app-space-4);
}

/* 标签页容器与内容区默认 overflow:hidden 会拦截粘性定位，这里放开让左侧组织树随页面滚动固定。 */
.directory-tabs :deep(.t-tabs__content) {
  overflow: visible;
}

.directory-layout {
  display: grid;
  grid-template-columns: 264px minmax(0, 1fr);
  gap: var(--app-space-5);
  align-items: start;
}

.directory-side {
  position: sticky;
  top: var(--app-space-2);
  align-self: start;
  min-width: 0;
  padding-right: var(--app-space-5);
  border-right: 1px solid var(--wk-border);
}

.side-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: var(--app-space-3);
}

.side-title {
  color: var(--wk-ink);
  font-size: var(--app-text-base);
  font-weight: 600;
}

.side-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: var(--app-space-5);
  height: var(--app-space-5);
  padding: 0 var(--app-space-1);
  border-radius: var(--app-radius-pill);
  background: var(--wk-surface-sunken);
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}

.side-search {
  margin-bottom: var(--app-space-2);
}

.tree-all {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-2);
  width: 100%;
  height: 36px;
  padding: 0 var(--app-space-3);
  margin-bottom: var(--app-space-1);
  border: 0;
  border-radius: var(--app-radius-md);
  background: transparent;
  color: var(--wk-text);
  font-family: inherit;
  font-size: var(--app-text-base);
  text-align: left;
  cursor: pointer;
  transition:
    background-color var(--app-motion-instant) var(--wk-ease-standard),
    color var(--app-motion-instant) var(--wk-ease-standard);
}

.tree-all:hover {
  background: var(--wk-surface-sunken);
  color: var(--wk-ink);
}

.tree-all.is-active {
  background: var(--wk-primary-soft);
  color: var(--wk-primary-hover);
  font-weight: 500;
}

.tree-all__label {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-2);
  min-width: 0;
  white-space: nowrap;
}

.tree-all__count {
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  font-variant-numeric: tabular-nums;
}

.tree-scroll {
  max-height: clamp(240px, calc(100svh - 340px), 540px);
  overflow-y: auto;
  padding-right: var(--app-space-1);
}

.directory-main {
  min-width: 0;
}

.list-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--app-space-3);
  margin-bottom: var(--app-space-3);
}

.list-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--app-space-2);
  margin-left: auto;
}

.list-title {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
  min-width: 0;
}

.list-title h2 {
  margin: 0;
  overflow: hidden;
  color: var(--wk-ink);
  font-size: var(--app-text-lg);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.list-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: var(--app-space-5);
  height: var(--app-space-5);
  flex-shrink: 0;
  padding: 0 var(--app-space-1);
  border-radius: var(--app-radius-pill);
  background: var(--wk-primary-soft);
  color: var(--wk-primary-hover);
  font-size: var(--app-text-sm);
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}

.filter-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--app-space-3);
  margin-bottom: var(--app-space-3);
}

.filter-search {
  width: 260px;
}

.filter-checkbox {
  margin-left: var(--app-space-1);
}

.filter-reset {
  margin-left: auto;
}

.panel-footer {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--app-space-4);
}

.member-cell {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  width: 100%;
  min-width: 0;
}

.member-cell__inner {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-3);
  max-width: 100%;
  min-width: 0;
  text-align: left;
}

.member-avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--wk-primary-soft);
  color: var(--wk-primary);
  font-size: var(--app-text-sm);
  font-weight: 600;
}

.member-meta {
  min-width: 0;
}

.member-name {
  overflow: hidden;
  color: var(--wk-ink);
  font-size: var(--app-text-base);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.member-sub {
  max-width: 110px;
  margin-top: 2px;
  overflow: hidden;
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cell-mono {
  color: var(--wk-text);
  font-family: var(--app-font-family-mono);
  font-size: var(--app-text-md);
}

.cell-empty {
  color: var(--wk-text-muted);
}

.contact-cell {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  color: var(--wk-text);
  font-size: var(--app-text-sm);
}

.contact-line {
  max-width: 100%;
  white-space: nowrap;
}

.dept-list {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--app-space-1);
}

.dept-chip {
  display: inline-block;
  max-width: 150px;
  padding: 1px var(--app-space-2);
  overflow: hidden;
  border-radius: var(--app-radius-md);
  background: var(--wk-surface-sunken);
  color: var(--wk-text);
  font-size: var(--app-text-sm);
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dept-chip--more {
  background: var(--wk-primary-soft);
  color: var(--wk-primary-hover);
}

.role-tags {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--app-space-1);
}

.role-tag {
  cursor: pointer;
}

.status-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
  min-height: var(--app-space-5);
  padding: 0 var(--app-space-2);
  border-radius: var(--app-radius-pill);
  font-size: var(--app-text-sm);
  font-weight: 500;
  line-height: 1.5;
  white-space: nowrap;
}

/* 本地账号列的可点击胶囊：形态与只读状态一致，悬停/聚焦才显式提示可切换。 */
.status-toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
  min-height: var(--app-space-5);
  padding: 0 var(--app-space-2);
  border: 1px solid transparent;
  border-radius: var(--app-radius-pill);
  background: transparent;
  font-family: inherit;
  font-size: var(--app-text-sm);
  font-weight: 500;
  line-height: 1.5;
  white-space: nowrap;
  cursor: pointer;
  transition:
    background-color var(--app-motion-instant) var(--wk-ease-standard),
    border-color var(--app-motion-instant) var(--wk-ease-standard),
    color var(--app-motion-instant) var(--wk-ease-standard);
}

.status-toggle.is-success {
  background: var(--wk-success-soft);
  color: var(--wk-success);
}

.status-toggle.is-danger {
  background: var(--wk-error-soft);
  color: var(--wk-error);
}

.status-toggle:hover:not(:disabled) {
  border-color: currentColor;
}

.status-toggle:focus-visible {
  outline: 2px solid var(--wk-primary);
  outline-offset: 2px;
}

.status-toggle:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

.status-pill.is-success {
  background: var(--wk-success-soft);
  color: var(--wk-success);
}

.status-pill.is-warning {
  background: var(--wk-warn-soft);
  color: var(--wk-warn);
}

.status-pill.is-danger {
  background: var(--wk-error-soft);
  color: var(--wk-error);
}

.error-text {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
  max-width: 100%;
  overflow: hidden;
  color: var(--wk-error);
  font-size: var(--app-text-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.error-text .t-icon {
  flex-shrink: 0;
}

@media (max-width: 1180px) {
  .directory-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .directory-side {
    position: static;
    padding-right: 0;
    padding-bottom: var(--app-space-4);
    border-right: 0;
    border-bottom: 1px solid var(--wk-border);
  }

  .tree-scroll {
    max-height: 240px;
  }
}

@media (max-width: 720px) {
  .filter-search {
    width: 100%;
  }

  .filter-reset {
    margin-left: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .tree-all {
    transition: none;
  }
}
</style>
