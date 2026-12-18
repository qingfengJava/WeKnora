<template>
  <div class="admin-empty">
    <t-icon name="queue" size="32px" />
    <p class="admin-empty__title">{{ $t(titleKey) }}</p>
    <p class="admin-empty__desc">{{ $t('admin.placeholder') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()

const titleKeyByRoute: Record<string, string> = {
  adminOverview: 'admin.navOverview',
  adminBindings: 'admin.navBindings',
  adminAudit: 'admin.navAudit',
  adminTenants: 'admin.navTenants',
}

const titleKey = computed(() => titleKeyByRoute[route.name as string] ?? 'admin.consoleTitle')
</script>
