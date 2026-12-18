<template>
  <div class="role-members">
    <div class="admin-toolbar">
      <t-input
        v-model="keyword"
        clearable
        :placeholder="$t('admin.memberSearchPlaceholder')"
        style="width: 260px"
        @enter="reload"
        @clear="reload"
      >
        <template #prefix-icon><t-icon name="search" /></template>
      </t-input>
      <t-select
        v-model="departmentId"
        clearable
        :placeholder="$t('admin.allDepartments')"
        :options="departmentOptions"
        style="width: 200px"
        @change="reload"
      />
      <t-button
        v-if="canWrite"
        theme="primary"
        style="margin-left: auto"
        @click="addVisible = true"
      >
        <template #icon><t-icon name="add" /></template>
        {{ $t('admin.addMember') }}
      </t-button>
    </div>

    <t-table
      :data="members"
      :columns="columns"
      :loading="loading"
      row-key="user_id"
      size="medium"
      hover
    >
      <template #empty>
        <div class="admin-empty">
          <t-icon name="usergroup" size="48px" />
          <p class="admin-empty__title">{{ hasFilters ? $t('admin.empty') : $t('admin.roleMembersEmpty') }}</p>
          <p v-if="!hasFilters" class="admin-empty__desc">{{ $t('admin.roleMembersEmptyDesc') }}</p>
          <t-button v-if="!hasFilters && canWrite" theme="primary" variant="outline" @click="addVisible = true">
            {{ $t('admin.addMember') }}
          </t-button>
        </div>
      </template>
      <template #member="{ row }">
        <div class="role-members__member">
          <button type="button" class="role-members__name" @click="goUser(row)">
            {{ row.name || row.username }}
          </button>
          <span class="role-members__sub">{{ row.employee_no || row.username }}</span>
        </div>
      </template>
      <template #departments="{ row }">
        <div v-if="row.departments?.length" class="role-members__depts">
          <span v-for="dept in row.departments.slice(0, 2)" :key="dept.id" class="role-members__chip" :title="dept.name">
            {{ dept.name || dept.id }}
          </span>
          <t-tooltip v-if="row.departments.length > 2" :content="departmentNames(row)">
            <span class="role-members__chip role-members__chip--more">+{{ row.departments.length - 2 }}</span>
          </t-tooltip>
        </div>
        <span v-else class="admin-muted">-</span>
      </template>
      <template #otherRoles="{ row }">
        <t-tag
          v-for="code in otherRoles(row)"
          :key="code"
          theme="primary"
          variant="light"
          class="role-members__tag"
          @click="emit('switch-role', code)"
        >
          {{ roleName(code) }}
        </t-tag>
        <span v-if="!otherRoles(row).length" class="admin-muted">-</span>
      </template>
      <template #status="{ row }">
        <span class="admin-status-pill" :class="row.is_active ? 'is-success' : 'is-danger'">
          <span class="admin-dot" />
          {{ row.is_active ? $t('admin.accountReady') : $t('admin.accountDisabled') }}
        </span>
      </template>
      <template #actions="{ row }">
        <t-popconfirm
          :content="$t('admin.removeMemberConfirm', { name: row.name || row.username, role: role?.name || '' })"
          theme="warning"
          :confirm-btn="{ content: $t('admin.removeMember'), theme: 'danger' }"
          :cancel-btn="$t('admin.cancel')"
          @confirm="removeMember(row)"
        >
          <t-button theme="danger" variant="text" size="small">{{ $t('admin.removeMember') }}</t-button>
        </t-popconfirm>
      </template>
    </t-table>

    <div class="admin-pagination">
      <t-pagination
        v-model="page"
        v-model:page-size="pageSize"
        :total="total"
        :page-size-options="[10, 20, 50, 100]"
        @change="loadMembers"
      />
    </div>

    <RoleMemberAddDrawer v-model:visible="addVisible" :role="role" @added="onAdded" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  getFeishuOverview,
  listPlatformRoleMembers,
  removePlatformRoleMembers,
  type FeishuDepartment,
  type PlatformRole,
  type PlatformRoleMember,
} from '@/api/admin'
import RoleMemberAddDrawer from './RoleMemberAddDrawer.vue'

