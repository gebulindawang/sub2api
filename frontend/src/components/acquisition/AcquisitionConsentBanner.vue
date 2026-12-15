<template>
  <aside
    v-if="prompt.visible"
    class="acquisition-consent"
    role="region"
    :aria-label="text.label"
  >
    <p>{{ text.body }}</p>
    <div class="acquisition-consent__actions">
      <button
        type="button"
        class="acquisition-consent__secondary"
        :disabled="prompt.submitting"
        @click="reject"
      >
        {{ text.reject }}
      </button>
      <button
        type="button"
        class="acquisition-consent__primary"
        :disabled="prompt.submitting"
        @click="accept"
      >
        {{ text.accept }}
      </button>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  acceptAcquisitionConsent,
  acquisitionConsentPrompt as prompt,
  rejectAcquisitionConsent
} from '@/utils/acquisition'

const { locale } = useI18n()
const text = computed(() => {
  const days = prompt.windowDays
  if (locale.value.toLowerCase().startsWith('zh')) {
    return {
      label: 'X 来源统计选择',
      body: `是否允许本站为统计 X 引流效果，在注册时保存本次来源及首次访问时间？关联仅在首次访问后 ${days} 天内有效，报表只展示汇总数据。拒绝不影响登录、注册、第三方登录或支付。`,
      reject: '不允许',
      accept: '允许统计'
    }
  }
  return {
    label: 'X source statistics choice',
    body: `Allow this site to save this campaign source and first-visit time when you register, so we can measure the X referral? The association is valid for ${days} days and reports show aggregates only. Declining does not affect sign-in, registration, third-party login, or payment.`,
    reject: 'Decline',
    accept: 'Allow statistics'
  }
})

async function accept(): Promise<void> {
  await acceptAcquisitionConsent()
}

async function reject(): Promise<void> {
  await rejectAcquisitionConsent()
}
</script>

<style scoped>
.acquisition-consent {
  position: fixed;
  z-index: 80;
  right: 1rem;
  bottom: 1rem;
  left: 1rem;
  display: flex;
  gap: 1rem;
  align-items: center;
  justify-content: space-between;
  max-width: 54rem;
  margin-inline: auto;
  padding: 0.9rem 1rem;
  border: 1px solid var(--ui-border);
  border-radius: 0.9rem;
  background: var(--ui-bg);
  color: var(--ui-text);
  box-shadow: 0 12px 36px rgb(0 0 0 / 18%);
  font-size: 0.875rem;
  line-height: 1.55;
}

.acquisition-consent p {
  margin: 0;
}

.acquisition-consent__actions {
  display: flex;
  flex: none;
  gap: 0.5rem;
}

.acquisition-consent button {
  min-height: 2.25rem;
  padding: 0.4rem 0.8rem;
  border: 1px solid var(--ui-border);
  border-radius: 0.6rem;
  font-weight: 600;
}

.acquisition-consent__primary {
  background: var(--ui-primary);
  color: var(--ui-bg);
}

.acquisition-consent__secondary {
  background: transparent;
  color: var(--ui-text);
}

@media (max-width: 640px) {
  .acquisition-consent {
    align-items: stretch;
    flex-direction: column;
  }

  .acquisition-consent__actions {
    justify-content: flex-end;
  }
}
</style>
