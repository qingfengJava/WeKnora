<template>
  <div class="admin-audit">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navAudit') }}</h1>
        <p>{{ $t('admin.auditSubtitle') }}</p>
      </div>
    </header>

    <section class="admin-card">
      <div class="admin-filter-bar">
        <t-select v-model="tenantId" :placeholder="$t('admin.allTenants')" clearable style="width: 200px" @change="reload">
          <t-option v-for="t in tenants" :key="t.id" :value="t.id" :label="t.name" />
        </t-select>
        <t-input
          v-model="action"
          :placeholder="$t('admin.auditActionPlaceholder')"
          clearable
          style="width: 260px"
          @enter="reload"
          @clear="reload"
        >
          <template #prefix-icon><t-icon name="search" /></template>
        </t-input>
        <t-select
          v-model="outcome"
          :placeholder="$t('admin.auditOutcomePlaceholder')"
          clearable
          style="width: 150px"
          @change="reload"
        >
          <t-option value="success" :label="$t('admin.outcomeSuccess')" />
          <t-option value="denied" :label="$t('admin.outcomeDenied')" />
          <t-option value="failed" :label="$t('admin.outcomeFailed')" />
        </t-select>
        <t-date-picker
          v-model="fromDate"
          value-type="YYYY-MM-DD"
          :placeholder="$t('admin.auditFrom')"
          clearable
          style="width: 150px"
          @change="reload"
        />
        <t-date-picker
          v-model="toDate"
          value-type="YYYY-MM-DD"
          :placeholder="$t('admin.auditTo')"
          clearable
          style="width: 150px"
          @change="reload"
        />
        <t-button theme="primary" :loading="loading" @click="reload">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('admin.refresh') }}
        </t-button>
        <t-button variant="outline" :loading="exporting" @click="exportCsv">
          <template #icon><t-icon name="download" /></template>
          {{ $t('admin.auditExport') }}
        </t-button>
      </div>

      <t-table
        class="admin-table"
        :data="rows"
        :columns="columns"
        :loading="loading"
        row-key="id"
        hover
        :empty="$t('admin.empty')"
        size="medium"
      >
        <template #outcome="{ row }">
          <t-tag :theme="outcomeTheme(row.outcome)" variant="light">{{ outcomeLabel(row.outcome) }}</t-tag>
        </template>
        <template #created_at="{ row }">{{ formatAdminTime(row.created_at) }}</template>
        <template #operation="{ row }">
          <t-button variant="text" theme="primary" size="small" @click="openDetail(row)">{{ $t('admin.auditDetails') }}</t-button>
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
    </section>

    <t-drawer v-model:visible="detailVisible" :header="$t('admin.auditDetails')" size="520px" :footer="false">
      <pre v-if="detailRow" class="admin-code-block">{{ detailJson }}</pre>
    </t-drawer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { listAllTenants } from '@/api/tenant'
import { exportAdminAuditLog, listAdminAuditLog, type AdminAuditItem } from '@/api/admin'
import { formatAdminTime } from '@/utils/adminFormat'

const { t } = useI18n()

const tenantId = ref<number | undefined>(undefined)
const action = ref('')
const outcome = ref<string | undefined>(undefined)
const fromDate = ref('')
const toDate = ref('')
const exporting = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const rows = ref<AdminAuditItem[]>([])
const loading = ref(false)
const tenants = ref<{ id: number; name: string }[]>([])
const detailVisible = ref(false)
const detailRow = ref<AdminAuditItem | null>(null)

const detailJson = computed(() => (detailRow.value ? JSON.stringify(detailRow.value, null, 2) : ''))

const columns = computed(() => [
  { colKey: 'created_at', title: t('admin.auditTime'), width: 180, align: 'center' as const },
  { colKey: 'tenant_name', title: t('admin.tenant'), width: 140, align: 'center' as const },
  { colKey: 'actor_name', title: t('admin.auditActor'), width: 140, align: 'center' as const },
  { colKey: 'action', title: t('admin.auditAction'), align: 'center' as const },
  { colKey: 'target_id', title: t('admin.target'), ellipsis: true, align: 'center' as const },
  { colKey: 'outcome', title: t('admin.auditOutcome'), width: 110, align: 'center' as const },
  { colKey: 'operation', title: t('admin.auditDetails'), width: 90, align: 'center' as const, fixed: 'right' as const },
])

function outcomeLabel(value: string) {
  if (value === 'success') return t('admin.outcomeSuccess')
  if (value === 'denied') return t('admin.outcomeDenied')
  if (value === 'failed') return t('admin.outcomeFailed')
  return value
}

function outcomeTheme(value: string) {
  if (value === 'success') return 'success'
  if (value === 'denied') return 'warning'
  return 'danger'
}

async function load() {
  loading.value = true
  try {
    const pageData = await listAdminAuditLog({
      tenant_id: tenantId.value || undefined,
      action: action.value || undefined,
      outcome: outcome.value || undefined,
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    rows.value = pageData.items ?? []
    total.value = pageData.total ?? 0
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

function openDetail(row: AdminAuditItem) {
  detailRow.value = row
  detailVisible.value = true
}

async function exportCsv() {
  exporting.value = true
  try {
    const blob = await exportAdminAuditLog({
      tenant_id: tenantId.value || undefined,
      action: action.value || undefined,
      outcome: outcome.value || undefined,
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
    })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `audit-export-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    URL.revokeObjectURL(url)
    MessagePlugin.success(t('admin.auditExportSuccess'))
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    exporting.value = false
  }
}

onMounted(async () => {
  const res = await listAllTenants()
  if (res.success && res.data?.items) {
    tenants.value = res.data.items.map((i) => ({ id: Number(i.id), name: i.name }))
  }
  load()
})
</script>