const props = defineProps<{
  role: PlatformRole | null
  roles: PlatformRole[]
  canWrite: boolean
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'switch-role', code: string): void
}>()

const { t } = useI18n()
const router = useRouter()

const keyword = ref('')
const departmentId = ref('')
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)
const members = ref<PlatformRoleMember[]>([])
const departments = ref<FeishuDepartment[]>([])
const loading = ref(false)
const addVisible = ref(false)

const hasFilters = computed(() => Boolean(keyword.value || departmentId.value))

const departmentOptions = computed(() =>
  departments.value.map((dept) => ({ label: dept.name, value: dept.department_id })),
)

const columns = computed(() => {
  const base = [
    { colKey: 'member', title: t('admin.memberColumn'), width: 180, align: 'left' as const },
    { colKey: 'email', title: t('admin.accountColumn'), width: 200, align: 'center' as const },
    { colKey: 'departments', title: t('admin.departments'), minWidth: 140, align: 'center' as const },
    { colKey: 'otherRoles', title: t('admin.otherRoles'), minWidth: 150, align: 'center' as const },
    { colKey: 'status', title: t('admin.accountState'), width: 100, align: 'center' as const },
  ]
  if (props.canWrite) {
    base.push({ colKey: 'actions', title: t('admin.actions'), width: 110, align: 'center' as const })
  }
  return base
})

function roleName(code: string) {
  return props.roles.find((role) => role.code === code)?.name || code
}

function otherRoles(row: PlatformRoleMember) {
  return (row.roles || []).filter((code) => code !== props.role?.code)
}

function departmentNames(row: PlatformRoleMember) {
  return (row.departments || []).map((dept) => dept.name || dept.id).join(' / ')
}

function goUser(row: PlatformRoleMember) {
  router.push({ name: 'adminUsers', query: { keyword: row.employee_no || row.username } })
}

async function loadMembers() {
  if (!props.role) return
  loading.value = true
  try {
    const pageData = await listPlatformRoleMembers(props.role.code, {
      keyword: keyword.value || undefined,
      department_id: departmentId.value || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    members.value = pageData.items ?? []
    total.value = pageData.total ?? 0
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function reload() {
  page.value = 1
  loadMembers()
}

async function removeMember(row: PlatformRoleMember) {
  if (!props.role) return
  try {
    await removePlatformRoleMembers(props.role.code, [row.user_id])
    MessagePlugin.success(t('admin.memberRemoved'))
    await loadMembers()
    emit('changed')
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  }
}

function onAdded() {
  loadMembers()
  emit('changed')
}

watch(
  () => props.role?.code,
  () => {
    keyword.value = ''
    departmentId.value = ''
    page.value = 1
    loadMembers()
  },
  { immediate: true },
)

onMounted(async () => {
  try {
    const overview = await getFeishuOverview({ page: 1, page_size: 1 })
    departments.value = overview.departments ?? []
  } catch {
    departments.value = []
  }
})
</script>

<style scoped>
.role-members__member {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  min-width: 0;
}

.role-members__name {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--wk-ink);
  font-family: inherit;
  font-size: var(--app-text-base);
  font-weight: 600;
  text-align: left;
  cursor: pointer;
}

.role-members__name:hover {
  color: var(--wk-primary);
  text-decoration: underline;
}

.role-members__sub {
  color: var(--wk-text-muted);
  font-family: var(--app-font-family-mono);
  font-size: var(--app-text-sm);
}

.role-members__depts {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--app-space-1);
}

.role-members__chip {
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

.role-members__chip--more {
  background: var(--wk-primary-soft);
  color: var(--wk-primary-hover);
}

.role-members__tag {
  margin: 0 var(--app-space-1) var(--app-space-1) 0;
  cursor: pointer;
}
</style>