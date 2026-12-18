<template>
  <div class="admin-models">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navModels') }}</h1>
        <p>{{ $t('admin.modelsSubtitle') }}</p>
      </div>
      <t-button v-if="canGovern && tab === 'platform'" theme="primary" @click="openCreate">
        <template #icon><t-icon name="add" /></template>
        {{ $t('admin.modelCreate') }}
      </t-button>
    </header>

    <section class="admin-kpi-row">
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.modelsTotal') }}</span>
        <span class="admin-kpi-card__value">{{ inventory.platform.length }}</span>
      </div>
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.modelsOpen') }}</span>
        <span class="admin-kpi-card__value">{{ openCount }}</span>
      </div>
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.modelsClosed') }}</span>
        <span class="admin-kpi-card__value">{{ inventory.platform.length - openCount }}</span>
      </div>
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.modelsPersonal') }}</span>
        <span class="admin-kpi-card__value">{{ inventory.personal.length }}</span>
      </div>
    </section>

    <section class="admin-card">
      <t-tabs v-model="tab">
        <t-tab-panel value="platform" :label="$t('admin.modelsPlatformTab')" />
        <t-tab-panel value="personal" :label="$t('admin.modelsPersonalTab')" />
      </t-tabs>

      <t-table
        class="admin-table"
        :data="tab === 'platform' ? inventory.platform : inventory.personal"
        :columns="columns"
        :loading="loading"
        row-key="id"
        hover
        :empty="$t('admin.empty')"
        size="medium"
      >
        <template #type="{ row }">
          <t-tag theme="primary" variant="light">{{ typeLabel(row.type) }}</t-tag>
        </template>
        <template #managed="{ row }">
          <span class="admin-muted">{{ row.managed_by === 'yaml' ? $t('admin.modelManagedYaml') : $t('admin.modelManagedManual') }}</span>
        </template>
        <template #enabled="{ row }">
          <t-tag :theme="row.platform_enabled ? 'success' : 'danger'" variant="light-outline">
            {{ row.platform_enabled ? $t('admin.modelOpen') : $t('admin.modelClose') }}
          </t-tag>
        </template>
        <template #actions="{ row }">
          <div v-if="canGovern && tab === 'platform'" class="model-actions">
            <t-button size="small" variant="text" theme="primary" @click="openEdit(row)">
              {{ $t('admin.edit') }}
            </t-button>
            <t-button
              size="small"
              variant="text"
              :theme="row.platform_enabled ? 'danger' : 'success'"
              @click="openToggle(row)"
            >
              {{ row.platform_enabled ? $t('admin.modelClose') : $t('admin.modelOpen') }}
            </t-button>
          </div>
          <span v-else class="admin-muted">-</span>
        </template>
      </t-table>
    </section>

    <t-dialog
      v-model:visible="toggleDialog.visible"
      :header="$t('admin.modelToggleTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitToggle"
    >
      <p class="models-dialog__tip">
        {{
          toggleDialog.enabled
            ? $t('admin.modelOpenConfirm', { name: toggleDialog.name })
            : $t('admin.modelCloseConfirm', { name: toggleDialog.name })
        }}
      </p>
      <t-textarea v-model="toggleDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
    </t-dialog>

    <t-dialog
      v-model:visible="formDialog.visible"
      :header="formDialog.id ? $t('admin.modelEditTitle') : $t('admin.modelCreateTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      width="640px"
      @confirm="submitForm"
    >
      <div class="models-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.modelName') }}</span>
          <t-input v-model="formDialog.name" placeholder="qwen-plus" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.modelDisplayName') }}</span>
          <t-input v-model="formDialog.displayName" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.modelType') }}</span>
          <t-select v-model="formDialog.type">
            <t-option value="KnowledgeQA" :label="$t('admin.modelTypeQA')" />
            <t-option value="Embedding" :label="$t('admin.modelTypeEmbedding')" />
            <t-option value="Rerank" :label="$t('admin.modelTypeRerank')" />
            <t-option value="VLLM" :label="$t('admin.modelTypeVLLM')" />
            <t-option value="ASR" :label="$t('admin.modelTypeASR')" />
          </t-select>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.modelSource') }}</span>
          <t-select v-model="formDialog.source" filterable>
            <t-option v-for="s in sourceOptions" :key="s" :value="s" :label="s" />
          </t-select>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.modelBaseUrl') }}</span>
          <t-input v-model="formDialog.baseUrl" placeholder="https://..." />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.modelApiKey') }}</span>
          <t-input v-model="formDialog.apiKey" type="password" :placeholder="formDialog.id ? $t('admin.modelApiKeyKeep') : 'sk-...'" />
        </div>
        <div class="admin-field admin-field--full">
          <span class="admin-field__label">{{ $t('admin.modelDesc') }}</span>
          <t-textarea v-model="formDialog.description" :maxlength="500" />
        </div>
        <div class="admin-field admin-field--full">
          <span class="admin-field__label">{{ $t('admin.reasonPlaceholder') }}</span>
          <t-textarea v-model="formDialog.reason" :maxlength="200" />
        </div>
      </div>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  listAdminModels,
  toggleAdminModelOpen,
  createAdminPlatformModel,
  updateAdminPlatformModel,
  type AdminModelItem,
  type AdminModelsInventory,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'

