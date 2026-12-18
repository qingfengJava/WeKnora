<template>
  <div class="admin-roles">
    <div class="roles-head">
      <p class="roles-head__desc">{{ $t('admin.rolesPageDesc') }}</p>
      <t-button variant="outline" size="small" @click="refresh">
        <template #icon><t-icon name="refresh" /></template>
        {{ $t('admin.refresh') }}
      </t-button>
    </div>
    <div class="roles-layout">
      <RoleRail
        :roles="roles"
        :loading="loadingRoles"
        :selected-code="selectedCode"
        :can-write="canWrite"
        @select="selectRole"
        @create="openCreate"
      />

      <section class="roles-detail admin-card">
        <template v-if="selectedRole">
          <header class="roles-detail__head">
            <div class="roles-detail__title">
              <h2>{{ selectedRole.name }}</h2>
              <t-tag size="small" :theme="selectedRole.is_builtin ? 'primary' : 'default'" variant="light">
                {{ selectedRole.is_builtin ? $t('admin.builtin') : $t('admin.customRole') }}
              </t-tag>
              <span class="roles-detail__code">{{ selectedRole.code }}</span>
            </div>
            <div v-if="canWrite" class="roles-detail__actions">
              <t-button variant="outline" size="small" @click="openEdit">{{ $t('admin.edit') }}</t-button>
              <t-button
                v-if="!selectedRole.is_builtin"
                theme="danger"
                variant="text"
                size="small"
                @click="askRemoveRole"
              >
                {{ $t('admin.delete') }}
              </t-button>
            </div>
          </header>
          <div class="roles-detail__summary">
            <p class="roles-detail__desc" :title="selectedRole.description || undefined">
              {{ selectedRole.description || '-' }}
            </p>
            <div class="roles-detail__meta">
              <span>{{ $t('admin.rolePermissions') }}<b class="admin-count">{{ selectedRole.permissions?.length || 0 }}</b></span>
              <span>{{ $t('admin.roleUserCount') }}<b class="admin-count">{{ selectedRole.user_count }}</b></span>
            </div>
          </div>
          <t-tabs v-model="activeTab">
            <t-tab-panel value="members" :label="$t('admin.roleMembersTab')">
              <RoleMembersPanel
                :role="selectedRole"
                :roles="roles"
                :can-write="canWrite"
                @changed="loadRoles"
                @switch-role="selectRole"
              />
            </t-tab-panel>
            <t-tab-panel value="permissions" :label="$t('admin.rolePermissionsTab')">
              <RolePermissionsPanel
                :role="selectedRole"
                :permissions="permissions"
                :can-write="canWrite"
                @saved="loadRoles"
              />
            </t-tab-panel>
          </t-tabs>
        </template>
        <div v-else-if="loadingRoles" class="roles-detail__loading">
          <span class="admin-skeleton roles-detail__skeleton-title" />
          <span class="admin-skeleton roles-detail__skeleton-line" />
          <span class="admin-skeleton roles-detail__skeleton-line" />
        </div>
        <div v-else class="admin-empty">
          <t-icon name="usergroup" size="48px" />
          <p class="admin-empty__title">{{ $t('admin.empty') }}</p>
        </div>
      </section>
    </div>

    <RoleEditorDialog
      v-model:visible="editorVisible"
      :mode="editorMode"
      :role="editorRole"
      @saved="loadRoles"
    />

    <t-dialog
      v-model:visible="deleteVisible"
      theme="warning"
      :header="$t('admin.deleteRoleTitle')"
      :confirm-btn="{ content: $t('admin.delete'), theme: 'danger' }"
      :cancel-btn="$t('admin.cancel')"
      :on-confirm="confirmRemoveRole"
      width="440px"
    >
      <p class="roles-confirm-text">{{ $t('admin.deleteRoleConfirm', { name: deletingRole?.name || '' }) }}</p>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  listPlatformPermissions,
  listPlatformRoles,
  removePlatformRole,
  type PlatformPermission,
  type PlatformRole,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'
import RoleRail from './components/RoleRail.vue'
import RoleMembersPanel from './components/RoleMembersPanel.vue'
import RolePermissionsPanel from './components/RolePermissionsPanel.vue'
import RoleEditorDialog from './components/RoleEditorDialog.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const access = useAdminAccessStore()

const canWrite = computed(() => access.has('admin.rbac.write'))

