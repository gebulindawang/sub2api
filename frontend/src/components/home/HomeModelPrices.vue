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
          <span>{{ hasUnits ? t('home.landing.officialInputOrUnit') : t('home.landing.officialInput') }}</span>
          <span>{{ t('home.landing.officialOutput') }}</span>
        </template>
        <span v-else class="unit-price">{{ t('home.landing.officialUnit') }}</span>
        <span class="rate">{{ t('home.landing.lowestRate') }}</span>
      </div>
      <RouterLink v-for="row in preview" :key="row.name" :to="{ path: '/model-plaza', query: { q: row.name } }" class="price-grid model-row">
        <span class="model-name"><PlatformIcon :platform="row.platform" size="md" />{{ row.name }}</span>
        <template v-if="row.token">
          <span class="price-val">{{ row.input }}</span>
          <span class="price-val">{{ row.output }}</span>
        </template>
        <span v-else class="unit-price price-val">{{ row.input === '—' ? row.input : `${row.input} ${t('home.landing.' + row.unit)}` }}</span>
        <span class="rate">
          <span class="rate-badge" data-testid="home-model-rate">{{ row.rateLabel }}</span>
          <Icon class="row-chevron" name="chevronRight" size="sm" />
        </span>
      </RouterLink>
      <div class="more-row">
        <RouterLink
          :to="search ? { path: '/model-plaza', query: { q: search } } : '/model-plaza'"
          class="more-link"
          data-testid="home-models-more"
        >
          <span>{{ moreLabel }}</span>
          <Icon name="arrowRight" size="sm" />
        </RouterLink>
      </div>
      <p class="footnote">{{ footnoteText }}</p>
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
const DEFAULT_PREVIEW_LIMIT = 10
const SEARCH_PREVIEW_LIMIT = 10
const MAJOR_VENDORS = ['anthropic', 'openai', 'gemini', 'deepseek', 'grok'] as const
const SECONDARY_VARIANT_RE = /(?:^|[-/_])(abliterated|thinking|exact|1k|eco|santa|ultrafast|build-fast)(?:$|[-/_])/i

function categoryOf(model: PlazaModel): Category {
  const mode = model.pricing?.billing_mode
  const outputs = model.output_modalities ?? []
  if (mode === 'video' || outputs.includes('video')) return 'video'
  if (mode === 'image' || outputs.includes('image')) return 'image'
  if (mode === 'per_request' || outputs.includes('audio') || getDeepSeekToolSpec(model.name)) return 'other'
  return 'text'
}

function vendorOf(name: string, platform: string): string {
  const lower = name.toLowerCase()
  if (lower.includes('claude')) return 'anthropic'
  if (/^(gpt|chatgpt|o[1-9]|codex)/.test(lower) || lower.includes('openai/')) return 'openai'
  if (lower.includes('gemini') || lower.includes('gemma')) return 'gemini'
  if (lower.includes('deepseek')) return 'deepseek'
  if (lower.includes('grok')) return 'grok'
  return platform.toLowerCase() || 'other'
}

function versionScore(name: string): number {
  const match = name.match(/(\d+)(?:[.-](\d+))?/)
  if (!match) return 0
  const major = Number(match[1])
  const minor = match[2] ? Number(match[2]) : 0
  return major * 100 + Math.min(minor, 99)
}

function formatMultiplier(rate: number): string {
  if (!Number.isFinite(rate) || rate < 0) return '—'
  return `${Number(rate.toPrecision(10))}x`
}

function firstUnitPrice(intervals?: { per_request_price?: number | null }[]): number | null | undefined {
  return intervals?.find(item => item.per_request_price != null && Number.isFinite(item.per_request_price))?.per_request_price
}

