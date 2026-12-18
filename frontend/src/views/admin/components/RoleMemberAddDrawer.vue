<template>
  <t-drawer
    v-model:visible="visibleProxy"
    class="member-add-drawer"
    :header="$t('admin.addMemberTitle', { name: role?.name || '' })"
    size="min(760px, 94vw)"
    :close-on-overlay-click="true"
  >
    <div class="member-add">
      <aside class="member-add__side">
        <t-input
          v-model="deptKeyword"
          size="small"
          clearable
          :placeholder="$t('admin.searchDepartment')"
        >
          <template #prefix-icon><t-icon name="search" /></template>
        </t-input>
        <button
          type="button"
          class="member-add__all"
          :class="{ 'is-active': !departmentId }"
          @click="selectDepartment('')"
        >
          {{ $t('admin.allMembers') }}
        </button>
        <div class="member-add__tree">
          <t-tree
            :data="displayDepartments"
            :keys="treeKeys"
            :actived="departmentId ? [departmentId] : []"
            :expand-level="deptKeyword ? 99 : 1"
            activable
            hover
            @active="onTreeActive"
          />
        </div>
      </aside>
      <div class="member-add__main">
        <div class="member-add__filter">
          <t-input
            v-model="keyword"
            clearable
            :placeholder="$t('admin.memberSearchPlaceholder')"
            @enter="reload"
            @clear="reload"
          >
            <template #prefix-icon><t-icon name="search" /></template>
          </t-input>
        </div>
        <t-table
          :data="employees"
          :columns="columns"
          :loading="loading"
          row-key="id"
          size="medium"
          hover
          :empty="$t('admin.empty')"
        >
          <template #select="{ row }">
            <t-tooltip v-if="!row.local_user_id" :content="$t('admin.memberNotProvisioned')">
              <t-checkbox :checked="false" disabled />
            </t-tooltip>
            <t-tooltip v-else-if="existingIds.includes(row.local_user_id)" :content="$t('admin.memberAlready')">
              <t-checkbox :checked="true" disabled />
            </t-tooltip>
            <t-checkbox
              v-else
              :checked="selected.includes(row.local_user_id)"
              @change="(v: boolean) => toggleSelect(row.local_user_id, v)"
            />
          </template>
          <template #name="{ row }">
            <div class="member-add__name">
              <span class="member-add__title">{{ row.name || '-' }}</span>
              <span class="member-add__sub">{{ row.employee_no || '-' }}</span>
            </div>
          </template>
          <template #account="{ row }">
            <span v-if="!row.local_user_id" class="admin-status-pill is-warning">
              <span class="admin-dot" />{{ $t('admin.accountMissing') }}
            </span>
            <span v-else class="admin-status-pill" :class="row.local_is_active === false ? 'is-danger' : 'is-success'">
              <span class="admin-dot" />
              {{ row.local_is_active === false ? $t('admin.accountDisabled') : $t('admin.accountReady') }}
            </span>
          </template>
        </t-table>
        <div class="member-add__pager">
          <t-pagination
            v-model="page"
            v-model:page-size="pageSize"
            :total="total"
            :page-size-options="[10, 20, 50]"
            size="small"
            @change="loadEmployees"
          />
        </div>
      </div>
    </div>
    <template #footer>
      <div class="member-add__footer">
        <span class="member-add__selected">{{ $t('admin.memberSelected', { count: selected.length }) }}</span>
        <div class="member-add__footer-actions">
          <t-button variant="outline" @click="visibleProxy = false">{{ $t('admin.cancel') }}</t-button>
          <t-button
            theme="primary"
            :loading="submitting"
            :disabled="selected.length === 0"
            @click="submit"
          >
            {{ $t('admin.addMember') }}
          </t-button>
        </div>
      </div>
    </template>
  </t-drawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  addPlatformRoleMembers,
  getFeishuOverview,
  listPlatformRoleMembers,
  type FeishuDepartment,
  type FeishuEmployee,
  type PlatformRole,
} from '@/api/admin'

const props = defineProps<{
  visible: boolean
  role: PlatformRole | null
}>()

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'added'): void
}>()

const { t } = useI18n()

const visibleProxy = computed({
  get: () => props.visible,
  set: (value: boolean) => emit('update:visible', value),
})

const keyword = ref('')
const deptKeyword = ref('')
const departmentId = ref('')
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)
const employees = ref<FeishuEmployee[]>([])
const departments = ref<FeishuDepartment[]>([])
const existingIds = ref<string[]>([])
const selected = ref<string[]>([])
const loading = ref(false)
const submitting = ref(false)

const treeKeys = { value: 'value', label: 'label', children: 'children' }

interface TreeNode {
  value: string
  label: string
  children?: TreeNode[]
}

const departmentTree = computed<TreeNode[]>(() => {
  const nodes = new Map<string, TreeNode>()
  for (const dept of departments.value) {
    nodes.set(dept.department_id, { value: dept.department_id, label: dept.name })
  }
  const roots: TreeNode[] = []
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
  return roots
})

