<template>
  <div class="admin-settings">
    <header class="admin-page-header">
      <div>
        <h1>{{ $t('admin.navSettings') }}</h1>
        <p>{{ $t('system.globalSettings.description') }}</p>
      </div>
    </header>
    <section class="admin-card">
      <SystemSettings />
    </section>
  </div>
</template>

<script setup lang="ts">
import SystemSettings from '@/views/system/SystemSettings.vue'
</script>
