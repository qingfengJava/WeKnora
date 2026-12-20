<template>
  <div class="admin-skill-catalog">
    <section class="skill-market">
      <div class="skill-market__head">
        <div class="skill-market__heading">
          <div class="skill-market__title-row">
            <h2 class="skill-market__title">{{ $t('gov.skillCatalog.title') }}</h2>
            <span class="skill-market__count">{{ visibleItems.length }}</span>
          </div>
          <p class="skill-market__subtitle">{{ $t('gov.skillCatalog.subtitle') }}</p>
        </div>
        <div class="skill-market__tools">
          <t-input
            v-model="keyword"
            class="skill-market__search"
            :placeholder="$t('gov.skillCatalog.keywordPlaceholder')"
            clearable
            @enter="load"
            @clear="load"
          >
            <template #prefix-icon><t-icon name="search" /></template>
          </t-input>
          <t-button v-if="canWrite" theme="primary" @click="openCreate">
            <template #icon><t-icon name="add" /></template>
            {{ $t('gov.skillCatalog.create') }}
          </t-button>
        </div>
      </div>

      <div class="skill-market__bar">
        <div class="skill-market__chips" role="tablist" :aria-label="$t('gov.skillCatalog.category')">
          <button
            type="button"
            class="market-chip"
            :class="{ 'is-active': activeCategory === '' }"
            role="tab"
            :aria-selected="activeCategory === ''"
            @click="activeCategory = ''"
          >
            {{ $t('gov.skillCatalog.allCategories') }}
          </button>
          <button
            v-for="cat in categoryOptions"
            :key="cat"
            type="button"
            class="market-chip"
            :class="{ 'is-active': activeCategory === cat }"
            role="tab"
            :aria-selected="activeCategory === cat"
            @click="activeCategory = cat"
          >
            {{ cat }}
          </button>
        </div>
        <div class="skill-market__sort" role="tablist" :aria-label="$t('gov.skillCatalog.sortLabel')">
          <button
            v-for="option in sortOptions"
            :key="option.value"
            type="button"
            class="market-sort"
            :class="{ 'is-active': sortBy === option.value }"
            role="tab"
            :aria-selected="sortBy === option.value"
            @click="sortBy = option.value"
          >
            {{ option.label }}
          </button>
        </div>
      </div>

      <div v-if="loading" class="skill-market__grid">
        <div v-for="n in 8" :key="'sk-' + n" class="skill-tile is-skeleton">
          <div class="skill-tile__skeleton-head">
            <t-skeleton
              animation="gradient"
              :row-col="[[{ width: '40px', height: '40px', type: 'rect' }, { width: '56%', height: '16px' }]]"
            />
          </div>
          <t-skeleton
            animation="gradient"
            :row-col="[{ width: '100%', height: '12px' }, { width: '76%', height: '12px' }]"
          />
        </div>
      </div>

      <div v-else-if="!visibleItems.length" class="admin-empty-state">
        <span class="admin-empty-state__icon"><t-icon name="app" size="24px" /></span>
        <p class="admin-empty-state__title">{{ $t('gov.skillCatalog.empty') }}</p>
        <p class="admin-empty-state__desc">{{ $t('gov.skillCatalog.subtitle') }}</p>
        <div v-if="keyword || activeCategory" class="admin-empty-state__actions">
          <t-button variant="outline" @click="resetFilters">{{ $t('admin.resetFilters') }}</t-button>
        </div>
      </div>

      <div v-else class="skill-market__grid">
        <article v-for="row in visibleItems" :key="row.id" class="skill-tile">
          <div class="skill-tile__top">
            <span class="skill-tile__icon" :style="badgeStyle(row.name)" aria-hidden="true">
              {{ skillInitial(row.name) }}
            </span>
            <div class="skill-tile__title-group">
              <h3 class="skill-tile__title" :title="row.name">{{ row.name }}</h3>
              <span v-if="row.version" class="skill-tile__version">v{{ row.version }}</span>
            </div>
            <t-popup
              :visible="openMenuId === row.id"
              trigger="click"
              placement="bottom-right"
              destroy-on-close
              @visible-change="(visible: boolean) => onRowMenuVisibleChange(row.id, visible)"
            >
              <button
                v-if="canWrite"
                type="button"
                class="skill-tile__more"
                :aria-label="$t('admin.moreActions')"
                @click.stop
              >
                <t-icon name="ellipsis" size="16px" />
              </button>
              <template #content>
                <div class="admin-menu-list">
                  <button type="button" class="admin-menu-item" @click="closeRowMenu(); openEdit(row)">
                    <t-icon name="edit" size="14px" />
                    {{ $t('gov.common.edit') }}
                  </button>
                  <button
                    v-if="row.enabled"
                    type="button"
                    class="admin-menu-item"
                    @click="closeRowMenu(); toggleStatus(row, false)"
                  >
                    <t-icon name="poweroff" size="14px" />
                    {{ $t('gov.skillCatalog.unpublish') }}
                  </button>
                  <button
                    v-else
                    type="button"
                    class="admin-menu-item"
                    @click="closeRowMenu(); toggleStatus(row, true)"
                  >
                    <t-icon name="play-circle" size="14px" />
                    {{ $t('gov.skillCatalog.publish') }}
                  </button>
                  <button type="button" class="admin-menu-item is-danger" @click="closeRowMenu(); remove(row)">
                    <t-icon name="delete" size="14px" />
                    {{ $t('gov.skillCatalog.delete') }}
                  </button>
                </div>
              </template>
            </t-popup>
          </div>

          <p class="skill-tile__desc" :class="{ 'is-empty': !row.description }">
            {{ row.description || $t('admin.noDescription') }}
          </p>

          <div class="skill-tile__footer">
            <div class="skill-tile__meta">
              <span class="skill-tile__category">
                {{ row.category || $t('gov.skillCatalog.uncategorized') }}
              </span>
              <span v-if="row.updated_at" class="skill-tile__date">{{ formatDate(row.updated_at) }}</span>
            </div>
            <t-tag :theme="row.enabled ? 'success' : 'default'" variant="light-outline" size="small">
              {{ row.enabled ? $t('gov.skillCatalog.statusOn') : $t('gov.skillCatalog.statusOff') }}
            </t-tag>
          </div>
        </article>
      </div>
    </section>

    <t-dialog
      v-model:visible="dialog.visible"
      :header="dialog.id ? $t('gov.skillCatalog.edit') : $t('gov.skillCatalog.create')"
      :confirm-btn="{ content: $t('gov.common.save'), loading: submitting }"
      :cancel-btn="$t('gov.common.cancel')"
      width="640px"
      @confirm="submit"
    >
      <div class="catalog-form">
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.skillCatalog.name') }}</span>
          <t-input v-model="dialog.name" :maxlength="100" />
        </div>
        <div class="catalog-form__row">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.skillCatalog.version') }}</span>
            <t-input v-model="dialog.version" :maxlength="30" />
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.skillCatalog.category') }}</span>
            <t-input v-model="dialog.category" :maxlength="50" />
          </div>
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.skillCatalog.description') }}</span>
          <t-textarea v-model="dialog.description" :maxlength="500" />
        </div>
        <div class="admin-field">
          <span class="admin-field__label">{{ $t('gov.skillCatalog.instructions') }}</span>
          <t-textarea v-model="dialog.instructions" :autosize="{ minRows: 3, maxRows: 6 }" />
        </div>
        <div v-if="!dialog.id" class="admin-field">
          <span class="admin-field__label">{{ $t('gov.skillCatalog.sourceCatalogId') }}</span>
          <t-input
            v-model="dialog.source_catalog_id"
            :placeholder="$t('gov.skillCatalog.sourceCatalogPlaceholder')"
          />
        </div>
        <div class="catalog-form__row">
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.skillCatalog.bundleRef') }}</span>
            <t-input v-model="dialog.bundle_ref" />
          </div>
          <div class="admin-field">
            <span class="admin-field__label">{{ $t('gov.skillCatalog.bundleSha256') }}</span>
            <t-input v-model="dialog.bundle_sha256" />
          </div>
        </div>
      </div>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { useAdminAccessStore } from '@/stores/adminAccess'
