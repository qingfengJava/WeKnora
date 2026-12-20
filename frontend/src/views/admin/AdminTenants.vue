<template>
  <div class="admin-tenants">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navTenants') }}</h1>
        <p>{{ $t('admin.tenantsSubtitle') }}</p>
      </div>
      <t-button v-if="canGovern && tab === 'enterprise'" theme="primary" @click="openCreate">
        <template #icon><t-icon name="add" /></template>
        {{ $t('admin.spaceCreateEnterprise') }}
      </t-button>
    </header>

    <section class="admin-card">
      <t-tabs v-model="tab">
        <t-tab-panel value="personal" :label="$t('admin.spaceTabPersonal')" />
        <t-tab-panel value="shared" :label="$t('admin.spaceTabShared')" />
        <t-tab-panel value="enterprise" :label="$t('admin.spaceTabEnterprise')" />
      </t-tabs>

      <div class="admin-filter-bar admin-filter-bar--spaced">
        <t-input
          v-model="keyword"
          :placeholder="$t('admin.keyword')"
          clearable
          style="width: 240px"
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
        :data="filteredRows"
        :columns="columns"
        :loading="loading"
        row-key="tenant_id"
        hover
        :empty="$t('admin.empty')"
        size="medium"
      >
        <template #storage="{ row }">
          <div class="tenant-storage">
            <div class="tenant-storage__text">
              <span class="tenant-storage__used">{{ formatAdminBytes(row.storage_used_bytes) }}</span>
              <span class="admin-muted">/ {{ formatAdminBytes(row.storage_quota) }}</span>
              <span class="tenant-storage__percent" :class="{ 'is-danger': quotaPercent(row) > 90 }">
                {{ quotaPercent(row) }}%
              </span>
            </div>
            <t-progress
              :percentage="quotaPercent(row)"
              :color="quotaPercent(row) > 90 ? 'var(--wk-error)' : 'var(--wk-primary)'"
              :label="false"
              style="width: 160px"
            />
          </div>
        </template>
        <template #status="{ row }">
          <t-tag v-if="row.status === 'suspended'" theme="danger" variant="light-outline">
            {{ $t('admin.tenantSuspended') }}
          </t-tag>
          <t-tag v-else theme="success" variant="light-outline">{{ $t('admin.tenantActive') }}</t-tag>
        </template>
        <template #quality="{ row }">
          <span v-if="row.quality && row.quality.retrieval_requests > 0">
            {{ formatPercent(row.quality.hit_rate) }}
          </span>
          <span v-else class="admin-muted">-</span>
        </template>
        <template #risk_flags="{ row }">
          <div v-if="row.risk_flags && row.risk_flags.length" class="tenant-risk">
            <t-tag v-for="flag in row.risk_flags" :key="flag" theme="warning" variant="light-outline" size="small">
              {{ riskLabel(flag) }}
            </t-tag>
          </div>
          <span v-else class="admin-muted">{{ $t('gov.workspace.riskNone') }}</span>
        </template>
        <template #actions="{ row }">
          <div class="tenant-actions">
            <t-button size="small" variant="text" theme="primary" @click="goDetail(row)">
              {{ $t('gov.workspace.viewDetail') }}
            </t-button>
            <template v-if="canGovern">
              <t-button
                v-if="row.category === 'enterprise'"
                size="small"
                variant="text"
                theme="primary"
                @click="openMaintainers(row)"
              >
                {{ $t('admin.spaceMaintainers') }}
              </t-button>
              <t-button size="small" variant="text" theme="primary" @click="openQuota(row)">
                {{ $t('admin.tenantQuotaEdit') }}
              </t-button>
              <t-button size="small" variant="text" @click="openCategory(row)">
                {{ $t('admin.spaceCategoryEdit') }}
              </t-button>
              <t-button
                v-if="row.status === 'suspended'"
                size="small"
                variant="text"
                theme="success"
                @click="openStatus(row, false)"
              >
                {{ $t('admin.tenantResume') }}
              </t-button>
              <t-button v-else size="small" variant="text" theme="danger" @click="openStatus(row, true)">
                {{ $t('admin.tenantSuspend') }}
              </t-button>
            </template>
          </div>
        </template>
      </t-table>

      <div class="admin-pagination">
        <t-pagination
          v-model="page"
          v-model:page-size="pageSize"
          :total="filteredRows.length"
          :page-size-options="[20, 50, 100]"
        />
      </div>
    </section>

    <t-dialog
      v-model:visible="statusDialog.visible"
      :header="statusDialog.suspend ? $t('admin.tenantSuspendTitle') : $t('admin.tenantResumeTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitStatus"
    >
      <p class="tenant-dialog__tip">
        {{
          statusDialog.suspend
            ? $t('admin.tenantSuspendConfirm', { name: statusDialog.name })
            : $t('admin.tenantResumeConfirm', { name: statusDialog.name })
        }}
      </p>
      <t-textarea v-model="statusDialog.reason" :placeholder="$t('admin.reasonPlaceholder')" :maxlength="200" />
    </t-dialog>

    <t-dialog
      v-model:visible="quotaDialog.visible"
      :header="$t('admin.tenantQuotaEdit')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitQuota"
    >
      <p class="tenant-dialog__tip">
        {{ $t('admin.quotaImpact', { used: formatAdminBytes(quotaDialog.used) }) }}
      </p>
      <div class="tenant-dialog__quota">
        <t-input-number v-model="quotaDialog.gb" :min="0.1" :step="1" theme="column" style="width: 200px" />
        <span class="admin-muted">GB</span>
      </div>
      <t-textarea
        v-model="quotaDialog.reason"
        :placeholder="$t('admin.reasonPlaceholder')"
        :maxlength="200"
        class="tenant-dialog__reason"
      />
    </t-dialog>

    <t-dialog
      v-model:visible="createDialog.visible"
      :header="$t('admin.spaceCreateEnterpriseTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitCreate"
    >
      <t-input v-model="createDialog.name" :placeholder="$t('admin.spaceNamePlaceholder')" :maxlength="100" />
      <t-textarea
        v-model="createDialog.reason"
        :placeholder="$t('admin.reasonPlaceholder')"
        :maxlength="200"
        class="tenant-dialog__reason"
      />
    </t-dialog>

    <t-dialog
      v-model:visible="maintDialog.visible"
      :header="$t('admin.spaceMaintainersTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitMaintainers"
    >
      <p class="tenant-dialog__tip">{{ $t('admin.spaceMaintainersTip') }}</p>
      <t-select
        v-model="maintDialog.userIds"
        multiple
        filterable
        :placeholder="$t('admin.spaceMaintainersPlaceholder')"
        style="width: 100%"
      >
        <t-option v-for="u in userOptions" :key="u.user_id" :value="u.user_id" :label="`${u.username}（${u.email}）`" />
      </t-select>
      <t-textarea
        v-model="maintDialog.reason"
        :placeholder="$t('admin.reasonPlaceholder')"
        :maxlength="200"
        class="tenant-dialog__reason"
      />
    </t-dialog>

    <t-dialog
      v-model:visible="categoryDialog.visible"
      :header="$t('admin.spaceCategoryTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitCategory"
    >
      <t-select v-model="categoryDialog.category" style="width: 100%">
        <t-option value="personal" :label="$t('admin.spaceCategoryPersonal')" />
        <t-option value="shared" :label="$t('admin.spaceCategoryShared')" />
        <t-option value="enterprise" :label="$t('admin.spaceCategoryEnterprise')" />
      </t-select>
      <t-textarea
        v-model="categoryDialog.reason"
        :placeholder="$t('admin.reasonPlaceholder')"
        :maxlength="200"
        class="tenant-dialog__reason"
      />
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  listAdminTenantUsage,
  suspendAdminTenant,
  resumeAdminTenant,
  setAdminTenantQuota,
  createAdminEnterpriseSpace,
  setAdminTenantMaintainers,
  setAdminTenantCategory,
  listPlatformUsers,
  type AdminTenantUsage,
  type PlatformUserRow,
} from '@/api/admin'
import { formatAdminBytes } from '@/utils/adminFormat'
import { useAdminAccessStore } from '@/stores/adminAccess'

