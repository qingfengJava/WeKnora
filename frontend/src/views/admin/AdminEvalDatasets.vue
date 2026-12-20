<template>
  <div class="admin-eval-datasets">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('gov.eval.datasetsTitle') }}</h1>
        <p>{{ $t('gov.eval.datasetsSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('gov.common.refresh') }}
        </t-button>
        <t-button v-if="canWrite" theme="primary" @click="openCreate">
          <template #icon><t-icon name="add" /></template>
          {{ $t('gov.eval.createDataset') }}
        </t-button>
      </div>
    </header>

    <section class="admin-card">
      <t-table
        class="admin-table"
        :data="datasets"
        :columns="columns"
        :loading="loading"
        :empty="$t('gov.eval.empty')"
        row-key="id"
        hover
        size="medium"
      >
        <template #actions="{ row }">
          <div class="eval-actions">
            <t-button size="small" variant="text" theme="primary" @click="openCases(row)">
              {{ $t('gov.eval.viewCases') }}
            </t-button>
            <template v-if="canWrite">
              <t-button size="small" variant="text" @click="openEdit(row)">
                {{ $t('gov.common.edit') }}
              </t-button>
              <t-button size="small" variant="text" theme="danger" @click="remove(row)">
                {{ $t('gov.common.delete') }}
              </t-button>
            </template>
          </div>
        </template>
      </t-table>
    </section>

    <t-dialog
      v-model:visible="dialog.visible"
      :header="dialog.id ? $t('gov.eval.editDataset') : $t('gov.eval.createDataset')"
      :confirm-btn="{ content: $t('gov.common.save'), loading: submitting }"
      :cancel-btn="$t('gov.common.cancel')"
      @confirm="submit"
    >
      <div class="eval-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.name') }}</span>
          <t-input v-model="dialog.name" :maxlength="100" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.description') }}</span>
          <t-textarea v-model="dialog.description" :maxlength="500" />
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="caseDrawer.visible"
      :header="`${$t('gov.eval.casesTitle')}${caseDrawer.datasetName ? ' · ' + caseDrawer.datasetName : ''}`"
      :footer="false"
      width="900px"
    >
      <div class="eval-cases">
        <div v-if="canWrite" class="eval-cases__toolbar">
          <t-button size="small" theme="primary" @click="openAddCase">
            <template #icon><t-icon name="add" /></template>
            {{ $t('gov.eval.addCase') }}
          </t-button>
        </div>
        <t-table
          class="admin-table"
          :data="casePage.items"
          :columns="caseColumns"
          :loading="loadingCases"
          :empty="$t('gov.eval.empty')"
          row-key="id"
          hover
          size="small"
        >
          <template #actions="{ row }">
            <t-button size="small" variant="text" theme="danger" @click="removeCase(row)">
              {{ $t('gov.eval.deleteCase') }}
            </t-button>
          </template>
        </t-table>
        <div class="admin-pagination">
          <t-pagination
            v-model="casePage.current"
            v-model:page-size="casePageSize"
            :total="casePage.total"
            :page-size-options="[20, 50, 100]"
            @change="loadCases"
          />
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="caseDialog.visible"
      :header="$t('gov.eval.addCase')"
      :confirm-btn="{ content: $t('gov.eval.saveCase'), loading: submitting }"
      :cancel-btn="$t('gov.common.cancel')"
      width="620px"
      @confirm="submitCase"
    >
      <div class="eval-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.caseQuery') }}</span>
          <t-textarea v-model="caseDialog.query" :maxlength="500" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.expectedAnswer') }}</span>
          <t-textarea v-model="caseDialog.expectedAnswer" :maxlength="1000" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.goldenChunkIds') }}</span>
          <t-input v-model="caseDialog.goldenChunkIds" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.goldenKbIds') }}</span>
          <t-input v-model="caseDialog.goldenKbIds" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.eval.tags') }}</span>
          <t-input v-model="caseDialog.tags" />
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
  createEvalCase,
  createEvalDataset,
  deleteEvalCase,
  deleteEvalDataset,
  listEvalCases,
  listEvalDatasets,
  updateEvalDataset,
  type GovEvalCase,
  type GovEvalDataset,
} from '@/api/gov'

const { t } = useI18n()
const access = useAdminAccessStore()
const canWrite = computed(() => access.has('admin.eval.write'))

const loading = ref(false)
const loadingCases = ref(false)
const submitting = ref(false)
const datasets = ref<GovEvalDataset[]>([])
const casePageSize = ref(20)

const dialog = reactive({ visible: false, id: '', name: '', description: '' })
const caseDrawer = reactive({ visible: false, datasetId: '', datasetName: '' })
const caseDialog = reactive({
  visible: false,
  query: '',
  expectedAnswer: '',
  goldenChunkIds: '',
  goldenKbIds: '',
  tags: '',
})
const casePage = reactive<{ items: GovEvalCase[]; total: number; current: number }>({
  items: [],
  total: 0,
  current: 1,
})

const columns = computed(() => [
  { colKey: 'name', title: t('gov.eval.name'), align: 'center' as const },
  { colKey: 'description', title: t('gov.eval.description'), align: 'center' as const },
  { colKey: 'version', title: t('gov.eval.version'), width: 90, align: 'center' as const },
  { colKey: 'case_count', title: t('gov.eval.caseCount'), width: 100, align: 'center' as const },
  { colKey: 'updated_at', title: t('gov.common.updatedAt'), width: 180, align: 'center' as const },
  { colKey: 'actions', title: t('gov.common.actions'), width: 240, align: 'center' as const },
])

const caseColumns = computed(() => [
  { colKey: 'query', title: t('gov.eval.caseQuery'), align: 'center' as const },
  { colKey: 'expected_answer', title: t('gov.eval.expectedAnswer'), align: 'center' as const },
  { colKey: 'source', title: t('gov.eval.caseSource'), width: 110, align: 'center' as const },
  { colKey: 'created_at', title: t('gov.common.createdAt'), width: 170, align: 'center' as const },
  { colKey: 'actions', title: t('gov.common.actions'), width: 100, align: 'center' as const },
])

function splitList(value: string): string[] {
  return value
    .split(/[,，]/)
    .map((s) => s.trim())
    .filter(Boolean)
}

async function load() {
  loading.value = true
  try {
    datasets.value = (await listEvalDatasets()) || []
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  dialog.id = ''
  dialog.name = ''
  dialog.description = ''
  dialog.visible = true
}

function openEdit(row: GovEvalDataset) {
  dialog.id = row.id
  dialog.name = row.name || ''
  dialog.description = row.description || ''
  dialog.visible = true
}

async function submit() {
  if (!dialog.name.trim()) {
    MessagePlugin.warning(t('gov.eval.name'))
    return
  }
  submitting.value = true
  try {
    const payload = { name: dialog.name.trim(), description: dialog.description.trim() }
    if (dialog.id) {
      await updateEvalDataset(dialog.id, payload)
      MessagePlugin.success(t('gov.eval.saveSuccess'))
    } else {
      await createEvalDataset(payload)
      MessagePlugin.success(t('gov.eval.createSuccess'))
    }
    dialog.visible = false
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function remove(row: GovEvalDataset) {
  try {
    await deleteEvalDataset(row.id)
    MessagePlugin.success(t('gov.eval.deleteSuccess'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  }
}

function openCases(row: GovEvalDataset) {
  caseDrawer.datasetId = row.id
  caseDrawer.datasetName = row.name
  casePage.current = 1
  casePage.items = []
  casePage.total = 0
  caseDrawer.visible = true
  void loadCases()
}

async function loadCases() {
  if (!caseDrawer.datasetId) return
  loadingCases.value = true
  try {
    const res = await listEvalCases(caseDrawer.datasetId, {
      page: casePage.current,
      page_size: casePageSize.value,
    })
    casePage.items = res?.items || []
    casePage.total = res?.total || 0
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loadingCases.value = false
  }
}

function openAddCase() {
  caseDialog.query = ''
  caseDialog.expectedAnswer = ''
  caseDialog.goldenChunkIds = ''
  caseDialog.goldenKbIds = ''
  caseDialog.tags = ''
  caseDialog.visible = true
}

async function submitCase() {
  if (!caseDialog.query.trim()) {
    MessagePlugin.warning(t('gov.eval.caseQuery'))
    return
  }
  submitting.value = true
  try {
    await createEvalCase(caseDrawer.datasetId, {
      query: caseDialog.query.trim(),
      expected_answer: caseDialog.expectedAnswer.trim(),
      golden_chunk_ids: splitList(caseDialog.goldenChunkIds),
      golden_kb_ids: splitList(caseDialog.goldenKbIds),
      tags: splitList(caseDialog.tags),
      source: 'manual',
    })
    MessagePlugin.success(t('gov.eval.saveSuccess'))
    caseDialog.visible = false
    await Promise.all([loadCases(), load()])
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function removeCase(row: GovEvalCase) {
  try {
    await deleteEvalCase(row.id)
    MessagePlugin.success(t('gov.eval.deleteSuccess'))
    await Promise.all([loadCases(), load()])
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  }
}

onMounted(load)
</script>

<style scoped>
.eval-actions {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--app-space-1);
}

.eval-form {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.eval-cases {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.eval-cases__toolbar {
  display: flex;
  justify-content: flex-end;
}
</style>