import {
  createPlatformSkillCatalog,
  deletePlatformSkillCatalog,
  listPlatformSkillCatalog,
  setPlatformSkillCatalogStatus,
  updatePlatformSkillCatalog,
  type GovPlatformSkill,
} from '@/api/gov'

type SkillSort = 'default' | 'latest' | 'name'

const SKILL_BADGE_HUES = [
  '#366ef4', '#0594fa', '#00a870', '#8e56dd', '#e37318', '#d6418f', '#5b5bd6', '#b07b3b',
]

const { t } = useI18n()
const access = useAdminAccessStore()
const canWrite = computed(() => access.has('admin.skill.write'))

const loading = ref(false)
const submitting = ref(false)
const keyword = ref('')
const items = ref<GovPlatformSkill[]>([])
const activeCategory = ref('')
const sortBy = ref<SkillSort>('default')
const openMenuId = ref<string | null>(null)

function onRowMenuVisibleChange(rowId: string, visible: boolean) {
  if (visible) {
    openMenuId.value = rowId
    return
  }
  if (openMenuId.value === rowId) openMenuId.value = null
}

function closeRowMenu() {
  openMenuId.value = null
}

const sortOptions = computed<{ value: SkillSort; label: string }[]>(() => [
  { value: 'default', label: t('gov.skillCatalog.sortDefault') },
  { value: 'latest', label: t('gov.skillCatalog.sortLatest') },
  { value: 'name', label: t('gov.skillCatalog.sortName') },
])

