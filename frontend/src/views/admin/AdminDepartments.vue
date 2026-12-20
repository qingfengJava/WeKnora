<template>
  <div class="admin-departments">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.menuDepartments') }}</h1>
        <p>{{ $t('admin.departmentsSubtitle') }}</p>
      </div>
      <div class="admin-page-actions">
        <t-button variant="outline" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" /></template>
          {{ $t('admin.refresh') }}
        </t-button>
      </div>
    </header>

    <section class="admin-stat-grid depts-kpi-grid">
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon"><t-icon name="building" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.departmentsTotal') }}</div>
          <div class="admin-stat-card__value">{{ items.length }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="usergroup" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.departmentsMembers') }}</div>
          <div class="admin-stat-card__value">{{ totalMembers }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-neutral"><t-icon name="book" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.departmentsKbShares') }}</div>
          <div class="admin-stat-card__value">{{ totalKbShares }}</div>
        </div>
      </div>
      <div class="admin-stat-card">
        <span class="admin-stat-card__icon is-gold"><t-icon name="app" size="20px" /></span>
        <div class="admin-stat-card__body">
          <div class="admin-stat-card__label">{{ $t('admin.departmentsAgentShares') }}</div>
          <div class="admin-stat-card__value">{{ totalAgentShares }}</div>
        </div>
      </div>
    </section>

    <div v-if="loading && !items.length" class="admin-card-grid">
      <div v-for="n in 6" :key="'dp-sk-' + n" class="admin-entity-card is-skeleton">
        <div class="admin-entity-card__skeleton-head">
          <t-skeleton
            animation="gradient"
            :row-col="[[{ width: '36px', height: '36px', type: 'rect' }, { width: '50%', height: '18px' }]]"
          />
        </div>
        <t-skeleton
          animation="gradient"
          :row-col="[{ width: '100%', height: '14px' }, { width: '64%', height: '14px' }]"
        />
      </div>
    </div>

    <div v-else-if="!items.length" class="admin-empty-state">
      <span class="admin-empty-state__icon"><t-icon name="building" size="24px" /></span>
      <p class="admin-empty-state__title">{{ $t('admin.empty') }}</p>
      <p class="admin-empty-state__desc">{{ $t('admin.departmentsSubtitle') }}</p>
    </div>

    <div v-else class="admin-card-grid">
      <article v-for="org in items" :key="org.organization_id" class="admin-entity-card">
        <div class="admin-entity-card__head">
          <span class="admin-entity-card__avatar" aria-hidden="true">
            <t-icon name="building" size="18px" />
          </span>
          <div class="admin-entity-card__heading">
            <div class="admin-entity-card__title-row">
              <h3 class="admin-entity-card__title" :title="org.name">{{ org.name }}</h3>
            </div>
            <div class="admin-entity-card__meta">
              <span>{{ org.department_path || org.department_id }}</span>
            </div>
          </div>
        </div>

        <p class="admin-entity-card__desc" :class="{ 'is-empty': !org.department_id }">
          {{ org.department_id || '-' }}
        </p>

        <div class="admin-entity-card__footer">
          <div class="admin-entity-card__stats">
            <span class="admin-entity-card__stat">
              <t-icon name="usergroup" size="14px" />
              {{ $t('admin.departmentsColMembers') }} <strong>{{ org.member_count ?? 0 }}</strong>
            </span>
            <span class="admin-entity-card__stat">
              <t-icon name="book" size="14px" />
              {{ $t('admin.departmentsKbShares') }} <strong>{{ org.kb_share_count ?? 0 }}</strong>
            </span>
            <span class="admin-entity-card__stat">
              <t-icon name="app" size="14px" />
              {{ $t('admin.departmentsAgentShares') }} <strong>{{ org.agent_share_count ?? 0 }}</strong>
            </span>
          </div>
        </div>
      </article>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { listAdminDeptOrgs, type AdminDeptOrg } from '@/api/admin'

const { t } = useI18n()
const loading = ref(false)
const items = ref<AdminDeptOrg[]>([])

const totalMembers = computed(() => items.value.reduce((sum, it) => sum + (it.member_count ?? 0), 0))
const totalKbShares = computed(() => items.value.reduce((sum, it) => sum + (it.kb_share_count ?? 0), 0))
const totalAgentShares = computed(() => items.value.reduce((sum, it) => sum + (it.agent_share_count ?? 0), 0))

async function load() {
  loading.value = true
  try {
    items.value = await listAdminDeptOrgs()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.depts-kpi-grid {
  margin-bottom: var(--app-space-4);
}
</style>
