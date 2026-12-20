<template>
  <div class="admin-quality-samples">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('gov.quality.samplesTitle') }}</h1>
        <p>{{ $t('gov.quality.samplesSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('gov.common.refresh') }}
        </t-button>
      </div>
    </header>

    <section class="admin-card">
      <div class="admin-filter-bar admin-filter-bar--spaced">
        <t-select v-model="filters.signal" style="width: 180px" @change="reload">
          <t-option value="" :label="$t('gov.quality.signalAll')" />
          <t-option value="no_hit" :label="$t('gov.quality.signalNoHit')" />
          <t-option value="no_citation" :label="$t('gov.quality.signalNoCitation')" />
          <t-option value="fallback" :label="$t('gov.quality.signalFallback')" />
          <t-option value="low_rerank" :label="$t('gov.quality.signalLowRerank')" />
          <t-option value="downvote" :label="$t('gov.quality.signalDownvote')" />
        </t-select>
        <t-select v-model="filters.days" style="width: 140px" @change="reload">
          <t-option :value="7" :label="$t('gov.quality.days7')" />
          <t-option :value="30" :label="$t('gov.quality.days30')" />
          <t-option :value="90" :label="$t('gov.quality.days90')" />
        </t-select>
        <t-input
          v-model="filters.tenantId"
          :placeholder="$t('gov.quality.tenant')"
          clearable
          style="width: 160px"
          @enter="reload"
          @clear="reload"
        />
      </div>

      <t-table
        class="admin-table"
        :data="page.items"
        :columns="columns"
        :loading="loading"
        :empty="$t('gov.quality.noData')"
        row-key="id"
        hover
        size="medium"
      >
        <template #query="{ row }">
          <span class="samples-query" :title="row.query">{{ row.query || '-' }}</span>
        </template>
        <template #tokens="{ row }">
          {{ (row.prompt_tokens || 0) + (row.completion_tokens || 0) }}
        </template>
        <template #actions="{ row }">
          <div class="samples-actions">
            <t-button size="small" variant="text" theme="primary" @click="openDetail(row)">
              {{ $t('gov.common.view') }}
            </t-button>
            <t-button size="small" variant="text" theme="primary" @click="openIssue(row)">
              {{ $t('gov.quality.createIssue') }}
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
      v-model:visible="detail.visible"
      :header="$t('gov.quality.traceDetail')"
      :footer="false"
      width="820px"
    >
      <div v-if="detail.data" class="trace-detail">
        <div class="trace-detail__row">
          <span class="trace-detail__label">{{ $t('gov.quality.query') }}</span>
          <span class="trace-detail__value">{{ detail.data.trace.query || '-' }}</span>
        </div>
        <div v-if="detail.data.trace.rewrite_query" class="trace-detail__row">
          <span class="trace-detail__label">{{ $t('gov.quality.rewriteQuery') }}</span>
          <span class="trace-detail__value">{{ detail.data.trace.rewrite_query }}</span>
        </div>
        <div class="trace-detail__row">
          <span class="trace-detail__label">{{ $t('gov.quality.params') }}</span>
          <pre class="trace-detail__code">{{ prettyJson(detail.data.trace.params) }}</pre>
        </div>
        <div class="trace-detail__row">
          <span class="trace-detail__label">{{ $t('gov.quality.candidates') }}</span>
          <div class="trace-detail__candidates">
            <div v-for="(c, idx) in candidates" :key="idx" class="trace-detail__candidate">
              <span class="trace-detail__candidate-id">{{ c.chunk_id || '-' }}</span>
              <span>{{ $t('gov.quality.score') }}: {{ c.score ?? '-' }}</span>
              <span>
                {{ $t('gov.quality.cited') }}:
                {{ c.cited ? $t('gov.common.yes') : $t('gov.common.no') }}
              </span>
            </div>
            <span v-if="!candidates.length" class="admin-muted">{{ $t('gov.quality.noData') }}</span>
          </div>
        </div>
        <div v-if="detail.data.feedback?.length" class="trace-detail__row">
          <span class="trace-detail__label">{{ $t('gov.quality.feedbackTitle') }}</span>
          <div class="trace-detail__candidates">
            <div v-for="fb in detail.data.feedback" :key="fb.id" class="trace-detail__candidate">
              <span>{{ fb.rating === 'up' ? '👍' : '👎' }}</span>
              <span>{{ fb.reason_code || '-' }}</span>
              <span>{{ fb.comment || '-' }}</span>
            </div>
          </div>
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="issue.visible"
      :header="$t('gov.quality.createIssue')"
      :confirm-btn="{ content: $t('gov.common.submit'), loading: submitting }"
      :cancel-btn="$t('gov.common.cancel')"
      width="640px"
      @confirm="submitIssue"
    >
      <div class="issue-form">
        <div class="issue-form__row">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.issues.issueType') }}</span>
            <t-select v-model="issue.type">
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
            <t-select v-model="issue.severity">
              <t-option value="low" :label="$t('gov.issues.severityLow')" />
              <t-option value="medium" :label="$t('gov.issues.severityMedium')" />
              <t-option value="high" :label="$t('gov.issues.severityHigh')" />
            </t-select>
          </div>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.issues.titleField') }}</span>
          <t-input v-model="issue.title" :maxlength="200" />
        </div>
        <div class="issue-form__row">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.quality.tenant') }}</span>
            <t-input v-model="issue.tenant_id" />
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.issues.kbId') }}</span>
            <t-input v-model="issue.kb_id" />
          </div>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.issues.query') }}</span>
          <t-textarea v-model="issue.query" :maxlength="500" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.issues.description') }}</span>
          <t-textarea v-model="issue.description" :maxlength="1000" />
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
  createQualityIssue,
  getQualityTrace,
  listQualityTraces,
} from '@/api/gov'

const { t } = useI18n()

const loading = ref(false)
const submitting = ref(false)
const pageSize = ref(20)
const filters = reactive({ signal: '', days: 30, tenantId: '' })
const page = reactive<{ items: Record<string, any>[]; total: number; current: number }>({
  items: [],
  total: 0,
  current: 1,
})
const detail = reactive<{ visible: boolean; data: any }>({ visible: false, data: null })
const issue = reactive({
  visible: false,
  type: 'retrieval_failure',
  severity: 'medium',
  title: '',
  tenant_id: '',
  kb_id: '',
  query: '',
  description: '',
  source_signal: '',
  sample_refs: [] as Record<string, any>[],
})

const columns = computed(() => [
  { colKey: 'created_at', title: t('gov.quality.createdAt'), width: 180, align: 'center' as const },
  { colKey: 'tenant_id', title: t('gov.quality.tenant'), width: 100, align: 'center' as const },
  { colKey: 'query', title: t('gov.quality.query'), align: 'center' as const },
  { colKey: 'hit_count', title: t('gov.quality.hitCount'), width: 100, align: 'center' as const },
  { colKey: 'has_citation', title: t('gov.quality.hasCitation'), width: 110, align: 'center' as const },
  { colKey: 'is_fallback', title: t('gov.quality.isFallback'), width: 110, align: 'center' as const },
  { colKey: 'tokens', title: t('gov.quality.tokens'), width: 110, align: 'center' as const },
  { colKey: 'actions', title: t('gov.common.actions'), width: 180, align: 'center' as const },
])

const candidates = computed<any[]>(() => {
  const raw = detail.data?.trace?.candidates
  if (!raw) return []
  try {
    const parsed = typeof raw === 'string' ? JSON.parse(raw) : raw
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
})

function prettyJson(value: any): string {
  if (!value) return '{}'
  try {
    const parsed = typeof value === 'string' ? JSON.parse(value) : value
    return JSON.stringify(parsed, null, 2)
  } catch {
    return String(value)
  }
}

async function load() {
  loading.value = true
  try {
    const res = await listQualityTraces({
      signal: filters.signal || undefined,
      days: filters.days,
      tenant_id: filters.tenantId || undefined,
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

async function openDetail(row: Record<string, any>) {
  try {
    detail.data = await getQualityTrace(String(row.id))
    detail.visible = true
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  }
}

function openIssue(row: Record<string, any>) {
  issue.type = 'retrieval_failure'
  issue.severity = 'medium'
  issue.title = String(row.query || '').slice(0, 80)
  issue.tenant_id = String(row.tenant_id ?? '')
  issue.kb_id = ''
  issue.query = String(row.query || '')
  issue.description = ''
  issue.source_signal = filters.signal || ''
  issue.sample_refs = [{ trace_id: row.id, message_id: row.message_id }]
  issue.visible = true
}

async function submitIssue() {
  if (!issue.title.trim()) {
    MessagePlugin.warning(t('gov.issues.titleField'))
    return
  }
  submitting.value = true
  try {
    await createQualityIssue({
      tenant_id: Number(issue.tenant_id) || 0,
      kb_id: issue.kb_id.trim(),
      type: issue.type,
      severity: issue.severity,
      title: issue.title.trim(),
      description: issue.description.trim(),
      query: issue.query.trim(),
      source_signal: issue.source_signal,
      sample_refs: issue.sample_refs,
    })
    MessagePlugin.success(t('gov.quality.issueCreated'))
    issue.visible = false
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.samples-query {
  display: inline-block;
  max-width: 340px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}

.samples-actions {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--app-space-1);
}

.trace-detail {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.trace-detail__row {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.trace-detail__label {
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}

.trace-detail__value {
  font-size: var(--app-text-md);
  color: var(--wk-ink);
  word-break: break-word;
}

.trace-detail__code {
  margin: 0;
  padding: var(--app-space-2);
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-sm);
  white-space: pre-wrap;
  word-break: break-all;
}

.trace-detail__candidates {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.trace-detail__candidate {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding: 6px 8px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-sm);
  font-size: var(--app-text-sm);
}

.trace-detail__candidate-id {
  font-family: monospace;
}

.issue-form {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.issue-form__row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--app-space-3);
}
</style>