const categoryOptions = computed(() => {
  const seen = new Set<string>()
  for (const item of items.value) {
    const category = (item.category || '').trim()
    if (category) seen.add(category)
  }
  return Array.from(seen)
})

const visibleItems = computed(() => {
  const filtered = activeCategory.value
    ? items.value.filter(item => (item.category || '').trim() === activeCategory.value)
    : items.value
  const list = [...filtered]
  if (sortBy.value === 'latest') {
    list.sort((a, b) => (Date.parse(b.updated_at || '') || 0) - (Date.parse(a.updated_at || '') || 0))
  } else if (sortBy.value === 'name') {
    list.sort((a, b) => (a.name || '').localeCompare(b.name || ''))
  }
  return list
})

const dialog = reactive({
  visible: false,
  id: '',
  name: '',
  version: '',
  category: '',
  description: '',
  instructions: '',
  source_catalog_id: '',
  bundle_ref: '',
  bundle_sha256: '',
})

function skillInitial(name: string): string {
  const ch = Array.from((name || '').replace(/^[^\p{L}\p{N}]+/u, ''))[0] || '?'
  return ch.toUpperCase()
}

function badgeStyle(name: string): Record<string, string> {
  let hash = 0
  for (const ch of name || '') hash = (hash * 31 + ch.codePointAt(0)!) >>> 0
  return { '--skill-hue': SKILL_BADGE_HUES[hash % SKILL_BADGE_HUES.length] }
}

function formatDate(value?: string): string {
  if (!value) return ''
  return value.slice(0, 10)
}

function resetDialog() {
  dialog.id = ''
  dialog.name = ''
  dialog.version = ''
  dialog.category = ''
  dialog.description = ''
  dialog.instructions = ''
  dialog.source_catalog_id = ''
  dialog.bundle_ref = ''
  dialog.bundle_sha256 = ''
}

function resetFilters() {
  keyword.value = ''
  activeCategory.value = ''
  void load()
}

