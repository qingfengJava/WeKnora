<template>
  <div class="admin-quality-feedback">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('gov.quality.feedbackTitle') }}</h1>
        <p>{{ $t('gov.quality.feedbackSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-select v-model="days" style="width: 140px" @change="load">
          <t-option :value="7" :label="$t('gov.quality.days7')" />
          <t-option :value="30" :label="$t('gov.quality.days30')" />
          <t-option :value="90" :label="$t('gov.quality.days90')" />
        </t-select>
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('gov.common.refresh') }}
        </t-button>
      </div>
    </header>

    <section class="admin-stat-grid admin-stat-grid--4">
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.feedbackTotal') }}</div>
          <div class="admin-stat-card__value">{{ summary?.total ?? 0 }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.feedbackUp') }}</div>
          <div class="admin-stat-card__value">{{ summary?.up ?? 0 }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.feedbackDown') }}</div>
          <div class="admin-stat-card__value">{{ summary?.down ?? 0 }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.downRate') }}</div>
          <div class="admin-stat-card__value">{{ formatPercent(summary?.down_rate) }}</div>
        </div>
      </div>
    </section>

    <section class="admin-card">
      <h2 class="feedback-section-title">{{ $t('gov.quality.reasonsTitle') }}</h2>
      <t-table
        class="admin-table"
        :data="summary?.reasons || []"
        :columns="reasonColumns"
        :loading="loading"
        :empty="$t('gov.quality.noData')"
        row-key="reason_code"
        hover
        size="medium"
      >
        <template #reason_code="{ row }">
          {{ reasonLabel(row.reason_code) }}
        </template>
      </t-table>
    </section>

    <section class="admin-card feedback-card">
      <h2 class="feedback-section-title">{{ $t('gov.quality.groupByTenant') }}</h2>
      <t-table
        class="admin-table"
        :data="summary?.groups || []"
        :columns="groupColumns"
        :loading="loading"
        :empty="$t('gov.quality.noData')"
        row-key="tenant_id"
        hover
        size="medium"
      >
        <template #downvote_rate="{ row }">{{ formatPercent(row.downvote_rate) }}</template>
      </t-table>
    </section>

    <section class="admin-card feedback-card">
      <h2 class="feedback-section-title">{{ $t('gov.quality.followupsTitle') }}</h2>
      <p class="feedback-section-desc">{{ $t('gov.quality.followupsSubtitle') }}</p>
      <t-table
        class="admin-table"
        :data="followups"
        :columns="followupColumns"
        :loading="loading"
        :empty="$t('gov.quality.noData')"
        hover
        size="medium"
      >
        <template #query="{ row }">
          <span class="followup-query" :title="row.query">{{ row.query }}</span>
        </template>
      </t-table>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  getQualityFeedbackSummary,
  listQualityFollowups,
  type GovFeedbackSummary,
} from '@/api/gov'

const { t } = useI18n()
const loading = ref(false)
const days = ref(30)
const summary = ref<GovFeedbackSummary | null>(null)
const followups = ref<Record<string, any>[]>([])

function formatPercent(value: number | undefined): string {
  if (value == null) return '-'
  return `${(value * 100).toFixed(1)}%`
}

function reasonLabel(code: string): string {
  const key = `gov.feedback.reasons.${code}`
  const label = t(key)
  return label === key ? code || '-' : label
}

const reasonColumns = computed(() => [
  { colKey: 'reason_code', title: t('gov.quality.reason'), align: 'center' as const },
  { colKey: 'count', title: t('gov.quality.count'), width: 140, align: 'center' as const },
])

const groupColumns = computed(() => [
  { colKey: 'tenant_name', title: t('gov.quality.tenantName'), align: 'center' as const },
  { colKey: 'up', title: t('gov.quality.feedbackUp'), width: 120, align: 'center' as const },
  { colKey: 'down', title: t('gov.quality.feedbackDown'), width: 120, align: 'center' as const },
  { colKey: 'downvote_rate', title: t('gov.quality.downRate'), width: 140, align: 'center' as const },
])

const followupColumns = computed(() => [
  { colKey: 'tenant_name', title: t('gov.quality.tenantName'), width: 160, align: 'center' as const },
  { colKey: 'query', title: t('gov.quality.followupQuery'), align: 'center' as const },
  { colKey: 'count', title: t('gov.quality.followupCount'), width: 120, align: 'center' as const },
  { colKey: 'tokens', title: t('gov.quality.followupTokens'), width: 140, align: 'center' as const },
  { colKey: 'last_at', title: t('gov.quality.followupLastAt'), width: 190, align: 'center' as const },
])

async function load() {
  loading.value = true
  try {
    const [s, f] = await Promise.all([
      getQualityFeedbackSummary(days.value),
      listQualityFollowups(days.value),
    ])
    summary.value = s
    followups.value = f || []
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.feedback-section-title {
  margin: 0 0 var(--app-space-3);
  font-size: var(--app-text-lg);
  font-weight: 600;
  color: var(--wk-ink);
}

.feedback-section-desc {
  margin: 0 0 var(--app-space-3);
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}

.feedback-card {
  margin-top: var(--app-space-4);
}

.followup-query {
  display: inline-block;
  max-width: 420px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}
</style>
