<template>
  <div class="admin-bindings">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navBindings') }}</h1>
        <p>{{ $t('admin.bindingsSubtitle') }}</p>
      </div>
    </header>

    <section class="admin-card">
      <t-tabs v-model="view" @change="onViewChange">
        <t-tab-panel value="kb" :label="$t('admin.bindingsKbView')" />
        <t-tab-panel value="agent" :label="$t('admin.bindingsAgentView')" />
      </t-tabs>

      <div class="admin-filter-bar admin-filter-bar--spaced">
        <t-select
          v-if="view === 'agent'"
          v-model="tenantId"
          :placeholder="$t('admin.filterTenant')"
          style="width: 200px"
          @change="onTenantChange"
        >
          <t-option v-for="t in tenants" :key="t.id" :value="t.id" :label="t.name" />
        </t-select>
        <t-select
          v-model="subjectId"
          filterable
          :placeholder="$t('admin.bindingsPickPlaceholder')"
          style="width: 320px"
          :loading="optionsLoading"
          @change="loadBindings"
        >
          <t-option v-for="o in subjectOptions" :key="o.value" :value="o.value" :label="o.label" />
        </t-select>
      </div>

      <t-loading :loading="loading" show-overlay>
        <div v-if="kbBindings">
          <div class="admin-binding-summary">
            <h2>{{ kbBindings.name }}</h2>
            <t-tag theme="primary" variant="light">{{ kbBindings.tenant_name }}</t-tag>
          </div>

          <section class="admin-binding-section">
            <h3>
              {{ $t('admin.referencingAgents') }}
              <span class="admin-count">{{ kbBindings.referencing_agents.length }}</span>
            </h3>
            <t-table
              :data="kbBindings.referencing_agents"
              :columns="refColumns"
              row-key="agent_id"
              size="medium"
              hover
              :empty="$t('admin.bindingsNoRecord')"
            >
              <template #binding="{ row }">
                <t-tag :theme="row.binding === 'implicit' ? 'warning' : 'success'" variant="light">
                  {{ row.binding === 'implicit' ? $t('admin.implicit') : $t('admin.explicit') }}
                </t-tag>
                <t-tag v-if="row.mention_only" theme="default" variant="light" style="margin-left: 4px">{{ $t('admin.mentionOnly') }}</t-tag>
              </template>
            </t-table>
          </section>

          <section class="admin-binding-section">
            <h3>
              {{ $t('admin.directShare') }}
              <span class="admin-count">{{ kbBindings.direct_shares.length }}</span>
            </h3>
            <t-table
              :data="kbBindings.direct_shares"
              :columns="shareColumns"
              row-key="share_id"
              size="medium"
              hover
              :empty="$t('admin.bindingsNoRecord')"
            >
              <template #actions="{ row }">
                <t-button size="small" variant="text" theme="danger" @click="openRevoke(true, row)">
                  {{ $t('admin.bindingsRevoke') }}
                </t-button>
              </template>
            </t-table>
          </section>

          <section class="admin-binding-section">
            <h3>
              {{ $t('admin.indirectShare') }}
              <span class="admin-count">{{ kbBindings.indirect_exposure.length }}</span>
            </h3>
            <t-table
              :data="kbBindings.indirect_exposure"
              :columns="indirectColumns"
              row-key="agent_id"
              size="medium"
              hover
              :empty="$t('admin.bindingsNoRecord')"
            >
              <template #covers="{ row }">
                <t-tag v-if="row.covers_future_kb" theme="danger" variant="light">{{ $t('admin.coversFutureKb') }}</t-tag>
                <span v-else class="admin-muted">-</span>
              </template>
            </t-table>
          </section>
        </div>

        <div v-else-if="agentBindings">
          <div class="admin-binding-summary">
            <h2>{{ agentBindings.agent_name }}</h2>
            <t-tag theme="primary" variant="light">{{ agentBindings.tenant_name }}</t-tag>
            <t-button
              v-if="canRevoke && hasMissingBindings"
              size="small"
              theme="warning"
              variant="outline"
              style="margin-left: auto"
              @click="openRepair"
            >
              {{ $t('admin.bindingsRepair') }}
            </t-button>
          </div>

          <section class="admin-binding-section">
            <h3>
              {{ $t('admin.kbTab') }}
              <span class="admin-count">{{ agentBindings.knowledge_bases.length }}</span>
              <t-tag theme="default" variant="light">{{ kbScopeLabel(agentBindings.kb_selection_mode) }}</t-tag>
            </h3>
            <t-table
              :data="agentBindings.knowledge_bases"
              :columns="scopedKbColumns"
              row-key="id"
              size="medium"
              hover
              :empty="$t('admin.bindingsNoRecord')"
            >
              <template #status="{ row }">
                <t-tag :theme="row.status === 'ok' ? 'success' : 'danger'" variant="light">
                  {{ row.status === 'ok' ? $t('admin.ok') : $t('admin.missing') }}
                </t-tag>
              </template>
            </t-table>
          </section>

          <section class="admin-binding-section">
            <h3>
              {{ $t('admin.skillTab') }}
              <span class="admin-count">{{ agentBindings.skills.length }}</span>
            </h3>
            <t-table
              :data="agentBindings.skills"
              :columns="scopedSkillColumns"
              row-key="name"
              size="medium"
              hover
              :empty="$t('admin.bindingsNoRecord')"
            >
              <template #status="{ row }">
                <t-tag v-if="row.missing" theme="danger" variant="light">{{ $t('admin.missing') }}</t-tag>
                <t-tag v-else :theme="row.status === 'ready' ? 'success' : 'warning'" variant="light">
                  {{ row.status === 'ready' ? $t('admin.ready') : row.status }}
                </t-tag>
              </template>
            </t-table>
          </section>

          <section class="admin-binding-section">
            <h3>
              {{ $t('admin.exposure') }}
              <span class="admin-count">{{ agentBindings.shares.length }}</span>
            </h3>
            <t-table
              :data="agentBindings.shares"
              :columns="shareColumns"
              row-key="share_id"
              size="medium"
              hover
              :empty="$t('admin.bindingsNoRecord')"
            >
              <template #actions="{ row }">
                <t-button size="small" variant="text" theme="danger" @click="openRevoke(false, row)">
                  {{ $t('admin.bindingsRevoke') }}
                </t-button>
              </template>
            </t-table>
          </section>
        </div>

        <div v-else class="admin-empty">
          <t-icon name="swap" size="32px" />
          <p class="admin-empty__title">{{ subjectId ? $t('admin.empty') : $t('admin.bindingsPickPlaceholder') }}</p>
          <p class="admin-empty__desc">{{ $t('admin.bindingsPickSubject') }}</p>
        </div>
      </t-loading>
    </section>

    <t-dialog
      v-model:visible="revokeDialog.visible"
      :header="$t('admin.bindingsRevokeTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitRevoke"
    >
      <p class="bindings-revoke__tip">
        {{ $t('admin.bindingsRevokeConfirm', { org: revokeDialog.orgName }) }}
      </p>
      <t-textarea
        v-model="revokeDialog.reason"
        :placeholder="$t('admin.reasonPlaceholder')"
        :maxlength="200"
      />
    </t-dialog>

    <t-dialog
      v-model:visible="repairDialog.visible"
      :header="$t('admin.bindingsRepairTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitRepair"
    >
      <p class="bindings-revoke__tip">{{ $t('admin.bindingsRepairTip') }}</p>
      <div v-if="repairDialog.kbIds.length" class="bindings-repair__group">
        <h4>{{ $t('admin.bindingsRepairKb') }}</h4>
        <t-tag v-for="id in repairDialog.kbIds" :key="id" theme="danger" variant="light" style="margin: 0 4px 4px 0">
          {{ id }}
        </t-tag>
      </div>
      <div v-if="repairDialog.skillNames.length" class="bindings-repair__group">
        <h4>{{ $t('admin.bindingsRepairSkills') }}</h4>
        <t-tag v-for="n in repairDialog.skillNames" :key="n" theme="danger" variant="light" style="margin: 0 4px 4px 0">
          {{ n }}
        </t-tag>
      </div>
      <t-textarea
        v-model="repairDialog.reason"
        :placeholder="$t('admin.reasonPlaceholder')"
        :maxlength="200"
        style="margin-top: 12px"
      />
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { listAllTenants } from '@/api/tenant'
import {
  getAdminAgentBindings,
  getAdminKBBindings,
  listAdminAgents,
  listAdminKnowledgeBases,
  revokeAdminKBShare,
  revokeAdminAgentShare,
  repairAdminAgentBindings,
  type AdminAgentBindings,
  type AdminKBBindings,
  type AdminOrgShare,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'

const { t } = useI18n()
const access = useAdminAccessStore()
// 强制解除为超管专属（phase 2 D1/D5），与后端 RequireSystemAdmin 对齐。
const canRevoke = computed(() => access.isSystemAdmin)
const submitting = ref(false)
const revokeDialog = reactive({
  visible: false,
  kb: true,
  shareId: '',
  orgName: '',
  reason: '',
})

function openRevoke(kb: boolean, row: AdminOrgShare) {
  revokeDialog.kb = kb
  revokeDialog.shareId = row.share_id
  revokeDialog.orgName = row.organization_name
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
    if (revokeDialog.kb) {
      await revokeAdminKBShare(revokeDialog.shareId, revokeDialog.reason.trim())
    } else {
      await revokeAdminAgentShare(revokeDialog.shareId, revokeDialog.reason.trim())
    }
    MessagePlugin.success(t('admin.bindingsRevokeSuccess'))
    revokeDialog.visible = false
    loadBindings()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

const hasMissingBindings = computed(() => {
  if (!agentBindings.value) return false
  return (
    agentBindings.value.knowledge_bases.some((k) => k.status === 'missing') ||
    agentBindings.value.skills.some((s) => s.missing)
  )
})

const repairDialog = reactive({
  visible: false,
  kbIds: [] as string[],
  skillNames: [] as string[],
  reason: '',
})

async function openRepair() {
  if (!agentBindings.value || !subjectId.value) return
  const opt = subjectOptions.value.find((o) => o.value === subjectId.value)
  try {
    const preview = await repairAdminAgentBindings(subjectId.value, opt?.tenantId ?? 0, true)
    repairDialog.kbIds = preview.removed_kb_ids ?? []
    repairDialog.skillNames = preview.removed_skill_names ?? []
    repairDialog.reason = ''
    repairDialog.visible = true
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  }
}

async function submitRepair() {
  if (!repairDialog.reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return
  }
  if (!subjectId.value) return
  const opt = subjectOptions.value.find((o) => o.value === subjectId.value)
  submitting.value = true
  try {
    await repairAdminAgentBindings(subjectId.value, opt?.tenantId ?? 0, false, repairDialog.reason.trim())
    MessagePlugin.success(t('admin.bindingsRepairSuccess'))
    repairDialog.visible = false
    loadBindings()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

const view = ref<'kb' | 'agent'>('kb')
const tenantId = ref<number | undefined>(undefined)
const subjectId = ref<string | undefined>(undefined)
const subjectOptions = ref<{ value: string; label: string; tenantId: number }[]>([])
const optionsLoading = ref(false)
const loading = ref(false)
const tenants = ref<{ id: number; name: string }[]>([])
const kbBindings = ref<AdminKBBindings | null>(null)
const agentBindings = ref<AdminAgentBindings | null>(null)

const refColumns = computed(() => [
  { colKey: 'agent_name', title: t('admin.agentTab'), align: 'center' as const },
  { colKey: 'tenant_name', title: t('admin.tenant'), align: 'center' as const },
  { colKey: 'source', title: t('admin.source'), align: 'center' as const },
  { colKey: 'binding', title: t('admin.navBindings'), align: 'center' as const },
])
const shareColumns = computed(() => {
  const cols: any[] = [
    { colKey: 'organization_name', title: t('admin.organization'), align: 'center' as const },
    { colKey: 'permission', title: t('admin.permission'), align: 'center' as const },
    { colKey: 'shared_by_user_id', title: t('admin.sharedBy'), align: 'center' as const },
  ]
  if (canRevoke.value) {
    cols.push({ colKey: 'actions', title: t('admin.actions'), width: 120, align: 'center' as const })
  }
  return cols
})
const indirectColumns = computed(() => [
  { colKey: 'agent_name', title: t('admin.agentTab'), align: 'center' as const },
  { colKey: 'organization_name', title: t('admin.organization'), align: 'center' as const },
  { colKey: 'covers', title: t('admin.coversFutureKb'), align: 'center' as const },
])
const scopedKbColumns = computed(() => [
  { colKey: 'name', title: t('admin.kbTab'), align: 'center' as const },
  { colKey: 'id', title: t('admin.id'), align: 'center' as const, ellipsis: true },
  { colKey: 'status', title: t('admin.status'), align: 'center' as const },
])
const scopedSkillColumns = computed(() => [
  { colKey: 'name', title: t('admin.skillTab'), align: 'center' as const },
  { colKey: 'version', title: t('admin.version'), align: 'center' as const },
  { colKey: 'status', title: t('admin.status'), align: 'center' as const },
])

function kbScopeLabel(mode?: string) {
  if (mode === 'all') return t('admin.kbScopeAll')
  if (mode === 'selected') return t('admin.kbScopeSelected')
  return mode || '-'
}

async function loadOptions() {
  optionsLoading.value = true
  subjectId.value = undefined
  kbBindings.value = null
  agentBindings.value = null
  try {
    if (view.value === 'kb') {
      const page = await listAdminKnowledgeBases({ page: 1, page_size: 100 })
      subjectOptions.value = (page.items ?? []).map((i) => ({ value: i.id, label: `${i.name}（${i.tenant_name}）`, tenantId: i.tenant_id }))
    } else {
      const page = await listAdminAgents({ tenant_id: tenantId.value, page: 1, page_size: 100 })
      subjectOptions.value = (page.items ?? []).map((i) => ({ value: i.id, label: `${i.name}（${i.tenant_name}）`, tenantId: i.tenant_id }))
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    optionsLoading.value = false
  }
}

async function loadBindings() {
  if (!subjectId.value) return
  loading.value = true
  kbBindings.value = null
  agentBindings.value = null
  try {
    if (view.value === 'kb') {
      kbBindings.value = await getAdminKBBindings(subjectId.value)
    } else {
      const opt = subjectOptions.value.find((o) => o.value === subjectId.value)
      agentBindings.value = await getAdminAgentBindings(subjectId.value, opt?.tenantId ?? 0)
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function onViewChange() {
  loadOptions()
}

function onTenantChange() {
  loadOptions()
}

onMounted(async () => {
  const res = await listAllTenants()
  if (res.success && res.data?.items) {
    tenants.value = res.data.items.map((i) => ({ id: Number(i.id), name: i.name }))
  }
  loadOptions()
})
</script>

<style scoped>
.bindings-revoke__tip {
  margin: 0 0 var(--app-space-3);
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  line-height: 1.6;
}

.bindings-repair__group {
  margin-bottom: var(--app-space-3);
}

.bindings-repair__group h4 {
  margin: 0 0 var(--app-space-2);
  font-size: var(--app-text-md);
  color: var(--wk-ink);
}
</style>
