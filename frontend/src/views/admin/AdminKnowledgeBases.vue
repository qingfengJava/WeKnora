<template>
  <div class="admin-kb-gov">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navKnowledgeBases') }}</h1>
        <p>{{ $t('admin.kbGovSubtitle') }}</p>
      </div>
    </header>

    <section class="admin-stat-grid kb-kpi-grid">
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon"><t-icon name="building" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.kbGovEnterprise') }}</div>
          <div class="admin-stat-card__value">{{ summary.enterprise_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="user" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.kbGovPersonal') }}</div>
          <div class="admin-stat-card__value">{{ summary.personal_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="file" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.kbGovDocs') }}</div>
          <div class="admin-stat-card__value">{{ summary.knowledge_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-gold"><t-icon name="chart-bar" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.kbGovRefs30d') }}</div>
          <div class="admin-stat-card__value">{{ summary.reference_count_30d }}</div>
        </div>
      </div>
    </section>

    <div class="admin-filter-bar">
      <t-select
        v-model="category"
        :placeholder="$t('admin.kbGovAllCategories')"
        clearable
        style="width: 160px"
        @change="reload"
      >
        <t-option value="enterprise" :label="$t('admin.kbGovCategoryEnterprise')" />
        <t-option value="personal" :label="$t('admin.kbGovCategoryPersonal')" />
        <t-option value="shared" :label="$t('admin.kbGovCategoryShared')" />
      </t-select>
      <t-select
        v-model="departmentId"
        :placeholder="$t('admin.kbGovAllDepartments')"
        clearable
        filterable
        style="width: 200px"
        @change="reload"
      >
        <t-option v-for="d in deptOrgs" :key="d.department_id" :value="d.department_id" :label="d.name" />
      </t-select>
      <t-select
        v-model="tenantId"
        :placeholder="$t('admin.allTenants')"
        clearable
        filterable
        style="width: 180px"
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

    <div v-if="loading && !rows.length" class="admin-card-grid">
      <div v-for="n in 6" :key="'kb-sk-' + n" class="admin-entity-card is-skeleton">
        <div class="admin-entity-card__skeleton-head">
          <t-skeleton
            animation="gradient"
            :row-col="[[{ width: '36px', height: '36px', type: 'rect' }, { width: '56%', height: '18px' }]]"
          />
        </div>
        <t-skeleton
          animation="gradient"
          :row-col="[{ width: '100%', height: '14px' }, { width: '74%', height: '14px' }]"
        />
      </div>
    </div>

    <div v-else-if="!rows.length" class="admin-empty-state">
      <span class="admin-empty-state__icon"><t-icon name="book" size="24px" /></span>
      <p class="admin-empty-state__title">{{ $t('admin.empty') }}</p>
      <p class="admin-empty-state__desc">{{ $t('admin.kbGovSubtitle') }}</p>
      <div v-if="keyword || category || departmentId || tenantId" class="admin-empty-state__actions">
        <t-button variant="outline" @click="resetFilters">{{ $t('admin.resetFilters') }}</t-button>
      </div>
    </div>

    <div v-else class="admin-card-grid">
      <article
        v-for="row in rows"
        :key="row.id"
        class="admin-entity-card admin-entity-card--clickable"
        tabindex="0"
        role="button"
        @click="openDetail(row)"
        @keydown.enter.prevent="openDetail(row)"
      >
        <div class="admin-entity-card__head">
          <span
            class="admin-entity-card__avatar"
            :class="row.type === 'faq' ? 'is-gold' : row.type === 'wiki' ? 'is-neutral' : ''"
            aria-hidden="true"
          >
            <t-icon :name="row.type === 'faq' ? 'chat-bubble-help' : row.type === 'wiki' ? 'book' : 'folder'" size="18px" />
          </span>
          <div class="admin-entity-card__heading">
            <div class="admin-entity-card__title-row">
              <h3 class="admin-entity-card__title" :title="row.name">{{ row.name }}</h3>
              <t-tag :theme="categoryTheme(row.category)" variant="light" size="small">
                {{ categoryLabel(row.category) }}
              </t-tag>
            </div>
            <div class="admin-entity-card__meta">
              <span>{{ row.tenant_name || '-' }}</span>
              <span class="admin-entity-card__meta-sep">·</span>
              <span>{{ row.creator_name || '-' }}</span>
            </div>
          </div>
          <t-popup trigger="click" placement="bottom-right" destroy-on-close @click.stop>
            <button type="button" class="admin-entity-card__menu" :aria-label="$t('admin.moreActions')" @click.stop>
              <t-icon name="ellipsis" size="16px" />
            </button>
            <template #content>
              <div class="admin-menu-list" @click.stop>
                <button type="button" class="admin-menu-item" @click.stop="openDetail(row)">
                  <t-icon name="browse" size="14px" />
                  {{ $t('admin.detail') }}
                </button>
                <button
                  v-if="canGovern && row.category === 'enterprise'"
                  type="button"
                  class="admin-menu-item"
                  @click.stop="openGrant(row)"
                >
                  <t-icon name="usergroup-add" size="14px" />
                  {{ $t('admin.kbGovGrant') }}
                </button>
                <button
                  v-if="canGovern && row.category === 'enterprise'"
                  type="button"
                  class="admin-menu-item"
                  @click.stop="enterMaintain(row)"
                >
                  <t-icon name="setting" size="14px" />
                  {{ $t('admin.kbGovMaintain') }}
                </button>
              </div>
            </template>
          </t-popup>
        </div>

        <p class="admin-entity-card__desc" :class="{ 'is-empty': !row.description }">
          {{ row.description || $t('admin.noDescription') }}
        </p>

        <div v-if="row.departments.length" class="admin-entity-card__section">
          <t-tag
            v-for="d in row.departments.slice(0, 2)"
            :key="d.share_id"
            theme="primary"
            variant="light"
            size="small"
          >
            {{ d.name }}
          </t-tag>
          <t-tooltip v-if="row.departments.length > 2" :content="restDeptNames(row)">
            <t-tag theme="default" variant="light" size="small">
              {{ $t('admin.kbGovMoreDepts', { n: row.departments.length - 2 }) }}
            </t-tag>
          </t-tooltip>
        </div>

        <div class="admin-entity-card__footer">
          <div class="admin-entity-card__stats">
            <span class="admin-entity-card__stat">
              <t-icon name="file" size="14px" />
              {{ $t('admin.docs') }} <strong>{{ row.knowledge_count }}</strong>
            </span>
            <span class="admin-entity-card__stat">
              <t-icon name="app" size="14px" />
              {{ $t('admin.kbGovAgentCount') }} <strong>{{ row.agent_count }}</strong>
            </span>
            <span class="admin-entity-card__stat">
              <t-icon name="chart-bar" size="14px" />
              {{ $t('admin.kbGovRefs30d') }} <strong>{{ row.usage_30d.reference_count }}</strong>
            </span>
          </div>
        </div>
      </article>
    </div>

    <div v-if="total > pageSize" class="admin-pagination">
      <t-pagination
        v-model="page"
        v-model:page-size="pageSize"
        :total="total"
        :page-size-options="[12, 24, 48]"
        @change="load"
      />
    </div>

    <t-drawer
      v-model:visible="detailVisible"
      :header="$t('admin.kbGovDetailTitle')"
      size="560px"
      :footer="false"
    >
      <div v-if="detailLoading" class="admin-empty"><t-loading size="small" :text="$t('common.loading')" /></div>
      <template v-else-if="detail">
        <section class="kb-drawer-section">
          <h3>{{ $t('admin.kbGovBasic') }}</h3>
          <div class="admin-detail">
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.name') }}</span>
              <span class="admin-detail-value">{{ detail.item.name }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.type') }}</span>
              <span class="admin-detail-value">{{ kbTypeLabel(detail.item.type) }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.kbGovCategoryLabel') }}</span>
              <span class="admin-detail-value">{{ categoryLabel(detail.item.category) }}</span>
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
              <span class="admin-detail-key">{{ $t('admin.docs') }}</span>
              <span class="admin-detail-value">{{ detail.item.knowledge_count }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.updatedAt') }}</span>
              <span class="admin-detail-value">{{ formatAdminTime(detail.item.updated_at) }}</span>
            </div>
          </div>
        </section>

        <section class="kb-drawer-section">
          <h3>{{ $t('admin.kbGovDepartments') }}</h3>
          <div v-if="detail.item.departments.length" class="kb-share-list">
            <div v-for="d in detail.item.departments" :key="d.share_id" class="kb-share-row">
              <span class="kb-share-row__name">{{ d.name }}</span>
              <t-tag theme="primary" variant="light" size="small">
                {{ d.permission === 'editor' ? $t('admin.kbGovPermissionEditor') : $t('admin.kbGovPermissionViewer') }}
              </t-tag>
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

        <section class="kb-drawer-section">
          <h3>{{ $t('admin.kbGovBindingAgents') }}</h3>
          <div v-if="detail.bindings.referencing_agents.length" class="kb-share-list">
            <div v-for="a in detail.bindings.referencing_agents" :key="a.agent_id" class="kb-share-row">
              <span class="kb-share-row__name">{{ a.agent_name }}</span>
              <t-tag :theme="a.binding === 'explicit' ? 'primary' : 'default'" variant="light" size="small">
                {{ a.binding === 'explicit' ? $t('admin.kbGovBindingExplicit') : $t('admin.kbGovBindingImplicit') }}
              </t-tag>
            </div>
          </div>
          <div v-else class="admin-muted">{{ $t('admin.kbGovNoAgent') }}</div>
        </section>

        <section class="kb-drawer-section">
          <h3>{{ $t('admin.kbGovUsageTrend') }}</h3>
          <template v-if="detail.usage_trend.length">
            <svg class="kb-trend" viewBox="0 0 300 120" preserveAspectRatio="none" role="img">
              <rect
                v-for="(bar, i) in trendBars"
                :key="'b' + i"
                :x="bar.x"
                :y="bar.y"
                width="6"
                :height="bar.h"
                class="kb-trend__bar"
              >
                <title>{{ bar.date }} · {{ $t('admin.kbGovTrendRefs') }} {{ bar.value }}</title>
              </rect>
              <polyline :points="trendLine" class="kb-trend__line" fill="none" />
            </svg>
            <div class="kb-trend-legend">
              <span class="kb-trend-legend__item"><i class="kb-trend-legend__swatch kb-trend-legend__swatch--bar" />{{ $t('admin.kbGovTrendRefs') }}</span>
              <span class="kb-trend-legend__item"><i class="kb-trend-legend__swatch kb-trend-legend__swatch--line" />{{ $t('admin.kbGovTrendSessions') }}</span>
            </div>
          </template>
          <div v-else class="admin-muted">{{ $t('admin.kbGovNoUsage') }}</div>
        </section>
      </template>
    </t-drawer>

    <t-dialog
      v-model:visible="grantDialog.visible"
      :header="$t('admin.kbGovGrantTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      width="520px"
      @confirm="submitGrant"
    >
      <div class="kb-grant-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.kbGovGrantDept') }}</span>
          <t-select v-model="grantDialog.organizationId" :placeholder="$t('admin.kbGovGrantDeptPlaceholder')" filterable>
            <t-option v-for="d in deptOrgs" :key="d.organization_id" :value="d.organization_id" :label="d.name" />
          </t-select>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.kbGovGrantPermission') }}</span>
          <t-radio-group v-model="grantDialog.permission">
            <t-radio value="viewer">{{ $t('admin.kbGovPermissionViewer') }}</t-radio>
            <t-radio value="editor">{{ $t('admin.kbGovPermissionEditor') }}</t-radio>
          </t-radio-group>
        </div>
        <p v-if="grantTargetDept" class="kb-grant-form__impact">
          {{ $t('admin.kbGovGrantImpact', { count: grantTargetDept.member_count }) }}
        </p>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('admin.reasonPlaceholder') }}</span>
          <t-textarea v-model="grantDialog.reason" :maxlength="200" />
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="revokeDialog.visible"
      :header="$t('admin.kbGovRevokeTitle')"
      :confirm-btn="{ content: $t('admin.kbGovRevoke'), loading: submitting, theme: 'danger' }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitRevoke"
    >
      <p class="kb-grant-form__impact">{{ $t('admin.kbGovRevokeConfirm', { name: revokeDialog.name }) }}</p>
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
  listAdminKBGovernance,
  getAdminKBDetail,
  grantAdminKBDeptShare,
  revokeAdminKBShare,
  listAdminDeptOrgs,
  type AdminKBGovernanceItem,
  type AdminKBGovernanceSummary,
  type AdminKBDetail,
  type AdminDeptGrantTag,
  type AdminDeptOrg,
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

const loading = ref(false)
const submitting = ref(false)
const rows = ref<AdminKBGovernanceItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(12)
const summary = ref<AdminKBGovernanceSummary>({
  enterprise_count: 0,
  personal_count: 0,
  shared_count: 0,
  knowledge_count: 0,
  reference_count_30d: 0,
})
const category = ref<'personal' | 'shared' | 'enterprise' | undefined>(undefined)
const departmentId = ref<string | undefined>(undefined)
const tenantId = ref<number | undefined>(undefined)
const keyword = ref('')
const tenants = ref<{ id: number; name: string }[]>([])
const deptOrgs = ref<AdminDeptOrg[]>([])

const detailVisible = ref(false)
const detailLoading = ref(false)
const detail = ref<AdminKBDetail | null>(null)

const grantDialog = reactive({ visible: false, kbId: '', kbName: '', organizationId: '', permission: 'viewer' as 'viewer' | 'editor', reason: '' })
const revokeDialog = reactive({ visible: false, shareId: '', name: '', reason: '' })

function resetFilters() {
  category.value = undefined
  departmentId.value = undefined
  tenantId.value = undefined
  keyword.value = ''
  reload()
}

const grantTargetDept = computed(() => deptOrgs.value.find((d) => d.organization_id === grantDialog.organizationId))

// SVG 趋势：柱=引用次数，折线=会话数（各自归一化，30 天窗口）。
const trendBars = computed(() => {
  const points = detail.value?.usage_trend ?? []
  if (!points.length) return []
  const max = Math.max(...points.map((p) => p.reference_count), 1)
  const slot = 300 / points.length
  return points.map((p, i) => {
    const h = Math.max(2, Math.round((p.reference_count / max) * 100))
    return { x: i * slot + (slot - 6) / 2, y: 110 - h, h, value: p.reference_count, date: p.date.slice(0, 10) }
  })
})

const trendLine = computed(() => {
  const points = detail.value?.usage_trend ?? []
  if (!points.length) return ''
  const max = Math.max(...points.map((p) => p.session_count), 1)
  const slot = 300 / points.length
  return points
    .map((p, i) => `${i * slot + slot / 2},${110 - Math.round((p.session_count / max) * 100)}`)
    .join(' ')
})

function categoryLabel(c: string) {
  if (c === 'enterprise') return t('admin.kbGovCategoryEnterprise')
  if (c === 'shared') return t('admin.kbGovCategoryShared')
  return t('admin.kbGovCategoryPersonal')
}

function categoryTheme(c: string): 'danger' | 'primary' | 'default' {
  if (c === 'enterprise') return 'danger'
  if (c === 'shared') return 'primary'
  return 'default'
}

function kbTypeLabel(type: string) {
  if (type === 'faq') return t('admin.kbGovTypeFAQ')
  if (type === 'wiki') return t('admin.kbGovTypeWiki')
  return t('admin.kbGovTypeDocument')
}

function restDeptNames(row: AdminKBGovernanceItem) {
  return row.departments.slice(3).map((d) => d.name).join('、')
}

async function load() {
  loading.value = true
  try {
    const pageData = await listAdminKBGovernance({
      tenant_id: tenantId.value || undefined,
      keyword: keyword.value || undefined,
      category: category.value,
      department_id: departmentId.value || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    rows.value = pageData.items ?? []
    total.value = pageData.total ?? 0
    if (pageData.summary) summary.value = pageData.summary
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

async function openDetail(row: AdminKBGovernanceItem) {
  detailVisible.value = true
  detailLoading.value = true
  detail.value = null
  try {
    detail.value = await getAdminKBDetail(row.id)
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
    detailVisible.value = false
  } finally {
    detailLoading.value = false
  }
}

function openGrant(row: AdminKBGovernanceItem) {
  grantDialog.kbId = row.id
  grantDialog.kbName = row.name
  grantDialog.organizationId = ''
  grantDialog.permission = 'viewer'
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
    await grantAdminKBDeptShare(grantDialog.kbId, grantDialog.organizationId, grantDialog.permission, grantDialog.reason.trim())
    MessagePlugin.success(t('admin.kbGovGrantSuccess'))
    grantDialog.visible = false
    load()
    if (detail.value?.item.id === grantDialog.kbId) openDetail(detail.value.item)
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
    await revokeAdminKBShare(revokeDialog.shareId, revokeDialog.reason.trim())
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

// 进入维护：切到企业空间并跳工作台 KB 列表。仅当超管已是该空间成员时可用，
// 否则提示先去空间治理指派维护者（X-Tenant-ID 中间件按成员关系校验）。
function enterMaintain(row: AdminKBGovernanceItem) {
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
.kb-kpi-grid {
  margin-bottom: var(--app-space-4);
}

.kb-dept-tags {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--app-space-1);
}

.kb-actions {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
}

.kb-drawer-section {
  margin-bottom: var(--app-space-5);
}

.kb-drawer-section h3 {
  margin: 0 0 var(--app-space-3);
  font-size: var(--app-text-md);
  font-weight: 600;
  color: var(--wk-ink);
}

.kb-share-list {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
}

.kb-share-row {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
  padding: var(--app-space-2) var(--app-space-3);
  background: var(--wk-surface-sunken);
  border-radius: var(--app-radius-md);
}

.kb-share-row__name {
  flex: 1;
  color: var(--wk-ink);
  font-size: var(--app-text-md);
}

.kb-trend {
  width: 100%;
  height: 120px;
  display: block;
}

.kb-trend__bar {
  fill: var(--wk-primary);
  fill-opacity: 0.25;
}

.kb-trend__line {
  stroke: var(--wk-text-muted);
  stroke-width: 1.5;
}

.kb-trend-legend {
  display: flex;
  gap: var(--app-space-4);
  margin-top: var(--app-space-2);
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
}

.kb-trend-legend__item {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-1);
}

.kb-trend-legend__swatch {
  width: 10px;
  height: 10px;
  border-radius: var(--app-radius-xs);
  display: inline-block;
}

.kb-trend-legend__swatch--bar {
  background: var(--wk-primary-soft);
  border: 1px solid var(--wk-primary);
}

.kb-trend-legend__swatch--line {
  background: var(--wk-text-muted);
}

.kb-grant-form {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.kb-grant-form__impact {
  margin: 0;
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  line-height: 1.6;
}
</style>