async function load() {
  loading.value = true
  try {
    items.value = (await listPlatformSkillCatalog(keyword.value.trim())) || []
    if (activeCategory.value && !categoryOptions.value.includes(activeCategory.value)) {
      activeCategory.value = ''
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.loadFailed'))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  resetDialog()
  dialog.visible = true
}

function openEdit(row: GovPlatformSkill) {
  resetDialog()
  dialog.id = row.id
  dialog.name = row.name || ''
  dialog.version = row.version || ''
  dialog.category = row.category || ''
  dialog.description = row.description || ''
  dialog.instructions = row.instructions || ''
  dialog.bundle_ref = row.bundle_ref || ''
  dialog.bundle_sha256 = row.bundle_sha256 || ''
  dialog.visible = true
}

async function submit() {
  if (!dialog.name.trim()) {
    MessagePlugin.warning(t('gov.skillCatalog.name'))
    return
  }
  submitting.value = true
  try {
    const payload = {
      name: dialog.name.trim(),
      version: dialog.version.trim(),
      category: dialog.category.trim(),
      description: dialog.description.trim(),
      instructions: dialog.instructions.trim(),
      source_catalog_id: dialog.id ? undefined : dialog.source_catalog_id.trim() || undefined,
      bundle_ref: dialog.bundle_ref.trim() || undefined,
      bundle_sha256: dialog.bundle_sha256.trim() || undefined,
    }
    if (dialog.id) {
      await updatePlatformSkillCatalog(dialog.id, payload)
      MessagePlugin.success(t('gov.skillCatalog.saveSuccess'))
    } else {
      await createPlatformSkillCatalog(payload)
      MessagePlugin.success(t('gov.skillCatalog.createSuccess'))
    }
    dialog.visible = false
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  } finally {
    submitting.value = false
  }
}

async function toggleStatus(row: GovPlatformSkill, enabled: boolean) {
  try {
    await setPlatformSkillCatalogStatus(row.id, enabled)
    MessagePlugin.success(t('gov.skillCatalog.saveSuccess'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  }
}

async function remove(row: GovPlatformSkill) {
  try {
    await deletePlatformSkillCatalog(row.id)
    MessagePlugin.success(t('gov.skillCatalog.deleteSuccess'))
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('admin.operationFailed'))
  }
}

onMounted(load)

defineExpose({ load })
</script>

<style scoped>
.skill-market {
  padding: var(--app-space-5) var(--app-space-6) var(--app-space-6);
  background: var(--wk-surface);
  border-radius: var(--app-radius-xl);
  box-shadow: var(--wk-shadow-2);
}

.skill-market__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--app-space-4);
  flex-wrap: wrap;
}

.skill-market__heading {
  min-width: 0;
}

.skill-market__title-row {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
}

.skill-market__title {
  margin: 0;
  font-size: var(--app-text-xl);
  font-weight: 700;
  color: var(--wk-ink);
}

.skill-market__count {
  padding: 1px 8px;
  border-radius: var(--app-radius-md);
  background: var(--wk-surface-sunken);
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
}

.skill-market__subtitle {
  margin: 4px 0 0;
  font-size: var(--app-text-sm);
  color: var(--wk-text-muted);
}

.skill-market__tools {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
  flex-wrap: wrap;
}

.skill-market__search {
  width: 240px;
}

.skill-market__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-3);
  margin-top: var(--app-space-4);
  padding-bottom: var(--app-space-3);
  border-bottom: 1px solid var(--wk-border);
}

.skill-market__chips {
  display: flex;
  align-items: center;
  gap: var(--app-space-1);
  min-width: 0;
  overflow-x: auto;
  padding-bottom: 2px;
}

.market-chip {
  height: 30px;
  padding: 0 12px;
  border: none;
  border-radius: var(--app-radius-md);
  background: transparent;
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  white-space: nowrap;
  cursor: pointer;
  transition: background var(--app-motion-base) ease, color var(--app-motion-base) ease;
}