const roles = ref<PlatformRole[]>([])
const permissions = ref<PlatformPermission[]>([])
const loadingRoles = ref(false)
const selectedCode = ref('')
const activeTab = ref<'members' | 'permissions'>('members')

const editorVisible = ref(false)
const editorMode = ref<'create' | 'edit'>('create')
const editorRole = ref<PlatformRole | null>(null)
const deleteVisible = ref(false)
const deletingRole = ref<PlatformRole | null>(null)

const selectedRole = computed(() => roles.value.find((role) => role.code === selectedCode.value) || null)

function selectRole(code: string) {
  selectedCode.value = code
  router.replace({ query: { ...route.query, role: code } })
}

async function loadRoles() {
  loadingRoles.value = true
  try {
    roles.value = await listPlatformRoles()
    if (!roles.value.some((role) => role.code === selectedCode.value)) {
      selectedCode.value = roles.value[0]?.code || ''
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loadingRoles.value = false
  }
}

function refresh() {
  loadRoles()
  loadPermissions()
}

async function loadPermissions() {
  try {
    permissions.value = await listPlatformPermissions()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  }
}

function openCreate() {
  editorMode.value = 'create'
  editorRole.value = null
  editorVisible.value = true
}

function openEdit() {
  if (!selectedRole.value) return
  editorMode.value = 'edit'
  editorRole.value = selectedRole.value
  editorVisible.value = true
}

function askRemoveRole() {
  deletingRole.value = selectedRole.value
  deleteVisible.value = true
}

async function confirmRemoveRole() {
  if (!deletingRole.value) return
  try {
    await removePlatformRole(deletingRole.value.code)
    MessagePlugin.success(t('admin.deleted'))
    deleteVisible.value = false
    await loadRoles()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.deleteFailed'))
  }
}

onMounted(async () => {
  await Promise.all([loadRoles(), loadPermissions()])
  const queryRole = String(route.query.role || '')
  if (queryRole && roles.value.some((role) => role.code === queryRole)) {
    selectedCode.value = queryRole
  }
})
</script>

<style scoped>
.roles-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-3);
  margin-bottom: var(--app-space-4);
}

.roles-head__desc {
  margin: 0;
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
}

.roles-layout {
  display: grid;
  grid-template-columns: 264px minmax(0, 1fr);
  gap: var(--app-space-4);
  align-items: start;
}

.roles-detail {
  min-width: 0;
}

/* 列表与详情是并排的两张卡片，抵消 .admin-card + .admin-card 的纵向间距，保证卡片标题同高对齐。 */
.roles-layout .roles-detail.admin-card {
  margin-top: 0;
}

/* 标签页容器与内容区默认 overflow:hidden 会拦截粘性定位（保存条），放开同用户页先例。 */
.roles-detail :deep(.t-tabs),
.roles-detail :deep(.t-tabs__content) {
  overflow: visible;
}

.roles-detail :deep(.t-tab-panel) {
  padding-top: var(--app-space-4);
}

.roles-detail__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-3);
  min-height: var(--app-space-8);
}

.roles-detail__title {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
  min-width: 0;
}

.roles-detail__title h2 {
  margin: 0;
  color: var(--wk-ink);
  font-size: var(--wk-fs-card-title);
  font-weight: 600;
}

.roles-detail__code {
  color: var(--wk-text-muted);
  font-family: var(--app-font-family-mono);
  font-size: var(--app-text-sm);
}

.roles-detail__actions {
  display: flex;
  gap: var(--app-space-2);
  flex-shrink: 0;
}

.roles-detail__summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-4);
  margin: var(--app-space-2) 0;
}

.roles-detail__desc {
  flex: 1 1 auto;
  min-width: 0;
  margin: 0;
  overflow: hidden;
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.roles-detail__meta {
  display: flex;
  flex: 0 0 auto;
  gap: var(--app-space-4);
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
}

.roles-detail__meta span {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-2);
}

.roles-detail__loading {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.roles-detail__skeleton-title {
  width: 200px;
  height: var(--app-space-6);
}

.roles-detail__skeleton-line {
  width: 100%;
  height: var(--app-space-8);
}

.roles-confirm-text {
  margin: 0;
  color: var(--wk-ink);
  font-size: var(--app-text-base);
  line-height: 1.6;
}

@media (max-width: 1024px) {
  .roles-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>