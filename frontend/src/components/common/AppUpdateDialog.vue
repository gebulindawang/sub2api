<script setup lang="ts">
// 「页面已更新，必须刷新」：创建 Key 之类的敏感操作发现页面过期时弹出。
// 不能关：旧页面继续操作多半会失败，让用户先刷新比发一个注定失败的请求更省事。
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppUpdate } from '@/composables/useAppUpdate'
import { useReleaseChangelog } from '@/composables/useReleaseChangelog'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const authStore = useAuthStore()
const { blockingOpen, reloadNow } = useAppUpdate()
const { openChangelog } = useReleaseChangelog()
const canViewChangelog = computed(() => authStore.isAdmin && !authStore.isAdminObserver)

function handleViewChangelog() {
  if (!canViewChangelog.value) return
  void openChangelog({ force: true })
}
</script>

<template>
  <BaseDialog
    :show="blockingOpen"
    :title="t('appUpdate.dialogTitle')"
    :help="t('appUpdate.dialogHint')"
    width="narrow"
    :z-index="70"
    :close-on-escape="false"
    :close-on-click-outside="false"
    :show-close-button="false"
  >
    <p class="text-sm text-muted" data-testid="app-update-dialog-description">
      {{ t('appUpdate.dialogDescription') }}
    </p>
    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <UButton
          v-if="canViewChangelog"
          type="button"
          color="neutral"
          variant="outline"
          icon="i-kubai-sparkles"
          :label="t('appUpdate.whatsNew')"
          data-testid="app-update-dialog-changelog"
          @click="handleViewChangelog"
        />
        <UButton
          type="button"
          size="lg"
          icon="i-kubai-rotate-cw"
          :label="t('appUpdate.dialogAction')"
          data-testid="app-update-dialog-refresh"
          @click="reloadNow"
        />
      </div>
    </template>
  </BaseDialog>
</template>
