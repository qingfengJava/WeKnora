<template>
  <div class="admin-feishu">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navFeishu') }}</h1>
        <p>{{ $t('admin.feishuSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button theme="primary" :loading="saving" @click="save">{{ $t('admin.save') }}</t-button>
        <t-button theme="default" variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('admin.refresh') }}
        </t-button>
      </div>
    </header>

    <t-alert v-if="status && !status.configured" theme="warning" class="feishu-alert">
      {{ $t('admin.feishuNotConfigured') }}
    </t-alert>

    <section class="admin-stat-grid feishu-stats">
      <article v-for="card in statCards" :key="card.label" class="admin-stat-card">
        <span class="admin-stat-card__icon" :class="card.tone">
          <t-icon :name="card.icon" size="20px" />
        </span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ card.label }}</div>
          <div class="admin-stat-card__value">{{ card.value }}</div>
        </div>
      </article>
      <article class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="time" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.feishuLastSync') }}</div>
          <div class="admin-stat-card__value is-time">{{ lastSyncText }}</div>
          <span class="admin-inline-state" :class="status?.running ? 'is-warning' : 'is-success'">
            <span class="admin-status-dot" />
            {{ status?.running ? $t('admin.syncRunning') : $t('admin.syncIdle') }}
          </span>
        </div>
      </article>
    </section>

    <div class="feishu-grid">
      <section class="admin-card">
        <div class="admin-card__head">
          <h2 class="admin-card__title">{{ $t('admin.feishuCredentials') }}</h2>
        </div>
        <div class="admin-field-grid">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('admin.feishuAppId') }}</span>
            <t-input v-model="form.app_id" placeholder="cli_xxxxxxxxxxxx" />
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('admin.feishuAppSecret') }}</span>
            <t-input v-model="form.app_secret" type="password" :placeholder="secretPlaceholder" />
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('admin.feishuRegion') }}</span>
            <t-select v-model="form.region">
              <t-option value="feishu" :label="$t('admin.feishuRegionFeishu')" />
              <t-option value="lark" :label="$t('admin.feishuRegionLark')" />
            </t-select>
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('admin.feishuProviderName') }}</span>
            <t-input v-model="form.provider_display_name" />
          </div>
          <div class="admin-field admin-field--full">
            <span class="admin-field__label">{{ $t('admin.feishuLoginEnabled') }}</span>
            <div class="admin-switch-line">
              <t-switch v-model="form.login_enabled" />
              <span class="admin-field__hint">{{ $t('admin.feishuLoginEnabledHint') }}</span>
            </div>
          </div>
        </div>
      </section>

      <section class="admin-card">
        <div class="admin-card__head">
          <h2 class="admin-card__title">{{ $t('admin.feishuSyncPolicy') }}</h2>
        </div>
        <div class="policy-list">
          <div class="admin-policy-row">
            <span class="admin-field__label">{{ $t('admin.feishuSyncEnabled') }}</span>
            <t-switch v-model="form.sync_enabled" />
          </div>
          <div class="admin-policy-row admin-policy-row--stack">
            <span class="admin-field__label">{{ $t('admin.feishuSyncSchedule') }}</span>
            <t-input v-model="form.sync_schedule" placeholder="0 0 3 * * *" />
            <p class="admin-field__hint">{{ $t('admin.feishuSyncScheduleHint') }}</p>
          </div>
          <div class="admin-policy-row">
            <div class="admin-policy-row__text">
              <span class="admin-field__label">{{ $t('admin.feishuAutoProvision') }}</span>
              <p class="admin-field__hint">{{ $t('admin.feishuAutoProvisionHint') }}</p>
            </div>
            <t-switch v-model="form.auto_provision" />
          </div>
          <div class="admin-policy-row">
            <div class="admin-policy-row__text">
              <span class="admin-field__label">{{ $t('admin.feishuAutoDisable') }}</span>
              <p class="admin-field__hint">{{ $t('admin.feishuAutoDisableHint') }}</p>
            </div>
            <t-switch v-model="form.auto_disable" />
          </div>
        </div>
      </section>
    </div>

    <section class="admin-card feishu-dept-orgs">
      <div class="admin-card__head">
        <h2 class="admin-card__title">{{ $t('admin.deptOrgsTitle') }}</h2>
        <span class="admin-muted">{{ $t('admin.deptOrgsHint') }}</span>
      </div>
      <t-table
        class="admin-table"
        :data="deptOrgs"
        :columns="deptOrgColumns"
        :loading="deptOrgsLoading"
        row-key="organization_id"
        size="small"
        hover
        :empty="$t('admin.empty')"
      />
    </section>

    <section class="admin-card">
      <div class="admin-card__head">
        <h2 class="admin-card__title">{{ $t('admin.syncHistory') }}</h2>
      </div>
      <t-table
        class="admin-table"
        :data="runs"
        :columns="runColumns"
        row-key="id"
        size="small"
        hover
        :empty="$t('admin.empty')"
      >
        <template #runStatus="{ row }">
          <span class="admin-status-pill" :class="runStatusClass(row.status)">
            <span class="admin-dot" />
            {{ runStatusLabel(row.status) }}
          </span>
        </template>
        <template #runTime="{ row }">{{ formatAdminTime(row.started_at) }}</template>
        <template #error_message="{ row }">
          <t-tooltip v-if="row.error_message" :content="row.error_message">
            <span class="admin-error-text">
              <t-icon name="error-circle" />
              {{ row.error_message }}
            </span>
          </t-tooltip>
          <span v-else class="admin-cell-empty">-</span>
        </template>
      </t-table>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  getFeishuConfig,
  getFeishuStatus,
  listFeishuRuns,
  updateFeishuConfig,
  listAdminDeptOrgs,
  type FeishuSyncRun,
  type FeishuSyncStatus,
  type AdminDeptOrg,
} from '@/api/admin'
import { formatAdminTime } from '@/utils/adminFormat'

