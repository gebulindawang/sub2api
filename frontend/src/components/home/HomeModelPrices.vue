<template>
  <section id="home-models" class="wrap section-block" data-home-chapter data-testid="home-status" tabindex="-1" aria-labelledby="price-title">
    <div class="title-row">
      <h2 id="price-title">{{ t('home.landing.models') }}</h2>
      <RouterLink :to="search ? { path: '/model-plaza', query: { q: search } } : '/model-plaza'">
        {{ search ? t('home.landing.seeResults') : t('home.landing.allModels') }} <Icon name="arrowRight" size="sm" />
      </RouterLink>
    </div>
    <div v-if="search" class="filters" aria-live="polite">
      <button @click="$emit('clear')">
        {{ search }} <Icon name="x" size="sm" /> {{ t('home.landing.clear') }}
      </button>
    </div>
    <div v-else-if="categories.length" class="filters">
      <button
        v-for="category in categories"
        :key="category"
        :aria-pressed="selected === category"
        @click="active = category"
      >{{ t('home.landing.' + category) }}</button>
    </div>
    <div v-if="failed" class="message">
      {{ t('home.landing.loadFailed') }}
      <button @click="$emit('retry')">{{ t('home.landing.retry') }}</button>
    </div>
    <p v-else-if="!plaza" class="message" role="status">{{ t('common.loading') }}</p>
    <p v-else-if="!preview.length" class="message" role="status">{{ search ? t('home.landing.noSearchResult') : t('home.landing.empty') }}</p>
    <div v-else data-testid="home-pricing-preview">
      <div class="price-grid columns">
        <span>{{ t('home.pricing.model') }}</span>
        <template v-if="hasTokens">
          <span>{{ t('home.landing.input') }}</span>
          <span>{{ t('home.landing.output') }}</span>
        </template>
        <span v-else class="unit-price">{{ t('home.landing.perUnit') }}</span>
        <span class="rate">{{ t('home.landing.rate') }}</span>
      </div>
      <RouterLink v-for="row in preview" :key="row.name" :to="{ path: '/model-plaza', query: { q: row.name } }" class="price-grid model-row">
        <span class="model-name"><PlatformIcon :platform="row.platform" size="md" />{{ row.name }}</span>
        <template v-if="row.token">
          <span>{{ row.input }}</span>
          <span>{{ row.output }}</span>
        </template>
        <span v-else class="unit-price">{{ row.input }} {{ t('home.landing.' + row.unit) }}</span>
        <span class="rate">
          <span>{{ row.token ? t('home.landing.perMillion') : '' }}</span>
          <Icon name="chevronRight" size="sm" />
        </span>
      </RouterLink>
      <p class="footnote">{{ hasTokens ? t('home.landing.priceNote') : t('home.landing.requestNote') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ModelPlazaGroup, ModelPlazaResponse, PlazaModel } from '@/api/modelPlaza'
import type { GroupPlatform } from '@/types'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { getDeepSeekToolSpec, matchesDeepSeekToolQuery } from '@/utils/deepseekTools'
import { formatScaled, resolveIntervalPrices } from '@/utils/pricing'

const props = defineProps<{ plaza: ModelPlazaResponse | null; search: string; failed: boolean }>()
defineEmits<{ clear: []; retry: [] }>()
const { t } = useI18n()
const categoryOrder = ['text', 'image', 'video', 'other'] as const
type Category = typeof categoryOrder[number]
const active = ref<Category>('text')

function categoryOf(model: PlazaModel): Category {
  const mode = model.pricing?.billing_mode
  const outputs = model.output_modalities ?? []
  if (mode === 'video' || outputs.includes('video')) return 'video'
  if (mode === 'image' || outputs.includes('image')) return 'image'
  if (mode === 'per_request' || outputs.includes('audio') || getDeepSeekToolSpec(model.name)) return 'other'
  return 'text'
}

function priceRow(group: ModelPlazaGroup, model: PlazaModel) {
  const pricing = model.pricing
  const mode = pricing?.billing_mode ?? 'token'
  const tool = getDeepSeekToolSpec(model.name)
  let rate = group.user_rate_multiplier ?? group.rate_multiplier ?? 1
  if (mode === 'image' && group.image_rate_independent) rate = group.image_rate_multiplier
  if (mode === 'video' && group.video_rate_independent) rate = group.video_rate_multiplier ?? 1
  if (tool && group.tool_rate_independent) rate = group.tool_rate_multiplier ?? 1
  const token = mode === 'token'
  const tier = pricing?.intervals?.find(item => item.min_tokens === 0 && (token || item.per_request_price != null))
  const base = tier && pricing ? resolveIntervalPrices(tier, pricing) : pricing ?? model.official_pricing
  const input = token ? base?.input_price : tier?.per_request_price ?? base?.per_request_price
  const output = base?.output_price
  const scale = token ? 1_000_000 : 1
  const currency = model.pricing_currency ?? model.pricing?.pricing_currency
  const format = (value?: number | null) => value != null && value >= 0 && Number.isFinite(value * rate) && rate >= 0
    ? formatScaled(value * rate, scale, 2, currency) : '—'
  return {
    name: model.name,
    platform: (model.platform || group.platform) as GroupPlatform,
    category: categoryOf(model),
    token,
    unit: tool?.unitKey ?? (mode === 'image' ? 'perUnitImage' : mode === 'video' ? 'perUnitVideo' : 'perUnitRequest'),
    input: format(input),
    output: format(output),
    cost: input == null ? Infinity : input * rate
  }
}

// Keep the input and output prices from the same group when comparing duplicate models.
const models = computed(() => {
  const unique = new Map<string, ReturnType<typeof priceRow>>()
  for (const group of props.plaza?.groups ?? []) {
    for (const model of group.models ?? []) {
      if (!model.name) continue
      const row = priceRow(group, model)
      const current = unique.get(model.name)
      if (!current || (row.token === current.token && row.cost < current.cost)) unique.set(model.name, row)
    }
  }
  return [...unique.values()]
})
const categories = computed(() => categoryOrder.filter(category => models.value.some(row => row.category === category)))
const selected = computed(() => categories.value.includes(active.value) ? active.value : categories.value[0])
watch(() => props.search, () => { active.value = 'text' })
const preview = computed(() => {
  const query = props.search.toLowerCase()
  if (!query) return models.value.filter(row => row.category === selected.value).slice(0, 3)
  return models.value
    .filter(row => row.name.toLowerCase().includes(query) || matchesDeepSeekToolQuery(row.name, query))
    .sort((a, b) => Number(b.name.toLowerCase() === query) - Number(a.name.toLowerCase() === query))
    .slice(0, 6)
})
const hasTokens = computed(() => preview.value.some(row => row.token))
</script>

<style scoped>
.title-row, .title-row a, .filters, .filters button, .rate, .model-name { display: flex; align-items: center; }
.title-row { justify-content: space-between; gap: 14px; }
.title-row a { font-size: .94rem; gap: 8px; }
.title-row svg { transform: rotate(-45deg); }
.filters { gap: 36px; margin-block: 32px 26px; border-bottom: 1px solid var(--home-line); flex-wrap: wrap; row-gap: 0; }
.filters button { padding: 12px 0; color: var(--home-muted); border-bottom: 2px solid transparent; gap: 10px; overflow-wrap: anywhere; }
.filters button[aria-pressed=true] { color: var(--home-accent); border-color: currentColor; }
.price-grid {
  display: grid;
  grid-template-columns: minmax(0, 2fr) 1fr 1fr 1.1fr;
  align-items: center;
  gap: 20px;
  padding: 24px 6px;
  border-bottom: 1px solid var(--home-line);
}
.columns, .message, .footnote { color: var(--home-muted); font-size: .87rem; }
.columns { padding-block: 14px; }
.rate { justify-content: end; gap: 20px; color: var(--home-muted); font-size: .84rem; }
.message { padding-block: 40px; }
.message button { color: var(--home-accent); margin-left: 10px; }
.model-row { color: var(--home-accent); font-variant-numeric: tabular-nums; font-weight: 500; }
.model-name { gap: 14px; color: var(--home-ink); overflow-wrap: anywhere; }
.model-name :deep(svg) { flex: none; }
.model-row:hover .model-name { color: var(--home-accent); }
.unit-price { grid-column: span 2; }
.footnote { margin-top: 20px; line-height: 1.7; }
@media(max-width: 700px) {
  .title-row a { font-size: .82rem; }
  .filters { font-size: .85rem; margin-block: 22px 14px; gap: 0 18px; }
  .price-grid { grid-template-columns: minmax(0, 1.6fr) 1fr 1fr 12px; gap: 8px; font-size: .85rem; padding: 18px 0; }
  .price-grid > span { overflow-wrap: anywhere; min-width: 0; }
  .model-name { gap: 6px; }
  .model-name :deep(svg), .rate span, .columns .rate { display: none; }
  .footnote { font-size: .78rem; }
}
</style>
