<template>
  <div class="about-content">
    <div class="about-appname">TIMDFT</div>
    <p class="about-desc">{{ t('settings.aboutDesc') }}</p>
    <div class="about-version">
      {{ t('settings.version') }}: {{ updateCheck.updateInfo?.current || '...' }}
    </div>
    <div class="about-links">
      <a href="#" class="about-link" @click.prevent="openExternalUrl('https://github.com/junzhoublog/timdft#readme')">
        <BookOpen :size="14" class="about-link-icon" />
        {{ t('settings.userManual') }}
      </a>
      <a href="#" class="about-link" @click.prevent="openExternalUrl('https://github.com/junzhoublog/timdft')">
        <GitHubLogo class="about-link-icon" />
        GitHub
      </a>
    </div>
    <!-- In-app update download is desktop-only; mobile updates via APK and
         server (Docker) deployments update by pulling a new image, so the
         update UI stays hidden there (the backend refuses the calls). -->
    <div v-if="!isMobile && !webServerMode" class="about-update-actions">
      <el-button :loading="updateCheck.checking" @click="handleCheckUpdate">
        {{ updateCheck.checking ? t('settings.checking') : t('settings.checkUpdate') }}
      </el-button>
    </div>
    <div v-if="!isMobile && !webServerMode" class="about-auto-check">
      <el-checkbox v-model="updateCheck.autoCheck">
        {{ t('settings.autoCheckUpdate') }}
      </el-checkbox>
    </div>
    <div v-if="!isMobile && !webServerMode" class="about-update-source">
      <span class="about-update-source-label">{{ t('settings.updateSource') }}</span>
      <el-select
        v-model="updateCheck.source"
        size="small"
        class="about-update-source-select"
        @change="(v: 'github') => updateCheck.setSource(v)"
      >
        <el-option :label="t('settings.updateSourceGithub')" value="github" />
      </el-select>
    </div>
  </div>
</template>

<script setup lang="ts">
// 关于面板：从 SettingsTab.vue 拆出的自包含区块（版本 / 链接 / 应用内更新）。
// updateCheck 由父组件注入，保证与 UpdateDialog 的自动检查共用同一实例。
import { BookOpen } from '@lucide/vue'
import { useI18n } from '../i18n'
import { useUpdateCheck } from '../composables/useUpdateCheck'
import { openExternalUrl } from '../services/webSftpBridge'
import GitHubLogo from './icons/GitHubLogo.vue'

const props = defineProps<{
  updateCheck: ReturnType<typeof useUpdateCheck>
  isMobile: boolean
  webServerMode: boolean
}>()

const { t } = useI18n()
const handleCheckUpdate = () => props.updateCheck.checkForUpdate(true)
</script>

<style scoped>
.about-content {
  text-align: left;
  padding: 1.25rem 0;
}
.about-appname {
  font-size: 1.75rem;
  font-weight: 700;
  color: var(--text-primary);
  margin-bottom: 0.75rem;
}
.about-desc {
  font-size: 0.875rem;
  color: var(--text-secondary);
  margin: 0 0 1.5rem 0;
  line-height: 1.6;
  max-width: 25rem;
}
.about-version {
  font-size: 0.75rem;
  color: var(--text-muted);
  font-family: var(--font-mono);
}
.about-links {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  margin-top: 0.75rem;
}
.about-link {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  font-size: 0.75rem;
  color: var(--accent);
  text-decoration: none;
  transition: opacity 0.12s ease;
}
.about-link:hover {
  opacity: 0.8;
  text-decoration: underline;
}
.about-link-icon {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
  opacity: 0.7;
}
.about-update-actions {
  margin-top: 1.25rem;
}
.about-auto-check {
  margin-top: 0.75rem;
  font-size: 0.8125rem;
  font-family: var(--font-ui);
}
.about-update-source {
  margin-top: 0.625rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.8125rem;
  font-family: var(--font-ui);
}
.about-update-source-select {
  width: 11.875rem;
}
</style>
