<template>
  <t-dialog
    v-model:visible="visibleProxy"
    :header="mode === 'create' ? $t('admin.roleCreate') : $t('admin.roleEdit')"
    :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
    :cancel-btn="$t('admin.cancel')"
    :on-confirm="submit"
    width="640px"
  >
    <t-form :data="editor" label-width="100px" label-align="right">
      <t-form-item v-if="mode === 'edit'" :label="$t('admin.roleCode')">
        <t-input v-model="editor.code" disabled />
      </t-form-item>
      <t-form-item :label="$t('admin.roleName')">
        <t-input v-model="editor.name" />
      </t-form-item>
      <t-form-item :label="$t('admin.roleDescription')">
        <t-input v-model="editor.description" />
      </t-form-item>
    </t-form>
  </t-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  createPlatformRole,
  updatePlatformRole,
  type PlatformRole,
} from '@/api/admin'

const props = defineProps<{
  visible: boolean
  mode: 'create' | 'edit'
  role: PlatformRole | null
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

const editor = reactive({ code: '', name: '', description: '' })
const submitting = ref(false)

async function submit() {
  const name = editor.name.trim()
  if (!name) {
    MessagePlugin.error(t('admin.roleName'))
    return
  }
  submitting.value = true
  try {
    if (props.mode === 'create') {
      await createPlatformRole({
        name,
        description: editor.description.trim(),
        permissions: [],
      })
    } else if (props.role) {
      await updatePlatformRole(props.role.code, {
        name,
        description: editor.description.trim(),
        permissions: props.role.permissions ?? [],
      })
    }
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
  (value) => {
    if (!value) return
    if (props.mode === 'edit' && props.role) {
      editor.code = props.role.code
      editor.name = props.role.name
      editor.description = props.role.description || ''
    } else {
      editor.code = ''
      editor.name = ''
      editor.description = ''
    }
  },
)
</script>