const displayDepartments = computed(() => {
  const text = deptKeyword.value.trim().toLowerCase()
  if (!text) return departmentTree.value
  const filter = (nodes: TreeNode[]): TreeNode[] => {
    const result: TreeNode[] = []
    for (const node of nodes) {
      const children = node.children ? filter(node.children) : []
      if (node.label.toLowerCase().includes(text)) result.push(node)
      else if (children.length) result.push({ ...node, children })
    }
    return result
  }
  return filter(departmentTree.value)
})

const columns = computed(() => [
  { colKey: 'select', title: '', width: 48, align: 'center' as const },
  { colKey: 'name', title: t('admin.memberColumn'), minWidth: 140, align: 'left' as const },
  { colKey: 'account', title: t('admin.accountColumn'), width: 110, align: 'center' as const },
])

function toggleSelect(id: string, value: boolean) {
  selected.value = value ? [...selected.value, id] : selected.value.filter((item) => item !== id)
}

function selectDepartment(id: string) {
  departmentId.value = id
  page.value = 1
  loadEmployees()
}

function onTreeActive(value: string[]) {
  selectDepartment(value.length ? String(value[0]) : '')
}

function reload() {
  page.value = 1
  loadEmployees()
}

async function loadEmployees() {
  loading.value = true
  try {
    const overview = await getFeishuOverview({
      keyword: keyword.value || undefined,
      department_id: departmentId.value || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    employees.value = overview.employees ?? []
    total.value = overview.total ?? 0
    departments.value = overview.departments ?? []
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function loadExisting() {
  if (!props.role) return
  try {
    const pageData = await listPlatformRoleMembers(props.role.code, { page: 1, page_size: 200 })
    existingIds.value = (pageData.items ?? []).map((item) => item.user_id)
  } catch {
    existingIds.value = []
  }
}

async function submit() {
  if (!props.role || selected.value.length === 0) return
  submitting.value = true
  try {
    await addPlatformRoleMembers(props.role.code, selected.value)
    MessagePlugin.success(t('admin.memberAdded', { count: selected.value.length }))
    emit('added')
    visibleProxy.value = false
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    submitting.value = false
  }
}

watch(
  () => props.visible,
  (value) => {
    if (!value) return
    keyword.value = ''
    deptKeyword.value = ''
    departmentId.value = ''
    page.value = 1
    selected.value = []
    loadEmployees()
    loadExisting()
  },
)
</script>

<style scoped>
:global(.t-drawer.member-add-drawer .t-drawer__body) {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.member-add {
  display: grid;
  flex: 1 1 auto;
  grid-template-columns: 220px minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  gap: var(--app-space-4);
  min-height: 0;
  align-items: stretch;
}

.member-add__side {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
  min-width: 0;
  padding-right: var(--app-space-4);
  border-right: 1px solid var(--wk-border);
}

.member-add__all {
  height: 32px;
  padding: 0 var(--app-space-3);
  border: 0;
  border-radius: var(--app-radius-md);
  background: transparent;
  color: var(--wk-text);
  font-family: inherit;
  font-size: var(--app-text-base);
  text-align: left;
  cursor: pointer;
}

.member-add__all:hover {
  background: var(--wk-surface-sunken);
}

.member-add__all.is-active {
  background: var(--wk-primary-soft);
  color: var(--wk-primary-hover);
  font-weight: 500;
}

.member-add__tree {
  flex: 1 1 auto;
  min-height: 120px;
  overflow-y: auto;
}

.member-add__main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow-y: auto;
}

.member-add__filter {
  margin-bottom: var(--app-space-3);
}

.member-add__name {
  display: flex;
  flex-direction: row;
  align-items: baseline;
  gap: var(--app-space-2);
  min-width: 0;
}

.member-add__title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.member-add__sub {
  flex-shrink: 0;
  color: var(--wk-text-muted);
  font-family: var(--app-font-family-mono);
  font-size: var(--app-text-sm);
  white-space: nowrap;
}

.member-add__pager {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--app-space-3);
}

.member-add__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-3);
}

.member-add__selected {
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  font-variant-numeric: tabular-nums;
}

.member-add__footer-actions {
  display: flex;
  gap: var(--app-space-2);
}

@media (max-width: 767px) {
  :global(.t-drawer.member-add-drawer .t-drawer__body) {
    display: block;
    overflow-y: auto;
  }

  .member-add {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: auto;
  }

  .member-add__main {
    overflow-y: visible;
  }

  .member-add__side {
    padding-right: 0;
    padding-bottom: var(--app-space-3);
    border-right: 0;
    border-bottom: 1px solid var(--wk-border);
  }

  .member-add__tree {
    flex: 0 1 auto;
    min-height: 0;
    max-height: 200px;
  }
}
</style>