const { t } = useI18n()

const loading = ref(false)
const saving = ref(false)
const secretConfigured = ref(false)
const status = ref<FeishuSyncStatus | null>(null)
const runs = ref<FeishuSyncRun[]>([])
const deptOrgs = ref<AdminDeptOrg[]>([])
const deptOrgsLoading = ref(false)

const form = reactive({
  app_id: '',
  app_secret: '',
  region: 'feishu' as 'feishu' | 'lark',
  provider_display_name: '飞书',
  login_enabled: false,
  sync_enabled: true,
  sync_schedule: '0 0 3 * * *',
  auto_provision: true,
  auto_disable: true,
})

const secretPlaceholder = computed(() =>
  secretConfigured.value ? t('admin.feishuSecretKeep') : t('admin.feishuSecretInput'),
)

const lastSyncText = computed(() => {
  const startedAt = status.value?.last_run?.started_at
  return startedAt ? formatAdminTime(startedAt) : t('admin.neverSynced')
})

const statCards = computed(() => [
  { icon: 'usergroup', tone: '', label: t('admin.feishuEmployeeCount'), value: status.value?.employee_size ?? 0 },
  { icon: 'building', tone: 'is-neutral', label: t('admin.feishuDepartmentCount'), value: status.value?.department_size ?? 0 },
  { icon: 'user-clear', tone: 'is-warn', label: t('admin.feishuMissingCount'), value: status.value?.missing_size ?? 0 },
])

const runColumns = computed(() => [
  { colKey: 'runTime', title: t('admin.auditTime'), width: 190, align: 'center' as const },
  { colKey: 'runStatus', title: t('admin.status'), width: 120, align: 'center' as const },
  { colKey: 'employee_count', title: t('admin.feishuEmployeeCount'), width: 120, align: 'center' as const },
  { colKey: 'created_count', title: t('admin.syncCreated'), width: 110, align: 'center' as const },
  { colKey: 'updated_count', title: t('admin.syncUpdated'), width: 110, align: 'center' as const },
  { colKey: 'disabled_count', title: t('admin.syncDisabled'), width: 110, align: 'center' as const },
  { colKey: 'error_message', title: t('admin.syncError'), align: 'center' as const },
])

const deptOrgColumns = computed(() => [
  { colKey: 'name', title: t('admin.organization'), align: 'center' as const },
  { colKey: 'department_path', title: t('admin.deptOrgPath'), align: 'center' as const },
  { colKey: 'member_count', title: t('admin.deptOrgMembers'), width: 120, align: 'center' as const },
  { colKey: 'kb_share_count', title: t('admin.deptOrgKbShares'), width: 140, align: 'center' as const },
  { colKey: 'agent_share_count', title: t('admin.deptOrgAgentShares'), width: 150, align: 'center' as const },
])

function runStatusLabel(value: string) {
  if (value === 'succeeded') return t('admin.syncStatusSucceeded')
  if (value === 'failed') return t('admin.syncStatusFailed')
  if (value === 'running') return t('admin.syncRunning')
  return value
}

function runStatusClass(value: string) {
  if (value === 'succeeded') return 'is-success'
  if (value === 'failed') return 'is-danger'
  return 'is-warning'
}

async function load() {
  loading.value = true
  try {
    const [config, statusData, runsData] = await Promise.all([
      getFeishuConfig(),
      getFeishuStatus(),
      listFeishuRuns(10),
    ])
    form.app_id = config.app_id || ''
    form.app_secret = ''
    secretConfigured.value = config.app_secret_configured
    form.region = config.region === 'lark' ? 'lark' : 'feishu'
    form.provider_display_name = config.provider_display_name || '飞书'
    form.login_enabled = !!config.login_enabled
    form.sync_enabled = !!config.sync_enabled
    form.sync_schedule = config.sync_schedule || '0 0 3 * * *'
    form.auto_provision = !!config.auto_provision
    form.auto_disable = !!config.auto_disable
    status.value = statusData
    runs.value = runsData
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function loadDeptOrgs() {
  deptOrgsLoading.value = true
  try {
    deptOrgs.value = await listAdminDeptOrgs()
  } catch {
    // 未配置飞书或无权限时静默：盘点区显示空态即可。
  } finally {
    deptOrgsLoading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    await updateFeishuConfig({
      app_id: form.app_id,
      app_secret: form.app_secret,
      region: form.region,
      provider_display_name: form.provider_display_name,
      login_enabled: form.login_enabled,
      sync_enabled: form.sync_enabled,
      sync_schedule: form.sync_schedule,
      auto_provision: form.auto_provision,
      auto_disable: form.auto_disable,
    })
    MessagePlugin.success(t('admin.saved'))
    form.app_secret = ''
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  load()
  loadDeptOrgs()
})
</script>

<style scoped>
.feishu-alert,
.feishu-stats {
  margin-bottom: var(--app-space-4);
}

/* 两栏设置区：凭据 2 份 + 同步策略 1 份，窄屏折叠为单列 */
.feishu-grid {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
  gap: var(--app-space-4);
  align-items: stretch;
  margin-bottom: var(--app-space-4);
}

.feishu-grid > .admin-card + .admin-card { margin-top: 0; }

.feishu-dept-orgs {
  margin-bottom: var(--app-space-4);
}

@media (max-width: 1024px) {
  .feishu-grid { grid-template-columns: minmax(0, 1fr); }
}

@media (max-width: 767px) {
  .admin-field-grid { grid-template-columns: minmax(0, 1fr); }

  .admin-field--full { grid-column: auto; }

  .admin-policy-row { flex-wrap: wrap; }
}
</style>