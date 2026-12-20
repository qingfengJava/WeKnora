<template>
  <div class="admin-tenant-detail">
    <header class="admin-page-header">
      <div>
        <div class="detail-title-row">
          <t-button variant="text" size="small" @click="goBack">
            <template #icon><t-icon name="chevron-left" /></template>
            {{ $t('gov.workspace.backToList') }}
          </t-button>
          <h1>{{ detail?.name || $t('gov.workspace.detailTitle') }}</h1>
          <t-tag v-if="detail" :theme="detail.status === 'suspended' ? 'danger' : 'success'" variant="light-outline">
            {{ detail.status === 'suspended' ? $t('admin.tenantSuspended') : $t('admin.tenantActive') }}
          </t-tag>
        </div>
        <p v-if="detail?.description">{{ detail.description }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loadingDetail" @click="loadDetail">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('gov.common.refresh') }}
        </t-button>
      </div>
    </header>

    <section class="admin-card">
      <div class="detail-tabs-head">
        <t-tabs v-model="tab" @change="onTabChange">
          <t-tab-panel v-for="t in tabKeys" :key="t" :value="t" :label="$t(`gov.workspace.tabs.${t}`)" />
        </t-tabs>
      </div>

      <!-- 概览 Tab -->
      <div v-if="tab === 'overview'" class="detail-overview">
        <div v-if="detail" class="admin-stat-grid admin-stat-grid--4">
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('gov.workspace.members') }}</div>
              <div class="admin-stat-card__value">{{ detail.member_count }}</div>
            </div>
          </div>
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('admin.overviewKbs') }}</div>
              <div class="admin-stat-card__value">{{ detail.kb_count }}</div>
            </div>
          </div>
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('admin.docs') }}</div>
              <div class="admin-stat-card__value">{{ detail.knowledge_count }}</div>
            </div>
          </div>
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('admin.overviewAgents') }}</div>
              <div class="admin-stat-card__value">{{ detail.agent_count }}</div>
            </div>
          </div>
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('admin.overviewSkills') }}</div>
              <div class="admin-stat-card__value">{{ detail.skill_count }}</div>
            </div>
          </div>
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('gov.workspace.customModels') }}</div>
              <div class="admin-stat-card__value">{{ detail.custom_model_count }}</div>
            </div>
          </div>
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('gov.workspace.sessions') }}</div>
              <div class="admin-stat-card__value">{{ detail.session_count }}</div>
            </div>
          </div>
          <div class="admin-stat-card">
            <div class="admin-stat-card__body">
              <div class="admin-stat-card__label">{{ $t('gov.workspace.tokens30d') }}</div>
              <div class="admin-stat-card__value">{{ detail.token_count }}</div>
            </div>
          </div>
        </div>

        <div v-if="detail" class="detail-basic-grid">
          <div class="detail-basic-item">
            <span class="detail-basic-item__label">{{ $t('gov.workspace.storage') }}</span>
            <span class="detail-basic-item__value">
              {{ formatAdminBytes(detail.storage_used_bytes) }} /
              {{ formatAdminBytes(detail.storage_quota) }}
            </span>
          </div>
          <div class="detail-basic-item">
            <span class="detail-basic-item__label">{{ $t('gov.workspace.lastActive') }}</span>
            <span class="detail-basic-item__value">{{ detail.last_active_at || '-' }}</span>
          </div>
          <div class="detail-basic-item">
            <span class="detail-basic-item__label">{{ $t('gov.common.createdAt') }}</span>
            <span class="detail-basic-item__value">{{ detail.created_at || '-' }}</span>
          </div>
          <div class="detail-basic-item">
            <span class="detail-basic-item__label">{{ $t('gov.workspace.riskFlags') }}</span>
            <span class="detail-basic-item__value">
              <template v-if="detail.risk_flags?.length">
                <t-tag v-for="flag in detail.risk_flags" :key="flag" theme="warning" variant="light-outline" size="small">
                  {{ riskLabel(flag) }}
                </t-tag>
              </template>
              <template v-else>{{ $t('gov.workspace.riskNone') }}</template>
            </span>
          </div>
        </div>

        <div v-if="detail?.quality" class="detail-quality">
          <h3 class="detail-quality__title">{{ $t('gov.workspace.qualityBlock') }}</h3>
          <div class="detail-quality__grid">
            <div class="detail-quality__item">
              <span>{{ $t('gov.workspace.hitRate') }}</span>
              <strong>{{ formatPercent(detail.quality.hit_rate) }}</strong>
            </div>
            <div class="detail-quality__item">
              <span>{{ $t('gov.workspace.effectiveRate') }}</span>
              <strong>{{ formatPercent(detail.quality.effective_rate) }}</strong>
            </div>
            <div class="detail-quality__item">
              <span>{{ $t('gov.workspace.fallbackRate') }}</span>
              <strong>{{ formatPercent(detail.quality.fallback_rate) }}</strong>
            </div>
            <div class="detail-quality__item">
              <span>{{ $t('gov.workspace.downvoteRate') }}</span>
              <strong>{{ formatPercent(detail.quality.downvote_rate) }}</strong>
            </div>
          </div>
        </div>
        <p v-else class="admin-muted">{{ $t('gov.workspace.qualityNoData') }}</p>
      </div>

      <!-- 产物 Tab -->
      <div v-else class="detail-artifacts">
        <div class="admin-filter-bar admin-filter-bar--spaced">
          <t-input
            v-model="keyword"
            :placeholder="$t('gov.common.keywordPlaceholder')"
            clearable
            style="width: 260px"
            @enter="reloadArtifacts"
            @clear="reloadArtifacts"
          >
            <template #prefix-icon><t-icon name="search" /></template>
          </t-input>
        </div>

        <t-table
          class="admin-table"
          :data="page.items"
          :columns="artifactColumns"
          :loading="loadingArtifacts"
          :empty="$t('gov.common.empty')"
          row-key="id"
          hover
          size="medium"
        />
        <div class="admin-pagination">
          <t-pagination
            v-model="page.current"
            v-model:page-size="pageSize"
            :total="page.total"
            :page-size-options="[20, 50, 100]"
            @change="loadArtifacts"
          />
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import { formatAdminBytes } from '@/utils/adminFormat'
import {
  getWorkspaceDetail,
  listWorkspaceArtifacts,
  type GovWorkspaceDetail,
  type WorkspaceArtifactPage,
} from '@/api/gov'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const tenantId = computed(() => String(route.params.id || ''))

