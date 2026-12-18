<template>
  <div class="admin-channels">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navChannels') }}</h1>
        <p>{{ $t('admin.channelsSubtitle') }}</p>
      </div>
    </header>

    <section class="admin-kpi-row">
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.channelsEmbedTotal') }}</span>
        <span class="admin-kpi-card__value">{{ channels.embed.length }}</span>
      </div>
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.channelsEmbedEnabled') }}</span>
        <span class="admin-kpi-card__value">{{ enabledCount(channels.embed) }}</span>
      </div>
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.channelsMcpTotal') }}</span>
        <span class="admin-kpi-card__value">{{ channels.mcp.length }}</span>
      </div>
      <div class="admin-kpi-card">
        <span class="admin-kpi-card__label">{{ $t('admin.channelsMcpEnabled') }}</span>
        <span class="admin-kpi-card__value">{{ enabledCount(channels.mcp) }}</span>
      </div>
    </section>

    <section class="admin-card">
      <t-tabs v-model="tab">
        <t-tab-panel value="embed" :label="$t('admin.channelsEmbedTab')" />
        <t-tab-panel value="mcp" :label="$t('admin.channelsMcpTab')" />
      </t-tabs>

      <t-table
        class="admin-table"
        :data="tab === 'embed' ? channels.embed : channels.mcp"
        :columns="columns"
        :loading="loading"
        row-key="id"
        hover
        :empty="$t('admin.empty')"
        size="medium"
      >
        <template #extra="{ row }">
          <span v-if="tab === 'embed'" class="admin-muted">{{ row.agent_id || '-' }}</span>
          <span v-else class="admin-muted">
            {{ row.token_hint ? `${row.token_hint}…` : '-' }}
            <t-tag theme="default" variant="light" style="margin-left: 4px">
              {{ $t('admin.channelTools') }} {{ row.tool_count ?? 0 }}
            </t-tag>
          </span>
        </template>
        <template #enabled="{ row }">
          <t-tag :theme="row.enabled ? 'success' : 'danger'" variant="light-outline">
            {{ row.enabled ? $t('admin.channelEnabled') : $t('admin.channelDisabled') }}
          </t-tag>
        </template>
        <template #actions="{ row }">
          <t-button
            v-if="canGovern"
            size="small"
            variant="text"
            :theme="row.enabled ? 'danger' : 'success'"
            @click="openToggle(row)"
          >
            {{ row.enabled ? $t('admin.channelDisable') : $t('admin.channelEnable') }}
          </t-button>
          <span v-else class="admin-muted">-</span>
        </template>
      </t-table>
    </section>

    <t-dialog
      v-model:visible="toggleDialog.visible"
      :header="$t('admin.channelToggleTitle')"
      :confirm-btn="{ content: $t('admin.save'), loading: submitting }"
      :cancel-btn="$t('admin.cancel')"
      @confirm="submitToggle"
    >
      <p class="channels-dialog__tip">
        {{
          toggleDialog.enabled
            ? $t('admin.channelEnableConfirm', { name: toggleDialog.name })
            : $t('admin.channelDisableConfirm', { name: toggleDialog.name })
        }}
      </p>
      <t-textarea
        v-model="toggleDialog.reason"
        :placeholder="$t('admin.reasonPlaceholder')"
        :maxlength="200"
      />
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  listAdminChannels,
  toggleAdminChannel,
  type AdminChannelItem,
  type AdminChannels,
} from '@/api/admin'
import { useAdminAccessStore } from '@/stores/adminAccess'

const { t } = useI18n()
const access = useAdminAccessStore()
const canGovern = computed(() => access.isSystemAdmin)

const tab = ref<'embed' | 'mcp'>('embed')
const loading = ref(false)
const submitting = ref(false)
const channels = ref<AdminChannels>({ embed: [], mcp: [] })

const toggleDialog = reactive({
  visible: false,
  kind: 'embed' as 'embed' | 'mcp',
  id: '',
  name: '',
  enabled: false,
  reason: '',
})

const columns = computed(() => [
  { colKey: 'name', title: t('admin.name'), align: 'center' as const },
  { colKey: 'tenant_name', title: t('admin.tenant'), align: 'center' as const },
  { colKey: 'extra', title: tab.value === 'embed' ? t('admin.channelAgent') : t('admin.channelTokenHint'), align: 'center' as const },
  { colKey: 'enabled', title: t('admin.status'), width: 110, align: 'center' as const },
  { colKey: 'created_at', title: t('admin.createdAt'), width: 180, align: 'center' as const },
  { colKey: 'actions', title: t('admin.actions'), width: 120, align: 'center' as const },
])

function enabledCount(rows: AdminChannelItem[]) {
  return rows.filter((r) => r.enabled).length
}

async function load() {
  loading.value = true
  try {
    channels.value = await listAdminChannels()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function openToggle(row: AdminChannelItem) {
  toggleDialog.kind = row.kind
  toggleDialog.id = row.id
  toggleDialog.name = row.name
  toggleDialog.enabled = !row.enabled
  toggleDialog.reason = ''
  toggleDialog.visible = true
}

async function submitToggle() {
  if (!toggleDialog.reason.trim()) {
    MessagePlugin.warning(t('admin.reasonRequired'))
    return
  }
  submitting.value = true
  try {
    await toggleAdminChannel(toggleDialog.kind, toggleDialog.id, toggleDialog.enabled, toggleDialog.reason.trim())
    MessagePlugin.success(t('admin.channelToggleSuccess'))
    toggleDialog.visible = false
    load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.admin-kpi-row {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: var(--app-space-4);
  margin-bottom: var(--app-space-4);
}

.admin-kpi-card {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
  padding: var(--app-space-5);
  background: var(--wk-card);
  border-radius: var(--app-radius-lg);
  box-shadow: var(--wk-shadow-2);
}

.admin-kpi-card__label {
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
}

.admin-kpi-card__value {
  color: var(--wk-ink);
  font-size: var(--app-text-2xl);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.channels-dialog__tip {
  margin: 0 0 var(--app-space-3);
  color: var(--wk-text-muted);
  font-size: var(--app-text-md);
  line-height: 1.6;
}

@media (max-width: 768px) {
  .admin-kpi-row {
    grid-template-columns: repeat(2, 1fr);
  }
}
</style>