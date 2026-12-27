import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import AccountDetailSlideover from '@/components/admin/account/AccountDetailSlideover.vue'
import type { AccountCacheStats, AccountCacheWindowMinutes, GroupCacheSummaryResponse } from '@/types'
import AccountsView from '../AccountsView.vue'

const { list, getBatchCacheStats, getGroupCacheSummary } = vi.hoisted(() => ({
  list: vi.fn(),
  getBatchCacheStats: vi.fn(),
  getGroupCacheSummary: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list, getBatchCacheStats, getGroupCacheSummary,
      getBatchTodayStats: vi.fn(async (ids: number[]) => ({
        stats: Object.fromEntries(ids.map(id => [id, { requests: 0, tokens: 0, cost: 0 }]))
      })),
      getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({ enabled: true })
    },
    groups: { getAll: vi.fn().mockResolvedValue([{ id: 7, name: 'Pool 7', platform: 'openai' }]) },
    proxies: { getAll: vi.fn().mockResolvedValue([]) }
  }
}))

vi.mock('@/api/admin/schedulableTimers', () => ({
  schedulableTimersAPI: { batchSummary: vi.fn().mockResolvedValue({ summaries: {} }) }
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isAdmin: true, isDelegatedAdmin: true, isAdminObserver: false })
}))

vi.mock('@/stores/app', () => ({ useAppStore: () => ({}) }))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

const AccountTableFiltersStub = defineComponent({
  emits: ['update:filters', 'change'],
  template: '<div><slot name="actions" /></div>'
})

const DataTableStub = defineComponent({
  props: ['data'],
  template: `
    <div>
      <slot name="header-cache_rate" :column="{ label: 'Cache rate' }" />
      <div v-for="row in data" :key="row.id" :data-row-id="row.id">
        <slot name="cell-cache_rate" :row="row" />
        <slot name="cell-actions" :row="row" />
      </div>
    </div>
  `
})

function mountView() {
  return mount(AccountsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /></div>' },
        AccountTableFilters: AccountTableFiltersStub,
        AccountTableActions: {
          emits: ['refresh'],
          template: `<button data-test="manual-refresh" @click="$emit('refresh')" />`
        },
        DataTable: DataTableStub,
        AccountDetailSlideover: true,
        AccountActionMenu: true,
        HelpTooltip: true
      }
    }
  })
}

const rows = [31, 32].map(id => ({
  id, name: `account-${id}`, platform: 'openai', type: 'apikey', status: 'active',
  schedulable: true, group_ids: [7], extra: {}
}))

function cacheStats(rate: number | null): AccountCacheStats {
  return {
    requests: rate === null ? 0 : 5,
    cache_hit_requests: rate !== null && rate > 0 ? 3 : 0,
    input_tokens: rate === null ? 0 : 100,
    cache_read_tokens: Math.round(100 * (rate ?? 0)),
    cache_creation_tokens: 0,
    cache_rate: rate,
    request_hit_rate: rate
  }
}

function groupResponse(window: AccountCacheWindowMinutes, rate: number) {
  const data: GroupCacheSummaryResponse = {
    group: { id: 7, name: 'Pool 7', platform: 'openai' },
    window_minutes: window,
    summary: { ...cacheStats(rate), total_accounts: 2, active_accounts: 1, low_cache_accounts: 0, idle_accounts: 1 },
    accounts: rows.map((row, index) => ({
      account_id: row.id, name: row.name, platform: 'openai', type: 'apikey', status: 'active',
      schedulable: true, priority: 1, low_cache: false, ...cacheStats(index === 0 ? rate : null)
    })),
    computed_at: '2026-12-22T00:00:00Z'
  }
  return { data, etag: `group-${window}`, notModified: false }
}