const tabKeys = [
  'overview',
  'knowledge_bases',
  'agents',
  'skills',
  'models',
  'sessions',
  'artifacts',
  'members',
  'usage',
  'quality',
  'audit',
] as const
type TabKey = (typeof tabKeys)[number]

const tab = ref<TabKey>('overview')
const keyword = ref('')
const pageSize = ref(20)
const loadingDetail = ref(false)
const loadingArtifacts = ref(false)
const detail = ref<GovWorkspaceDetail | null>(null)
const page = reactive<{ items: Record<string, any>[]; total: number; current: number }>({
  items: [],
  total: 0,
  current: 1,
})

const ARTIFACT_COLUMNS: Record<string, string[]> = {
  knowledge_bases: ['id', 'name', 'description', 'knowledge_count', 'created_at'],
  agents: ['id', 'name', 'description', 'created_at'],
  skills: ['id', 'name', 'description', 'created_at'],
  models: ['id', 'name', 'model', 'origin', 'platform_enabled', 'created_at'],
  sessions: ['id', 'title', 'knowledge_base_id', 'updated_at'],
  artifacts: ['file_name', 'file_type', 'file_size', 'session_id', 'created_at'],
  members: ['user_id', 'role', 'status', 'joined_at'],
  usage: ['stat_date', 'resource_kind', 'resource_id', 'session_count', 'message_count', 'token_count'],
  quality: ['id', 'type', 'severity', 'status', 'title', 'assignee', 'created_at'],
  audit: ['id', 'actor_user_id', 'action', 'target_type', 'target_id', 'outcome', 'created_at'],
}

