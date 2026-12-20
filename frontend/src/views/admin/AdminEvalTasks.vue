<template>
  <div class="admin-eval-tasks">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('gov.eval.tasksTitle') }}</h1>
        <p>{{ $t('gov.eval.tasksSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('gov.common.refresh') }}
        </t-button>
        <t-button v-if="canWrite" theme="primary" @click="openCreate">
          <template #icon><t-icon name="add" /></template>
          {{ $t('gov.eval.createTask') }}
        </t-button>
      </div>
    </header>

    <section class="admin-card">
      <t-table
        class="admin-table"
        :data="tasks"
        :columns="columns"
        :loading="loading"
        :empty="$t('gov.eval.noTasks')"
        row-key="id"
        hover
        size="medium"
      >
        <template #dataset_id="{ row }">
          {{ datasetName(row.dataset_id) }}
        </template>
        <template #status="{ row }">
          <t-tag :theme="statusTheme(row.status)" variant="light-outline" size="small">
            {{ statusLabel(row.status) }}
          </t-tag>
        </template>
        <template #progress="{ row }">
          {{ row.finished || 0 }} / {{ row.total || 0 }}
        </template>
        <template #metrics="{ row }">
          <span>{{ metricValue(row, 'hit_rate') }}</span>
        </template>
        <template #actions="{ row }">
          <div class="eval-task-actions">
            <t-button size="small" variant="text" theme="primary" @click="openDetail(row)">
              {{ $t('gov.eval.viewResults') }}
            </t-button>
            <t-button
              v-if="canWrite && (row.status === 'pending' || row.status === 'running')"
              size="small"
              variant="text"
              theme="danger"
              @click="cancel(row)"
            >
              {{ $t('gov.eval.cancelTask') }}
            </t-button>
            <t-button
              v-if="row.status === 'success'"
              size="small"
              variant="text"
              @click="openCompare(row)"
            >
              {{ $t('gov.eval.runCompare') }}
            </t-button>
          </div>
        </template>
      </t-table>

      <div class="admin-pagination">
        <t-pagination
          v-model="page.current"
          v-model:page-size="pageSize"
          :total="page.total"
          :page-size-options="[20, 50, 100]"
          @change="load"
        />
      </div>
    </section>

    <t-dialog
      v-model:visible="createDialog.visible"
      :header="$t('gov.eval.createTask')"
      :confirm-btn="{ content: $t('gov.eval.startTask'), loading: submitting }"
      :cancel-btn="$t('gov.common.cancel')"
      width="640px"
      @confirm="submitCreate"
    >
      <div class="eval-task-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.dataset') }}</span>
          <t-select v-model="createDialog.datasetId" :placeholder="$t('gov.eval.selectDataset')">
            <t-option v-for="d in datasets" :key="d.id" :value="d.id" :label="d.name" />
          </t-select>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.targetKB') }}</span>
          <t-input v-model="createDialog.targetKbIds" />
          <span class="eval-task-hint">{{ $t('gov.eval.targetKBHint') }}</span>
        </div>
        <div class="eval-task-form__row">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.eval.chatModel') }}</span>
            <t-input v-model="createDialog.chatModelId" />
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.eval.embeddingModel') }}</span>
            <t-input v-model="createDialog.embeddingModelId" />
          </div>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.rerankModel') }}</span>
          <t-input v-model="createDialog.rerankModelId" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.retrievalParams') }}</span>
          <t-textarea
            v-model="createDialog.retrievalParams"
            :placeholder="$t('gov.eval.retrievalParamsHint')"
            :autosize="{ minRows: 2, maxRows: 5 }"
          />
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="detail.visible"
      :header="$t('gov.eval.resultsTitle')"
      :footer="false"
      width="900px"
    >
      <div v-if="detail.data" class="eval-detail">
        <div class="eval-detail__summary">
          <span>
            {{ $t('gov.eval.status') }}: {{ statusLabel(detail.data.task.status) }}
          </span>
          <span>
            {{ $t('gov.eval.progress') }}: {{ detail.data.task.finished || 0 }} /
            {{ detail.data.task.total || 0 }}
          </span>
          <span v-for="(val, key) in parseJson(detail.data.task.metrics)" :key="key">
            {{ key }}: {{ formatNumber(val) }}
          </span>
        </div>
        <t-table
          class="admin-table"
          :data="detail.data.results || []"
          :columns="resultColumns"
          :empty="$t('gov.eval.noResults')"
          row-key="id"
          hover
          size="small"
        >
          <template #query="{ row }">
            <span class="eval-detail__query" :title="row.query">{{ row.query }}</span>
          </template>
        </t-table>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="compareDialog.visible"
      :header="$t('gov.eval.compareTitle')"
      :confirm-btn="{ content: $t('gov.eval.runCompare'), loading: comparing }"
      :cancel-btn="$t('gov.common.close')"
      width="820px"
      @confirm="runCompare"
    >
      <div class="eval-task-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.compareBaseline') }}</span>
          <t-select v-model="compareDialog.baselineId">
            <t-option
              v-for="t in tasks.filter((x) => x.status === 'success')"
              :key="t.id"
              :value="t.id"
              :label="`${t.id.slice(0, 8)} · ${datasetName(t.dataset_id)}`"
            />
          </t-select>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.compareVerify') }}</span>
          <t-input :model-value="compareDialog.verifyId" disabled />
        </div>
        <div v-if="compareResult" class="eval-compare">
          <h4 class="eval-compare__title">{{ $t('gov.eval.metricDeltas') }}</h4>
          <div class="eval-compare__deltas">
            <span v-for="(delta, key) in compareResult.metric_deltas" :key="key" class="eval-compare__delta">
              {{ key }}: {{ delta > 0 ? '+' : '' }}{{ formatNumber(delta) }}
            </span>
          </div>
          <p class="eval-compare__summary">
            {{ $t('gov.eval.improved') }}: {{ compareResult.improved_cases }} ·
            {{ $t('gov.eval.regressed') }}: {{ compareResult.regressed_cases }} ·
            {{ $t('gov.eval.same') }}: {{ compareResult.same_cases }}
          </p>
          <t-table
            class="admin-table"
            :data="compareResult.cases || []"
            :columns="compareColumns"
            :empty="$t('gov.eval.noResults')"
            row-key="case_id"
            hover
            size="small"
          >
            <template #verdict="{ row }">
              <t-tag
                size="small"
                variant="light-outline"
                :theme="row.verdict === 'improved' ? 'success' : row.verdict === 'regressed' ? 'danger' : 'default'"
              >
                {{ verdictLabel(row.verdict) }}
              </t-tag>
            </template>
          </t-table>
        </div>
      </div>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { useAdminAccessStore } from '@/stores/adminAccess'
import {
  cancelEvalTask,
  compareEvalTasks,
  createEvalTask,
  getEvalTask,
  listEvalDatasets,
  listEvalTasks,
  type GovEvalDataset,
} from '@/api/gov'

const { t } = useI18n()
const access = useAdminAccessStore()
const canWrite = computed(() => access.has('admin.eval.write'))

const loading = ref(false)
const submitting = ref(false)
const comparing = ref(false)
const pageSize = ref(20)
const tasks = ref<Record<string, any>[]>([])
const datasets = ref<GovEvalDataset[]>([])
const page = reactive<{ total: number; current: number }>({ total: 0, current: 1 })
const detail = reactive<{ visible: boolean; data: any }>({ visible: false, data: null })
const compareResult = ref<any>(null)

const createDialog = reactive({
  visible: false,
  datasetId: '',
  targetKbIds: '',
  chatModelId: '',
  embeddingModelId: '',
  rerankModelId: '',
  retrievalParams: '',
})
const compareDialog = reactive({ visible: false, baselineId: '', verifyId: '' })

const columns = computed(() => [
  { colKey: 'created_at', title: t('gov.common.createdAt'), width: 180, align: 'center' as const },
  { colKey: 'dataset_id', title: t('gov.eval.dataset'), align: 'center' as const },
  { colKey: 'status', title: t('gov.eval.status'), width: 110, align: 'center' as const },
  { colKey: 'progress', title: t('gov.eval.progress'), width: 110, align: 'center' as const },
  { colKey: 'metrics', title: t('gov.quality.kpiHitRate'), width: 120, align: 'center' as const },
  { colKey: 'actions', title: t('gov.common.actions'), width: 280, align: 'center' as const },
])

const resultColumns = computed(() => [
  { colKey: 'query', title: t('gov.eval.caseColumn'), align: 'center' as const },
  { colKey: 'latency_ms', title: t('gov.eval.latency'), width: 110, align: 'center' as const },
  { colKey: 'has_citation', title: t('gov.quality.hasCitation'), width: 110, align: 'center' as const },
  { colKey: 'metrics', title: t('gov.eval.metrics'), width: 280, align: 'center' as const },
])

const compareColumns = computed(() => [
  { colKey: 'query', title: t('gov.eval.caseColumn'), align: 'center' as const },
  { colKey: 'baseline_score', title: t('gov.eval.baselineScore'), width: 110, align: 'center' as const },
  { colKey: 'verify_score', title: t('gov.eval.verifyScore'), width: 110, align: 'center' as const },
  { colKey: 'delta', title: t('gov.eval.delta'), width: 100, align: 'center' as const },
  { colKey: 'verdict', title: t('gov.eval.verdict'), width: 110, align: 'center' as const },
])

function statusLabel(status: string): string {
  const map: Record<string, string> = {
    pending: t('gov.eval.statusPending'),
    running: t('gov.eval.statusRunning'),
    success: t('gov.eval.statusSuccess'),
    failed: t('gov.eval.statusFailed'),
    cancelled: t('gov.eval.statusCancelled'),
  }
  return map[status] || status
}

function statusTheme(status: string): string {
  if (status === 'success') return 'success'
  if (status === 'failed') return 'danger'
  if (status === 'cancelled') return 'default'
  return 'warning'
}

function verdictLabel(verdict: string): string {
  if (verdict === 'improved') return t('gov.eval.verdictImproved')
  if (verdict === 'regressed') return t('gov.eval.verdictRegressed')
  return t('gov.eval.verdictSame')
}

function formatNumber(value: any): string {
  const num = Number(value)
  if (!Number.isFinite(num)) return String(value ?? '-')
  return Number.isInteger(num) ? String(num) : num.toFixed(4)
}

function parseJson(raw: any): Record<string, any> {
  if (!raw) return {}
  try {
    const parsed = typeof raw === 'string' ? JSON.parse(raw) : raw
    return parsed && typeof parsed === 'object' ? parsed : {}
  } catch {
    return {}
  }
}

function metricValue(row: Record<string, any>, key: string): string {
  const metrics = parseJson(row.metrics)
  if (metrics[key] == null) return '-'
  return formatNumber(metrics[key])
}

function datasetName(id: string): string {
  const found = datasets.value.find((d) => d.id === id)
  return found?.name || id || '-'
}

function splitList(value: string): string[] {
  return value
    .split(/[,，]/)
    .map((s) => s.trim())
    .filter(Boolean)
}

async function load() {
  loading.value = true
  try {
    const res = await listEvalTasks({ page: page.current, page_size: pageSize.value })
    tasks.value = res?.items || []
    page.total = res?.total || 0
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function loadDatasets() {
  try {
    datasets.value = (await listEvalDatasets()) || []
  } catch {
    datasets.value = []
  }
}

function openCreate() {
  createDialog.datasetId = ''
  createDialog.targetKbIds = ''
  createDialog.chatModelId = ''
  createDialog.embeddingModelId = ''
  createDialog.rerankModelId = ''
  createDialog.retrievalParams = ''
  createDialog.visible = true
  void loadDatasets()
}

async function submitCreate() {
  if (!createDialog.datasetId) {
    MessagePlugin.warning(t('gov.eval.selectDataset'))
    return
  }
  const kbIds = splitList(createDialog.targetKbIds)
  if (!kbIds.length) {
    MessagePlugin.warning(t('gov.eval.targetKBHint'))
    return
  }
  let params: Record<string, any> | undefined
  if (createDialog.retrievalParams.trim()) {
    try {
      params = JSON.parse(createDialog.retrievalParams)
    } catch {
      MessagePlugin.warning(t('gov.eval.retrievalParamsHint'))
      return
    }
  }
  submitting.value = true
  try {
    await createEvalTask({
      dataset_id: createDialog.datasetId,
      target_kb_ids: kbIds,
      chat_model_id: createDialog.chatModelId.trim() || undefined,
      embedding_model_id: createDialog.embeddingModelId.trim() || undefined,
      rerank_model_id: createDialog.rerankModelId.trim() || undefined,
      retrieval_params: params,
    })
    MessagePlugin.success(t('gov.eval.createSuccess'))
    createDialog.visible = false
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function openDetail(row: Record<string, any>) {
  try {
    detail.data = await getEvalTask(String(row.id))
    detail.visible = true
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  }
}

async function cancel(row: Record<string, any>) {
  try {
    await cancelEvalTask(String(row.id))
    MessagePlugin.success(t('gov.common.confirm'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  }
}

function openCompare(row: Record<string, any>) {
  compareDialog.verifyId = String(row.id)
  const successTasks = tasks.value.filter((x) => x.status === 'success' && x.id !== row.id)
  compareDialog.baselineId = successTasks[0]?.id || ''
  compareResult.value = null
  compareDialog.visible = true
}

async function runCompare() {
  if (!compareDialog.baselineId) {
    MessagePlugin.warning(t('gov.eval.compareBaseline'))
    return
  }
  comparing.value = true
  try {
    compareResult.value = await compareEvalTasks(compareDialog.verifyId, compareDialog.baselineId)
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    comparing.value = false
  }
}

onMounted(async () => {
  await Promise.all([load(), loadDatasets()])
})
</script>

<style scoped>
.eval-task-actions {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--app-space-1);
}

.eval-task-form {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.eval-task-form__row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--app-space-3);
}

.eval-task-hint {
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}

.eval-detail {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.eval-detail__summary {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}

.eval-detail__query {
  display: inline-block;
  max-width: 380px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}

.eval-compare {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
}

.eval-compare__title {
  margin: 0;
  font-size: var(--app-text-md);
  font-weight: 600;
}

.eval-compare__deltas {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.eval-compare__delta {
  padding: 2px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-sm);
}

.eval-compare__summary {
  margin: 0;
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}
</style>
