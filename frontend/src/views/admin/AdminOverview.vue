<template>
  <div class="admin-overview">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navOverview') }}</h1>
        <p>{{ $t('admin.overviewSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('admin.refresh') }}
        </t-button>
      </div>
    </header>

    <section class="admin-section">
      <h2 class="admin-section__title">{{ $t('admin.overviewSectionScale') }}</h2>
      <div class="admin-stat-grid admin-stat-grid--3">
        <template v-if="loading && !overview">
          <div v-for="n in 3" :key="`scale-skeleton-${n}`" class="admin-stat-card">
            <span class="admin-skeleton admin-skeleton--icon" />
            <div class="admin-stat-card__body">
              <span class="admin-skeleton admin-skeleton--label" />
              <span class="admin-skeleton admin-skeleton--value" />
            </div>
          </div>
        </template>
        <template v-else>
          <article v-for="card in scaleCards" :key="card.label" class="admin-stat-card">
            <span class="admin-stat-card__icon" :class="card.tone">
              <t-icon :name="card.icon" size="20px" />
            </span>
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ card.label }}</div>
              <div class="admin-stat-card__value">{{ card.value }}</div>
            </div>
          </article>
        </template>
      </div>
    </section>

    <section class="admin-section">
      <h2 class="admin-section__title">{{ $t('admin.overviewSectionUsage') }}</h2>
      <div class="admin-stat-grid admin-stat-grid--3">
        <template v-if="loading && !overview">
          <div v-for="n in 3" :key="`usage-skeleton-${n}`" class="admin-stat-card">
            <span class="admin-skeleton admin-skeleton--icon" />
            <div class="admin-stat-card__body">
              <span class="admin-skeleton admin-skeleton--label" />
              <span class="admin-skeleton admin-skeleton--value" />
            </div>
          </div>
        </template>
        <template v-else>
          <article v-for="card in usageCards" :key="card.label" class="admin-stat-card">
            <span class="admin-stat-card__icon" :class="card.tone">
              <t-icon :name="card.icon" size="20px" />
            </span>
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ card.label }}</div>
              <div class="admin-stat-card__value">{{ card.value }}</div>
            </div>
          </article>
        </template>
      </div>
    </section>

    <section class="admin-section">
      <h2 class="admin-section__title">{{ $t('admin.overviewSectionUsage30d') }}</h2>
      <div class="admin-stat-grid admin-stat-grid--3">
        <template v-if="loading && !overview">
          <div v-for="n in 3" :key="`usage30-skeleton-${n}`" class="admin-stat-card">
            <span class="admin-skeleton admin-skeleton--icon" />
            <div class="admin-stat-card__body">
              <span class="admin-skeleton admin-skeleton--label" />
              <span class="admin-skeleton admin-skeleton--value" />
            </div>
          </div>
        </template>
        <template v-else>
          <article v-for="card in usage30Cards" :key="card.label" class="admin-stat-card">
            <span class="admin-stat-card__icon" :class="card.tone">
              <t-icon :name="card.icon" size="20px" />
            </span>
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ card.label }}</div>
              <div class="admin-stat-card__value">{{ card.value }}</div>
            </div>
          </article>
        </template>
      </div>
    </section>

    <section class="admin-section overview-insight-grid">
      <div class="admin-card overview-insight-card">
        <h2 class="admin-section__title">{{ $t('admin.overviewDeptTop5') }}</h2>
        <div v-if="deptTop5.length" class="overview-rank">
          <div v-for="rank in deptTop5" :key="rank.department_id" class="overview-rank__row">
            <span class="overview-rank__name" :title="rank.name">{{ rank.name }}</span>
            <span class="overview-rank__track">
              <span class="overview-rank__bar" :style="{ width: rankWidth(rank.session_count) }" />
            </span>
            <span class="overview-rank__value">{{ rank.session_count }}</span>
          </div>
        </div>
        <div v-else class="admin-muted">{{ $t('admin.overviewNoDeptUsage') }}</div>
      </div>
      <div class="admin-card overview-insight-card">
        <h2 class="admin-section__title">{{ $t('admin.overviewAnomalies') }}</h2>
        <div class="overview-anomaly">
          <div class="overview-anomaly__row">
            <span class="overview-anomaly__label">{{ $t('admin.overviewInvalidBindings') }}</span>
            <t-tag :theme="(overview?.invalid_binding_count ?? 0) > 0 ? 'warning' : 'success'" variant="light">
              {{ overview?.invalid_binding_count ?? 0 }}
            </t-tag>
          </div>
          <div class="overview-anomaly__row">
            <span class="overview-anomaly__label">{{ $t('admin.overviewResignedActive') }}</span>
            <t-tag :theme="(overview?.resigned_active_count ?? 0) > 0 ? 'warning' : 'success'" variant="light">
              {{ overview?.resigned_active_count ?? 0 }}
            </t-tag>
          </div>
        </div>
      </div>
    </section>

    <section v-if="entries.length" class="admin-section">
      <h2 class="admin-section__title">{{ $t('admin.quickEntry') }}</h2>
      <div class="admin-entry-grid">
        <button
          v-for="entry in entries"
          :key="entry.path"
          type="button"
          class="admin-entry-card"
          @click="$router.push(entry.path)"
        >
          <span class="admin-entry-card__icon">
            <t-icon :name="entry.icon" size="20px" />
          </span>
          <span class="admin-entry-card__body">
            <span class="admin-entry-card__title">{{ entry.title }}</span>
            <span class="admin-entry-card__desc">{{ entry.desc }}</span>
          </span>
          <t-icon name="chevron-right" size="16px" class="admin-entry-card__arrow" />
        </button>
      </div>
    </section>

    <div v-if="error && !overview" class="admin-card admin-state">
      <t-icon name="error-circle" size="32px" />
      <p class="admin-state__title">{{ $t('admin.loadFailed') }}</p>
      <p class="admin-state__desc">{{ error }}</p>
      <t-button theme="primary" :loading="loading" @click="load">{{ $t('admin.retry') }}</t-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { getAdminOverview, type AdminOverview } from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'
