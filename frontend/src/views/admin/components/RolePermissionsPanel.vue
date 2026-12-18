<template>
  <div class="perm">
    <t-alert v-if="locked" theme="info" :message="$t('admin.permissionsLocked')" class="perm__lock" />

    <section class="perm-section">
      <header class="perm-section__head">
        <h3 class="perm-section__title">{{ $t('admin.permFrontTitle') }}</h3>
        <p class="perm-section__desc">{{ $t('admin.permFrontDesc') }}</p>
      </header>
      <div class="perm-ref">
        <table class="perm-ref__table">
          <thead>
            <tr>
              <th scope="col">{{ $t('admin.permColCapability') }}</th>
              <th v-for="roleKey in frontRoles" :key="roleKey" scope="col" class="perm-ref__col">
                <span class="perm-ref__role">
                  <t-icon :name="tenantRoleIcon(roleKey)" size="14px" />
                  {{ $t('tenantMember.role.' + roleKey) }}
                </span>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="capability in frontCapabilities" :key="capability.key">
              <th scope="row">{{ $t('tenantMember.permissions.' + capability.key) }}</th>
              <td v-for="roleKey in frontRoles" :key="roleKey" class="perm-ref__cell">
                <t-icon
                  v-if="capability.roles[roleKey]"
                  name="check"
                  size="16px"
                  class="perm-ref__yes"
                />
                <span v-else class="perm-ref__no" aria-hidden="true">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section class="perm-section">
      <header class="perm-section__head perm-section__head--bar">
        <div class="perm-section__titlewrap">
          <t-checkbox
            :checked="allChecked"
            :indeterminate="checkedCount > 0 && checkedCount < totalCount"
            :disabled="!editing"
            :aria-label="$t('admin.permBackTitle')"
            @change="(value: boolean) => toggleAll(value)"
          />
          <h3 class="perm-section__title">{{ $t('admin.permBackTitle') }}</h3>
          <span class="perm-section__summary">
            {{ $t('admin.permChecked', { checked: checkedCount, total: totalCount }) }}
            <span class="perm__sep">·</span>
            {{ $t('admin.permCoverage', { covered: coveredCount, total: rowCount }) }}
          </span>
        </div>
        <div class="perm-section__tools">
          <t-tag v-if="editing" theme="primary" variant="light" size="small">
            {{ $t('admin.permEditingTag') }}
          </t-tag>
          <t-button v-else-if="canWrite && !locked" variant="outline" size="small" @click="enterEdit">
            <template #icon><t-icon name="edit" /></template>
            {{ $t('admin.permEditBtn') }}
          </t-button>
        </div>
      </header>
      <p class="perm-section__desc">{{ $t('admin.permBackDesc') }}</p>

      <div v-if="permGroups.length" class="perm-panel" :class="{ 'is-editing': editing }">
        <div v-for="group in permGroups" :key="group.name" class="perm-group">
          <div v-if="group.name" class="perm-group__caption">{{ group.name }}</div>
          <div v-for="row in group.rows" :key="row.category" class="perm-row">
            <div class="perm-row__label">
              <t-checkbox
                :checked="rowChecked(row) === row.items.length && row.items.length > 0"
                :indeterminate="rowChecked(row) > 0 && rowChecked(row) < row.items.length"
                :disabled="!editing"
                :aria-label="row.label"
                @change="(value: boolean) => toggleRow(row, value)"
              />
              <t-icon :name="iconFor(row.category)" size="16px" class="perm-row__icon" />
              <span class="perm-row__name">{{ row.label }}</span>
              <span class="perm-row__count">{{ rowChecked(row) }}/{{ row.items.length }}</span>
            </div>
            <div class="perm-row__items">
              <t-checkbox
                v-for="permission in row.items"
                :key="permission.code"
                class="perm-chip"
                :checked="checked.includes(permission.code)"
                :disabled="!editing"
                @change="(value: boolean) => toggleOne(permission.code, value)"
              >
                <span class="perm-chip__name">{{ permission.name }}</span>
                <t-tooltip :content="permissionHint(permission)" placement="top" :show-arrow="false">
                  <t-icon
                    name="help-circle"
                    size="14px"
                    class="perm-chip__info"
                    @click.stop.prevent
                  />
                </t-tooltip>
              </t-checkbox>
            </div>
          </div>
        </div>
      </div>
      <div v-else class="admin-empty">
        <t-icon name="lock-on" size="48px" />
        <p class="admin-empty__title">{{ $t('admin.permEmpty') }}</p>
      </div>

      <div v-if="editing" class="perm__savebar">
        <span class="perm__dirty">
          {{
            dirtyCount > 0
              ? $t('admin.permDiff', { add: addedCount, remove: removedCount })
              : $t('admin.permNoChanges')
          }}
        </span>
        <div class="perm__savebar-actions">
          <t-button variant="outline" size="small" :disabled="saving" @click="cancelEdit">
            {{ $t('admin.cancel') }}
          </t-button>
          <t-button
            theme="primary"
            size="small"
            :disabled="dirtyCount === 0"
            :loading="saving"
            @click="save"
          >
            {{ $t('admin.save') }}
          </t-button>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { updatePlatformRole, type PlatformPermission, type PlatformRole } from '@/api/admin'
