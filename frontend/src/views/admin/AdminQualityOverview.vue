<template>
  <div class="admin-quality-overview">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('gov.quality.overviewTitle') }}</h1>
        <p>{{ $t('gov.quality.overviewSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-select v-model="days" style="width: 140px" @change="load">
          <t-option :value="7" :label="$t('gov.quality.days7')" />
          <t-option :value="30" :label="$t('gov.quality.days30')" />
          <t-option :value="90" :label="$t('gov.quality.days90')" />
        </t-select>
        <t-select v-model="groupBy" style="width: 160px" @change="load">
          <t-option value="tenant" :label="$t('gov.quality.groupByTenant')" />
          <t-option value="kb" :label="$t('gov.quality.groupByKb')" />
          <t-option value="model" :label="$t('gov.quality.groupByModel')" />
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
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiRequests') }}</div>
          <div class="admin-stat-card__value">{{ overview?.kpi?.retrieval_requests ?? 0 }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiHitRate') }}</div>
          <div class="admin-stat-card__value">{{ formatPercent(overview?.kpi?.hit_rate) }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiNoCitation') }}</div>
          <div class="admin-stat-card__value">{{ formatPercent(overview?.kpi?.no_citation_rate) }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiFallback') }}</div>
          <div class="admin-stat-card__value">{{ formatPercent(overview?.kpi?.fallback_rate) }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiEffective') }}</div>
          <div class="admin-stat-card__value">{{ formatPercent(overview?.kpi?.effective_rate) }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiDownvote') }}</div>
          <div class="admin-stat-card__value">{{ formatPercent(overview?.kpi?.downvote_rate) }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiFollowup') }}</div>
          <div class="admin-stat-card__value">{{ formatPercent(overview?.kpi?.followup_rate) }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('gov.quality.kpiTokensPerEffective') }}</div>
          <div class="admin-stat-card__value">{{ formatNumber(overview?.kpi?.tokens_per_effective) }}</div>
        </div>
      </div>
    </section>

    <section class="admin-card">
      <h2 class="quality-section-title">{{ $t('gov.quality.groupsTitle') }}</h2>
      <t-table
        class="admin-table"
        :data="overview?.groups || []"
        :columns="groupColumns"
        :loading="loading"
        :empty="$t('gov.quality.noData')"
        row-key="key"
        hover
        size="medium"
      >
        <template #key="{ row }">
          <span class="quality-group-key">{{ row.name || row.key || '-' }}</span>
        </template>
        <template #hit_rate="{ row }">{{ formatPercent(row.hit_rate) }}</template>
        <template #no_citation_rate="{ row }">{{ formatPercent(row.no_citation_rate) }}</template>
        <template #effective_rate="{ row }">{{ formatPercent(row.effective_rate) }}</template>
        <template #downvote_rate="{ row }">{{ formatPercent(row.downvote_rate) }}</template>
        <template #tokens_per_effective="{ row }">{{ formatNumber(row.tokens_per_effective) }}</template>
      </t-table>
    </section>

    <section class="admin-card quality-trend-card">
      <h2 class="quality-section-title">{{ $t('gov.quality.trendTitle') }}</h2>
      <t-table
        class="admin-table"
        :data="overview?.trend || []"
        :columns="trendColumns"
        :loading="loading"
        :empty="$t('gov.quality.noData')"
        row-key="date"
        hover
        size="medium"
      >
        <template #hit_rate="{ row }">{{ formatPercent(row.hit_rate) }}</template>
        <template #effective_rate="{ row }">{{ formatPercent(row.effective_rate) }}</template>
        <template #downvote_rate="{ row }">{{ formatPercent(row.downvote_rate) }}</template>
      </t-table>
    </section>

    <section class="admin-card">
      <h2 class="quality-section-title">{{ $t('gov.quality.definitionsTitle') }}</h2>
      <t-table
        class="admin-table"
        :data="overview?.definitions || []"
        :columns="definitionColumns"
        :loading="loading"
        :empty="$t('gov.quality.noData')"
        row-key="key"
        hover
        size="medium"
      />
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { getQualityOverview, type GovQualityOverview } from '@/api/gov'

const { t } = useI18n()
const loading = ref(false)
const days = ref(30)
const groupBy = ref('tenant')
const overview = ref<GovQualityOverview | null>(null)

function formatPercent(value: number | undefined): string {
  if (value == null) return '-'
  return `${(value * 100).toFixed(1)}%`
}

function formatNumber(value: number | undefined): string {
  if (value == null) return '-'
  return typeof value === 'number' ? value.toFixed(2) : String(value)
}

const groupColumns = computed(() => [
  { colKey: 'key', title: t('gov.quality.groupKey'), align: 'center' as const },
  { colKey: 'retrieval_requests', title: t('gov.quality.requests'), width: 110, align: 'center' as const },
  { colKey: 'hit_rate', title: t('gov.quality.hitRate'), width: 110, align: 'center' as const },
  { colKey: 'no_citation_rate', title: t('gov.quality.noCitationRate'), width: 120, align: 'center' as const },
  { colKey: 'effective_rate', title: t('gov.quality.effectiveRate'), width: 130, align: 'center' as const },
  { colKey: 'downvote_rate', title: t('gov.quality.downvoteRate'), width: 110, align: 'center' as const },
  {
    colKey: 'tokens_per_effective',
    title: t('gov.quality.tokensPerEffective'),
    width: 160,
    align: 'center' as const,
  },
])

const trendColumns = computed(() => [
  { colKey: 'date', title: t('gov.quality.trendDate'), align: 'center' as const },
  { colKey: 'retrieval_requests', title: t('gov.quality.requests'), align: 'center' as const },
  { colKey: 'hit_rate', title: t('gov.quality.hitRate'), align: 'center' as const },
  { colKey: 'effective_rate', title: t('gov.quality.effectiveRate'), align: 'center' as const },
  { colKey: 'downvote_rate', title: t('gov.quality.downvoteRate'), align: 'center' as const },
])

const definitionColumns = computed(() => [
  { colKey: 'name', title: t('gov.common.name'), width: 200, align: 'center' as const },
  { colKey: 'formula', title: t('gov.quality.formula'), align: 'center' as const },
  { colKey: 'source', title: t('gov.quality.source'), width: 220, align: 'center' as const },
  { colKey: 'refresh', title: t('gov.quality.refresh'), width: 180, align: 'center' as const },
])

async function load() {
  loading.value = true
  try {
    overview.value = await getQualityOverview({ days: days.value, group_by: groupBy.value })
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.quality-section-title {
  margin: 0 0 var(--app-space-3);
  font-size: var(--app-text-lg);
  font-weight: 600;
  color: var(--wk-ink);
}

.quality-group-key {
  font-weight: 500;
  color: var(--wk-ink);
}

.quality-trend-card {
  margin-top: var(--app-space-4);
}
</style>
