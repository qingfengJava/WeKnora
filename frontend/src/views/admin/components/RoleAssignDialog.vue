<template>
  <t-dialog
    v-model:visible="visibleProxy"
    :header="$t('admin.assignRoles')"
    :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
    :cancel-btn="$t('admin.cancel')"
    :on-confirm="submit"
    width="480px"
  >
    <p class="admin-muted role-assign__user">{{ user?.name || user?.username }} · {{ user?.email }}</p>
    <t-checkbox-group v-model="checked" class="role-assign__list">
      <t-checkbox v-for="role in roles" :key="role.code" :value="role.code" class="role-assign__item">
        <span class="role-assign__label">
          {{ role.name }}（{{ role.code }}）
          <span class="admin-count">{{ $t('admin.assignRolesPreview', { count: role.permissions?.length || 0 }) }}</span>
        </span>
      </t-checkbox>
    </t-checkbox-group>
    <p class="admin-form-hint">{{ $t('admin.assignRolesHint') }}</p>
  </t-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { listPlatformRoles, setPlatformUserRoles, type PlatformRole, type RoleAssignUser } from '@/api/admin'

const props = defineProps<{
  visible: boolean
  user: RoleAssignUser | null
}>()

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'saved'): void
}>()

const { t } = useI18n()

const visibleProxy = computed({
  get: () => props.visible,
  set: (value: boolean) => emit('update:visible', value),
})

const roles = ref<PlatformRole[]>([])
const checked = ref<string[]>([])
const submitting = ref(false)

async function submit() {
  if (!props.user) return
  submitting.value = true
  try {
    await setPlatformUserRoles(props.user.user_id, checked.value)
    MessagePlugin.success(t('admin.saved'))
    emit('saved')
    visibleProxy.value = false
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    submitting.value = false
  }
}

watch(
  () => props.visible,
  async (value) => {
    if (!value) return
    checked.value = [...(props.user?.roles || [])]
    try {
      roles.value = await listPlatformRoles()
    } catch (e: any) {
      MessagePlugin.error(e?.message || t('admin.loadFailed'))
    }
  },
)
</script>

<style scoped>
.role-assign__user {
  margin: 0 0 var(--app-space-3);
}

.role-assign__list {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
}

.role-assign__label {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-2);
}
</style>