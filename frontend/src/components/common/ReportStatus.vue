<template>
  <div v-if="failed || loading" :role="failed && !loading ? 'alert' : 'status'" class="flex items-center gap-2 py-2 text-sm" :class="failed && !loading ? 'text-error' : 'text-muted'">
    <span>{{ loading ? t('common.loading') : message || t('common.reportFailed') }}</span>
    <span v-if="stale">{{ t('common.reportStale') }}</span>
    <button v-if="failed && !loading" type="button" class="font-medium underline" @click="$emit('retry')">{{ t('common.refresh') }}</button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ failed: boolean; loading?: boolean; stale?: boolean; message?: string }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>