.market-chip:hover {
  background: var(--wk-surface-sunken);
  color: var(--wk-ink);
}

.market-chip.is-active {
  background: var(--wk-surface-sunken);
  color: var(--wk-ink);
  font-weight: 600;
}

.skill-market__sort {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
  padding: 2px;
  border-radius: var(--app-radius-md);
  background: var(--wk-surface-sunken);
}

.market-sort {
  height: 26px;
  padding: 0 10px;
  border: none;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--wk-text-muted);
  font-size: var(--app-text-sm);
  white-space: nowrap;
  cursor: pointer;
  transition: background var(--app-motion-base) ease, color var(--app-motion-base) ease;
}

.market-sort.is-active {
  background: var(--wk-surface);
  color: var(--wk-ink);
  font-weight: 600;
  box-shadow: var(--wk-shadow-1);
}

.skill-market__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 228px), 1fr));
  gap: var(--app-space-3);
  margin-top: var(--app-space-4);
}

.skill-tile {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 166px;
  padding: 14px;
  border: 1px solid var(--wk-border);
  border-radius: var(--app-radius-lg);
  background: var(--wk-surface);
  transition:
    border-color var(--app-motion-base) ease,
    box-shadow var(--app-motion-base) ease,
    transform var(--app-motion-base) ease;
}

.skill-tile:not(.is-skeleton):hover {
  border-color: color-mix(in srgb, var(--wk-primary) 32%, var(--wk-border));
  box-shadow: var(--wk-shadow-2);
  transform: translateY(-1px);
}

.skill-tile.is-skeleton {
  gap: 12px;
}

.skill-tile__skeleton-head {
  width: 100%;
}

.skill-tile__top {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.skill-tile__icon {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: var(--app-radius-md);
  background: color-mix(in srgb, var(--skill-hue, var(--wk-primary)) 12%, var(--wk-surface));
  color: var(--skill-hue, var(--wk-primary));
  font-size: var(--app-text-md);
  font-weight: 700;
  line-height: 1;
  user-select: none;
}

.skill-tile__title-group {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.skill-tile__title {
  margin: 0;
  font-size: var(--app-text-md);
  font-weight: 600;
  line-height: 1.35;
  color: var(--wk-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.skill-tile__version {
  font-size: var(--app-text-xs);
  color: var(--wk-text-muted);
}

.skill-tile__more {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: none;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--wk-text-muted);
  cursor: pointer;
  transition: background var(--app-motion-base) ease, color var(--app-motion-base) ease;
}

.skill-tile__more:hover {
  background: var(--wk-surface-sunken);
  color: var(--wk-ink);
}

.skill-tile__desc {
  flex: 1;
  margin: 10px 0;
  font-size: var(--app-text-sm);
  line-height: 1.55;
  color: var(--wk-text-muted);
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
}

.skill-tile__desc.is-empty {
  opacity: 0.72;
}

.skill-tile__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--wk-border);
}

.skill-tile__meta {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: var(--app-text-xs);
  color: var(--wk-text-muted);
}

.skill-tile__category {
  max-width: 92px;
  padding: 1px 7px;
  border-radius: var(--app-radius-sm);
  background: var(--wk-surface-sunken);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.skill-tile__date {
  white-space: nowrap;
}

.catalog-form {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
}

.catalog-form__row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--app-space-3);
}

@media (max-width: 720px) {
  .skill-market {
    padding: var(--app-space-4);
  }

  .skill-market__tools,
  .skill-market__search {
    width: 100%;
  }

  .skill-market__bar {
    flex-direction: column;
    align-items: flex-start;
  }

  .skill-market__sort {
    align-self: flex-end;
  }
}

@media (prefers-reduced-motion: reduce) {
  .market-chip,
  .market-sort,
  .skill-tile,
  .skill-tile__more {
    transition: none;
  }

  .skill-tile:not(.is-skeleton):hover {
    transform: none;
  }
}
</style>