const { t } = useI18n()
const access = useAdminAccessStore()
const canGovern = computed(() => access.isSystemAdmin)

const tab = ref<'personal' | 'shared' | 'enterprise'>('personal')
const keyword = ref('')
const page = ref(1)
const pageSize = ref(20)
const rows = ref<AdminTenantUsage[]>([])
const loading = ref(false)
const submitting = ref(false)
const userOptions = ref<PlatformUserRow[]>([])

const filteredRows = computed(() => rows.value.filter((r) => r.category === tab.value))

const statusDialog = reactive({ visible: false, suspend: true, tenantId: 0, name: '', reason: '' })
const quotaDialog = reactive({ visible: false, tenantId: 0, used: 0, gb: 10, reason: '' })
const createDialog = reactive({ visible: false, name: '', reason: '' })
const maintDialog = reactive({ visible: false, tenantId: 0, userIds: [] as string[], reason: '' })
const categoryDialog = reactive({ visible: false, tenantId: 0, category: 'personal', reason: '' })

const columns = computed(() => [
  { colKey: 'name', title: t('admin.tenant'), align: 'center' as const },
  { colKey: 'status', title: t('admin.status'), width: 100, align: 'center' as const },
  { colKey: 'member_count', title: t('gov.workspace.members'), width: 90, align: 'center' as const },
  { colKey: 'kb_count', title: t('admin.overviewKbs'), width: 100, align: 'center' as const },
  { colKey: 'knowledge_count', title: t('admin.docs'), width: 100, align: 'center' as const },
  { colKey: 'agent_count', title: t('admin.overviewAgents'), width: 100, align: 'center' as const },
  { colKey: 'skill_count', title: t('admin.overviewSkills'), width: 90, align: 'center' as const },
  { colKey: 'custom_model_count', title: t('gov.workspace.customModels'), width: 110, align: 'center' as const },
  { colKey: 'session_count', title: t('gov.workspace.sessions'), width: 100, align: 'center' as const },
  { colKey: 'token_count', title: t('gov.workspace.tokens30d'), width: 120, align: 'center' as const },
  { colKey: 'quality', title: t('gov.workspace.hitRate'), width: 110, align: 'center' as const },
  { colKey: 'storage', title: `${t('admin.used')} / ${t('admin.quota')}`, width: 240, align: 'center' as const },
  { colKey: 'risk_flags', title: t('gov.workspace.riskFlags'), width: 160, align: 'center' as const },
  { colKey: 'last_active_at', title: t('gov.workspace.lastActive'), width: 170, align: 'center' as const },
  { colKey: 'actions', title: t('admin.actions'), width: 300, align: 'center' as const },
])

