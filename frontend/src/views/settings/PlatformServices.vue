<template>
  <div class="platform-services">
    <div class="section-header">
      <h2>{{ t('gov.platformServices.title') }}</h2>
      <p class="section-description">{{ t('gov.platformServices.desc') }}</p>
    </div>

    <div class="platform-services__grid">
      <div v-for="item in serviceItems" :key="item.key" class="platform-services__card">
        <div class="platform-services__card-head">
          <t-icon :name="item.icon" size="20px" />
          <span class="platform-services__card-title">{{ item.title }}</span>
        </div>
        <p class="platform-services__card-desc">{{ item.desc }}</p>
        <t-tag theme="default" variant="light" size="small">
          <t-icon name="lock-on" size="12px" style="margin-right: 4px" />
          {{ t('gov.platformServices.unifiedHint') }}
        </t-tag>
      </div>
    </div>

    <div class="platform-services__footer">
      <t-alert theme="info" :close="false">{{ t('gov.platformServices.adminConsoleHint') }}</t-alert>
      <t-button v-if="canOpenAdmin" theme="primary" variant="outline" @click="openAdmin">
        {{ t('gov.platformServices.adminConsole') }}
      </t-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const authStore = useAuthStore()
const router = useRouter()

const canOpenAdmin = computed(() => Boolean((authStore as any).isSystemAdmin))

const serviceItems = computed(() => [
  { key: 'vectorstore', icon: 'cloud', title: t('gov.platformServices.vectorStore'), desc: t('gov.platformServices.vectorStoreDesc') },
  { key: 'storage', icon: 'folder', title: t('gov.platformServices.storage'), desc: t('gov.platformServices.storageDesc') },
  { key: 'parser', icon: 'file-copy', title: t('gov.platformServices.parser'), desc: t('gov.platformServices.parserDesc') },
  { key: 'ollama', icon: 'server', title: t('gov.platformServices.ollama'), desc: t('gov.platformServices.ollamaDesc') },
  { key: 'weknoracloud', icon: 'link', title: t('gov.platformServices.weknoraCloud'), desc: t('gov.platformServices.weknoraCloudDesc') },
])

function openAdmin() {
  router.push('/admin')
  const el = document.querySelector('.settings-page__close, .settings-close, [aria-label="close"]') as HTMLElement | null
  el?.click()
}
</script>

<style scoped>
.platform-services__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 12px;
  margin-top: 16px;
}

.platform-services__card {
  border: 1px solid var(--td-component-border);
  border-radius: var(--td-radius-medium);
  padding: 16px;
  background: var(--td-bg-color-container);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.platform-services__card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  color: var(--td-text-color-primary);
}

.platform-services__card-desc {
  margin: 0;
  font-size: var(--app-text-sm);
  line-height: 1.5;
  color: var(--td-text-color-secondary);
  flex: 1;
}

.platform-services__footer {
  margin-top: 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  align-items: flex-start;
}
</style>
