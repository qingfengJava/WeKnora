<template>
  <div class="admin-skills">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.menuSkills') }}</h1>
        <p>{{ $t('gov.skillCatalog.pageSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="tab === 'space' && loading" @click="refreshCurrent">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('admin.refresh') }}
        </t-button>
      </div>
    </header>

    <t-tabs v-model="tab" class="skills-tabs" @change="onTabChange">
      <t-tab-panel value="space" :label="$t('gov.skillCatalog.tabSpace')" />
      <t-tab-panel value="platform" :label="$t('gov.skillCatalog.tabPlatform')" />
    </t-tabs>

    <template v-if="tab === 'space'">
    <section class="admin-stat-grid admin-stat-grid--4 skills-kpi-grid">
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon"><t-icon name="folder" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.skillsCatalogCount') }}</div>
          <div class="admin-stat-card__value">{{ summary.catalog_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="check-circle" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.skillsInstalledCount') }}</div>
          <div class="admin-stat-card__value">{{ summary.installed_count }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-gold"><t-icon name="app" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.skillsAgentBound') }}</div>
          <div class="admin-stat-card__value">{{ summary.agent_bound }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-warn"><t-icon name="error-circle" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.skillsMissingCount') }}</div>
          <div class="admin-stat-card__value">{{ summary.missing_count }}</div>
        </div>
      </div>
    </section>

    <div class="skills-toolbar">
      <t-input
        v-model="filters.keyword"
        class="skills-toolbar__search"
        :placeholder="$t('admin.skillsKeyword')"
        clearable
        @enter="reload"
        @clear="reload"
      >
        <template #prefix-icon><t-icon name="search" /></template>
      </t-input>
      <t-select
        v-model="filters.category"
        class="skills-toolbar__select"
        :placeholder="$t('admin.skillsCategory')"
        clearable
        @change="reload"
      >
        <t-option value="enterprise" :label="$t('admin.skillCatEnterprise')" />
        <t-option value="shared" :label="$t('admin.skillCatShared')" />
        <t-option value="personal" :label="$t('admin.skillCatPersonal')" />
      </t-select>
    </div>

    <div v-if="loading && !items.length" class="admin-card-grid">
      <div v-for="n in 6" :key="'sk-' + n" class="admin-entity-card is-skeleton">
        <div class="admin-entity-card__skeleton-head">
          <t-skeleton
            animation="gradient"
            :row-col="[[{ width: '36px', height: '36px', type: 'rect' }, { width: '48%', height: '18px' }]]"
          />
        </div>
        <t-skeleton
          animation="gradient"
          :row-col="[{ width: '100%', height: '14px' }, { width: '72%', height: '14px' }]"
        />
      </div>
    </div>

    <div v-else-if="!items.length" class="admin-empty-state">
      <span class="admin-empty-state__icon"><t-icon name="link" size="24px" /></span>
      <p class="admin-empty-state__title">{{ $t('admin.empty') }}</p>
      <p class="admin-empty-state__desc">{{ $t('admin.skillsSubtitle') }}</p>
      <div v-if="filters.keyword || filters.category" class="admin-empty-state__actions">
        <t-button variant="outline" @click="resetFilters">{{ $t('admin.resetFilters') }}</t-button>
      </div>
    </div>

    <div v-else class="admin-card-grid">
      <article
        v-for="item in items"
        :key="`${item.tenant_id}:${item.skill_name}`"
        class="admin-entity-card admin-entity-card--clickable"
        tabindex="0"
        role="button"
        @click="openDetail(item)"
        @keydown.enter.prevent="openDetail(item)"
      >
        <div class="admin-entity-card__head">
          <span class="admin-entity-card__avatar is-hued" :style="badgeStyle(item.skill_name)" aria-hidden="true">
            {{ skillInitial(item.skill_name) }}
          </span>
          <div class="admin-entity-card__heading">
            <div class="admin-entity-card__title-row">
              <h3 class="admin-entity-card__title" :title="item.skill_name">{{ item.skill_name }}</h3>
              <span v-if="item.version" class="skill-version-pill">{{ item.version }}</span>
              <t-tag v-if="item.missing" theme="danger" variant="light-outline" size="small">
                {{ $t('admin.skillsMissingTag') }}
              </t-tag>
            </div>
            <div class="admin-entity-card__meta">
              <span>{{ item.tenant_name || '-' }}</span>
              <span class="admin-entity-card__meta-sep">·</span>
              <span>{{ categoryLabel(item.category) }}</span>
            </div>
          </div>
          <t-popup
            :visible="openMenuKey === skillRowKey(item)"
            trigger="click"
            placement="bottom-right"
            destroy-on-close
            @visible-change="(visible: boolean) => onRowMenuVisibleChange(skillRowKey(item), visible)"
          >
            <button
              type="button"
              class="admin-entity-card__menu"
              :aria-label="$t('admin.moreActions')"
              @click.stop
            >
              <t-icon name="ellipsis" size="16px" />
            </button>
            <template #content>
              <div class="admin-menu-list">
                <button type="button" class="admin-menu-item" @click="closeRowMenu(); openDetail(item)">
                  <t-icon name="browse" size="14px" />
                  {{ $t('admin.detail') }}
                </button>
                <button
                  v-if="canWrite && item.installed"
                  type="button"
                  class="admin-menu-item"
                  @click="closeRowMenu(); openToggle(item)"
                >
                  <t-icon name="poweroff" size="14px" />
                  {{ item.enabled ? $t('admin.skillsDisable') : $t('admin.skillsEnable') }}
                </button>
                <button
                  v-if="canWrite && !item.missing"
                  type="button"
                  class="admin-menu-item"
                  @click="closeRowMenu(); openShare(item)"
                >
                  <t-icon name="usergroup-add" size="14px" />
                  {{ $t('admin.skillsShare') }}
                </button>
                <button
                  v-if="canWrite && !item.missing"
                  type="button"
                  class="admin-menu-item"
                  @click="closeRowMenu(); openBind(item)"
                >
                  <t-icon name="link" size="14px" />
                  {{ $t('admin.skillsBindAgent') }}
                </button>
              </div>
            </template>
          </t-popup>
        </div>

        <p class="admin-entity-card__desc" :class="{ 'is-empty': !item.description }">
          {{ item.description || $t('admin.noDescription') }}
        </p>

        <div v-if="item.departments.length" class="admin-entity-card__section">
          <t-tag
            v-for="d in item.departments.slice(0, 2)"
            :key="d.share_id"
            theme="primary"
            variant="light"
            size="small"
          >
            {{ d.name }}
          </t-tag>
          <t-tag v-if="item.departments.length > 2" theme="default" variant="light" size="small">
            +{{ item.departments.length - 2 }}
          </t-tag>
        </div>

        <div class="admin-entity-card__footer">
          <div class="admin-entity-card__stats">
            <span class="admin-entity-card__stat">
              <t-icon
                :name="item.installed ? 'check-circle' : 'close-circle'"
                size="14px"
                :class="item.installed ? 'skill-dot is-ok' : 'skill-dot is-off'"
              />
              {{ item.installed ? (item.enabled ? $t('admin.enabled') : $t('admin.disabled')) : $t('admin.skillsNotInstalled') }}
            </span>
            <span class="admin-entity-card__stat">
              <t-icon name="app" size="14px" />
              {{ $t('admin.kbGovAgentCount') }} <strong>{{ item.agent_count }}</strong>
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

    <t-drawer v-model:visible="detailVisible" :header="$t('admin.skillsDetailTitle')" size="520px" :footer="false">
      <template v-if="active">
        <div class="skill-detail__hero">
          <span class="admin-entity-card__avatar is-hued" :style="badgeStyle(active.skill_name)" aria-hidden="true">
            {{ skillInitial(active.skill_name) }}
          </span>
          <div class="skill-detail__hero-text">
            <h3>{{ active.skill_name }}</h3>
            <p>{{ active.description || $t('admin.noDescription') }}</p>
          </div>
        </div>

        <section class="skill-detail__section">
          <h4>{{ $t('admin.kbGovBasic') }}</h4>
          <div class="admin-detail">
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.tenant') }}</span>
              <span class="admin-detail-value">{{ active.tenant_name || '-' }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.version') }}</span>
              <span class="admin-detail-value">{{ active.version || '-' }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.kbGovCategoryLabel') }}</span>
              <span class="admin-detail-value">{{ categoryLabel(active.category) }}</span>
            </div>
            <div class="admin-detail-row">
              <span class="admin-detail-key">{{ $t('admin.status') }}</span>
              <span class="admin-detail-value">
                <t-tag v-if="active.installed" :theme="active.enabled ? 'success' : 'danger'" variant="light-outline" size="small">
                  {{ active.enabled ? $t('admin.enabled') : $t('admin.disabled') }}
                </t-tag>
                <t-tag v-else theme="default" variant="light-outline" size="small">
                  {{ $t('admin.skillsNotInstalled') }}
                </t-tag>
              </span>
            </div>
          </div>
          <p v-if="active.missing" class="skill-detail__warn">
            <t-icon name="error-circle" size="14px" /> {{ $t('admin.skillsMissingWarn') }}
          </p>
        </section>

        <section class="skill-detail__section">
          <h4>{{ $t('admin.skillsAgentRefs') }} ({{ active.agent_refs.length }})</h4>
          <div v-if="active.agent_refs.length" class="skill-detail__list">
            <div v-for="a in active.agent_refs" :key="`${a.tenant_id}:${a.agent_id}`" class="skill-detail__row">
              <span class="skill-detail__row-name">{{ a.agent_name }}</span>
              <t-tag v-if="a.missing" theme="danger" variant="light" size="small">
                {{ $t('admin.skillsMissingTag') }}
              </t-tag>
            </div>
          </div>
          <div v-else class="admin-muted">{{ $t('admin.kbGovNoAgent') }}</div>
        </section>

        <section class="skill-detail__section">
          <h4>{{ $t('admin.skillsDeptGrants') }} ({{ active.departments.length }})</h4>
          <div v-if="active.departments.length" class="skill-detail__list">
            <div v-for="d in active.departments" :key="d.share_id" class="skill-detail__row">
              <span class="skill-detail__row-name">{{ d.name }}</span>
              <t-tag theme="primary" variant="light" size="small">
                {{ d.permission === 'editor' ? $t('admin.skillsPermEditor') : $t('admin.skillsPermViewer') }}
              </t-tag>
              <t-button
                v-if="canWrite"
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
      </template>
    </t-drawer>

    <t-dialog
      v-model:visible="toggleDialog.visible"
      :header="$t('admin.skillsToggleTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitToggle"
    >
      <p class="skill-dialog__tip">{{ toggleDialog.skillName }}</p>
      <t-textarea v-model="toggleDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
    </t-dialog>

    <t-dialog
      v-model:visible="shareDialog.visible"
      :header="$t('admin.skillsShareTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitShare"
    >
      <div class="admin-field">
        <span class="admin-field__label">{{ $t('admin.skillsShareDept') }}</span>
        <t-select v-model="shareDialog.organizationId" filterable>
          <t-option
            v-for="org in deptOrgs"
            :key="org.organization_id"
            :value="org.organization_id"
            :label="org.department_path || org.name"
          />
        </t-select>
      </div>
      <div class="admin-field">
        <span class="admin-field__label">{{ $t('admin.skillsSharePerm') }}</span>
        <t-select v-model="shareDialog.permission">
          <t-option value="viewer" :label="$t('admin.skillsPermViewer')" />
          <t-option value="editor" :label="$t('admin.skillsPermEditor')" />
        </t-select>
      </div>
      <div class="admin-field">
        <span class="admin-field__label">{{ $t('admin.reason') }}</span>
        <t-textarea v-model="shareDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="bindDialog.visible"
      :header="$t('admin.skillsBindTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitBind"
    >
      <div class="admin-field">
        <span class="admin-field__label">{{ $t('admin.skillsBindAgent') }}</span>
        <t-select v-model="bindDialog.agentId" filterable :loading="agentsLoading">
          <t-option v-for="a in tenantAgents" :key="a.id" :value="a.id" :label="`${a.name} · ${a.id}`" />
        </t-select>
      </div>
      <div class="admin-field">
        <span class="admin-field__label">{{ $t('admin.skillsBindBound') }}</span>
        <t-switch v-model="bindDialog.bound" />
      </div>
      <div class="admin-field">
        <span class="admin-field__label">{{ $t('admin.reason') }}</span>
        <t-textarea v-model="bindDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="revokeDialog.visible"
      :header="$t('admin.kbGovRevokeTitle')"
      :confirm-btn="{ content: $t('admin.kbGovRevoke'), loading: submitting, theme: 'danger' }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitRevoke"
    >
      <p class="skill-dialog__tip">{{ $t('admin.kbGovRevokeConfirm', { name: revokeDialog.name }) }}</p>
      <t-textarea v-model="revokeDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
    </t-dialog>
    </template>

    <SkillCatalogPanel v-if="catalogMounted" v-show="tab === 'platform'" ref="catalogPanelRef" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  bindAdminSkillAgent,
  grantAdminSkillDeptShare,
  listAdminAgents,
  listAdminDeptOrgs,
  listAdminSkillGovernance,
  revokeAdminSkillShare,
  toggleAdminSkill,
  type AdminDeptGrantTag,
  type AdminDeptOrg,
  type AdminSkillGovernanceItem,
  type AdminSkillGovernanceSummary,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'
import SkillCatalogPanel from '@/views/admin/components/SkillCatalogPanel.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const access = useAdminAccessStore()

const tab = ref<'space' | 'platform'>(route.query.tab === 'catalog' ? 'platform' : 'space')
const catalogMounted = ref(tab.value === 'platform')
const catalogPanelRef = ref<InstanceType<typeof SkillCatalogPanel> | null>(null)

function refreshCurrent() {
  if (tab.value === 'platform') {
    void catalogPanelRef.value?.load()
    return
  }
  reload()
}

function syncTabQuery(value: 'space' | 'platform') {
  const nextQuery = { ...route.query }
  if (value === 'platform') {
    nextQuery.tab = 'catalog'
  } else {
    delete nextQuery.tab
  }
  if (nextQuery.tab === route.query.tab) return
  void router.replace({ query: nextQuery })
}

function onTabChange(value: string | number) {
  const next = value === 'platform' ? 'platform' : 'space'
  tab.value = next
  if (next === 'platform') {
    catalogMounted.value = true
  } else if (!items.value.length && !loading.value) {
    reload()
  }
  syncTabQuery(next)
}

watch(
  () => route.query.tab,
  (value) => {
    const next = value === 'catalog' ? 'platform' : 'space'
    if (tab.value === next) return
    tab.value = next
    if (next === 'platform') {
      catalogMounted.value = true
    } else if (!items.value.length && !loading.value) {
      reload()
    }
  },
)

const loading = ref(false)
const submitting = ref(false)
const items = ref<AdminSkillGovernanceItem[]>([])
const openMenuKey = ref<string | null>(null)

function skillRowKey(item: AdminSkillGovernanceItem): string {
  return `${item.tenant_id}:${item.skill_name}`
}

function onRowMenuVisibleChange(rowKey: string, visible: boolean) {
  if (visible) {
    openMenuKey.value = rowKey
    return
  }
  if (openMenuKey.value === rowKey) openMenuKey.value = null
}

function closeRowMenu() {
  openMenuKey.value = null
}
const total = ref(0)
const page = ref(1)
const pageSize = ref(12)
const deptOrgs = ref<AdminDeptOrg[]>([])
const summary = ref<AdminSkillGovernanceSummary>({
  catalog_count: 0, installed_count: 0, tenant_count: 0, agent_bound: 0, missing_count: 0,
})
const filters = reactive({ keyword: '', category: '' as '' | 'personal' | 'shared' | 'enterprise' })

const canWrite = computed(() => access.has('admin.skill.write'))

const SKILL_BADGE_HUES = ['#366ef4', '#0594fa', '#00a870', '#8e56dd', '#e37318', '#d6418f', '#5b5bd6', '#b07b3b']

function skillInitial(name: string): string {
  const ch = Array.from((name || '').replace(/^[^\p{L}\p{N}]+/u, ''))[0] || '?'
  return ch.toUpperCase()
}

function badgeStyle(name: string): Record<string, string> {
  let hash = 0
  for (const ch of name || '') hash = (hash * 31 + ch.codePointAt(0)!) >>> 0
  return { '--skill-hue': SKILL_BADGE_HUES[hash % SKILL_BADGE_HUES.length] }
}

function categoryLabel(cat: string) {
  if (cat === 'enterprise') return t('admin.skillCatEnterprise')
  if (cat === 'shared') return t('admin.skillCatShared')
  return t('admin.skillCatPersonal')
}

async function load() {
  loading.value = true
  try {
    const res = await listAdminSkillGovernance({
      keyword: filters.keyword || undefined,
      category: filters.category || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    items.value = res.items ?? []
    total.value = res.total ?? 0
    if (res.summary) summary.value = res.summary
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

function resetFilters() {
  filters.keyword = ''
  filters.category = ''
  reload()
}

async function ensureDeptOrgs() {
  if (deptOrgs.value.length) return
  try {
    deptOrgs.value = await listAdminDeptOrgs()
  } catch {
    deptOrgs.value = []
  }
}

// ---- detail ----
const detailVisible = ref(false)
const active = ref<AdminSkillGovernanceItem | null>(null)
function openDetail(item: AdminSkillGovernanceItem) {
  active.value = item
  detailVisible.value = true
}

// ---- toggle ----
const toggleDialog = reactive({ visible: false, tenantId: 0, skillName: '', enabled: false, reason: '' })
function openToggle(item: AdminSkillGovernanceItem) {
  Object.assign(toggleDialog, {
    visible: true, tenantId: item.tenant_id, skillName: item.skill_name, enabled: !item.enabled, reason: '',
  })
}
async function submitToggle() {
  if (!toggleDialog.reason.trim()) return MessagePlugin.warning(t('admin.reasonRequired'))
  submitting.value = true
  try {
    await toggleAdminSkill({
      tenant_id: toggleDialog.tenantId, skill_name: toggleDialog.skillName,
      enabled: toggleDialog.enabled, reason: toggleDialog.reason.trim(),
    })
    toggleDialog.visible = false
    MessagePlugin.success(t('admin.saveSuccess'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    submitting.value = false
  }
}

// ---- share ----
const shareDialog = reactive({
  visible: false, tenantId: 0, skillName: '', organizationId: '',
  permission: 'viewer' as 'viewer' | 'editor', reason: '',
})
function openShare(item: AdminSkillGovernanceItem) {
  ensureDeptOrgs()
  Object.assign(shareDialog, {
    visible: true, tenantId: item.tenant_id, skillName: item.skill_name,
    organizationId: '', permission: 'viewer', reason: '',
  })
}
async function submitShare() {
  if (!shareDialog.organizationId) return MessagePlugin.warning(t('admin.skillsShareDeptRequired'))
  if (!shareDialog.reason.trim()) return MessagePlugin.warning(t('admin.reasonRequired'))
  submitting.value = true
  try {
    await grantAdminSkillDeptShare({
      tenant_id: shareDialog.tenantId, skill_name: shareDialog.skillName,
      organization_id: shareDialog.organizationId, permission: shareDialog.permission,
      reason: shareDialog.reason.trim(),
    })
    shareDialog.visible = false
    MessagePlugin.success(t('admin.saveSuccess'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    submitting.value = false
  }
}

// ---- revoke share ----
const revokeDialog = reactive({ visible: false, shareId: '', name: '', reason: '' })
function openRevoke(d: AdminDeptGrantTag) {
  Object.assign(revokeDialog, { visible: true, shareId: d.share_id, name: d.name, reason: '' })
}
async function submitRevoke() {
  if (!revokeDialog.reason.trim()) return MessagePlugin.warning(t('admin.reasonRequired'))
  submitting.value = true
  try {
    await revokeAdminSkillShare(revokeDialog.shareId, revokeDialog.reason.trim())
    MessagePlugin.success(t('admin.kbGovRevokeSuccess'))
    revokeDialog.visible = false
    await load()
    if (active.value) {
      const refreshed = items.value.find(
        (it) => it.tenant_id === active.value!.tenant_id && it.skill_name === active.value!.skill_name,
      )
      if (refreshed) active.value = refreshed
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.deleteFailed'))
  } finally {
    submitting.value = false
  }
}

// ---- bind agent ----
const bindDialog = reactive({ visible: false, tenantId: 0, skillName: '', agentId: '', bound: true, reason: '' })
const tenantAgents = ref<Array<{ id: string; name: string }>>([])
const agentsLoading = ref(false)
async function openBind(item: AdminSkillGovernanceItem) {
  Object.assign(bindDialog, {
    visible: true, tenantId: item.tenant_id, skillName: item.skill_name, agentId: '', bound: true, reason: '',
  })
  tenantAgents.value = []
  agentsLoading.value = true
  try {
    const res = await listAdminAgents({ tenant_id: item.tenant_id, page: 1, page_size: 100 })
    tenantAgents.value = (res.items ?? []).map((a) => ({ id: a.id, name: a.name }))
  } catch {
    tenantAgents.value = []
  } finally {
    agentsLoading.value = false
  }
}
async function submitBind() {
  if (!bindDialog.agentId) return MessagePlugin.warning(t('admin.skillsBindAgentRequired'))
  if (!bindDialog.reason.trim()) return MessagePlugin.warning(t('admin.reasonRequired'))
  submitting.value = true
  try {
    await bindAdminSkillAgent({
      tenant_id: bindDialog.tenantId, agent_id: bindDialog.agentId,
      skill_name: bindDialog.skillName, bound: bindDialog.bound, reason: bindDialog.reason.trim(),
    })
    bindDialog.visible = false
    MessagePlugin.success(t('admin.saveSuccess'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.saveFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  if (tab.value === 'space') {
    void load()
  }
})
</script>

<style scoped>
.skills-tabs {
  margin-bottom: var(--app-space-4);
}

.skills-kpi-grid {
  margin-bottom: var(--app-space-4);
}

.skills-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--app-space-3);
  margin-bottom: var(--app-space-4);
}

.skills-toolbar__search {
  flex: 1 1 320px;
  max-width: 420px;
}

.skills-toolbar__select {
  width: 180px;
}

.skill-version-pill {
  flex-shrink: 0;
  padding: 0 6px;
  border-radius: var(--app-radius-sm);
  background: var(--wk-surface-sunken);
  color: var(--wk-text-muted);
  font-size: var(--app-text-xs);
  font-weight: 500;
  line-height: 18px;
  font-variant-numeric: tabular-nums;
}

.skill-dot.is-ok {
  color: var(--wk-success);
}

.skill-dot.is-off {
  color: var(--wk-text-disabled);
}

.skill-detail__hero {
  display: flex;
  align-items: flex-start;
  gap: var(--app-space-3);
  margin-bottom: var(--app-space-5);
}

.skill-detail__hero-text {
  min-width: 0;
}

.skill-detail__hero-text h3 {
  margin: 0 0 var(--app-space-1);
  color: var(--wk-ink);
  font-size: var(--app-text-lg);
  font-weight: 600;
}

.skill-detail__hero-text p {
  margin: 0;
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.skill-detail__section {
  margin-bottom: var(--app-space-5);
}

.skill-detail__section h4 {
  margin: 0 0 var(--app-space-3);
  color: var(--wk-ink);
  font-size: var(--app-text-md);
  font-weight: 600;
}

.skill-detail__warn {
  display: flex;
  align-items: center;
  gap: var(--app-space-1);
  margin: var(--app-space-3) 0 0;
  color: var(--wk-error);
  font-size: var(--app-text-sm);
}

.skill-detail__list {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
}

.skill-detail__row {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
  padding: var(--app-space-2) var(--app-space-3);
  border-radius: var(--app-radius-md);
  background: var(--wk-surface-sunken);
}

.skill-detail__row-name {
  flex: 1;
  min-width: 0;
  color: var(--wk-ink);
  font-size: var(--app-text-sm);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.skill-dialog__tip {
  margin: 0 0 var(--app-space-3);
  color: var(--wk-ink);
  font-size: var(--app-text-md);
}
</style>