import { TENANT_ROLE_MATRIX, TENANT_ROLE_ORDER, tenantRoleIcon } from '@/config/tenantRoleMatrix'

interface PermRow {
  category: string
  label: string
  items: PlatformPermission[]
}

interface PermGroup {
  name: string
  rows: PermRow[]
}

const props = defineProps<{
  role: PlatformRole | null
  permissions: PlatformPermission[]
  canWrite: boolean
}>()

const emit = defineEmits<{ (e: 'saved'): void }>()

const { t } = useI18n()

const checked = ref<string[]>([])
const editing = ref(false)
const saving = ref(false)

const locked = computed(() => props.role?.code === 'platform_super_admin')
const baseline = computed<string[]>(() => props.role?.permissions ?? [])

const frontRoles = TENANT_ROLE_ORDER
const frontCapabilities = TENANT_ROLE_MATRIX[TENANT_ROLE_ORDER[0]].map((entry) => ({
  key: entry.key,
  roles: Object.fromEntries(
    TENANT_ROLE_ORDER.map((role) => [
      role,
      TENANT_ROLE_MATRIX[role].some((item) => item.key === entry.key && item.has),
    ]),
  ) as Record<(typeof TENANT_ROLE_ORDER)[number], boolean>,
}))

const permGroups = computed<PermGroup[]>(() => {
  const groupMap = new Map<string, Map<string, PermRow>>()
  for (const permission of props.permissions) {
    const groupName = permission.category_group || ''
    const category = permission.category || 'general'
    if (!groupMap.has(groupName)) groupMap.set(groupName, new Map())
    const rows = groupMap.get(groupName)!
    if (!rows.has(category)) {
      rows.set(category, {
        category,
        label: permission.category_name || category,
        items: [],
      })
    }
    rows.get(category)!.items.push(permission)
  }
  return Array.from(groupMap.entries()).map(([name, rows]) => ({
    name,
    rows: Array.from(rows.values()),
  }))
})

const allRows = computed(() => permGroups.value.flatMap((group) => group.rows))
const rowCount = computed(() => allRows.value.length)
const totalCount = computed(() => props.permissions.length)
const checkedCount = computed(() => checked.value.length)
const coveredCount = computed(
  () => allRows.value.filter((row) => row.items.some((item) => checked.value.includes(item.code))).length,
)
const allChecked = computed(() => totalCount.value > 0 && checkedCount.value === totalCount.value)

const addedCount = computed(
  () => checked.value.filter((code) => !baseline.value.includes(code)).length,
)
const removedCount = computed(
  () => baseline.value.filter((code) => !checked.value.includes(code)).length,
)
const dirtyCount = computed(() => addedCount.value + removedCount.value)

const CATEGORY_ICONS: Record<string, string> = {
  overview: 'chart-bar',
  resource: 'view-list',
  binding: 'swap',
  tenant: 'building',
  user: 'usergroup',
  audit: 'history',
  setting: 'setting',
  rbac: 'lock-on',
  feishu: 'link',
  model: 'cloud',
}

function iconFor(category: string) {
  return CATEGORY_ICONS[category] || 'view-list'
}

function permissionHint(permission: PlatformPermission) {
  return permission.description ? `${permission.description} · ${permission.code}` : permission.code
}

function rowChecked(row: PermRow) {
  return row.items.filter((item) => checked.value.includes(item.code)).length
}

function enterEdit() {
  if (locked.value || !props.canWrite) return
  checked.value = [...baseline.value]
  editing.value = true
}

function cancelEdit() {
  checked.value = [...baseline.value]
  editing.value = false
}

function toggleOne(code: string, value: boolean) {
  if (!editing.value) return
  checked.value = value
    ? Array.from(new Set([...checked.value, code]))
    : checked.value.filter((item) => item !== code)
}

function toggleRow(row: PermRow, value: boolean) {
  if (!editing.value) return
  const codes = row.items.map((item) => item.code)
  checked.value = value
    ? Array.from(new Set([...checked.value, ...codes]))
    : checked.value.filter((code) => !codes.includes(code))
}

function toggleAll(value: boolean) {
  if (!editing.value) return
  checked.value = value ? props.permissions.map((item) => item.code) : []
}

async function save() {
  if (!props.role || saving.value) return
  saving.value = true
  try {
    await updatePlatformRole(props.role.code, {
      name: props.role.name,
      description: props.role.description,
      permissions: checked.value,
    })
    MessagePlugin.success(t('admin.saved'))
    editing.value = false
    emit('saved')
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    saving.value = false
  }
}

watch(
  () => props.role?.code,
  () => {
    editing.value = false
    checked.value = [...baseline.value]
  },
  { immediate: true },
)

watch(baseline, (next) => {
  if (!editing.value) checked.value = [...next]
})
</script>