function priceRow(group: ModelPlazaGroup, model: PlazaModel, index: number) {
  const pricing = model.pricing
  const official = model.official_pricing
  const mode = pricing?.billing_mode ?? 'token'
  const category = categoryOf(model)
  const tool = getDeepSeekToolSpec(model.name)
  let rate = group.user_rate_multiplier ?? group.rate_multiplier ?? 1
  if ((mode === 'image' || category === 'image') && group.image_rate_independent) rate = group.image_rate_multiplier
  if (mode === 'video' && group.video_rate_independent) rate = group.video_rate_multiplier ?? 1
  if (tool && group.tool_rate_independent) rate = group.tool_rate_multiplier ?? 1
  const safeRate = Number.isFinite(rate) && rate >= 0 ? rate : Infinity
  const unitPrice = firstUnitPrice(official?.intervals)
    ?? official?.per_request_price
    ?? firstUnitPrice(pricing?.intervals)
    ?? pricing?.per_request_price
  const hasUnitPrice = unitPrice != null && unitPrice >= 0 && Number.isFinite(unitPrice)
  const token = mode === 'token' && !(category === 'image' && hasUnitPrice)
  let input: number | null | undefined
  let output: number | null | undefined
  if (token) {
    const source = official ?? pricing
    const tier = source?.intervals?.find(item => item.min_tokens === 0)
    const resolved = tier && source ? resolveIntervalPrices(tier, source) : source
    input = resolved?.input_price
    output = resolved?.output_price ?? (category === 'image' ? pricing?.image_output_price : null)
  } else {
    input = unitPrice
    output = null
  }
  const scale = token ? 1_000_000 : 1
  const currency = official?.pricing_currency ?? model.pricing_currency ?? pricing?.pricing_currency
  const format = (value?: number | null) => value != null && value >= 0 && Number.isFinite(value)
    ? formatScaled(value, scale, 2, currency) : '—'
  const formattedInput = format(input)
  const formattedOutput = format(output)
  const platform = (model.platform || group.platform) as GroupPlatform
  return {
    name: model.name,
    platform,
    vendor: vendorOf(model.name, platform),
    category,
    token,
    unit: tool?.unitKey ?? (mode === 'video' ? 'perUnitVideo' : 'perUnitRequest'),
    input: formattedInput,
    output: formattedOutput,
    hasPrice: formattedInput !== '—' || (token && formattedOutput !== '—'),
    baseCost: input == null ? Infinity : input,
    rate: safeRate,
    rateLabel: formatMultiplier(safeRate),
    releaseDate: model.release_date ?? '',
    version: versionScore(model.name),
    secondary: SECONDARY_VARIANT_RE.test(model.name),
    index,
  }
}

type PriceRow = ReturnType<typeof priceRow>

function compareRows(a: PriceRow, b: PriceRow): number {
  if (a.hasPrice !== b.hasPrice) return a.hasPrice ? -1 : 1
  if (a.secondary !== b.secondary) return a.secondary ? 1 : -1
  if (a.releaseDate !== b.releaseDate) {
    if (!a.releaseDate) return 1
    if (!b.releaseDate) return -1
    return b.releaseDate.localeCompare(a.releaseDate)
  }
  if (!a.releaseDate && a.version !== b.version) return b.version - a.version
  if (a.rate !== b.rate) return a.rate - b.rate
  return a.index - b.index
}

function selectCategoryPreview(rows: PriceRow[], category: Category, limit: number): PriceRow[] {
  const sorted = [...rows].sort(compareRows)
  if (category !== 'text' || sorted.length <= limit) return sorted.slice(0, limit)
  const picked: PriceRow[] = []
  const pickedNames = new Set<string>()
  for (const vendor of MAJOR_VENDORS) {
    const candidate = sorted.find(row => row.vendor === vendor && row.hasPrice && !row.secondary && !pickedNames.has(row.name))
    if (candidate) {
      picked.push(candidate)
      pickedNames.add(candidate.name)
    }
  }
  for (const row of sorted) {
    if (picked.length >= limit) break
    if (pickedNames.has(row.name)) continue
    picked.push(row)
    pickedNames.add(row.name)
  }
  return picked.sort(compareRows)
}

// Deduplicate models across groups by keeping the lowest effective multiplier.
const models = computed(() => {
  const unique = new Map<string, PriceRow>()
  let index = 0
  for (const group of props.plaza?.groups ?? []) {
    for (const model of group.models ?? []) {
      if (!model.name) continue
      const row = priceRow(group, model, index++)
      const current = unique.get(model.name)
      if (!current) {
        unique.set(model.name, row)
        continue
      }
      const betterRate = row.rate < current.rate
      const sameRateBetterData = row.rate === current.rate && (
        (row.hasPrice && !current.hasPrice) ||
        (row.hasPrice === current.hasPrice && row.baseCost < current.baseCost)
      )
      if (betterRate || sameRateBetterData) {
        unique.set(model.name, {
          ...row,
          releaseDate: row.releaseDate || current.releaseDate,
          index: current.index,
        })
      } else if (!current.releaseDate && row.releaseDate) {
        unique.set(model.name, { ...current, releaseDate: row.releaseDate })
      }
    }
  }
  return [...unique.values()]
})
const categories = computed(() => categoryOrder.filter(category => models.value.some(row => row.category === category)))
const selected = computed(() => categories.value.includes(active.value) ? active.value : categories.value[0])
watch(() => props.search, () => { active.value = 'text' })
const categoryMatches = computed(() => models.value.filter(row => row.category === selected.value))
const searchMatches = computed(() => {
  const query = props.search.toLowerCase()
  if (!query) return []
  return models.value
    .filter(row => row.name.toLowerCase().includes(query) || matchesDeepSeekToolQuery(row.name, query))
    .sort((a, b) => {
      const exactDiff = Number(b.name.toLowerCase() === query) - Number(a.name.toLowerCase() === query)
      return exactDiff !== 0 ? exactDiff : compareRows(a, b)
    })
})
const preview = computed(() => {
  if (props.search) return searchMatches.value.slice(0, SEARCH_PREVIEW_LIMIT)
  if (!selected.value) return []
  return selectCategoryPreview(categoryMatches.value, selected.value, DEFAULT_PREVIEW_LIMIT)
})
const hasTokens = computed(() => preview.value.some(row => row.token))
const hasUnits = computed(() => preview.value.some(row => !row.token))
const footnoteText = computed(() => {
  if (hasTokens.value && hasUnits.value) return t('home.landing.mixedPriceNote')
  return hasTokens.value ? t('home.landing.priceNote') : t('home.landing.requestNote')
})
const totalCount = computed(() => props.search ? searchMatches.value.length : categoryMatches.value.length)
const moreLabel = computed(() => {
  if (props.search) return t('home.landing.expandMoreSearch', { count: totalCount.value })
  if (totalCount.value > preview.value.length) {
    return t('home.landing.expandMoreModels', { count: totalCount.value })
  }
  return t('home.landing.openPlaza')
})
</script>