const { t } = useI18n()
const access = useAdminAccessStore()
const canGovern = computed(() => access.isSystemAdmin)

const tab = ref<'platform' | 'personal'>('platform')
const loading = ref(false)
const submitting = ref(false)
const inventory = ref<AdminModelsInventory>({ platform: [], personal: [] })

const openCount = computed(() => inventory.value.platform.filter((m) => m.platform_enabled).length)

const sourceOptions = [
  'remote', 'openai', 'aliyun', 'zhipu', 'volcengine', 'deepseek', 'hunyuan',
  'minimax', 'gemini', 'siliconflow', 'jina', 'openrouter', 'litellm', 'azure_openai', 'local',
]

const toggleDialog = reactive({ visible: false, id: '', name: '', enabled: false, reason: '' })
const formDialog = reactive({
  visible: false,
  id: '',
  name: '',
  displayName: '',
  type: 'KnowledgeQA',
  source: 'openai',
  baseUrl: '',
  apiKey: '',
  description: '',
  reason: '',
})

const columns = computed(() => {
  const base = [
    { colKey: 'name', title: t('admin.modelName'), align: 'center' as const },
    { colKey: 'type', title: t('admin.modelType'), width: 130, align: 'center' as const },
    { colKey: 'source', title: t('admin.modelSource'), width: 130, align: 'center' as const },
  ]
  if (tab.value === 'platform') {
    return [
      ...base,
      { colKey: 'managed', title: t('admin.modelManaged'), width: 120, align: 'center' as const },
      { colKey: 'enabled', title: t('admin.status'), width: 110, align: 'center' as const },
      { colKey: 'actions', title: t('admin.actions'), width: 160, align: 'center' as const },
    ]
  }
  return [
    ...base,
    { colKey: 'tenant_name', title: t('admin.tenant'), align: 'center' as const },
    { colKey: 'created_at', title: t('admin.createdAt'), width: 180, align: 'center' as const },
  ]
})

function typeLabel(type: string) {
  const map: Record<string, string> = {
    KnowledgeQA: t('admin.modelTypeQA'),
    Embedding: t('admin.modelTypeEmbedding'),
    Rerank: t('admin.modelTypeRerank'),
    VLLM: t('admin.modelTypeVLLM'),
    ASR: t('admin.modelTypeASR'),
  }
  return map[type] || type
}

async function load() {
  loading.value = true
  try {
    inventory.value = await listAdminModels()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function openToggle(row: AdminModelItem) {
  toggleDialog.id = row.id
  toggleDialog.name = row.display_name || row.name
  toggleDialog.enabled = !row.platform_enabled
  toggleDialog.reason = ''
  toggleDialog.visible = true
}

function openCreate() {
  Object.assign(formDialog, {
    visible: true, id: '', name: '', displayName: '', type: 'KnowledgeQA',
    source: 'openai', baseUrl: '', apiKey: '', description: '', reason: '',
  })
}

function openEdit(row: AdminModelItem) {
  Object.assign(formDialog, {
    visible: true, id: row.id, name: row.name, displayName: row.display_name,
    type: row.type, source: row.source, baseUrl: '', apiKey: '',
    description: row.description, reason: '',
  })
}

async function submitToggle() {
  if (!toggleDialog.reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return
  }
  submitting.value = true
  try {
    await toggleAdminModelOpen(toggleDialog.id, toggleDialog.enabled, toggleDialog.reason.trim())
    MessagePlugin.success(t('admin.modelToggleSuccess'))
    toggleDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function submitForm() {
  if (!formDialog.name.trim() || !formDialog.reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return
  }
  const payload = {
    name: formDialog.name.trim(),
    display_name: formDialog.displayName,
    type: formDialog.type,
    source: formDialog.source,
    description: formDialog.description,
    parameters: {
      base_url: formDialog.baseUrl || undefined,
      api_key: formDialog.apiKey || undefined,
    },
  }
  submitting.value = true
  try {
    if (formDialog.id) {
      await updateAdminPlatformModel(formDialog.id, payload, formDialog.reason.trim())
      MessagePlugin.success(t('admin.modelUpdated'))
    } else {
      await createAdminPlatformModel(payload, formDialog.reason.trim())
      MessagePlugin.success(t('admin.modelCreated'))
    }
    formDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.admin-kpi-row {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: var(--app-space-4);
  margin-bottom: var(--app-space-4);
}

.admin-kpi-card {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
  padding: var(--app-space-5);
  background: var(--wk-card);
  border-radius: var(--app-radius-lg);
  box-shadow: var(--wk-shadow-2);
}

.admin-kpi-card__label {
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
}

.admin-kpi-card__value {
  color: var(--wk-ink);
  font-size: var(--app-text-2xl);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.model-actions {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
}

.models-dialog__tip {
  margin: 0 0 var(--app-space-3);
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  line-height: 1.6;
}

.models-form {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--app-space-3);
}

.models-form .admin-field--full {
  grid-column: 1 / -1;
}

@media (max-width: 768px) {
  .admin-kpi-row {
    grid-template-columns: repeat(2, 1fr);
  }

  .models-form {
    grid-template-columns: 1fr;
  }
}
</style>