import { formatAdminBytes } from '@/utils/adminFormat'

const { t } = useI18n()
const access = useAdminAccessStore()

const loading = ref(false)
const overview = ref<AdminOverview | null>(null)
const error = ref('')

const scaleCards = computed(() => {
  const o = overview.value
  if (!o) return []
  return [
    { label: t('admin.overviewTenants'), value: String(o.tenant_count), icon: 'building', tone: 'is-primary' },
    { label: t('admin.overviewUsers'), value: String(o.user_count), icon: 'usergroup', tone: 'is-neutral' },
    { label: t('admin.overviewKbs'), value: String(o.kb_count), icon: 'folder', tone: 'is-warn' },
  ]
})

const usageCards = computed(() => {
  const o = overview.value
  if (!o) return []
  return [
    { label: t('admin.overviewAgents'), value: String(o.agent_count), icon: 'app', tone: 'is-primary' },
    { label: t('admin.overviewSkills'), value: String(o.skill_count), icon: 'link', tone: 'is-neutral' },
    { label: t('admin.overviewStorage'), value: formatAdminBytes(o.storage_used_bytes), icon: 'server', tone: 'is-warn' },
  ]
})

const usage30Cards = computed(() => {
  const o = overview.value
  if (!o) return []
  return [
    { label: t('admin.overviewSessions30d'), value: o.usage_sessions_30d.toLocaleString(), icon: 'chat', tone: 'is-primary' },
    { label: t('admin.overviewMessages30d'), value: o.usage_messages_30d.toLocaleString(), icon: 'chat-bubble', tone: 'is-neutral' },
    { label: t('admin.overviewTokens30d'), value: o.usage_tokens_30d.toLocaleString(), icon: 'chart-bar', tone: 'is-warn' },
  ]
})

const deptTop5 = computed(() => overview.value?.dept_usage_top5 ?? [])
const deptTop5Max = computed(() => Math.max(...deptTop5.value.map((r) => r.session_count), 1))

function rankWidth(count: number) {
  return `${Math.max(4, Math.round((count / deptTop5Max.value) * 100))}%`
}

const entries = computed(() =>
  [
    {
      path: '/admin/knowledge-bases',
      icon: 'folder',
      title: t('admin.navKnowledgeBases'),
      desc: t('admin.entryKnowledgeDesc'),
      permission: 'admin.resource.read',
    },
    {
      path: '/admin/agents',
      icon: 'app',
      title: t('admin.navAgents'),
      desc: t('admin.entryAgentsDesc'),
      permission: 'admin.resource.read',
    },
    {
      path: '/admin/models',
      icon: 'cpu',
      title: t('admin.navModels'),
      desc: t('admin.entryModelsDesc'),
      permission: 'admin.model.read',
    },
    {
      path: '/admin/bindings',
      icon: 'swap',
      title: t('admin.navBindings'),
      desc: t('admin.entryBindingsDesc'),
      permission: 'admin.binding.read',
    },
    {
      path: '/admin/tenants',
      icon: 'building',
      title: t('admin.tenantUsage'),
      desc: t('admin.entryTenantsDesc'),
      permission: 'admin.tenant.read',
    },
    {
      path: '/admin/audit',
      icon: 'history',
      title: t('admin.navAudit'),
      desc: t('admin.entryAuditDesc'),
      permission: 'admin.audit.read',
    },
  ].filter((entry) => access.has(entry.permission)),
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    overview.value = await getAdminOverview()
  } catch (e: any) {
    error.value = e?.message || ''
    if (overview.value) {
      MessagePlugin.error(error.value || t('admin.loadFailed'))
    }
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.overview-insight-grid {
  display: grid;
  grid-template-columns: 2fr 1fr;
  gap: var(--app-space-4);
}

.overview-insight-card {
  padding: var(--app-space-5);
}

.overview-rank {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.overview-rank__row {
  display: grid;
  grid-template-columns: 120px 1fr 60px;
  align-items: center;
  gap: var(--app-space-3);
}

.overview-rank__name {
  color: var(--wk-ink);
  font-size: var(--app-text-md);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.overview-rank__track {
  height: 10px;
  background: var(--wk-surface-sunken);
  border-radius: var(--app-radius-full);
  overflow: hidden;
}

.overview-rank__bar {
  display: block;
  height: 100%;
  background: var(--wk-primary);
  opacity: 0.75;
  border-radius: var(--app-radius-full);
}

.overview-rank__value {
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.overview-anomaly {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.overview-anomaly__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-3);
}

.overview-anomaly__label {
  color: var(--wk-ink);
  font-size: var(--app-text-md);
}

@media (max-width: 900px) {
  .overview-insight-grid {
    grid-template-columns: 1fr;
  }
}
</style>