<style scoped>
.title-row, .title-row a, .filters, .filters button, .rate, .model-name, .more-link { display: flex; align-items: center; }
.title-row { justify-content: space-between; gap: 14px; }
.title-row a { font-size: .94rem; gap: 8px; }
.title-row svg { transform: rotate(-45deg); }
.filters { gap: 36px; margin-block: 28px 18px; border-bottom: 1px solid var(--home-line); flex-wrap: wrap; row-gap: 0; }
.filters button { padding: 12px 0; color: var(--home-muted); border-bottom: 2px solid transparent; gap: 10px; overflow-wrap: anywhere; }
.filters button[aria-pressed=true] { color: var(--home-accent); border-color: currentColor; }
.price-grid {
  display: grid;
  grid-template-columns: minmax(0, 2.2fr) minmax(0, 1fr) minmax(0, 1fr) minmax(0, 1fr);
  align-items: center;
  gap: 18px;
  padding: 15px 8px;
  border-bottom: 1px solid var(--home-line);
}
.columns, .message, .footnote { color: var(--home-muted); font-size: .87rem; }
.columns { padding-block: 12px; }
.rate { justify-content: end; gap: 12px; color: var(--home-muted); font-size: .84rem; }
.message { padding-block: 40px; }
.message button { color: var(--home-accent); margin-left: 10px; }
.model-row {
  color: var(--home-ink);
  font-variant-numeric: tabular-nums;
  font-weight: 500;
  transition: background-color .16s ease;
}
.model-row:hover { background: color-mix(in srgb, var(--home-surface) 58%, transparent); }
.model-name { gap: 12px; color: var(--home-ink); overflow-wrap: anywhere; }
.model-name :deep(svg) { flex: none; }
.model-row:hover .model-name { color: var(--home-accent); }
.price-val { color: color-mix(in srgb, var(--home-ink) 88%, var(--home-muted)); }
.rate-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: .84rem;
  font-weight: 600;
  line-height: 1.3;
  color: var(--home-accent);
  background: color-mix(in srgb, var(--home-accent) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--home-accent) 28%, transparent);
  white-space: nowrap;
}
.row-chevron { color: var(--home-muted); flex: none; }
.model-row:hover .row-chevron { color: var(--home-accent); }
.unit-price { grid-column: span 2; }
.more-row { display: flex; justify-content: center; margin-top: 20px; }
.more-link {
  justify-content: center;
  gap: 8px;
  padding: 11px 22px;
  border-radius: 999px;
  border: 1px solid var(--home-line);
  background: color-mix(in srgb, var(--home-surface) 55%, transparent);
  color: var(--home-ink);
  font-size: .92rem;
  font-weight: 500;
  transition: border-color .18s ease, color .18s ease, background-color .18s ease;
}
.more-link:hover {
  color: var(--home-accent);
  border-color: color-mix(in srgb, var(--home-accent) 55%, var(--home-line));
  background: color-mix(in srgb, var(--home-accent) 10%, var(--home-surface));
}
.footnote { margin-top: 16px; line-height: 1.7; }
@media (prefers-reduced-motion: reduce) {
  .model-row, .more-link { transition: none; }
}
@media(max-width: 700px) {
  .title-row a { font-size: .82rem; }
  .filters { font-size: .85rem; margin-block: 22px 14px; gap: 0 18px; }
  .price-grid { grid-template-columns: minmax(0, 1.5fr) minmax(0, .85fr) minmax(0, .85fr) 58px; gap: 8px; font-size: .82rem; padding: 14px 0; }
  .price-grid > span { overflow-wrap: anywhere; min-width: 0; }
  .model-name { gap: 6px; }
  .model-name :deep(svg), .row-chevron { display: none; }
  .rate { gap: 0; }
  .columns .rate { white-space: nowrap; }
  .rate-badge { padding: 2px 7px; font-size: .78rem; }
  .more-link { width: 100%; font-size: .88rem; }
  .footnote { font-size: .78rem; }
}
</style>
