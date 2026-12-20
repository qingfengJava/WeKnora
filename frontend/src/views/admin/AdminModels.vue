<template>
  <div class="admin-models">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navModels') }}</h1>
        <p>{{ $t('admin.modelsSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('admin.refresh') }}
        </t-button>
        <t-button v-if="canGovern && tab === 'platform'" theme="primary" @click="openCreate">
          <template #icon><t-icon name="add" /></template>
          {{ $t('admin.modelCreate') }}
        </t-button>
      </div>
    </header>

    <section class="admin-stat-grid models-kpi-grid">
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon"><t-icon name="cpu" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.modelsTotal') }}</div>
          <div class="admin-stat-card__value">{{ inventory.platform.length }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="check-circle" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.modelsOpen') }}</div>
          <div class="admin-stat-card__value">{{ openCount }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-warn"><t-icon name="close-circle" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.modelsClosed') }}</div>
          <div class="admin-stat-card__value">{{ inventory.platform.length - openCount }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-gold"><t-icon name="lock-on" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.modelsPersonal') }}</div>
          <div class="admin-stat-card__value">{{ inventory.personal.length }}</div>
        </div>
      </div>
    </section>

    <section class="admin-models-content">
      <t-tabs v-model="tab" class="models-tabs" @change="onScopeChange">
        <t-tab-panel value="platform" :label="$t('admin.modelsPlatformTab')" />
        <t-tab-panel value="personal" :label="$t('admin.modelsPersonalTab')" />
      </t-tabs>

      <div class="model-toolbar">
        <t-tabs v-model="typeFilter" class="model-type-tabs">
          <t-tab-panel v-for="t in typeTabs" :key="t.value" :value="t.value">
            <template #label>
              <span class="model-type-tab">
                <t-icon :name="t.icon" size="16px" />
                <span>{{ t.label }}</span>
                <span class="model-tab-count">{{ t.count }}</span>
              </span>
            </template>
          </t-tab-panel>
        </t-tabs>
        <t-input v-model="query" class="model-search" :placeholder="$t('admin.keyword')" clearable>
          <template #prefix-icon><t-icon name="search" /></template>
        </t-input>
      </div>

      <div v-if="tab === 'personal'" class="model-scope-hint">
        <t-icon name="info-circle" size="16px" />
        <span>{{ $t('admin.modelsPersonalHint') }}</span>
      </div>

      <div v-if="loading && !visibleModels.length" class="admin-card-grid">
        <div v-for="n in 6" :key="'md-sk-' + n" class="admin-entity-card is-skeleton">
          <div class="admin-entity-card__skeleton-head">
            <t-skeleton
              animation="gradient"
              :row-col="[[{ width: '36px', height: '36px', type: 'rect' }, { width: '54%', height: '18px' }]]"
            />
          </div>
          <t-skeleton
            animation="gradient"
            :row-col="[{ width: '100%', height: '14px' }, { width: '68%', height: '14px' }]"
          />
        </div>
      </div>

      <div v-else-if="!visibleModels.length" class="admin-empty-state">
        <span class="admin-empty-state__icon"><t-icon name="cpu" size="24px" /></span>
        <p class="admin-empty-state__title">{{ $t('admin.empty') }}</p>
        <p class="admin-empty-state__desc">{{ $t('admin.modelsSubtitle') }}</p>
        <div v-if="query || typeFilter !== 'all'" class="admin-empty-state__actions">
          <t-button variant="outline" @click="resetFilters">{{ $t('admin.resetFilters') }}</t-button>
        </div>
        <div v-else-if="canGovern && tab === 'platform'" class="admin-empty-state__actions">
          <t-button theme="primary" @click="openCreate">
            <template #icon><t-icon name="add" /></template>
            {{ $t('admin.modelCreate') }}
          </t-button>
        </div>
      </div>

      <div v-else class="admin-card-grid">
        <article
          v-for="row in visibleModels"
          :key="row.id"
          class="admin-entity-card"
          :class="{ 'admin-entity-card--clickable': canGovern && tab === 'platform' }"
          :tabindex="canGovern && tab === 'platform' ? 0 : undefined"
          :role="canGovern && tab === 'platform' ? 'button' : undefined"
          @click="onCardClick(row)"
          @keydown.enter.prevent="onCardClick(row)"
        >
          <div class="admin-entity-card__head">
            <span class="admin-entity-card__avatar" :class="typeAvatarClass(row.type)" aria-hidden="true">
              <t-icon :name="typeIcon(row.type)" size="18px" />
            </span>
            <div class="admin-entity-card__heading">
              <div class="admin-entity-card__title-row">
                <h3 class="admin-entity-card__title" :title="displayName(row)">
                  {{ displayName(row) }}
                </h3>
                <t-tag theme="primary" variant="light" size="small">{{ typeLabel(row.type) }}</t-tag>
              </div>
              <div class="admin-entity-card__meta">
                <span class="model-vendor">
                  <img v-if="vendorIcon(row)" :src="vendorIcon(row)" class="model-vendor__icon" alt="" />
                  <span>{{ vendorLabel(row) }}</span>
                </span>
                <span class="admin-entity-card__meta-sep">·</span>
                <span>{{ row.name }}</span>
              </div>
            </div>
            <t-popup
              v-if="canGovern && tab === 'platform'"
              trigger="click"
              placement="bottom-right"
              destroy-on-close
              @click.stop
            >
              <button type="button" class="admin-entity-card__menu" :aria-label="$t('admin.moreActions')" @click.stop>
                <t-icon name="ellipsis" size="16px" />
              </button>
              <template #content>
                <div class="admin-menu-list" @click.stop>
                  <button type="button" class="admin-menu-item" @click.stop="openEdit(row)">
                    <t-icon name="edit" size="14px" />
                    {{ $t('admin.edit') }}
                  </button>
                  <button
                    type="button"
                    class="admin-menu-item"
                    :class="{ 'admin-menu-item--danger': row.platform_enabled }"
                    @click.stop="openToggle(row)"
                  >
                    <t-icon name="poweroff" size="14px" />
                    {{ row.platform_enabled ? $t('admin.modelClose') : $t('admin.modelOpen') }}
                  </button>
                </div>
              </template>
            </t-popup>
          </div>

          <p class="admin-entity-card__desc" :class="{ 'is-empty': !row.description }">
            {{ row.description || $t('admin.noDescription') }}
          </p>

          <div class="admin-entity-card__section">
            <t-tag v-if="row.type === 'Embedding' && dimension(row)" theme="default" variant="light" size="small">
              {{ $t('model.editor.dimensionLabel') }} {{ dimension(row) }}
            </t-tag>
            <t-tag v-if="row.type === 'KnowledgeQA' || row.type === 'VLLM'" theme="default" variant="light" size="small">
              {{ formatContextWindow(row.parameters?.context_window) }} tokens
            </t-tag>
            <t-tag v-if="row.parameters?.supports_vision || row.type === 'VLLM'" theme="default" variant="light" size="small">
              <t-icon name="image" size="12px" />
              {{ $t('model.editor.supportsVisionLabel') }}
            </t-tag>
          </div>

          <div class="admin-entity-card__footer">
            <div class="admin-entity-card__stats">
              <template v-if="tab === 'platform'">
                <t-tag :theme="row.platform_enabled ? 'success' : 'danger'" variant="light-outline" size="small">
                  {{ row.platform_enabled ? $t('admin.modelOpen') : $t('admin.modelClose') }}
                </t-tag>
                <span class="admin-entity-card__stat">
                  {{ row.managed_by === 'yaml' ? $t('admin.modelManagedYaml') : $t('admin.modelManagedManual') }}
                </span>
              </template>
              <template v-else>
                <span class="admin-entity-card__stat">
                  <t-icon name="building" size="14px" />
                  {{ row.tenant_name || '-' }}
                </span>
              </template>
            </div>
            <span class="admin-entity-card__stat">{{ formatAdminTime(row.updated_at) }}</span>
          </div>
        </article>
      </div>
    </section>

    <t-dialog
      v-model:visible="toggleDialog.visible"
      :header="$t('admin.modelOpen') + ' / ' + $t('admin.modelClose')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitToggle"
    >
      <p class="model-dialog__tip">
        {{
          toggleDialog.enabled
            ? $t('admin.modelOpenConfirm', { name: toggleDialog.name })
            : $t('admin.modelCloseConfirm', { name: toggleDialog.name })
        }}
      </p>
      <t-textarea v-model="toggleDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
    </t-dialog>

    <!-- 接入 / 编辑平台模型：直接复用前台的模型编辑抽屉（类型 / 厂商 / Base URL / 密钥 / 参数） -->
    <ModelEditorDialog
      v-model:visible="editorVisible"
      :model-type="editorModelType"
      :model-data="editorModelData"
      :save-model="handleModelSave"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import ModelEditorDialog from '@/components/ModelEditorDialog.vue'
import {
  createAdminPlatformModel,
  listAdminModels,
  toggleAdminModelOpen,
  updateAdminPlatformModel,
  type AdminModelItem,
  type AdminModelsInventory,
  type AdminPlatformModelPayload,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'
import { useModelProvidersStore } from '@/stores/modelProviders'
import { formatAdminTime } from '@/utils/adminFormat'
import { formatContextWindow } from '@/utils/contextWindow'

type EditorModelType = 'chat' | 'embedding' | 'rerank' | 'vllm' | 'asr'
type TypeFilter = 'all' | EditorModelType

const { t, locale } = useI18n()
const access = useAdminAccessStore()
const providersStore = useModelProvidersStore()

const loading = ref(false)
const submitting = ref(false)
const inventory = ref<AdminModelsInventory>({ platform: [], personal: [] })
const tab = ref<'platform' | 'personal'>('platform')
const typeFilter = ref<TypeFilter>('all')
const query = ref('')

const canGovern = computed(() => access.has('admin.model.write'))
const openCount = computed(() => inventory.value.platform.filter((m) => m.platform_enabled).length)

const backendTypeToEditor: Record<string, EditorModelType> = {
  KnowledgeQA: 'chat',
  Embedding: 'embedding',
  Rerank: 'rerank',
  VLLM: 'vllm',
  ASR: 'asr',
}

const editorTypeToBackend: Record<EditorModelType, AdminPlatformModelPayload['type']> = {
  chat: 'KnowledgeQA',
  embedding: 'Embedding',
  rerank: 'Rerank',
  vllm: 'VLLM',
  asr: 'ASR',
}

function editorType(row: AdminModelItem): EditorModelType {
  return backendTypeToEditor[row.type] || 'chat'
}

function typeIcon(type: string): string {
  const map: Record<string, string> = {
    KnowledgeQA: 'chat',
    Embedding: 'chart-bubble',
    Rerank: 'filter-sort',
    VLLM: 'image',
    ASR: 'sound',
  }
  return map[type] || 'cpu'
}

function typeAvatarClass(type: string): string {
  if (type === 'Embedding') return 'is-neutral'
  if (type === 'Rerank') return 'is-gold'
  if (type === 'VLLM') return 'is-success'
  return ''
}

function typeLabel(type: string): string {
  const map: Record<string, string> = {
    KnowledgeQA: t('admin.modelTypeQA'),
    Embedding: t('admin.modelTypeEmbedding'),
    Rerank: t('admin.modelTypeRerank'),
    VLLM: t('admin.modelTypeVLLM'),
    ASR: t('admin.modelTypeASR'),
  }
  return map[type] || type
}

function displayName(row: AdminModelItem): string {
  return (row.display_name || '').trim() || row.name
}

function dimension(row: AdminModelItem): number | undefined {
  return row.parameters?.embedding_parameters?.dimension
}

function vendorIcon(row: AdminModelItem): string {
  const provider = row.parameters?.provider
  if (row.source === 'local' || !provider) return ''
  return providersStore.iconFor(provider)
}

function vendorLabel(row: AdminModelItem): string {
  if (row.source === 'local') return 'Ollama'
  const provider = row.parameters?.provider || ''
  if (provider === 'generic') return t('modelSettings.source.custom')
  if (provider) return providersStore.labelFor(provider, String(locale.value || '')) || provider
  return t('modelSettings.source.remote')
}

const scopedModels = computed(() =>
  tab.value === 'platform' ? inventory.value.platform : inventory.value.personal,
)

const typeTabs = computed(() => {
  const all = scopedModels.value
  const countOf = (type: EditorModelType) => all.filter((m) => editorType(m) === type).length
  const tabs: Array<{ value: TypeFilter; label: string; icon: string; count: number }> = [
    { value: 'all', label: t('common.all'), icon: 'view-module', count: all.length },
  ]
  const types: EditorModelType[] = ['chat', 'embedding', 'rerank', 'vllm', 'asr']
  for (const type of types) {
    tabs.push({
      value: type,
      label: t(`modelSettings.typeShort.${type}`),
      icon: typeIcon(editorTypeToBackend[type]),
      count: countOf(type),
    })
  }
  return tabs
})

const visibleModels = computed(() => {
  const kw = query.value.trim().toLowerCase()
  return scopedModels.value.filter((row) => {
    if (typeFilter.value !== 'all' && editorType(row) !== typeFilter.value) return false
    if (!kw) return true
    return (
      displayName(row).toLowerCase().includes(kw) ||
      row.name.toLowerCase().includes(kw) ||
      vendorLabel(row).toLowerCase().includes(kw)
    )
  })
})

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

function onScopeChange() {
  typeFilter.value = 'all'
}

function resetFilters() {
  query.value = ''
  typeFilter.value = 'all'
}

// ---- toggle open / close ----
const toggleDialog = reactive({ visible: false, id: '', name: '', enabled: false, reason: '' })
function openToggle(row: AdminModelItem) {
  Object.assign(toggleDialog, {
    visible: true,
    id: row.id,
    name: displayName(row),
    enabled: !row.platform_enabled,
    reason: '',
  })
}
async function submitToggle() {
  if (!toggleDialog.reason.trim()) return MessagePlugin.warning(t('admin.reasonRequired'))
  submitting.value = true
  try {
    await toggleAdminModelOpen(toggleDialog.id, toggleDialog.enabled, toggleDialog.reason.trim())
    toggleDialog.visible = false
    MessagePlugin.success(t('admin.saveSuccess'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    submitting.value = false
  }
}

// ---- reuse frontend ModelEditorDialog ----
const editorVisible = ref(false)
const editorModelType = ref<EditorModelType>('chat')
const editorModelData = ref<any>(null)

function toEditorModel(row: AdminModelItem) {
  const p: any = row.parameters || {}
  return {
    id: row.id,
    name: row.name,
    displayName: row.display_name || '',
    source: row.source,
    modelName: row.name,
    baseUrl: p.base_url || '',
    apiKey: '',
    provider: p.provider || '',
    dimension: p.embedding_parameters?.dimension,
    supportsDimensionOverride: p.embedding_parameters?.supports_dimension_override || false,
    isBuiltin: row.is_builtin || false,
    supportsVision: p.supports_vision || false,
    contextWindow: p.context_window || undefined,
    maxConcurrency: p.max_concurrency,
    maxOutputTokens: p.max_output_tokens || undefined,
    customHeaders: p.custom_headers
      ? Object.entries(p.custom_headers).map(([key, value]) => ({ key, value: String(value) }))
      : [],
    extraConfig: Object.fromEntries(
      Object.entries(p.extra_config || {}).filter(([key]) => key !== 'thinking_control'),
    ) as Record<string, string>,
    thinkingControl: p.extra_config?.thinking_control || '',
    spec: p.spec || null,
    credentials: row.credentials,
    description: row.description || '',
    _modelType: editorType(row),
  }
}

function openCreate() {
  editorModelType.value = typeFilter.value === 'all' ? 'chat' : typeFilter.value
  editorModelData.value = null
  editorVisible.value = true
}

function openEdit(row: AdminModelItem) {
  editorModelType.value = editorType(row)
  editorModelData.value = toEditorModel(row)
  editorVisible.value = true
}

function onCardClick(row: AdminModelItem) {
  if (canGovern.value && tab.value === 'platform') openEdit(row)
}

function buildPayload(data: any): AdminPlatformModelPayload {
  const saveType: EditorModelType = data.modelType ?? editorModelType.value
  const isEdit = !!editorModelData.value
  const customHeadersMap: Record<string, string> = {}
  if (Array.isArray(data.customHeaders)) {
    for (const item of data.customHeaders) {
      const key = (item?.key ?? '').trim()
      const value = (item?.value ?? '').trim()
      if (key && value) customHeadersMap[key] = value
    }
  }
  const trimmedApiKey = (data.apiKey ?? '').trim()
  const apiKeyFields: { api_key?: string } = !isEdit && trimmedApiKey ? { api_key: trimmedApiKey } : {}
  const trimmedAppSecret = (data.appSecret ?? '').trim()
  const appSecretFields: { app_secret?: string } = !isEdit && trimmedAppSecret ? { app_secret: trimmedAppSecret } : {}
  const extraConfig: Record<string, string> = {}
  if (data.source === 'remote') {
    for (const [key, value] of Object.entries(data.extraConfig || {})) {
      const trimmed = String(value ?? '').trim()
      if (key && trimmed) extraConfig[key] = trimmed
    }
    const legacyThinking = String(data.thinkingControl || '').trim()
    if (saveType === 'chat' && legacyThinking) extraConfig.thinking_control = legacyThinking
    else delete extraConfig.thinking_control
  }
  const extraConfigFields = data.source === 'remote' ? { extra_config: extraConfig } : {}
  const specText = String(data.specCompat ?? '').trim()
  const baseSpec: Record<string, unknown> = data.spec && typeof data.spec === 'object' ? { ...data.spec } : {}
  if (specText) {
    let compat: unknown
    try {
      compat = JSON.parse(specText)
    } catch {
      throw new Error(t('model.editor.advanced.compat.invalid'))
    }
    if (!compat || typeof compat !== 'object' || Array.isArray(compat)) {
      throw new Error(t('model.editor.advanced.compat.invalid'))
    }
    baseSpec.compat = compat
  } else {
    delete baseSpec.compat
  }
  const specFields = Object.keys(baseSpec).length > 0 ? { spec: baseSpec } : {}
  const description = String(data.description ?? '').trim()
  return {
    name: String(data.modelName || '').trim(),
    display_name: String(data.displayName || '').trim(),
    type: editorTypeToBackend[saveType],
    source: data.source,
    description,
    parameters: {
      base_url: String(data.baseUrl || '').trim(),
      ...apiKeyFields,
      ...appSecretFields,
      provider: data.provider || '',
      ...extraConfigFields,
      ...(Object.keys(customHeadersMap).length > 0 ? { custom_headers: customHeadersMap } : {}),
      ...(saveType === 'embedding' && data.dimension
        ? {
            embedding_parameters: {
              dimension: data.dimension,
              truncate_prompt_tokens: 0,
              supports_dimension_override: data.supportsDimensionOverride ?? false,
            },
          }
        : {}),
      ...(saveType === 'vllm'
        ? { supports_vision: true }
        : saveType === 'chat'
          ? { supports_vision: data.supportsVision ?? false }
          : {}),
      ...((saveType === 'chat' || saveType === 'vllm') && Number(data.contextWindow) >= 1024
        ? { context_window: Math.round(Number(data.contextWindow)) }
        : {}),
      ...((saveType === 'chat' || saveType === 'vllm') && Number(data.maxOutputTokens) > 0
        ? { max_output_tokens: Math.round(Number(data.maxOutputTokens)) }
        : {}),
      ...specFields,
      ...(['chat', 'embedding', 'vllm'].includes(saveType) && Number(data.maxConcurrency) > 0
        ? { max_concurrency: Number(data.maxConcurrency) }
        : {}),
    },
  }
}

async function handleModelSave(data: any): Promise<void> {
  const payload = buildPayload(data)
  const editingId = editorModelData.value?.id
  if (editingId) {
    await updateAdminPlatformModel(editingId, payload)
  } else {
    await createAdminPlatformModel(payload)
  }
  MessagePlugin.success(t('admin.saveSuccess'))
  await load()
}

onMounted(() => {
  void providersStore.ensureLoaded('').catch(() => {})
  load()
})
</script>

<style scoped>
.models-kpi-grid {
  margin-bottom: var(--app-space-4);
}

.models-tabs {
  margin-bottom: var(--app-space-3);
}

.model-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-3);
  flex-wrap: wrap;
  margin-bottom: var(--app-space-4);
}

.model-type-tabs {
  min-width: 0;
}

.model-type-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.model-tab-count {
  min-width: 18px;
  padding: 0 5px;
  border-radius: var(--app-radius-pill);
  background: var(--wk-surface-sunken);
  color: var(--wk-text-muted);
  font-size: var(--app-text-xs);
  line-height: 18px;
  text-align: center;
  font-variant-numeric: tabular-nums;
}

.model-search {
  width: 240px;
  flex-shrink: 0;
}

.model-scope-hint {
  display: flex;
  align-items: flex-start;
  gap: var(--app-space-2);
  margin-bottom: var(--app-space-4);
  padding: var(--app-space-3) var(--app-space-4);
  border: 1px solid var(--wk-border);
  border-radius: var(--app-radius-md);
  background: var(--wk-surface-sunken);
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  line-height: 1.6;
}

.model-scope-hint :deep(.t-icon) {
  flex-shrink: 0;
  margin-top: 2px;
}

.model-vendor {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}

.model-vendor__icon {
  width: 14px;
  height: 14px;
  border-radius: var(--app-radius-xs);
  object-fit: contain;
}

.model-dialog__tip {
  margin: 0 0 var(--app-space-3);
  color: var(--wk-ink);
  font-size: var(--app-text-md);
}

@media (max-width: 768px) {
  .model-search {
    width: 100%;
  }
}
</style>