describe('delegated account cache rate filters', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    localStorage.clear()
    list.mockResolvedValue({ items: rows, total: rows.length, page: 1, page_size: 20, pages: 1 })
    getBatchCacheStats.mockImplementation(async (_ids, { etag, windowMinutes }) => {
      const tag = `batch-${windowMinutes}`
      if (etag === tag) return { data: null, etag: tag, notModified: true }
      return {
        data: { window_minutes: windowMinutes, group_id: 0, stats: { '31': cacheStats(0), '32': cacheStats(null) } },
        etag: tag,
        notModified: false
      }
    })
    getGroupCacheSummary.mockImplementation(async (_id, { windowMinutes }) => groupResponse(windowMinutes, 0.8))
  })

  afterEach(() => {
    vi.useRealTimers()
    list.mockReset()
    getBatchCacheStats.mockReset()
    getGroupCacheSummary.mockReset()
  })

  async function changeGroup(wrapper: ReturnType<typeof mountView>, group: string) {
    const filters = wrapper.getComponent(AccountTableFiltersStub)
    filters.vm.$emit('update:filters', { group })
    filters.vm.$emit('change')
    await flushPromises()
  }

  async function refresh(wrapper: ReturnType<typeof mountView>) {
    await wrapper.get('[data-test="manual-refresh"]').trigger('click')
    await flushPromises()
  }

  it('propagates pending and failed refreshes to details, discards stale values and retries without an ETag', async () => {
    const wrapper = mountView()
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    try {
      await flushPromises()
      await wrapper.get('[data-row-id="31"] [data-test="open-account-detail"]').trigger('click')
      const detail = wrapper.getComponent(AccountDetailSlideover)
      expect(detail.props('cacheStats')?.cache_rate).toBe(0)
      let rejectRequest!: (error: Error) => void
      getBatchCacheStats.mockImplementationOnce(() => new Promise((_, reject) => { rejectRequest = reject }))
      await refresh(wrapper)
      expect(detail.props('cacheStatsLoading')).toBe(true)
      rejectRequest(new Error('Failed to fetch stats'))
      await flushPromises()
      expect(detail.props()).toMatchObject({ cacheStats: null, cacheStatsLoading: false, cacheStatsError: 'common.reportFailed' })
      expect(wrapper.findAll('[data-testid="cache-rate-error"]')).toHaveLength(2)
      expect(wrapper.find('[data-testid="cache-rate-idle"]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('0.0%')
      await refresh(wrapper)
      expect(getBatchCacheStats).toHaveBeenLastCalledWith([31, 32], expect.objectContaining({ etag: null }))
      expect(detail.props('cacheStatsError')).toBeNull()
      expect(detail.props('cacheStats')?.cache_rate).toBe(0)
    } finally {
      consoleError.mockRestore()
      wrapper.unmount()
    }
  })

  it('distinguishes omitted rows from explicit idle rows in both scopes and retains the group on 304', async () => {
    getBatchCacheStats.mockResolvedValueOnce({
      data: { window_minutes: 5, group_id: 0, stats: { '32': cacheStats(null) } }, etag: null, notModified: false
    })
    const group = groupResponse(5, 0.8)
    group.data.accounts.pop()
    group.data.summary.total_accounts = 1
    group.data.summary.idle_accounts = 0
    getGroupCacheSummary.mockResolvedValueOnce(group).mockResolvedValueOnce({ data: null, etag: group.etag, notModified: true })
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(wrapper.get('[data-row-id="31"] [data-testid="cache-rate-unavailable"]').text()).toBe('common.notAvailable')
      expect(wrapper.find('[data-row-id="32"] [data-testid="cache-rate-idle"]').exists()).toBe(true)
      await wrapper.get('[data-row-id="32"] [data-test="open-account-detail"]').trigger('click')
      const detail = wrapper.getComponent(AccountDetailSlideover)
      await changeGroup(wrapper, '7')
      expect(detail.props()).toMatchObject({ cacheStats: null, cacheStatsLoading: true })
      expect(wrapper.find('[data-testid="cache-rate-idle"]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('admin.accounts.cacheRate.emptyGroupUpstreams')
      await vi.advanceTimersByTimeAsync(300)
      await flushPromises()
      await refresh(wrapper)
      await vi.advanceTimersByTimeAsync(500)
      await flushPromises()
      expect(getGroupCacheSummary).toHaveBeenLastCalledWith(7, expect.objectContaining({ etag: group.etag }))
      expect(wrapper.get('[data-testid="group-cache-weighted-rate"]').text()).toBe('80.0%')
      expect(wrapper.get('[data-row-id="31"] [data-testid="cache-rate-value"]').text()).toBe('80.0%')
      expect(wrapper.find('[data-row-id="32"] [data-testid="cache-rate-unavailable"]').exists()).toBe(true)
      expect(detail.props()).toMatchObject({ cacheStats: null, cacheStatsLoading: false, cacheStatsError: null })

      getGroupCacheSummary.mockRejectedValueOnce({ silentStepUp: true, code: 'STEP_UP_REQUIRED' })
      await refresh(wrapper)
      expect(detail.props('cacheStatsError')).toBe('stepUp.silentReadBlocked')
      expect(wrapper.get('[data-testid="group-upstream-cache-strip"] [role="alert"]').text()).toBe('stepUp.silentReadBlocked')
      expect(wrapper.text()).not.toContain('80.0%')
      expect(wrapper.text()).not.toContain('admin.accounts.cacheRate.upstreamCount')
    } finally {
      wrapper.unmount()
    }
  })

  it('rejects a missing payload and a 304 without a valid preceding snapshot', async () => {
    getBatchCacheStats.mockResolvedValueOnce({ data: null, etag: 'invalid', notModified: false })
      .mockResolvedValueOnce({ data: null, etag: 'invalid', notModified: true })
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(wrapper.findAll('[data-testid="cache-rate-error"]')).toHaveLength(2)
      await refresh(wrapper)
      expect(getBatchCacheStats).toHaveBeenLastCalledWith([31, 32], expect.objectContaining({ etag: null }))
      expect(wrapper.findAll('[data-testid="cache-rate-error"]')).toHaveLength(2)
      expect(wrapper.find('[data-testid="cache-rate-idle"]').exists()).toBe(false)
    } finally {
      consoleError.mockRestore()
      wrapper.unmount()
    }
  })

  it('fetches only the opened account when the cache column is hidden', async () => {
    localStorage.setItem('account-hidden-columns', JSON.stringify(['cache_rate']))
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(getBatchCacheStats).not.toHaveBeenCalled()
      await wrapper.get('[data-row-id="31"] [data-test="open-account-detail"]').trigger('click')
      await flushPromises()
      expect(getBatchCacheStats).toHaveBeenCalledWith([31], expect.objectContaining({ etag: null }))
      expect(wrapper.getComponent(AccountDetailSlideover).props('cacheStats')?.cache_rate).toBe(0)
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps the batch ETag tied to the ungrouped view with the same visible IDs', async () => {
    const wrapper = mountView()
    const firstRate = () => wrapper.get('[data-row-id="31"] [data-testid="cache-rate-value"]').text()
    const finishReload = async () => {
      await vi.advanceTimersByTimeAsync(300)
      await flushPromises()
    }
    try {
      await flushPromises()
      expect(getBatchCacheStats).toHaveBeenLastCalledWith([31, 32], expect.objectContaining({ etag: null, windowMinutes: 5 }))
      expect(firstRate()).toBe('0.0%')
      expect(wrapper.find('[data-row-id="32"] [data-testid="cache-rate-idle"]').exists()).toBe(true)

      await changeGroup(wrapper, '7')
      await finishReload()
      expect(getGroupCacheSummary).toHaveBeenLastCalledWith(7, expect.objectContaining({ etag: null, windowMinutes: 5 }))
      expect(firstRate()).toBe('80.0%')

      await changeGroup(wrapper, '')
      expect(wrapper.find('[data-row-id="31"] [data-testid="cache-rate-value"]').exists()).toBe(false)
      await finishReload()
      expect(getBatchCacheStats).toHaveBeenLastCalledWith([31, 32], expect.objectContaining({ etag: null, windowMinutes: 5 }))

      await wrapper.get('[data-test="manual-refresh"]').trigger('click')
      await flushPromises()
      expect(getBatchCacheStats).toHaveBeenLastCalledWith([31, 32], expect.objectContaining({ etag: 'batch-5', windowMinutes: 5 }))
      expect(firstRate()).toBe('0.0%')
    } finally {
      wrapper.unmount()
    }
  })

  it('does not publish a delayed group result after clearing the filter and loads each window fresh', async () => {
    let resolveGroup!: (value: ReturnType<typeof groupResponse>) => void
    getGroupCacheSummary.mockImplementationOnce(() => new Promise(resolve => { resolveGroup = resolve }))
    const wrapper = mountView()
    try {
      await flushPromises()
      await changeGroup(wrapper, '7')
      await vi.advanceTimersByTimeAsync(300)
      const request = getGroupCacheSummary.mock.calls[0][1]
      await changeGroup(wrapper, '')

      resolveGroup(groupResponse(5, 0.9))
      await flushPromises()
      expect(wrapper.text()).not.toContain('90.0%')
      expect(request.signal.aborted).toBe(true)
      await vi.advanceTimersByTimeAsync(300)

      for (const windowMinutes of [15, 60, 5]) {
        await wrapper.get('[data-testid="cache-rate-header-window-cycle"]').trigger('click')
        await flushPromises()
        expect(getBatchCacheStats).toHaveBeenLastCalledWith([31, 32], expect.objectContaining({ etag: null, windowMinutes }))
      }
    } finally {
      wrapper.unmount()
    }
  })
})
