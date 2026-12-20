<template>
  <div class="admin-quality-issues">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('gov.issues.title') }}</h1>
        <p>{{ $t('gov.issues.subtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('gov.common.refresh') }}
        </t-button>
        <t-button v-if="canWrite" theme="primary" @click="openCreate">
          <template #icon><t-icon name="add" /></template>
          {{ $t('gov.issues.create') }}
        </t-button>
      </div>
    </header>

    <section class="admin-card">
      <div class="admin-filter-bar admin-filter-bar--spaced">
        <t-select v-model="filters.status" clearable style="width: 150px" @change="reload">
          <t-option value="open" :label="$t('gov.issues.statusOpen')" />
          <t-option value="triaged" :label="$t('gov.issues.statusTriaged')" />
          <t-option value="fixing" :label="$t('gov.issues.statusFixing')" />
          <t-option value="verifying" :label="$t('gov.issues.statusVerifying')" />
          <t-option value="resolved" :label="$t('gov.issues.statusResolved')" />
          <t-option value="closed" :label="$t('gov.issues.statusClosed')" />
          <t-option value="rejected" :label="$t('gov.issues.statusRejected')" />
        </t-select>
        <t-select v-model="filters.type" clearable style="width: 170px" @change="reload">
          <t-option value="retrieval_failure" :label="$t('gov.issues.typeRetrievalFailure')" />
          <t-option value="knowledge_gap" :label="$t('gov.issues.typeKnowledgeGap')" />
          <t-option value="content_outdated" :label="$t('gov.issues.typeContentOutdated')" />
          <t-option value="chunking" :label="$t('gov.issues.typeChunking')" />
          <t-option value="model_quality" :label="$t('gov.issues.typeModelQuality')" />
          <t-option value="config_issue" :label="$t('gov.issues.typeConfigIssue')" />
        </t-select>
        <t-input
          v-model="filters.keyword"
          :placeholder="$t('gov.common.keywordPlaceholder')"
          clearable
          style="width: 240px"
          @enter="reload"
          @clear="reload"
        >
          <template #prefix-icon><t-icon name="search" /></template>
        </t-input>
      </div>

      <t-table
        class="admin-table"
        :data="page.items"
        :columns="columns"
        :loading="loading"
        :empty="$t('gov.issues.empty')"
        row-key="id"
        hover
        size="medium"
      >
        <template #type="{ row }">{{ typeLabel(row.type) }}</template>
        <template #severity="{ row }">{{ severityLabel(row.severity) }}</template>
        <template #status="{ row }">
          <t-tag :theme="statusTheme(row.status)" variant="light-outline" size="small">
            {{ statusLabel(row.status) }}
          </t-tag>
        </template>
        <template #title="{ row }">
          <span class="issue-title" :title="row.title">{{ row.title || row.query || '-' }}</span>
        </template>
        <template #actions="{ row }">
          <div class="issue-actions">
            <t-button size="small" variant="text" theme="primary" @click="openDetail(row)">
              {{ $t('gov.common.detail') }}
            </t-button>
            <t-button v-if="canWrite" size="small" variant="text" @click="openEdit(row)">
              {{ $t('gov.common.edit') }}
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
      v-model:visible="form.visible"
      :header="form.id ? $t('gov.issues.edit') : $t('gov.issues.create')"
      :confirm-btn="{ content: $t('gov.common.save'), loading: submitting }"
      :cancel-btn="$t('gov.common.cancel')"
      width="640px"
      @confirm="submitForm"
    >
      <div class="issue-form">
        <div class="issue-form__row">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.issues.issueType') }}</span>
            <t-select v-model="form.type">
              <t-option value="retrieval_failure" :label="$t('gov.issues.typeRetrievalFailure')" />
              <t-option value="knowledge_gap" :label="$t('gov.issues.typeKnowledgeGap')" />
              <t-option value="content_outdated" :label="$t('gov.issues.typeContentOutdated')" />
              <t-option value="chunking" :label="$t('gov.issues.typeChunking')" />
              <t-option value="model_quality" :label="$t('gov.issues.typeModelQuality')" />
              <t-option value="config_issue" :label="$t('gov.issues.typeConfigIssue')" />
            </t-select>
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.issues.severity') }}</span>
            <t-select v-model="form.severity">
              <t-option value="low" :label="$t('gov.issues.severityLow')" />
              <t-option value="medium" :label="$t('gov.issues.severityMedium')" />
              <t-option value="high" :label="$t('gov.issues.severityHigh')" />
            </t-select>
          </div>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.issues.titleField') }}</span>
          <t-input v-model="form.title" :maxlength="200" />
        </div>
        <div class="issue-form__row">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.quality.tenant') }}</span>
            <t-input v-model="form.tenant_id" />
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.issues.kbId') }}</span>
            <t-input v-model="form.kb_id" />
          </div>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.issues.query') }}</span>
          <t-textarea v-model="form.query" :maxlength="500" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.issues.description') }}</span>
          <t-textarea v-model="form.description" :maxlength="1000" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.issues.assignee') }}</span>
          <t-input v-model="form.assignee" :maxlength="64" />
        </div>
      </div>
    </t-dialog>

    <t-dialog v-model:visible="detail.visible" :header="$t('gov.issues.detail')" :footer="false" width="860px">
      <div v-if="detail.data" class="issue-detail">
        <div class="issue-detail__head">
          <h3 class="issue-detail__title">{{ detail.data.issue.title }}</h3>
          <div class="issue-detail__tags">
            <t-tag size="small" variant="light-outline">{{ typeLabel(detail.data.issue.type) }}</t-tag>
            <t-tag size="small" variant="light-outline">{{ severityLabel(detail.data.issue.severity) }}</t-tag>
            <t-tag size="small" variant="light-outline" :theme="statusTheme(detail.data.issue.status)">
              {{ statusLabel(detail.data.issue.status) }}
            </t-tag>
          </div>
        </div>
        <div class="issue-detail__meta">
          <span>{{ $t('gov.quality.tenant') }}: {{ detail.data.issue.tenant_id }}</span>
          <span>{{ $t('gov.issues.kbId') }}: {{ detail.data.issue.kb_id || '-' }}</span>
          <span>{{ $t('gov.issues.assignee') }}: {{ detail.data.issue.assignee || '-' }}</span>
          <span>{{ $t('gov.common.createdAt') }}: {{ detail.data.issue.created_at }}</span>
        </div>
        <p v-if="detail.data.issue.description" class="issue-detail__desc">
          {{ detail.data.issue.description }}
        </p>
        <p v-if="detail.data.issue.resolution" class="issue-detail__desc">
          {{ $t('gov.issues.resolution') }}: {{ detail.data.issue.resolution }}
        </p>

        <h4 class="issue-detail__section-title">{{ $t('gov.issues.actionsTitle') }}</h4>
        <div v-if="detail.data.actions?.length" class="issue-detail__actions">
          <div v-for="a in detail.data.actions" :key="a.id" class="issue-detail__action">
            <div class="issue-detail__action-head">
              <strong>{{ actionLabel(a.action_type) }}</strong>
              <span class="admin-muted">{{ a.created_at }}</span>
            </div>
            <p v-if="a.result_summary" class="issue-detail__action-summary">{{ a.result_summary }}</p>
          </div>
        </div>
        <p v-else class="admin-muted">{{ $t('gov.issues.noActions') }}</p>

        <template v-if="canWrite">
          <h4 class="issue-detail__section-title">{{ $t('gov.issues.addAction') }}</h4>
          <div class="issue-detail__form">
            <div class="issue-form__row">
              <div class="admin-field">
                <span class="admin-field__label">{{ $t('gov.issues.actionType') }}</span>
                <t-select v-model="actionForm.actionType">
                  <t-option value="add_content" :label="$t('gov.issues.actionAddContent')" />
                  <t-option value="reparse" :label="$t('gov.issues.actionReparse')" />
                  <t-option value="adjust_retrieval" :label="$t('gov.issues.actionAdjustRetrieval')" />
                  <t-option value="switch_model" :label="$t('gov.issues.actionSwitchModel')" />
                  <t-option value="verify" :label="$t('gov.issues.actionVerify')" />
                  <t-option value="ignore" :label="$t('gov.issues.actionIgnore')" />
                  <t-option value="other" :label="$t('gov.issues.actionOther')" />
                </t-select>
              </div>
              <div class="admin-field">
                <span class="admin-field__label">{{ $t('gov.issues.evaluationTaskId') }}</span>
                <t-input v-model="actionForm.evaluationTaskId" />
              </div>
            </div>
            <div class="admin-field">
              <span class="admin-field__label">{{ $t('gov.issues.resultSummary') }}</span>
              <t-textarea v-model="actionForm.resultSummary" :maxlength="500" />
            </div>
            <div class="issue-detail__submit">
              <t-button size="small" theme="primary" :loading="submitting" @click="submitAction">
                {{ $t('gov.issues.addAction') }}
              </t-button>
            </div>
          </div>

          <h4 class="issue-detail__section-title">{{ $t('gov.issues.verifyTitle') }}</h4>
          <div class="issue-detail__form">
            <div class="issue-form__row">
              <div class="admin-field">
                <span class="admin-field__label">{{ $t('gov.issues.verifyTitle') }}</span>
                <t-select v-model="verifyForm.improved">
                  <t-option :value="true" :label="$t('gov.issues.verifyImproved')" />
                  <t-option :value="false" :label="$t('gov.issues.verifyNotImproved')" />
                </t-select>
              </div>
              <div class="admin-field">
                <span class="admin-field__label">{{ $t('gov.issues.baselineTask') }}</span>
                <t-input v-model="verifyForm.baselineTaskId" />
              </div>
            </div>
            <div class="admin-field">
              <span class="admin-field__label">{{ $t('gov.issues.verifyTask') }}</span>
              <t-input v-model="verifyForm.evaluationTaskId" />
            </div>
            <div class="admin-field">
              <span class="admin-field__label">{{ $t('gov.issues.verifyNote') }}</span>
              <t-textarea v-model="verifyForm.note" :maxlength="500" />
            </div>
            <div class="issue-detail__submit">
              <t-button size="small" theme="success" :loading="submitting" @click="submitVerify">
                {{ $t('gov.issues.verifySubmit') }}
              </t-button>
            </div>
          </div>
        </template>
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
  addQualityIssueAction,
  createQualityIssue,
  getQualityIssue,
  listQualityIssues,
  updateQualityIssue,
  verifyQualityIssue,
} from '@/api/gov'

const { t } = useI18n()
const access = useAdminAccessStore()
const canWrite = computed(() => access.has('admin.quality.write'))

const loading = ref(false)
const submitting = ref(false)
const pageSize = ref(20)
const filters = reactive({ status: '', type: '', keyword: '' })
const page = reactive<{ items: Record<string, any>[]; total: number; current: number }>({
  items: [],
  total: 0,
  current: 1,
})
const form = reactive({
  visible: false,
  id: '',
  tenant_id: '',
  kb_id: '',
  type: 'retrieval_failure',
  severity: 'medium',
  title: '',
  description: '',
  query: '',
  assignee: '',
})
const detail = reactive<{ visible: boolean; data: any }>({ visible: false, data: null })
const actionForm = reactive({ actionType: 'add_content', evaluationTaskId: '', resultSummary: '' })
const verifyForm = reactive({ improved: true, baselineTaskId: '', evaluationTaskId: '', note: '' })

const columns = computed(() => [
  { colKey: 'created_at', title: t('gov.common.createdAt'), width: 180, align: 'center' as const },
  { colKey: 'tenant_id', title: t('gov.quality.tenant'), width: 90, align: 'center' as const },
  { colKey: 'type', title: t('gov.issues.issueType'), width: 130, align: 'center' as const },
  { colKey: 'severity', title: t('gov.issues.severity'), width: 90, align: 'center' as const },
  { colKey: 'status', title: t('gov.workspace.colStatus'), width: 110, align: 'center' as const },
  { colKey: 'title', title: t('gov.issues.titleField'), align: 'center' as const },
  { colKey: 'assignee', title: t('gov.issues.assignee'), width: 110, align: 'center' as const },
  { colKey: 'actions', title: t('gov.common.actions'), width: 160, align: 'center' as const },
])

function typeLabel(type: string): string {
  const map: Record<string, string> = {
    knowledge_gap: t('gov.issues.typeKnowledgeGap'),
    retrieval_failure: t('gov.issues.typeRetrievalFailure'),
    content_outdated: t('gov.issues.typeContentOutdated'),
    chunking: t('gov.issues.typeChunking'),
    model_quality: t('gov.issues.typeModelQuality'),
    config_issue: t('gov.issues.typeConfigIssue'),
  }
  return map[type] || type
}

function severityLabel(severity: string): string {
  const map: Record<string, string> = {
    low: t('gov.issues.severityLow'),
    medium: t('gov.issues.severityMedium'),
    high: t('gov.issues.severityHigh'),
  }
  return map[severity] || severity
}

function statusLabel(status: string): string {
  const map: Record<string, string> = {
    open: t('gov.issues.statusOpen'),
    triaged: t('gov.issues.statusTriaged'),
    fixing: t('gov.issues.statusFixing'),
    verifying: t('gov.issues.statusVerifying'),
    resolved: t('gov.issues.statusResolved'),
    closed: t('gov.issues.statusClosed'),
    rejected: t('gov.issues.statusRejected'),
  }
  return map[status] || status
}

function statusTheme(status: string): string {
  if (status === 'resolved' || status === 'closed') return 'success'
  if (status === 'rejected') return 'danger'
  if (status === 'fixing' || status === 'verifying') return 'warning'
  return 'primary'
}

function actionLabel(type: string): string {
  const map: Record<string, string> = {
    add_content: t('gov.issues.actionAddContent'),
    reparse: t('gov.issues.actionReparse'),
    adjust_retrieval: t('gov.issues.actionAdjustRetrieval'),
    switch_model: t('gov.issues.actionSwitchModel'),
    verify: t('gov.issues.actionVerify'),
    ignore: t('gov.issues.actionIgnore'),
    other: t('gov.issues.actionOther'),
  }
  return map[type] || type
}

async function load() {
  loading.value = true
  try {
    const res = await listQualityIssues({
      status: filters.status || undefined,
      type: filters.type || undefined,
      keyword: filters.keyword.trim() || undefined,
      page: page.current,
      page_size: pageSize.value,
    })
    page.items = res?.items || []
    page.total = res?.total || 0
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function reload() {
  page.current = 1
  void load()
}

function openCreate() {
  form.id = ''
  form.tenant_id = ''
  form.kb_id = ''
  form.type = 'retrieval_failure'
  form.severity = 'medium'
  form.title = ''
  form.description = ''
  form.query = ''
  form.assignee = ''
  form.visible = true
}

function openEdit(row: Record<string, any>) {
  form.id = String(row.id)
  form.tenant_id = String(row.tenant_id ?? '')
  form.kb_id = row.kb_id || ''
  form.type = row.type || 'retrieval_failure'
  form.severity = row.severity || 'medium'
  form.title = row.title || ''
  form.description = row.description || ''
  form.query = row.query || ''
  form.assignee = row.assignee || ''
  form.visible = true
}

async function submitForm() {
  if (!form.title.trim()) {
    MessagePlugin.warning(t('gov.issues.titleField'))
    return
  }
  submitting.value = true
  try {
    const payload = {
      tenant_id: Number(form.tenant_id) || 0,
      kb_id: form.kb_id.trim(),
      type: form.type,
      severity: form.severity,
      title: form.title.trim(),
      description: form.description.trim(),
      query: form.query.trim(),
      assignee: form.assignee.trim(),
    }
    if (form.id) {
      await updateQualityIssue(form.id, payload)
      MessagePlugin.success(t('gov.issues.updateSuccess'))
    } else {
      await createQualityIssue(payload)
      MessagePlugin.success(t('gov.issues.createSuccess'))
    }
    form.visible = false
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function openDetail(row: Record<string, any>) {
  try {
    detail.data = await getQualityIssue(String(row.id))
    actionForm.actionType = 'add_content'
    actionForm.evaluationTaskId = ''
    actionForm.resultSummary = ''
    verifyForm.improved = true
    verifyForm.baselineTaskId = ''
    verifyForm.evaluationTaskId = ''
    verifyForm.note = ''
    detail.visible = true
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  }
}

async function refreshDetail(id: string) {
  detail.data = await getQualityIssue(id)
}

async function submitAction() {
  const id = detail.data?.issue?.id
  if (!id) return
  submitting.value = true
  try {
    await addQualityIssueAction(String(id), {
      action_type: actionForm.actionType,
      result_summary: actionForm.resultSummary.trim(),
      evaluation_task_id: actionForm.evaluationTaskId.trim() || undefined,
    })
    MessagePlugin.success(t('gov.issues.actionSuccess'))
    actionForm.resultSummary = ''
    await Promise.all([refreshDetail(String(id)), load()])
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function submitVerify() {
  const id = detail.data?.issue?.id
  if (!id) return
  submitting.value = true
  try {
    await verifyQualityIssue(String(id), {
      improved: verifyForm.improved,
      baseline_task_id: verifyForm.baselineTaskId.trim() || undefined,
      evaluation_task_id: verifyForm.evaluationTaskId.trim() || undefined,
      note: verifyForm.note.trim(),
    })
    MessagePlugin.success(t('gov.issues.verifySuccess'))
    await Promise.all([refreshDetail(String(id)), load()])
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.issue-title {
  display: inline-block;
  max-width: 340px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}

.issue-actions {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--app-space-1);
}

.issue-form,
.issue-detail {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.issue-form__row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--app-space-3);
}

.issue-detail__head {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.issue-detail__title {
  margin: 0;
  font-size: var(--app-text-lg);
  font-weight: 600;
}

.issue-detail__tags {
  display: flex;
  gap: 6px;
}

.issue-detail__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}

.issue-detail__desc {
  margin: 0;
  font-size: var(--app-text-md);
  color: var(--wk-ink);
}

.issue-detail__section-title {
  margin: var(--app-space-2) 0 0;
  font-size: var(--app-text-md);
  font-weight: 600;
}

.issue-detail__actions {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.issue-detail__action {
  padding: 8px 10px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-sm);
}

.issue-detail__action-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--app-text-sm);
}

.issue-detail__action-summary {
  margin: 4px 0 0;
  font-size: var(--app-text-sm);
  color: var(--wk-ink);
}

.issue-detail__form {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
  padding: var(--app-space-3);
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
}

.issue-detail__submit {
  display: flex;
  justify-content: flex-end;
}
</style>
