<template>
  <div class="admin-agent-gov">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navAgents') }}</h1>
        <p>{{ $t('admin.agentGovSubtitle') }}</p>
      </div>
    </header>

    <section class="admin-stat-grid agent-kpi-grid">
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon"><t-icon name="app" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.agentGovEnterprise') }}</div>
          <div class="admin-stat-card__value">{{ summary.enterprise_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="user" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.agentGovPersonal') }}</div>
          <div class="admin-stat-card__value">{{ summary.personal_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="link" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.agentGovSkills') }}</div>
          <div class="admin-stat-card__value">{{ summary.skill_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-gold"><t-icon name="chat" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.agentGovSessions30d') }}</div>
          <div class="admin-stat-card__value">{{ summary.session_count_30d }}</div>
        </div>
      </div>
    </section>

    <section class="admin-card">
      <t-tabs v-model="activeTab" @change="onTabChange">
        <t-tab-panel value="enterprise" :label="$t('admin.agentGovTabEnterprise')" />
        <t-tab-panel value="personal" :label="$t('admin.agentGovTabPersonal')" />
        <t-tab-panel value="skill" :label="$t('admin.skillTab')" />
      </t-tabs>

      <template v-if="activeTab !== 'skill'">
        <div class="admin-filter-bar">
          <t-select
            v-model="departmentId"
            :placeholder="$t('admin.kbGovAllDepartments')"
            clearable
            filterable
            style="width: 220px"
            @change="reload"
          >
            <t-option v-for="d in deptOrgs" :key="d.department_id" :value="d.department_id" :label="d.name" />
          </t-select>
          <t-select
            v-model="tenantId"
            :placeholder="$t('admin.allTenants')"
            clearable
            filterable
            style="width: 200px"
            @change="reload"
          >
            <t-option v-for="t in tenants" :key="t.id" :value="t.id" :label="t.name" />
          </t-select>
          <t-input
            v-model="keyword"
            :placeholder="$t('admin.keyword')"
            clearable
            style="width: 220px"
            @enter="reload"
            @clear="reload"
          >
            <template #prefix-icon><t-icon name="search" /></template>
          </t-input>
          <t-button theme="primary" :loading="loading" @click="reload">
            <template #icon><t-icon name="refresh" /></template>
            {{ $t('admin.refresh') }}
          </t-button>
        </div>

        <t-table
          class="admin-table"
          :data="rows"
          :columns="columns"
          :loading="loading"
          row-key="rowKey"
          hover
          :empty="$t('admin.empty')"
          size="medium"
        >
          <template #source="{ row }">
            <t-tag :theme="row.source === 'custom' ? 'default' : 'primary'" variant="light" size="small">
              {{ sourceLabel(row.source) }}
            </t-tag>
          </template>
          <template #departments="{ row }">
            <div v-if="row.departments.length" class="agent-dept-tags">
              <t-tag v-for="d in row.departments.slice(0, 3)" :key="d.share_id" theme="primary" variant="light-outline" size="small">
                {{ d.name }}
              </t-tag>
              <t-tooltip v-if="row.departments.length > 3" :content="restDeptNames(row)">
                <t-tag theme="default" variant="light" size="small">{{ $t('admin.kbGovMoreDepts', { n: row.departments.length - 3 }) }}</t-tag>
              </t-tooltip>
            </div>
            <span v-else class="admin-muted">-</span>
          </template>
          <template #model_name="{ row }">{{ row.model_name || row.model_id || '-' }}</template>
          <template #usage="{ row }">{{ row.usage_30d.session_count }}</template>
          <template #updated_at="{ row }">{{ formatAdminTime(row.updated_at) }}</template>
          <template #actions="{ row }">
            <div class="agent-actions">
              <t-button size="small" variant="text" theme="primary" @click="openDetail(row)">
                {{ $t('admin.detail') }}
              </t-button>
              <template v-if="canGovern && activeTab === 'enterprise' && !row.is_builtin">
                <t-button size="small" variant="text" theme="primary" @click="openGrant(row)">
                  {{ $t('admin.kbGovGrant') }}
                </t-button>
                <t-button size="small" variant="text" theme="default" @click="openRepair(row)">
                  {{ $t('admin.agentGovRepair') }}
                </t-button>
                <t-button size="small" variant="text" theme="default" @click="enterMaintain(row)">
                  {{ $t('admin.kbGovMaintain') }}
                </t-button>
              </template>
            </div>
          </template>
        </t-table>

        <div class="admin-pagination">
          <t-pagination
            v-model="page"
            v-model:page-size="pageSize"
            :total="total"
            :page-size-options="[20, 50, 100]"
            @change="load"
          />
        </div>
      </template>

      <template v-else>
        <div class="admin-filter-bar">
          <t-select
            v-model="tenantId"
            :placeholder="$t('admin.allTenants')"
            clearable
            filterable
            style="width: 200px"
            @change="reload"
          >
            <t-option v-for="t in tenants" :key="t.id" :value="t.id" :label="t.name" />
          </t-select>
          <t-input
            v-model="keyword"
            :placeholder="$t('admin.keyword')"
            clearable
            style="width: 220px"
            @enter="reload"
            @clear="reload"
          >
            <template #prefix-icon><t-icon name="search" /></template>
          </t-input>
          <t-button theme="primary" :loading="loading" @click="reload">
            <template #icon><t-icon name="refresh" /></template>
            {{ $t('admin.refresh') }}
          </t-button>
        </div>
        <t-table
          class="admin-table"
          :data="skillRows"
          :columns="skillColumns"
          :loading="loading"
          row-key="id"
          hover
          :empty="$t('admin.empty')"
          size="medium"
        >
          <template #enabled="{ row }">
            <t-tag :theme="row.enabled ? 'success' : 'default'" variant="light">
              {{ row.enabled ? $t('admin.enabled') : $t('admin.disabled') }}
            </t-tag>
          </template>
          <template #updated_at="{ row }">{{ formatAdminTime(row.updated_at) }}</template>
        </t-table>
        <div class="admin-pagination">
          <t-pagination
            v-model="page"
            v-model:page-size="pageSize"
            :total="total"
            :page-size-options="[20, 50, 100]"
            @change="load"
          />
        </div>
      </template>
    </section>

    <t-drawer
      v-model:visible="detailVisible"
      :header="$t('admin.agentGovDetailTitle')"
      size="560px"
      :footer="false"
    >
      <div v-if="detailLoading" class="admin-empty"><t-loading size="small" :text="$t('common.loading')" /></div>
      <template v-else-if="detail">
        <section class="agent-drawer-section">
          <h3>{{ $t('admin.kbGovBasic') }}</h3>
          <div class="admin-detail">
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.name') }}</span>
              <span class="admin-detail-value">{{ detail.item.name }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.agentGovSource') }}</span>
              <span class="admin-detail-value">{{ sourceLabel(detail.item.source) }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.tenant') }}</span>
              <span class="admin-detail-value">{{ detail.item.tenant_name }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.creator') }}</span>
              <span class="admin-detail-value">{{ detail.item.creator_name || '-' }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.agentGovModel') }}</span>
              <span class="admin-detail-value">{{ detail.item.model_name || detail.item.model_id || '-' }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.updatedAt') }}</span>
              <span class="admin-detail-value">{{ formatAdminTime(detail.item.updated_at) }}</span>
            </div>
          </div>
        </section>

        <section class="agent-drawer-section">
          <h3>{{ $t('admin.agentGovPrompt') }}</h3>
          <pre v-if="detail.system_prompt" class="agent-prompt">{{ detail.system_prompt }}</pre>
          <div v-else class="admin-muted">{{ $t('admin.agentGovNoPrompt') }}</div>
        </section>

        <section class="agent-drawer-section">
          <h3>{{ $t('admin.agentGovKbScope') }}</h3>
          <div v-if="detail.bindings.knowledge_bases.length" class="agent-share-list">
            <div v-for="kb in detail.bindings.knowledge_bases" :key="kb.id" class="agent-share-row">
              <span class="agent-share-row__name">{{ kb.name || kb.id }}</span>
              <t-tag :theme="kb.status === 'ok' ? 'success' : 'danger'" variant="light" size="small">
                {{ kb.status === 'ok' ? $t('admin.agentGovBindingOk') : $t('admin.agentGovBindingMissing') }}
              </t-tag>
            </div>
          </div>
          <div v-else class="admin-muted">{{ $t('admin.agentGovNoKb') }}</div>
        </section>

        <section class="agent-drawer-section">
          <h3>{{ $t('admin.agentGovSkillScope') }}</h3>
          <div v-if="detail.bindings.skills.length" class="agent-share-list">
            <div v-for="sk in detail.bindings.skills" :key="sk.name" class="agent-share-row">
              <span class="agent-share-row__name">{{ sk.name }}</span>
              <t-tag v-if="sk.missing" theme="danger" variant="light" size="small">{{ $t('admin.agentGovBindingMissing') }}</t-tag>
              <t-tag v-else theme="success" variant="light" size="small">{{ sk.version || '-' }}</t-tag>
            </div>
          </div>
          <div v-else class="admin-muted">{{ $t('admin.agentGovNoSkill') }}</div>
        </section>

        <section class="agent-drawer-section">
          <h3>{{ $t('admin.kbGovDepartments') }}</h3>
          <div v-if="detail.item.departments.length" class="agent-share-list">
            <div v-for="d in detail.item.departments" :key="d.share_id" class="agent-share-row">
              <span class="agent-share-row__name">{{ d.name }}</span>
              <t-tag theme="primary" variant="light" size="small">{{ $t('admin.kbGovPermissionViewer') }}</t-tag>
              <t-button
                v-if="canGovern && detail.item.category === 'enterprise'"
                size="small"
                variant="text"
                theme="danger"
                @click="openRevoke(d)"
              >
                {{ $t('admin.kbGovRevoke') }}
              </t-button>
            </div>
          </div>
          <div v-else class="admin-muted">{{ $t('admin.kbGovNoDept') }}</div>
        </section>

        <section class="agent-drawer-section">
          <h3>{{ $t('admin.kbGovUsageTrend') }}</h3>
          <template v-if="detail.usage_trend.length">
            <svg class="agent-trend" viewBox="0 0 300 120" preserveAspectRatio="none" role="img">
              <rect
                v-for="(bar, i) in trendBars"
                :key="'b' + i"
                :x="bar.x"
                :y="bar.y"
                width="6"
                :height="bar.h"
                class="agent-trend__bar"
              >
                <title>{{ bar.date }} · {{ $t('admin.kbGovTrendSessions') }} {{ bar.value }}</title>
              </rect>
            </svg>
            <div class="agent-trend-legend">
              <span class="agent-trend-legend__item"><i class="agent-trend-legend__swatch" />{{ $t('admin.kbGovTrendSessions') }}</span>
            </div>
          </template>
          <div v-else class="admin-muted">{{ $t('admin.kbGovNoUsage') }}</div>
        </section>
      </template>
    </t-drawer>

    <t-dialog
      v-model:visible="grantDialog.visible"
      :header="$t('admin.agentGovGrantTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      width="520px"
      @confirm="submitGrant"
    >
      <div class="agent-grant-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.kbGovGrantDept') }}</span>
          <t-select v-model="grantDialog.organizationId" :placeholder="$t('admin.kbGovGrantDeptPlaceholder')" filterable>
            <t-option v-for="d in deptOrgs" :key="d.organization_id" :value="d.organization_id" :label="d.name" />
          </t-select>
        </div>
        <p class="agent-grant-form__impact">{{ $t('admin.agentGovGrantReadonly') }}</p>
        <p v-if="grantTargetDept" class="agent-grant-form__impact">
          {{ $t('admin.kbGovGrantImpact', { count: grantTargetDept.member_count }) }}
        </p>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.reasonPlaceholder') }}</span>
          <t-textarea v-model="grantDialog.reason" :maxlength="200" />
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="repairDialog.visible"
      :header="$t('admin.agentGovRepairTitle')"
      :confirm-btn="{ content: $t('admin.agentGovRepairApply'), loading: submitting, disabled: !repairHasChanges }"
      :cancel-btn="$t('admin.cancel')"
      width="520px"
      @confirm="submitRepair"
    >
      <div v-if="repairLoading" class="admin-empty"><t-loading size="small" :text="$t('common.loading')" /></div>
      <template v-else>
        <p class="agent-grant-form__impact">{{ $t('admin.agentGovRepairPreview', { kb: repairDialog.removedKbIds.length, skill: repairDialog.removedSkills.length }) }}</p>
        <div v-if="repairHasChanges" class="admin-field">
          <span class="admin-field__label">{{ $t('admin.reasonPlaceholder') }}</span>
          <t-textarea v-model="repairDialog.reason" :maxlength="200" />
        </div>
      </template>
    </t-dialog>

    <t-dialog
      v-model:visible="revokeDialog.visible"
      :header="$t('admin.kbGovRevokeTitle')"
      :confirm-btn="{ content: $t('admin.kbGovRevoke'), loading: submitting, theme: 'danger' }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitRevoke"
    >
      <p class="agent-grant-form__impact">{{ $t('admin.kbGovRevokeConfirm', { name: revokeDialog.name }) }}</p>
      <t-textarea v-model="revokeDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { listAllTenants } from '@/api/tenant'
import {
  listAdminAgentGovernance,
  getAdminAgentDetail,
  grantAdminAgentDeptShare,
  revokeAdminAgentShare,
  repairAdminAgentBindings,
  listAdminSkills,
  listAdminDeptOrgs,
  type AdminAgentGovernanceItem,
  type AdminAgentGovernanceSummary,
  type AdminAgentDetail,
  type AdminDeptGrantTag,
  type AdminDeptOrg,
  type AdminSkillItem,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'
import { useAuthStore } from '@/stores/auth'
import { formatAdminTime } from '@/utils/adminFormat'
import {
  navigateAfterTenantSwitch,
  persistLastActiveTenantPreference,
  stashTenantSwitchToast,
} from '@/utils/tenantSwitch'

const { t } = useI18n()
const access = useAdminAccessStore()
const authStore = useAuthStore()
const canGovern = computed(() => access.isSystemAdmin)

const activeTab = ref<'enterprise' | 'personal' | 'skill'>('enterprise')
const loading = ref(false)
const submitting = ref(false)
const rows = ref<(AdminAgentGovernanceItem & { rowKey: string })[]>([])
const skillRows = ref<AdminSkillItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const summary = ref<AdminAgentGovernanceSummary>({ enterprise_count: 0, personal_count: 0, skill_count: 0, session_count_30d: 0 })
const departmentId = ref<string | undefined>(undefined)
const tenantId = ref<number | undefined>(undefined)
const keyword = ref('')
const tenants = ref<{ id: number; name: string }[]>([])
const deptOrgs = ref<AdminDeptOrg[]>([])

const detailVisible = ref(false)
const detailLoading = ref(false)
const detail = ref<AdminAgentDetail | null>(null)

const grantDialog = reactive({ visible: false, agentId: '', tenantId: 0, organizationId: '', reason: '' })
const repairDialog = reactive({ visible: false, agentId: '', tenantId: 0, removedKbIds: [] as string[], removedSkills: [] as string[], reason: '' })
const repairLoading = ref(false)
const revokeDialog = reactive({ visible: false, shareId: '', name: '', reason: '' })

const columns = computed(() => [
  { colKey: 'name', title: t('admin.name'), ellipsis: true, align: 'center' as const },
  { colKey: 'source', title: t('admin.agentGovSource'), width: 100, align: 'center' as const },
  { colKey: 'tenant_name', title: t('admin.tenant'), width: 150, ellipsis: true, align: 'center' as const },
  { colKey: 'creator_name', title: t('admin.creator'), width: 120, align: 'center' as const },
  { colKey: 'departments', title: t('admin.kbGovDepartments'), width: 190, align: 'center' as const },
  { colKey: 'model_name', title: t('admin.agentGovModel'), width: 140, ellipsis: true, align: 'center' as const },
  { colKey: 'kb_count', title: t('admin.agentGovKbCount'), width: 100, align: 'center' as const },
  { colKey: 'skill_count', title: t('admin.agentGovSkillCount'), width: 90, align: 'center' as const },
  { colKey: 'usage', title: t('admin.agentGovSessions'), width: 110, align: 'center' as const },
  { colKey: 'updated_at', title: t('admin.updatedAt'), width: 170, align: 'center' as const },
  { colKey: 'actions', title: t('admin.actions'), width: 250, align: 'center' as const, fixed: 'right' as const },
])

const skillColumns = computed(() => [
  { colKey: 'name', title: t('admin.name'), ellipsis: true, align: 'center' as const },
  { colKey: 'tenant_name', title: t('admin.tenant'), width: 160, ellipsis: true, align: 'center' as const },
  { colKey: 'version', title: t('admin.version'), width: 100, align: 'center' as const },
  { colKey: 'status', title: t('admin.status'), width: 110, align: 'center' as const },
  { colKey: 'enabled', title: t('admin.enabledLabel'), width: 100, align: 'center' as const },
  { colKey: 'updated_at', title: t('admin.updatedAt'), width: 180, align: 'center' as const },
])

const grantTargetDept = computed(() => deptOrgs.value.find((d) => d.organization_id === grantDialog.organizationId))
const repairHasChanges = computed(() => repairDialog.removedKbIds.length + repairDialog.removedSkills.length > 0)

const trendBars = computed(() => {
  const points = detail.value?.usage_trend ?? []
  if (!points.length) return []
  const max = Math.max(...points.map((p) => p.session_count), 1)
  const slot = 300 / points.length
  return points.map((p, i) => {
    const h = Math.max(2, Math.round((p.session_count / max) * 100))
    return { x: i * slot + (slot - 6) / 2, y: 110 - h, h, value: p.session_count, date: p.date.slice(0, 10) }
  })
})

function sourceLabel(source: string) {
  if (source === 'builtin') return t('admin.agentGovSourceBuiltin')
  if (source === 'customized') return t('admin.agentGovSourceCustomized')
  return t('admin.agentGovSourceCustom')
}

function restDeptNames(row: AdminAgentGovernanceItem) {
  return row.departments.slice(3).map((d) => d.name).join('、')
}

async function load() {
  loading.value = true
  try {
    if (activeTab.value === 'skill') {
      const pageData = await listAdminSkills({
        tenant_id: tenantId.value || undefined,
        keyword: keyword.value || undefined,
        page: page.value,
        page_size: pageSize.value,
      })
      skillRows.value = pageData.items ?? []
      total.value = pageData.total ?? 0
    } else {
      const pageData = await listAdminAgentGovernance({
        tenant_id: tenantId.value || undefined,
        keyword: keyword.value || undefined,
        category: activeTab.value,
        department_id: departmentId.value || undefined,
        page: page.value,
        page_size: pageSize.value,
      })
      rows.value = (pageData.items ?? []).map((it) => ({ ...it, rowKey: `${it.tenant_id}:${it.id}` }))
      total.value = pageData.total ?? 0
      if (pageData.summary) summary.value = pageData.summary
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function reload() {
  page.value = 1
  load()
}

function onTabChange() {
  page.value = 1
  keyword.value = ''
  departmentId.value = undefined
  load()
}

async function openDetail(row: AdminAgentGovernanceItem) {
  detailVisible.value = true
  detailLoading.value = true
  detail.value = null
  try {
    detail.value = await getAdminAgentDetail(row.id, row.tenant_id)
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
    detailVisible.value = false
  } finally {
    detailLoading.value = false
  }
}

function openGrant(row: AdminAgentGovernanceItem) {
  grantDialog.agentId = row.id
  grantDialog.tenantId = row.tenant_id
  grantDialog.organizationId = ''
  grantDialog.reason = ''
  grantDialog.visible = true
}

async function submitGrant() {
  if (!grantDialog.organizationId) {
    MessagePlugin.warning(t('admin.kbGovGrantDeptPlaceholder'))
    return
  }
  if (!grantDialog.reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return
  }
  submitting.value = true
  try {
    await grantAdminAgentDeptShare(grantDialog.agentId, grantDialog.tenantId, grantDialog.organizationId, grantDialog.reason.trim())
    MessagePlugin.success(t('admin.kbGovGrantSuccess'))
    grantDialog.visible = false
    load()
    if (detail.value?.item.id === grantDialog.agentId && detail.value?.item.tenant_id === grantDialog.tenantId) {
      openDetail(detail.value.item)
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function openRepair(row: AdminAgentGovernanceItem) {
  repairDialog.agentId = row.id
  repairDialog.tenantId = row.tenant_id
  repairDialog.removedKbIds = []
  repairDialog.removedSkills = []
  repairDialog.reason = ''
  repairDialog.visible = true
  repairLoading.value = true
  try {
    const preview = await repairAdminAgentBindings(row.id, row.tenant_id, true)
    repairDialog.removedKbIds = preview.removed_kb_ids ?? []
    repairDialog.removedSkills = preview.removed_skill_names ?? []
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
    repairDialog.visible = false
  } finally {
    repairLoading.value = false
  }
}

async function submitRepair() {
  if (!repairHasChanges.value) return
  if (!repairDialog.reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return
  }
  submitting.value = true
  try {
    await repairAdminAgentBindings(repairDialog.agentId, repairDialog.tenantId, false, repairDialog.reason.trim())
    MessagePlugin.success(t('admin.agentGovRepairSuccess'))
    repairDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

function openRevoke(d: AdminDeptGrantTag) {
  revokeDialog.shareId = d.share_id
  revokeDialog.name = d.name
  revokeDialog.reason = ''
  revokeDialog.visible = true
}

async function submitRevoke() {
  if (!revokeDialog.reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return
  }
  submitting.value = true
  try {
    await revokeAdminAgentShare(revokeDialog.shareId, revokeDialog.reason.trim())
    MessagePlugin.success(t('admin.kbGovRevokeSuccess'))
    revokeDialog.visible = false
    load()
    if (detail.value) openDetail(detail.value.item)
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

function enterMaintain(row: AdminAgentGovernanceItem) {
  const membership = (authStore.memberships ?? []).find((m) => Number(m.tenant_id) === row.tenant_id)
  if (!membership) {
    MessagePlugin.warning(t('admin.kbGovMaintainDenied'))
    return
  }
  authStore.setSelectedTenant(row.tenant_id, row.tenant_name)
  stashTenantSwitchToast({ name: row.tenant_name, roleEnum: membership.role })
  const persist = persistLastActiveTenantPreference(row.tenant_id)
  Promise.race([persist, new Promise((r) => setTimeout(r, 500))]).finally(() => navigateAfterTenantSwitch())
}

onMounted(async () => {
  const [tenantRes, deptRes] = await Promise.all([
    listAllTenants().catch(() => null),
    listAdminDeptOrgs().catch(() => [] as AdminDeptOrg[]),
  ])
  if (tenantRes?.success && tenantRes.data?.items) {
    tenants.value = tenantRes.data.items.map((i) => ({ id: Number(i.id), name: i.name }))
  }
  deptOrgs.value = deptRes ?? []
  load()
})
</script>

<style scoped>
.agent-kpi-grid {
  margin-bottom: var(--app-space-4);
}

.agent-dept-tags {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--app-space-1);
}

.agent-actions {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
}

.agent-drawer-section {
  margin-bottom: var(--app-space-5);
}

.agent-drawer-section h3 {
  margin: 0 0 var(--app-space-3);
  font-size: var(--app-text-md);
  font-weight: 600;
  color: var(--wk-ink);
}

.agent-prompt {
  margin: 0;
  padding: var(--app-space-3);
  max-height: 200px;
  overflow: auto;
  background: var(--wk-surface-sunken);
  border-radius: var(--app-radius-md);
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.agent-share-list {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
}

.agent-share-row {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
  padding: var(--app-space-2) var(--app-space-3);
  background: var(--wk-surface-sunken);
  border-radius: var(--app-radius-md);
}

.agent-share-row__name {
  flex: 1;
  color: var(--wk-ink);
  font-size: var(--app-text-md);
}

.agent-trend {
  width: 100%;
  height: 120px;
  display: block;
}

.agent-trend__bar {
  fill: var(--wk-primary);
  fill-opacity: 0.25;
}

.agent-trend-legend {
  display: flex;
  gap: var(--app-space-4);
  margin-top: var(--app-space-2);
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
}

.agent-trend-legend__item {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
}

.agent-trend-legend__swatch {
  width: 10px;
  height: 10px;
  border-radius: 2px;
  display: inline-block;
  background: var(--wk-primary-soft);
  border: 1px solid var(--wk-primary);
}

.agent-grant-form {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.agent-grant-form__impact {
  margin: 0;
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  line-height: 1.6;
}
</style>
