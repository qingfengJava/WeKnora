<template>
  <aside class="roles-rail admin-card">
    <div class="roles-rail__head">
      <span class="roles-rail__title">{{ $t('admin.roleListTitle') }}</span>
      <span class="admin-count">{{ roles.length }}</span>
    </div>
    <t-input v-model="roleKeyword" size="small" clearable :placeholder="$t('admin.roleSearchPlaceholder')">
      <template #prefix-icon><t-icon name="search" /></template>
    </t-input>
    <div class="roles-rail__list">
      <template v-if="loading && !roles.length">
        <span v-for="i in 3" :key="i" class="admin-skeleton roles-rail__skeleton" />
      </template>
      <button
        v-for="role in filteredRoles"
        :key="role.code"
        type="button"
        class="roles-rail__item"
        :class="{ 'is-active': role.code === selectedCode }"
        @click="emit('select', role.code)"
      >
        <span class="roles-rail__name">{{ role.name }}</span>
        <span class="roles-rail__meta">
          <t-tag size="small" :theme="role.is_builtin ? 'primary' : 'default'" variant="light">
            {{ role.is_builtin ? $t('admin.builtin') : $t('admin.customRole') }}
          </t-tag>
          <span class="roles-rail__count">{{ role.user_count }}</span>
        </span>
      </button>
      <div v-if="!loading && !filteredRoles.length" class="admin-muted roles-rail__empty">
        {{ $t('admin.empty') }}
      </div>
    </div>
    <t-button v-if="canWrite" theme="primary" variant="outline" block @click="emit('create')">
      <template #icon><t-icon name="add" /></template>
      {{ $t('admin.roleCreate') }}
    </t-button>
  </aside>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type { PlatformRole } from '@/api/admin'

const props = defineProps<{
  roles: PlatformRole[]
  loading: boolean
  selectedCode: string
  canWrite: boolean
}>()

const emit = defineEmits<{
  (e: 'select', code: string): void
  (e: 'create'): void
}>()

const roleKeyword = ref('')

const filteredRoles = computed(() => {
  const text = roleKeyword.value.trim().toLowerCase()
  if (!text) return props.roles
  return props.roles.filter(
    (role) => role.name.toLowerCase().includes(text) || role.code.toLowerCase().includes(text),
  )
})
</script>

<style scoped>
.roles-rail {
  position: sticky;
  top: var(--app-space-2);
  display: flex;
  flex-direction: column;
  gap: var(--app-space-3);
  padding: var(--app-space-5) var(--app-space-6);
}

.roles-rail__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: var(--app-space-8);
}

.roles-rail__title {
  color: var(--wk-ink);
  font-size: var(--app-text-base);
  font-weight: 600;
}

.roles-rail__list {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-1);
  max-height: clamp(240px, calc(100svh - 360px), 560px);
  overflow-y: auto;
}

.roles-rail__skeleton {
  height: 40px;
}

.roles-rail__item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-2);
  width: 100%;
  min-height: 40px;
  padding: var(--app-space-1) var(--app-space-3);
  border: 0;
  border-radius: var(--app-radius-md);
  background: transparent;
  color: var(--wk-text);
  font-family: inherit;
  font-size: var(--app-text-base);
  text-align: left;
  cursor: pointer;
  transition: background-color var(--app-motion-instant) var(--wk-ease-standard);
}

.roles-rail__item:hover {
  background: var(--wk-surface-sunken);
}

.roles-rail__item.is-active,
.roles-rail__item.is-active:hover {
  background: var(--wk-primary);
  color: #ffffff;
}

.roles-rail__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.roles-rail__meta {
  display: inline-flex;
  align-items: center;
  gap: var(--app-space-2);
  flex-shrink: 0;
}

.roles-rail__count {
  font-size: var(--app-text-sm);
  font-variant-numeric: tabular-nums;
}

.roles-rail__empty {
  padding: var(--app-space-3);
  text-align: center;
}

@media (max-width: 1024px) {
  .roles-rail {
    position: static;
  }

  .roles-rail__list {
    max-height: 240px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .roles-rail__item {
    transition: none;
  }
}
</style>