function columnTitle(key: string): string {
  const map: Record<string, string> = {
    id: 'ID',
    name: t('gov.common.name'),
    description: t('gov.skillCatalog.description'),
    knowledge_count: t('gov.workspace.colDocs'),
    created_at: t('gov.common.createdAt'),
    updated_at: t('gov.common.updatedAt'),
    model: 'Model',
    origin: t('gov.workspace.colOrigin'),
    platform_enabled: t('gov.common.status'),
    title: t('gov.workspace.colTitle'),
    knowledge_base_id: t('admin.overviewKbs'),
    file_name: t('gov.workspace.colTitle'),
    file_type: t('gov.common.type'),
    file_size: t('gov.workspace.storage'),
    session_id: t('gov.workspace.sessions'),
    user_id: 'User ID',
    role: t('gov.workspace.colRole'),
    status: t('gov.workspace.colStatus'),
    joined_at: t('gov.workspace.colJoined'),
    stat_date: t('gov.workspace.colStatDate'),
    resource_kind: t('gov.common.type'),
    resource_id: 'Resource ID',
    session_count: t('gov.workspace.sessions'),
    message_count: 'Message',
    token_count: t('gov.workspace.colTokens'),
    type: t('gov.common.type'),
    severity: t('gov.workspace.colSeverity'),
    assignee: t('gov.workspace.colAssignee'),
    actor_user_id: t('gov.issues.assignee'),
    action: t('gov.workspace.colAction'),
    target_type: t('gov.common.type'),
    target_id: 'Target ID',
    outcome: t('gov.common.status'),
  }
  return map[key] || key
}

const artifactColumns = computed(() => {
  const keys = ARTIFACT_COLUMNS[tab.value] || []
  return keys.map((key) => ({
    colKey: key,
    title: columnTitle(key),
    align: 'center' as const,
    ellipsis: true,
  }))
})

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

async function loadDetail() {
  if (!tenantId.value) return
  loadingDetail.value = true
  try {
    detail.value = await getWorkspaceDetail(tenantId.value)
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loadingDetail.value = false
  }
}

async function loadArtifacts() {
  if (tab.value === 'overview' || !tenantId.value) return
  loadingArtifacts.value = true
  try {
    const res: WorkspaceArtifactPage = await listWorkspaceArtifacts(tenantId.value, tab.value, {
      page: page.current,
      page_size: pageSize.value,
      keyword: keyword.value.trim() || undefined,
    })
    page.items = res.items || []
    page.total = res.total || 0
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loadingArtifacts.value = false
  }
}

function reloadArtifacts() {
  page.current = 1
  void loadArtifacts()
}

function onTabChange() {
  keyword.value = ''
  page.current = 1
  page.items = []
  page.total = 0
  void loadArtifacts()
}

function goBack() {
  router.push('/admin/tenants')
}

watch(
  tenantId,
  () => {
    tab.value = 'overview'
    void loadDetail()
  },
  { immediate: true },
)
</script>

<style scoped>
.detail-title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--app-space-2);
}

.detail-tabs-head {
  margin-bottom: var(--app-space-3);
}

.detail-overview {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-4);
}

.detail-basic-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: var(--app-space-3);
}

.detail-basic-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: var(--app-space-3);
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
}

.detail-basic-item__label {
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}

.detail-basic-item__value {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  font-size: var(--app-text-md);
  color: var(--wk-ink);
  word-break: break-all;
}

.detail-quality {
  padding: var(--app-space-3);
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
}

.detail-quality__title {
  margin: 0 0 var(--app-space-2);
  font-size: var(--app-text-md);
  font-weight: 600;
}

.detail-quality__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: var(--app-space-3);
}

.detail-quality__item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);

  strong {
    font-size: var(--app-text-lg);
    color: var(--wk-ink);
  }
}

.admin-pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--app-space-3);
}
</style>