function formatPercent(value: number | undefined): string {
  if (value == null) return '-'
  return `${(value * 100).toFixed(1)}%`
}

function riskLabel(flag: string): string {
  const map: Record<string, string> = {
    quota_high: t('gov.workspace.quotaHigh'),
    low_hit_rate: t('gov.workspace.lowHitRate'),
    high_downvote: t('gov.workspace.highDownvote'),
  }
  return map[flag] || flag
}

const router = useRouter()

function goDetail(row: AdminTenantUsage) {
  router.push(`/admin/tenants/${row.tenant_id}`)
}

function quotaPercent(row: AdminTenantUsage) {
  if (!row.storage_quota) return 0
  return Math.min(100, Math.round((row.storage_used_bytes / row.storage_quota) * 100))
}

async function load() {
  loading.value = true
  try {
    const pageData = await listAdminTenantUsage({
      keyword: keyword.value || undefined,
      page: 1,
      page_size: 100,
    })
    rows.value = pageData.items ?? []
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

function openStatus(row: AdminTenantUsage, suspend: boolean) {
  statusDialog.tenantId = row.tenant_id
  statusDialog.name = row.name
  statusDialog.suspend = suspend
  statusDialog.reason = ''
  statusDialog.visible = true
}

function openQuota(row: AdminTenantUsage) {
  quotaDialog.tenantId = row.tenant_id
  quotaDialog.used = row.storage_used_bytes
  quotaDialog.gb = Math.max(0.1, Math.round((row.storage_quota / 1024 ** 3) * 100) / 100)
  quotaDialog.reason = ''
  quotaDialog.visible = true
}

function openCreate() {
  createDialog.name = ''
  createDialog.reason = ''
  createDialog.visible = true
}

function openMaintainers(row: AdminTenantUsage) {
  maintDialog.tenantId = row.tenant_id
  maintDialog.userIds = []
  maintDialog.reason = ''
  maintDialog.visible = true
}

function openCategory(row: AdminTenantUsage) {
  categoryDialog.tenantId = row.tenant_id
  categoryDialog.category = row.category
  categoryDialog.reason = ''
  categoryDialog.visible = true
}

function requireReason(reason: string): boolean {
  if (!reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return false
  }
  return true
}

async function submitStatus() {
  if (!requireReason(statusDialog.reason)) return
  submitting.value = true
  try {
    if (statusDialog.suspend) {
      await suspendAdminTenant(statusDialog.tenantId, statusDialog.reason.trim())
      MessagePlugin.success(t('admin.tenantSuspendSuccess'))
    } else {
      await resumeAdminTenant(statusDialog.tenantId, statusDialog.reason.trim())
      MessagePlugin.success(t('admin.tenantResumeSuccess'))
    }
    statusDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function submitQuota() {
  if (!quotaDialog.gb || quotaDialog.gb <= 0) {
    MessagePlugin.warning(t('admin.quotaInvalid'))
    return
  }
  if (!requireReason(quotaDialog.reason)) return
  submitting.value = true
  try {
    await setAdminTenantQuota(quotaDialog.tenantId, Math.round(quotaDialog.gb * 1024 ** 3), quotaDialog.reason.trim())
    MessagePlugin.success(t('admin.tenantQuotaSuccess'))
    quotaDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function submitCreate() {
  if (!createDialog.name.trim() || !requireReason(createDialog.reason)) return
  submitting.value = true
  try {
    await createAdminEnterpriseSpace(createDialog.name.trim(), createDialog.reason.trim())
    MessagePlugin.success(t('admin.spaceEnterpriseCreated'))
    createDialog.visible = false
    tab.value = 'enterprise'
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function submitMaintainers() {
  if (!maintDialog.userIds.length) {
    MessagePlugin.warning(t('admin.spaceMaintainersPlaceholder'))
    return
  }
  if (!requireReason(maintDialog.reason)) return
  submitting.value = true
  try {
    await setAdminTenantMaintainers(maintDialog.tenantId, maintDialog.userIds, maintDialog.reason.trim())
    MessagePlugin.success(t('admin.spaceMaintainersSaved'))
    maintDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function submitCategory() {
  if (!requireReason(categoryDialog.reason)) return
  submitting.value = true
  try {
    await setAdminTenantCategory(categoryDialog.tenantId, categoryDialog.category, categoryDialog.reason.trim())
    MessagePlugin.success(t('admin.spaceCategorySaved'))
    categoryDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  load()
  try {
    const users = await listPlatformUsers({ page: 1, page_size: 200 })
    userOptions.value = users.items ?? []
  } catch {
    // 维护者选择器加载失败不阻断页面；弹窗内会提示空选项。
  }
})
</script>

<style scoped>
.tenant-storage {
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  gap: var(--app-space-1);
}

.tenant-storage__text {
  display: flex;
  align-items: center;
  gap: var(--app-space-1);
  font-size: var(--app-text-md);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.tenant-storage__used {
  color: var(--wk-ink);
  font-weight: 500;
}

.tenant-storage__percent {
  margin-left: var(--app-space-1);
  color: var(--wk-text-muted);
}

.tenant-storage__percent.is-danger {
  color: var(--wk-error);
  font-weight: 600;
}

.tenant-risk {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 4px;
}

.tenant-actions {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--app-space-1);
}

.tenant-dialog__tip {
  margin: 0 0 var(--app-space-3);
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  line-height: 1.6;
}

.tenant-dialog__quota {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
}

.tenant-dialog__reason {
  margin-top: var(--app-space-3);
}
</style>