<template>
  <section v-if="status.enabled" class="acquisition-privacy" aria-labelledby="acquisition-privacy-title">
    <h2 id="acquisition-privacy-title">{{ text.title }}</h2>
    <p>{{ statusText }}</p>
    <button
      v-if="status.state !== 'denied'"
      type="button"
      :disabled="busy"
      @click="withdraw"
    >
      {{ text.withdraw }}
    </button>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getAcquisitionStatus,
  withdrawAcquisitionConsent,
  type AcquisitionStatus
} from '@/utils/acquisition'

const { locale } = useI18n()
const busy = ref(false)
const status = reactive<AcquisitionStatus>({
  enabled: false,
  windowDays: 30,
  state: ''
})
const zh = computed(() => locale.value.toLowerCase().startsWith('zh'))
const text = computed(() =>
  zh.value
    ? {
        title: 'X 来源统计',
        granted: `已允许本站保存活动来源及首次访问时间，有效期为 ${status.windowDays} 天。`,
        pending: '尚未作出选择。关闭后，此浏览器不会用于后续来源归因。',
        denied: '已关闭。此浏览器不会保存新的来源标记，已有的浏览器标记已清除。',
        withdraw: '关闭来源统计'
      }
    : {
        title: 'X source statistics',
        granted: `This site may save the campaign source and first-visit time for ${status.windowDays} days.`,
        pending: 'No choice has been made. Turning this off prevents later source attribution from this browser.',
        denied: 'Turned off. This browser will not save a new source marker, and its existing marker has been cleared.',
        withdraw: 'Turn off source statistics'
      }
)
const statusText = computed(() => {
  if (status.state === 'granted') return text.value.granted
  if (status.state === 'denied') return text.value.denied
  return text.value.pending
})

onMounted(async () => {
  Object.assign(status, await getAcquisitionStatus())
})

async function withdraw(): Promise<void> {
  busy.value = true
  const ok = await withdrawAcquisitionConsent()
  if (ok) status.state = 'denied'
  busy.value = false
}
</script>

<style scoped>
.acquisition-privacy {
  margin-top: 1.5rem;
  padding: 1rem 1.25rem;
  border: 1px solid var(--ui-border);
  border-radius: 0.75rem;
  background: color-mix(in oklab, var(--ui-bg) 92%, transparent);
}

.acquisition-privacy h2 {
  margin: 0 0 0.5rem;
  font-size: 1rem;
  font-weight: 700;
}

.acquisition-privacy p {
  margin: 0;
  color: var(--ui-text-muted);
  font-size: 0.875rem;
}

.acquisition-privacy button {
  margin-top: 0.75rem;
  padding: 0.4rem 0.75rem;
  border: 1px solid var(--ui-border);
  border-radius: 0.55rem;
  font-weight: 600;
}
</style>
