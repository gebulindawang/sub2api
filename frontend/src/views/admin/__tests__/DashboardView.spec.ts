import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'

import { dashboardAPI } from '@/api/admin/dashboard'
import { apiClient } from '@/api/client'
import type { DashboardStats } from '@/types'
import { clearViewCache, getViewCache } from '@/utils/viewCache'
import { useAuthStore } from '@/stores/auth'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useAppStore } from '@/stores/app'
import { useTicketNotificationStore } from '@/stores/ticketNotifications'
import DashboardView from '../DashboardView.vue'

const { getSnapshotV2, getUserUsageTrend, getUserSpendingRanking, ticketsStats, getUpstreamMonitorOverview } = vi.hoisted(() => ({
  getSnapshotV2: vi.fn(),
  getUserUsageTrend: vi.fn(),
  getUserSpendingRanking: vi.fn(),
  ticketsStats: vi.fn(),
  getUpstreamMonitorOverview: vi.fn()
}))

vi.mock('@/api/admin/upstreamMonitor', () => ({
  getOverview: getUpstreamMonitorOverview
}))

vi.mock('@/api/tickets', () => ({
  ticketsAPI: () => ({
    stats: ticketsStats
  })
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    dashboard: {
      getSnapshotV2,
      getUserUsageTrend,
      getUserSpendingRanking
    }
  }
}))

vi.mock('@/stores/app', async () => {
  const { reactive } = await import('vue')
  const app = reactive({ cachedPublicSettings: { payment_enabled: false }, showError: vi.fn() })
  return { useAppStore: () => app }
})

vi.mock('vue-chartjs', () => ({
  Line: { name: 'Line', props: ['data', 'options'], template: '<div />' },
  Doughnut: { name: 'Doughnut', props: ['data', 'options'], template: '<div />' }
}))

// UButton / UPageCard links render through Nuxt UI's router-aware ULink (useRoute, RouterLink).
vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: vi.fn()
  }),
  useRoute: () => ({ path: '/admin/dashboard', query: {}, hash: '' }),
  RouterLink: { name: 'RouterLink', props: ['to', 'custom'], template: '<a><slot /></a>' }
}))

vi.mock('@/composables/useBatchImageAccess', async () => {
  const { ref } = await vi.importActual<typeof import('vue')>('vue')
  const canUseBatchImage = ref(false)
  return { useBatchImageAccess: () => ({ canUseBatchImage, refreshBatchImageAccess: vi.fn() }) }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const { ref } = await vi.importActual<typeof import('vue')>('vue')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
      locale: ref('zh')
    })
  }
})


const createDashboardStats = (): DashboardStats => ({
  total_users: 0,
  today_new_users: 0,
  active_users: 0,
  hourly_active_users: 0,
  users_with_balance: 0,
  users_with_balance_total: 0,
  stats_updated_at: '',
  stats_stale: false,
  total_api_keys: 0,
  active_api_keys: 0,
  total_accounts: 0,
  normal_accounts: 0,
  error_accounts: 0,
  ratelimit_accounts: 0,
  overload_accounts: 0,
  total_requests: 0,
  total_input_tokens: 0,
  total_output_tokens: 0,
  total_cache_creation_tokens: 0,
  total_cache_read_tokens: 0,
  total_tokens: 0,
  total_cost: 0,
  total_actual_cost: 0,
  today_requests: 0,
  today_input_tokens: 0,
  today_output_tokens: 0,
  today_cache_creation_tokens: 0,
  today_cache_read_tokens: 0,
  today_tokens: 0,
  today_cost: 0,
  today_actual_cost: 0,
  average_duration_ms: 0,
  uptime: 0,
  rpm: 0,
  tpm: 0
})

const usageTotals = {
  requests: 37,
  input_tokens: 7000, output_tokens: 2000, cache_creation_tokens: 0, cache_read_tokens: 0,
  total_tokens: 9000, cost: 4.5, actual_cost: 3.8
}
const trendPoint = { date: '2026-12-21 22:00', ...usageTotals }
const modelPoint = { model: 'test-model', account_cost: 3.2, ...usageTotals }
const userTrendPoint = {
  date: trendPoint.date, user_id: 2, email: '', username: 'fixture-user',
  requests: 37, tokens: 7000, cost: 4.5, actual_cost: 3.8
}
const rankingResponse = {
  ranking: [{ user_id: 2, email: '', username: 'fixture-user', requests: 37, tokens: 7000, actual_cost: 3.8 }],
  total_actual_cost: 3.8, total_requests: 37, total_tokens: 7000, start_date: '2026-12-20', end_date: '2026-12-21'
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

const mountReports = (realDistribution = false) => mount(DashboardView, {
  global: {
    stubs: {
      AppLayout: { template: '<div><slot /></div>' },
      DateRangePicker: true,
      TokenUsageTrend: true,
      ModelDistributionChart: !realDistribution,
      DistributionPanel: true,
      Line: true
    }
  }
})

async function selectDistributionView(wrapper: ReturnType<typeof mountReports>, label: string) {
  const tab = wrapper.getComponent({ name: 'ModelDistributionChart' }).findAll('[role="tab"]')
    .find((item) => item.text() === label)
  expect(tab).toBeDefined()
  await tab!.trigger('mousedown', { button: 0, ctrlKey: false })
}

describe('admin DashboardView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    useAppStore().cachedPublicSettings = { payment_enabled: false } as NonNullable<ReturnType<typeof useAppStore>['cachedPublicSettings']>

    getSnapshotV2.mockReset()
    getUserUsageTrend.mockReset()
    getUserSpendingRanking.mockReset()
    ticketsStats.mockReset()
    getUpstreamMonitorOverview.mockReset()
    getUpstreamMonitorOverview.mockResolvedValue({
      generated_at: '2026-12-16T00:00:00Z',
      total_accounts: 0,
      with_balance: 0,
      healthy: 0,
      stale: 0,
      failed: 0,
      unsupported: 0,
      rate_known: 0,
      rate_changes_24h: 0,
      currencies: [],
      attention: [],
      spend: [],
      open_alerts: 0
    })
    ticketsStats.mockResolvedValue({ unread: 0, total: 0 })

    getSnapshotV2.mockResolvedValue({
      stats: createDashboardStats(),
      trend: [],
      models: []
    })
    getUserUsageTrend.mockResolvedValue({
      trend: [],
      start_date: '',
      end_date: '',
      granularity: 'hour'
    })
    getUserSpendingRanking.mockResolvedValue({
      ranking: [],
      total_actual_cost: 0,
      total_requests: 0,
      total_tokens: 0,
      start_date: '',
      end_date: ''
    })
  })

  it('loads the ranking on first open, deduplicates quick tab switches and caches successful empty results', async () => {
    const pending = deferred<typeof rankingResponse>()
    getUserSpendingRanking.mockReturnValueOnce(pending.promise)
    const wrapper = mountReports(true)
    try {
      await flushPromises()
      expect(getSnapshotV2).toHaveBeenCalledTimes(3)
      expect(getUserUsageTrend).toHaveBeenCalledTimes(1)
      expect(getUserSpendingRanking).not.toHaveBeenCalled()

      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(1)
      const range = getSnapshotV2.mock.calls[1][0]
      expect(getUserSpendingRanking).toHaveBeenLastCalledWith({
        start_date: range.start_date, end_date: range.end_date, limit: 12, signal: expect.any(AbortSignal)
      })
      expect(wrapper.getComponent({ name: 'ModelDistributionChart' }).props('rankingLoading')).toBe(true)
      expect(wrapper.get('.admin-model-card').text()).not.toContain('admin.dashboard.noDataAvailable')
      await selectDistributionView(wrapper, 'admin.dashboard.viewModelDistribution')
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(1)
      expect(getUserSpendingRanking.mock.lastCall![0].signal.aborted).toBe(false)
      pending.resolve({ ...rankingResponse, ranking: [], total_actual_cost: 0, total_requests: 0, total_tokens: 0 })
      await flushPromises()
      expect(wrapper.get('.admin-model-card').text()).toContain('admin.dashboard.noDataAvailable')
      expect(wrapper.find('.admin-model-card [role="alert"]').exists()).toBe(false)
      await selectDistributionView(wrapper, 'admin.dashboard.viewModelDistribution')
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(1)
      expect(getSnapshotV2).toHaveBeenCalledTimes(3)
      expect(getUserUsageTrend).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
    }
  })

  it('cancels old ranking windows while hidden and fetches the current window once when reopened or refreshed', async () => {
    const old = deferred<typeof rankingResponse>()
    const next = deferred<typeof rankingResponse>()
    const later = deferred<typeof rankingResponse>()
    getUserSpendingRanking.mockReturnValueOnce(old.promise).mockReturnValueOnce(next.promise).mockReturnValueOnce(later.promise)
    const wrapper = mountReports(true)
    try {
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      const oldSignal = getUserSpendingRanking.mock.lastCall![0].signal
      await selectDistributionView(wrapper, 'admin.dashboard.viewModelDistribution')
      const toolbar = wrapper.getComponent({ name: 'DashboardToolbar' })
      const newWindow = { startDate: '2026-12-01T00:00:00', endDate: '2026-12-07T23:59:59', preset: null }
      toolbar.vm.$emit('dateRangeChange', newWindow)
      toolbar.vm.$emit('refresh')
      await flushPromises()
      expect(oldSignal.aborted).toBe(true)
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(1)

      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(2)
      expect(getUserSpendingRanking).toHaveBeenLastCalledWith({
        start_date: newWindow.startDate, end_date: newWindow.endDate, limit: 12, refresh: true, signal: expect.any(AbortSignal)
      })
      expect(wrapper.get('.admin-model-card').text()).not.toContain('admin.dashboard.noDataAvailable')
      next.resolve(rankingResponse)
      await flushPromises()
      expect(wrapper.getComponent({ name: 'ModelDistributionChart' }).props('rankingItems')).toEqual(rankingResponse.ranking)
      old.resolve({ ...rankingResponse, ranking: [{ ...rankingResponse.ranking[0], username: 'obsolete fixture' }] })
      await flushPromises()
      expect(wrapper.getComponent({ name: 'ModelDistributionChart' }).props('rankingItems')).toEqual(rankingResponse.ranking)

      const laterWindow = { startDate: '2026-12-08T00:00:00', endDate: '2026-12-14T23:59:59', preset: null }
      toolbar.vm.$emit('dateRangeChange', laterWindow)
      await flushPromises()
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(3)
      expect(getUserSpendingRanking).toHaveBeenLastCalledWith({
        start_date: laterWindow.startDate, end_date: laterWindow.endDate, limit: 12, signal: expect.any(AbortSignal)
      })
      expect(wrapper.getComponent({ name: 'ModelDistributionChart' }).props('rankingItems')).toEqual([])
      const pendingSignal = getUserSpendingRanking.mock.lastCall![0].signal
      toolbar.vm.$emit('refresh')
      await flushPromises()
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(3)
      expect(pendingSignal.aborted).toBe(false)
      later.resolve(rankingResponse)
      await flushPromises()
      toolbar.vm.$emit('refresh')
      await flushPromises()
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(4)
      expect(getUserSpendingRanking).toHaveBeenLastCalledWith(expect.objectContaining({
        start_date: laterWindow.startDate, end_date: laterWindow.endDate, refresh: true
      }))
    } finally {
      wrapper.unmount()
    }
  })

  it('invalidates an in-flight ranking on a hidden same-window refresh and fetches it only on reopening', async () => {
    const old = deferred<typeof rankingResponse>()
    const fresh = deferred<typeof rankingResponse>()
    getUserSpendingRanking.mockReturnValueOnce(old.promise).mockReturnValueOnce(fresh.promise)
    const wrapper = mountReports(true)
    const fixedWindow = { startDate: '2026-12-20T00:00:00', endDate: '2026-12-20T23:59:59', preset: 'yesterday' }
    try {
      const toolbar = wrapper.getComponent({ name: 'DashboardToolbar' })
      toolbar.vm.$emit('dateRangeChange', fixedWindow)
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      const oldSignal = getUserSpendingRanking.mock.lastCall![0].signal
      await selectDistributionView(wrapper, 'admin.dashboard.viewModelDistribution')
      expect(oldSignal.aborted).toBe(false)

      toolbar.vm.$emit('refresh')
      await flushPromises()
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(1)
      expect(oldSignal.aborted).toBe(true)
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(2)
      expect(getUserSpendingRanking).toHaveBeenLastCalledWith({
        start_date: fixedWindow.startDate, end_date: fixedWindow.endDate, limit: 12, refresh: true, signal: expect.any(AbortSignal)
      })
      fresh.resolve(rankingResponse)
      await flushPromises()
      old.resolve({ ...rankingResponse, ranking: [] })
      await flushPromises()
      expect(wrapper.getComponent({ name: 'ModelDistributionChart' }).props('rankingItems')).toEqual(rankingResponse.ranking)
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps cached ranking on same-window failure and only retries again by explicit action', async () => {
    getUserSpendingRanking.mockResolvedValueOnce(rankingResponse)
      .mockRejectedValueOnce(new AxiosError('timeout', AxiosError.ECONNABORTED))
      .mockResolvedValueOnce({ ...rankingResponse, ranking: [] })
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountReports(true)
    try {
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      await flushPromises()
      const chart = wrapper.getComponent({ name: 'ModelDistributionChart' })
      expect(chart.props('rankingItems')).toEqual(rankingResponse.ranking)
      const toolbar = wrapper.getComponent({ name: 'DashboardToolbar' })
      toolbar.vm.$emit('refresh')
      await flushPromises()
      const status = '[data-testid="admin-dashboard-ranking-status"]'
      expect(wrapper.get(status).text()).toContain('common.reportStale')
      expect(chart.props('rankingItems')).toEqual(rankingResponse.ranking)
      await selectDistributionView(wrapper, 'admin.dashboard.viewModelDistribution')
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(2)
      expect(wrapper.get(status).text()).toContain('common.reportStale')
      await wrapper.get(status).get('button').trigger('click')
      await flushPromises()
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(3)
      expect(wrapper.find(status).exists()).toBe(false)
      expect(wrapper.get('.admin-model-card').text()).toContain('admin.dashboard.noDataAvailable')
    } finally {
      wrapper.unmount()
      log.mockRestore()
    }
  })

  it('does not show empty ranking or an error when the first ranking request is canceled', async () => {
    getUserSpendingRanking.mockRejectedValueOnce(new AxiosError('canceled', AxiosError.ERR_CANCELED))
    const wrapper = mountReports(true)
    try {
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      await flushPromises()
      const card = wrapper.get('.admin-model-card')
      expect(card.text()).not.toContain('admin.dashboard.noDataAvailable')
      expect(card.find('[role="alert"]').exists()).toBe(false)
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps a successful token trend available when the captured model, user trend and ranking requests return 500', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-21T14:21:40Z'))
    const offset = vi.spyOn(Date.prototype, 'getTimezoneOffset').mockReturnValue(-480)
    const resolveOptions = Intl.DateTimeFormat.prototype.resolvedOptions
    const timezone = vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockImplementation(function (this: Intl.DateTimeFormat) {
      return { ...resolveOptions.call(this), timeZone: 'Asia/Shanghai' }
    })
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const adapter = apiClient.defaults.adapter
    const requests: InternalAxiosRequestConfig[] = []
    const failures: string[] = []
    const bounds = { start_date: '2026-12-20T22:21:40', end_date: '2026-12-21T22:21:40' }
    const snapshot = {
      generated_at: '2026-12-21T14:21:40Z', start_date: '2026-12-20', end_date: '2026-12-21', granularity: 'hour'
    }
    apiClient.defaults.adapter = async (config) => {
      requests.push(config)
      const params = config.params
      const json = (data: unknown): AxiosResponse => ({
        config, headers: {}, status: 200, statusText: 'OK', data: { code: 0, data }
      })
      const fail = (message: string): never => {
        failures.push(message)
        throw new AxiosError(message, AxiosError.ERR_BAD_RESPONSE, config, undefined, {
          config, headers: {}, status: 500, statusText: 'Internal Server Error', data: { code: 500, message }
        })
      }
      switch (config.url) {
        case '/admin/dashboard/snapshot-v2':
          if (params.include_stats) return json({ ...snapshot, stats: { ...createDashboardStats(), today_requests: 51 } })
          if (params.include_model_stats) {
            if (!params.refresh) return fail('failed to get model statistics')
            return json({ ...snapshot, models: [modelPoint] })
          }
          return json({ ...snapshot, trend: [trendPoint] })
        case '/admin/dashboard/users-trend':
          if (!params.refresh) return fail('Failed to get user usage trend')
          return json({ ...snapshot, trend: [userTrendPoint] })
        case '/admin/dashboard/users-ranking':
          if (!params.refresh) return fail('Failed to get user spending ranking')
          return json(rankingResponse)
        default: throw new Error('Unexpected dashboard request: ' + config.url)
      }
    }
    getSnapshotV2.mockImplementation(dashboardAPI.getSnapshotV2)
    getUserUsageTrend.mockImplementation(dashboardAPI.getUserUsageTrend)
    getUserSpendingRanking.mockImplementation(dashboardAPI.getUserSpendingRanking)
    const wrapper = mountReports(true)

    try {
      await flushPromises()
      expect(failures).toEqual([
        'failed to get model statistics', 'Failed to get user usage trend'
      ])
      expect(wrapper.findAllComponents({ name: 'DashboardStat' })).toHaveLength(8)
      expect(wrapper.get('[data-testid="admin-stat-requests"]').text()).toContain('51')
      expect(wrapper.get('.admin-trend-card').text()).toContain('9.00K')
      expect(wrapper.getComponent({ name: 'TokenUsageTrend' }).props('trendData')).toEqual([trendPoint])
      const distribution = wrapper.getComponent({ name: 'ModelDistributionChart' })
      expect(distribution.props('modelStatsError')).toBe(true)
      expect(distribution.props('rankingError')).toBe(false)

      const include = (stats: boolean, trend: boolean, models: boolean) => ({
        include_stats: stats, include_trend: trend, include_model_stats: models,
        include_group_stats: false, include_users_trend: false
      })
      const request = (url: string, params: Record<string, unknown>) => ({
        method: 'get', url, params: { timezone: 'Asia/Shanghai', ...params }, timeout: 180000, signal: expect.any(AbortSignal)
      })
      expect(requests.map(({ method, url, params, timeout, signal }) => ({ method, url, params, timeout, signal })))
        .toEqual([
          request('/admin/dashboard/snapshot-v2', include(true, false, false)),
          request('/admin/dashboard/snapshot-v2', { ...bounds, granularity: 'hour', ...include(false, true, false) }),
          request('/admin/dashboard/snapshot-v2', { ...bounds, granularity: 'hour', ...include(false, false, true) }),
          request('/admin/dashboard/users-trend', { ...bounds, granularity: 'hour', limit: 12 })
        ])

      const modelStatus = '[data-testid="admin-dashboard-model-status"]'
      const rankingStatus = '[data-testid="admin-dashboard-ranking-status"]'
      const userTrendStatus = '[data-testid="admin-dashboard-user-trend-status"]'
      expect(wrapper.get(modelStatus).attributes('role')).toBe('alert')
      expect(wrapper.get(userTrendStatus).attributes('role')).toBe('alert')
      expect(wrapper.find(rankingStatus).exists()).toBe(false)
      expect(wrapper.find('[data-testid="admin-dashboard-overview-status"]').exists()).toBe(false)

      await wrapper.get(modelStatus).get('button').trigger('click')
      await flushPromises()
      expect(distribution.props('modelStats')).toEqual([modelPoint])
      expect(wrapper.find(modelStatus).exists()).toBe(false)
      expect(wrapper.get(userTrendStatus).attributes('role')).toBe('alert')

      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      await flushPromises()
      expect(failures.at(-1)).toBe('Failed to get user spending ranking')
      expect(distribution.props('rankingError')).toBe(true)
      expect(wrapper.get(rankingStatus).attributes('role')).toBe('alert')
      await selectDistributionView(wrapper, 'admin.dashboard.viewModelDistribution')
      await selectDistributionView(wrapper, 'admin.dashboard.viewSpendingRanking')
      expect(wrapper.get(rankingStatus).attributes('role')).toBe('alert')
      expect(requests.filter(({ url }) => url === '/admin/dashboard/users-ranking')).toHaveLength(1)
      await wrapper.get(rankingStatus).get('button').trigger('click')
      await wrapper.get(userTrendStatus).get('button').trigger('click')
      await flushPromises()
      expect(wrapper.find(rankingStatus).exists()).toBe(false)
      expect(wrapper.find(userTrendStatus).exists()).toBe(false)
      expect(distribution.props('rankingItems')).toEqual(rankingResponse.ranking)
      expect(wrapper.get('[data-testid="admin-dashboard-user-trend"]').text()).toContain('7.00K')
      expect(requests.slice(4).map(({ url, params, method, timeout, signal }) => ({ url, params, method, timeout, signal }))).toEqual([
        request('/admin/dashboard/snapshot-v2', { ...bounds, granularity: 'hour', ...include(false, false, true), refresh: true }),
        request('/admin/dashboard/users-ranking', { ...bounds, limit: 12 }),
        request('/admin/dashboard/users-ranking', { ...bounds, limit: 12, refresh: true }),
        request('/admin/dashboard/users-trend', { ...bounds, granularity: 'hour', limit: 12, refresh: true })
      ])
    } finally {
      wrapper.unmount()
      apiClient.defaults.adapter = adapter
      log.mockRestore()
      offset.mockRestore()
      timezone.mockRestore()
      vi.useRealTimers()
    }
  })

  it('keeps the last successful value and chart visible when a same-range refresh times out', async () => {
    getSnapshotV2.mockImplementation((params) => {
      if (params.refresh && (params.include_trend || params.include_stats)) {
        return Promise.reject(new AxiosError('timeout of 180000ms exceeded', AxiosError.ECONNABORTED))
      }
      if (params.include_stats) return Promise.resolve({ stats: { ...createDashboardStats(), today_requests: 51 } })
      return Promise.resolve({ trend: [trendPoint], models: [] })
    })
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountReports()
    try {
      await flushPromises()
      expect(wrapper.get('.admin-trend-card').text()).toContain('9.00K')
      wrapper.getComponent({ name: 'DashboardToolbar' }).vm.$emit('refresh')
      await flushPromises()
      expect(wrapper.get('[data-testid="admin-stat-requests"]').text()).toContain('51')
      expect(wrapper.get('.admin-trend-card').text()).toContain('9.00K')
      expect(wrapper.getComponent({ name: 'TokenUsageTrend' }).props('trendData')).toEqual([trendPoint])
      expect(wrapper.get('.admin-trend-card [role="alert"]').text()).toContain('common.reportStale')
      expect(wrapper.get('[data-testid="admin-dashboard-overview-status"]').text()).toContain('common.reportStale')
      expect(wrapper.getComponent({ name: 'ModelDistributionChart' }).props('modelStatsError')).toBe(false)
    } finally {
      wrapper.unmount()
      log.mockRestore()
    }
  })

  it('shows selected-range totals from the successful trend with a placeholder for unavailable account cost', async () => {
    getSnapshotV2.mockImplementation((params) => {
      if (params.include_stats) return Promise.resolve({ stats: { ...createDashboardStats(), today_requests: 51 } })
      if (params.include_model_stats) return Promise.reject(new Error('failed to get model statistics'))
      return Promise.resolve({ trend: [trendPoint] })
    })
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountReports()
    try {
      await flushPromises()
      wrapper.getComponent({ name: 'DashboardToolbar' }).vm.$emit('dateRangeChange', {
        startDate: '2026-12-21T00:00:00', endDate: '2026-12-21T23:59:59', preset: null
      })
      await flushPromises()
      expect(wrapper.get('[data-testid="admin-stat-requests"] .dashboard-stat-value').text()).toBe('37')
      const tokens = wrapper.get('[data-testid="admin-stat-tokens"]')
      expect(tokens.get('.dashboard-stat-value').text()).toBe('9.00K')
      expect(tokens.text()).toContain('$3.80')
      expect(tokens.text()).toContain('admin.dashboard.accountCost -')
      expect(tokens.text()).not.toContain('$0.0000')
    } finally {
      wrapper.unmount()
      log.mockRestore()
    }
  })

  it('ignores a late response and a late failure from refresh after changing chart granularity', async () => {
    const oldTrend = deferred<{ trend: typeof trendPoint[] }>()
    const oldUsersTrend = deferred<{ trend: typeof userTrendPoint[] }>()
    getSnapshotV2.mockImplementation((params) => {
      if (params.include_stats) return Promise.resolve({ stats: { ...createDashboardStats(), today_requests: 51 } })
      if (params.include_model_stats) return Promise.resolve({ models: [modelPoint] })
      if (params.refresh) return oldTrend.promise
      return Promise.resolve({ trend: [{ ...trendPoint, total_tokens: params.granularity === 'day' ? 19000 : 9000 }] })
    })
    getUserUsageTrend.mockImplementation((params) => params.refresh
      ? oldUsersTrend.promise
      : Promise.resolve({ trend: [userTrendPoint] }))
    getUserSpendingRanking.mockResolvedValue(rankingResponse)
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountReports()
    try {
      await flushPromises()
      wrapper.getComponent({ name: 'ModelDistributionChart' }).vm.$emit('view-change', 'spending_ranking')
      await flushPromises()
      const toolbar = wrapper.getComponent({ name: 'DashboardToolbar' })
      toolbar.vm.$emit('refresh')
      await flushPromises()
      expect(toolbar.props('refreshing')).toBe(true)
      const superseded = getSnapshotV2.mock.calls.find(([params]) => params.refresh && params.include_trend)![0].signal
      const supersededUsers = getUserUsageTrend.mock.lastCall![0].signal

      toolbar.vm.$emit('update:granularity', 'day')
      toolbar.vm.$emit('granularityChange', 'day')
      await flushPromises()
      expect(superseded.aborted).toBe(true)
      expect(supersededUsers.aborted).toBe(true)
      expect(toolbar.props('refreshing')).toBe(false)
      expect(getSnapshotV2.mock.calls.filter(([params]) => params.include_model_stats)).toHaveLength(2)
      expect(getUserSpendingRanking).toHaveBeenCalledTimes(2)

      oldTrend.resolve({ trend: [trendPoint] })
      oldUsersTrend.reject(new Error('late 500'))
      await flushPromises()
      expect(wrapper.get('.admin-trend-card').text()).toContain('19.00K')
      expect(wrapper.get('[data-testid="admin-dashboard-user-trend"]').text()).toContain('7.00K')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(log).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      log.mockRestore()
    }
  })

  it('restores chart successes independently of overview and does not reuse them after a refresh moves the range', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-21T14:21:40Z'))
    let revalidating = false
    getSnapshotV2.mockImplementation((params) => {
      if (params.include_stats && revalidating) return Promise.resolve({ stats: { ...createDashboardStats(), today_requests: 53 } })
      if (params.include_stats || revalidating) return Promise.reject(new Error('report failed'))
      return Promise.resolve({ trend: [trendPoint], models: [modelPoint] })
    })
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const first = mountReports()
    let restored: ReturnType<typeof mountReports> | undefined
    try {
      await flushPromises()
      expect(first.findAllComponents({ name: 'DashboardStat' })).toHaveLength(0)
      expect(first.get('.admin-trend-card').text()).toContain('9.00K')
      first.unmount()

      revalidating = true
      restored = mountReports()
      await flushPromises()
      expect(restored.get('.admin-trend-card').text()).toContain('9.00K')
      expect(restored.get('.admin-trend-card [role="alert"]').text()).toContain('common.reportStale')
      const distribution = restored.getComponent({ name: 'ModelDistributionChart' })
      expect(distribution.props('modelStats')).toEqual([modelPoint])
      expect(distribution.props('modelStatsError')).toBe(false)

      const toolbar = restored.getComponent({ name: 'DashboardToolbar' })
      toolbar.vm.$emit('update:startDate', '2026-12-21T00:00:00')
      toolbar.vm.$emit('update:endDate', '2026-12-22T00:00:00')
      toolbar.vm.$emit('refresh')
      await flushPromises()
      expect(restored.get('[data-testid="admin-stat-requests"]').text()).toContain('53')
      expect(restored.get('.admin-trend-card').text()).not.toContain('9.00K')
      expect(restored.get('.admin-trend-card [role="alert"]').text()).not.toContain('common.reportStale')
      expect(restored.findComponent({ name: 'TokenUsageTrend' }).exists()).toBe(false)
      expect(distribution.props('modelStats')).toEqual([])
      expect(distribution.props('modelStatsError')).toBe(true)
      expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({
        start_date: '2026-12-21T00:00:00', end_date: '2026-12-22T00:00:00', refresh: true, include_trend: true
      }))
    } finally {
      if (restored) restored.unmount()
      else first.unmount()
      log.mockRestore()
      vi.useRealTimers()
    }
  })

  it('does not report cancellations and discards requests invalidated by the view cache or unmount', async () => {
    const trend = deferred<{ trend: typeof trendPoint[] }>()
    const ranking = deferred<typeof rankingResponse>()
    getSnapshotV2.mockImplementation((params) => {
      if (params.include_stats) return Promise.resolve({ stats: createDashboardStats() })
      if (params.include_trend) return trend.promise
      return Promise.resolve({ models: [modelPoint] })
    })
    getUserUsageTrend.mockRejectedValueOnce(new AxiosError('canceled', AxiosError.ERR_CANCELED))
    getUserSpendingRanking.mockImplementationOnce(() => ranking.promise)
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountReports()
    try {
      await flushPromises()
      wrapper.getComponent({ name: 'ModelDistributionChart' }).vm.$emit('view-change', 'spending_ranking')
      await flushPromises()
      const recent = wrapper.get('[data-testid="admin-dashboard-user-trend"]')
      expect(recent.text()).not.toContain('admin.dashboard.noDataAvailable')
      expect(recent.find('[role="alert"]').exists()).toBe(false)

      clearViewCache()
      trend.resolve({ trend: [trendPoint] })
      await flushPromises()
      expect(wrapper.get('.admin-trend-card').text()).not.toContain('9.00K')
      expect(wrapper.findComponent({ name: 'TokenUsageTrend' }).exists()).toBe(false)
      expect(log).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      log.mockRestore()
    }
    expect(getUserSpendingRanking.mock.calls[0][0].signal.aborted).toBe(true)
    ranking.resolve(rankingResponse)
    await flushPromises()
    expect(getViewCache('admin:dashboard:report:users-ranking')).toBeUndefined()
  })

  it('uses last 24 hours as default dashboard range', async () => {
    mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          Icon: true,
          DateRangePicker: true,
          Select: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })

    await flushPromises()

    const range = getSnapshotV2.mock.calls[1][0]
    expect(range.start_date).toMatch(/T\d{2}:\d{2}:\d{2}$/)
    expect(new Date(range.end_date).getTime() - new Date(range.start_date).getTime()).toBe(86400000)
    expect(Math.abs(Date.now() - new Date(range.end_date).getTime())).toBeLessThan(5000)

    expect(getSnapshotV2).toHaveBeenCalledTimes(3)
    expect(getSnapshotV2).toHaveBeenNthCalledWith(1, expect.objectContaining({
      include_stats: true,
      include_trend: false,
      include_model_stats: false
    }))
    expect(getSnapshotV2).toHaveBeenNthCalledWith(2, expect.objectContaining({
      include_stats: false,
      include_trend: true,
      include_model_stats: false,
      start_date: range.start_date,
      end_date: range.end_date,
      granularity: 'hour'
    }))
    expect(getSnapshotV2).toHaveBeenNthCalledWith(3, expect.objectContaining({
      include_stats: false,
      include_trend: false,
      include_model_stats: true,
      start_date: range.start_date,
      end_date: range.end_date,
      granularity: 'hour'
    }))
  })

  it('shows overview cards while reports wait and retains them on report failure', async () => {
    let failReport!: (error: Error) => void
    const pending = new Promise((_, reject) => { failReport = reject })
    getSnapshotV2.mockImplementation((params) => params.include_stats
      ? Promise.resolve({ stats: createDashboardStats() })
      : pending)
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          TokenUsageTrend: true,
          ModelDistributionChart: true,
          Line: true
        }
      }
    })
    try {
      await flushPromises()
      expect(wrapper.findAllComponents({ name: 'DashboardStat' })).toHaveLength(8)
      expect(wrapper.findComponent({ name: 'TokenUsageTrend' }).exists()).toBe(true)
      failReport(new Error('report timeout'))
      await flushPromises()
      expect(wrapper.findAllComponents({ name: 'DashboardStat' })).toHaveLength(8)
      expect(wrapper.findComponent({ name: 'TokenUsageTrend' }).exists()).toBe(false)
      expect(wrapper.get('[data-testid="admin-dashboard-trend-status"]').text()).toContain('admin.dashboard.failedToLoad')
      const chart = wrapper.getComponent({ name: 'ModelDistributionChart' })
      expect(chart.props('modelStatsError')).toBe(true)
      expect(chart.props('rankingError')).toBe(false)
    } finally {
      wrapper.unmount()
      log.mockRestore()
    }
  })

  it('keeps every stat number in the eight tiles and the group pricing link', async () => {
    const authStore = useAuthStore()
    authStore.user = { id: 1, role: 'admin' } as NonNullable<typeof authStore.user>
    getSnapshotV2.mockResolvedValue({
      stats: {
        ...createDashboardStats(),
        total_api_keys: 26, active_api_keys: 23,
        total_accounts: 24, normal_accounts: 19, error_accounts: 2,
        today_requests: 49, total_requests: 1233,
        total_users: 34, today_new_users: 4, active_users: 26,
        today_tokens: 564180, today_actual_cost: 2.35, today_account_cost: 2.25, today_cost: 2.4,
        total_tokens: 2450000, total_actual_cost: 10.02, total_account_cost: 9.58, total_cost: 10.5,
        rpm: 7, tpm: 2620, average_duration_ms: 1340,
        users_with_balance: 128, users_with_balance_total: 4321.5
      },
      trend: [],
      models: []
    })
    const wrapper = mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })
    await flushPromises()

    expect(wrapper.findAllComponents({ name: 'DashboardStat' })).toHaveLength(8)
    const text = wrapper.text()
    for (const value of [
      '26', '23 common.active', '24', '19 common.active', '2 common.error',
      '49', '1,233', '34', '+4',
      '564.18K', '$2.35', '$2.25', '$2.40', '2.45M', '$10.02', '$9.58', '$10.50',
      // 余额卡：总余额在上，有余额的用户数在下。
      '7', 'RPM', '2.62K', 'TPM', '4.32K', '128 admin.dashboard.usersWithBalanceUnit'
    ]) expect(text).toContain(value)
    const links = wrapper.findAllComponents({ name: 'RouterLink' }).map((link) => link.props('to'))
    expect(links).toContain('/admin/groups')
    expect(links).toContain('/admin/users')
    expect(links).toContain('/admin/accounts')
    expect(links).toContain('/admin/ops-center')
    expect(links).toContain('/admin/tickets')
    expect(links).toContain('/admin/settings')
    wrapper.unmount()
  })

  it('uses public payment availability for delegated quick links and keeps settings primary-only', async () => {
    const authStore = useAuthStore()
    const appStore = useAppStore()
    const adminSettingsStore = useAdminSettingsStore()
    authStore.user = { id: 2, role: 'admin' } as NonNullable<typeof authStore.user>
    adminSettingsStore.setPaymentEnabledLocal(false)
    appStore.cachedPublicSettings!.payment_enabled = true
    const wrapper = mountReports()
    const links = () => wrapper.getComponent({ name: 'DashboardQuickLinks' })
      .findAllComponents({ name: 'RouterLink' }).map(link => link.props('to'))

    try {
      await flushPromises()
      expect(links()).toContain('/admin/orders')
      expect(links()).toContain('/admin/accounts')
      expect(links()).not.toContain('/admin/settings')

      adminSettingsStore.setPaymentEnabledLocal(true)
      appStore.cachedPublicSettings!.payment_enabled = false
      await flushPromises()
      expect(links()).not.toContain('/admin/orders')
    } finally {
      wrapper.unmount()
    }
  })

  it('surfaces account pool ratelimit/overload badges and gates quick actions by role, simple mode, payment and unread tickets', async () => {
    const authStore = useAuthStore()
    const adminSettingsStore = useAdminSettingsStore()
    const ticketStore = useTicketNotificationStore()
    authStore.user = { id: 1, role: 'admin' } as NonNullable<typeof authStore.user>
    adminSettingsStore.setPaymentEnabledLocal(true)
    ticketsStats.mockResolvedValue({ unread: 5, total: 12 })
    await ticketStore.fetchSummary('admin', true)

    getSnapshotV2.mockResolvedValue({
      stats: {
        ...createDashboardStats(),
        total_accounts: 10,
        normal_accounts: 7,
        error_accounts: 1,
        ratelimit_accounts: 1,
        overload_accounts: 1
      },
      trend: [],
      models: []
    })

    const mountView = () =>
      mount(DashboardView, {
        global: {
          stubs: {
            AppLayout: { template: '<div><slot /></div>' },
            LoadingSpinner: true,
            ModelDistributionChart: true,
            TokenUsageTrend: true,
            Line: true
          }
        }
      })

    const wrapper = mountView()
    try {
      await flushPromises()

      expect(wrapper.text()).toContain('1 opsCenter.rateLimited')
      expect(wrapper.text()).toContain('1 opsCenter.overloaded')
      expect(wrapper.text()).toContain('5')
      const links = wrapper.findAllComponents({ name: 'RouterLink' }).map((link) => link.props('to'))
      expect(links).toEqual([
        '/admin/users',
        '/admin/accounts',
        '/admin/groups',
        '/admin/ops-center',
        '/admin/orders',
        '/admin/tickets',
        '/admin/settings'
      ])

      // Simple mode hides user management & orders
      authStore.setAuthFromResponse({
        access_token: 'test-token',
        token_type: 'Bearer',
        user: { id: 1, role: 'admin', run_mode: 'simple' } as NonNullable<typeof authStore.user>
      })
      await flushPromises()
      const simpleLinks = wrapper.findAllComponents({ name: 'RouterLink' }).map((link) => link.props('to'))
      expect(simpleLinks).not.toContain('/admin/users')
      expect(simpleLinks).not.toContain('/admin/orders')
      expect(simpleLinks).toContain('/admin/accounts')
      expect(simpleLinks).toContain('/admin/settings')

      // Admin observer sees usage only
      authStore.setAuthFromResponse({
        access_token: 'test-token',
        token_type: 'Bearer',
        user: { id: 2, role: 'observer', run_mode: 'standard' } as NonNullable<typeof authStore.user>
      })
      await flushPromises()
      const observerLinks = wrapper.findAllComponents({ name: 'RouterLink' }).map((link) => link.props('to'))
      expect(observerLinks).toEqual(['/admin/usage'])
    } finally {
      authStore.clearAuth()
      wrapper.unmount()
    }
  })

  it('updates above-the-fold range KPIs and chart loading feedback on date range selection, and passes refresh=true on manual refresh', async () => {
    getSnapshotV2.mockImplementation((params) => {
      if (params.include_stats) {
        return Promise.resolve({
          stats: {
            ...createDashboardStats(),
            today_requests: 12,
            total_requests: 500,
            today_tokens: 12000,
            today_actual_cost: 0.5,
            today_account_cost: 0.4,
            today_cost: 0.6
          }
        })
      }
      if (params.start_date === '2026-12-06' && params.end_date === '2026-12-06') {
        return Promise.resolve({
          trend: [
            {
              date: '2026-12-06 08:00',
              requests: 88,
              input_tokens: 40000,
              output_tokens: 10000,
              cache_creation_tokens: 0,
              cache_read_tokens: 5000,
              total_tokens: 55000,
              cost: 4.5,
              actual_cost: 3.8
            }
          ],
          models: [
            {
              model: 'claude-sonnet-4-5',
              requests: 88,
              input_tokens: 40000,
              output_tokens: 10000,
              cache_creation_tokens: 0,
              cache_read_tokens: 5000,
              total_tokens: 55000,
              cost: 4.5,
              actual_cost: 3.8,
              account_cost: 3.2
            }
          ]
        })
      }
      return Promise.resolve({ trend: [], models: [] })
    })

    const wrapper = mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })

    try {
      await flushPromises()
      expect(wrapper.find('[data-testid="admin-dashboard-range-banner"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="admin-stat-requests"]').text()).toContain('12')

      // Select Yesterday from DashboardToolbar
      const toolbar = wrapper.getComponent({ name: 'DashboardToolbar' })
      toolbar.vm.$emit('update:startDate', '2026-12-06')
      toolbar.vm.$emit('update:endDate', '2026-12-06')
      toolbar.vm.$emit('dateRangeChange', {
        startDate: '2026-12-06',
        endDate: '2026-12-06',
        preset: 'yesterday'
      })
      await flushPromises()

      expect(wrapper.get('[data-testid="admin-dashboard-range-banner"]').text()).toContain('2026-12-06')
      expect(wrapper.get('[data-testid="admin-stat-requests"]').text()).toContain('88')
      expect(wrapper.get('[data-testid="admin-stat-tokens"]').text()).toContain('55.00K')
      expect(wrapper.get('[data-testid="admin-stat-tokens"]').text()).toContain('$3.80')
      expect(wrapper.get('[data-testid="admin-stat-tokens"]').text()).toContain('$3.20')
      expect(wrapper.get('[data-testid="admin-stat-tokens"]').text()).toContain('$4.50')

      // Manual refresh passes refresh: true to all dashboard endpoints
      wrapper.getComponent({ name: 'ModelDistributionChart' }).vm.$emit('view-change', 'spending_ranking')
      await flushPromises()
      getSnapshotV2.mockClear()
      getUserUsageTrend.mockClear()
      getUserSpendingRanking.mockClear()

      toolbar.vm.$emit('refresh')
      await flushPromises()

      expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({ include_stats: true, refresh: true }))
      expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({
        include_stats: false,
        start_date: '2026-12-06',
        end_date: '2026-12-06',
        refresh: true
      }))
      expect(getUserUsageTrend).toHaveBeenCalledWith(expect.objectContaining({
        start_date: '2026-12-06',
        end_date: '2026-12-06',
        refresh: true
      }))
      expect(getUserSpendingRanking).toHaveBeenCalledWith(expect.objectContaining({
        start_date: '2026-12-06',
        end_date: '2026-12-06',
        refresh: true
      }))

      // Reset returns KPI tiles back to default Today stats
      await wrapper.get('[data-testid="admin-dashboard-range-reset"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-testid="admin-dashboard-range-banner"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="admin-stat-requests"]').text()).toContain('12')
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps toolbar refreshing state active while user trend or spending ranking is still loading', async () => {
    let resolveRanking!: (value: any) => void
    getUserSpendingRanking.mockImplementationOnce(() => new Promise((resolve) => { resolveRanking = resolve }))

    const wrapper = mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })

    try {
      await flushPromises()
      const toolbar = wrapper.getComponent({ name: 'DashboardToolbar' })
      expect(toolbar.props('refreshing')).toBe(false)
      wrapper.getComponent({ name: 'ModelDistributionChart' }).vm.$emit('view-change', 'spending_ranking')
      await flushPromises()
      expect(toolbar.props('refreshing')).toBe(true)

      resolveRanking({
        ranking: [],
        total_actual_cost: 0,
        total_requests: 0,
        total_tokens: 0,
        start_date: '',
        end_date: ''
      })
      await flushPromises()
      expect(toolbar.props('refreshing')).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it.each([1, 2])('shows cached upstream balance for admin %i and skips it completely for explicit observers (#1237)', async (adminId) => {
    const authStore = useAuthStore()
    authStore.user = { id: adminId, role: 'admin' } as NonNullable<typeof authStore.user>
    expect(authStore.isAdminObserver).toBe(false)
    getUpstreamMonitorOverview.mockResolvedValueOnce({
      generated_at: '2026-12-16T00:00:00Z',
      total_accounts: 4,
      with_balance: 3,
      healthy: 2,
      stale: 0,
      failed: 1,
      unsupported: 0,
      rate_known: 3,
      rate_changes_24h: 1,
      currencies: [
        { unit: 'USD', total: 240.5, accounts: 2 },
        { unit: 'CNY', total: 880, accounts: 1 }
      ],
      attention: [],
      spend: [],
      open_alerts: 1
    })

    const adminWrapper = mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })
    await flushPromises()

    expect(getUpstreamMonitorOverview).toHaveBeenCalledTimes(1)
    const card = adminWrapper.get('[data-testid="admin-dashboard-upstream-balance"]')
    expect(card.text()).toContain('$240.50')
    expect(card.text()).toContain('¥880.00')
    expect(adminWrapper.find('[data-testid="admin-dashboard-upstream-anomalies-btn"]').exists()).toBe(true)
    expect(adminWrapper.find('[data-testid="admin-dashboard-upstream-accounts-btn"]').exists()).toBe(true)
    const monitorLinks = adminWrapper.findAllComponents({ name: 'RouterLink' })
      .filter(link => card.element.contains(link.element)).map(link => link.props('to'))
    expect(monitorLinks.filter(to => to === '/admin/upstream-monitor')).toHaveLength(3)
    expect(monitorLinks).not.toContain('/admin/accounts/upstream-ops')
    adminWrapper.unmount()

    getUpstreamMonitorOverview.mockClear()
    authStore.setAuthFromResponse({
      access_token: 'test-token',
      token_type: 'Bearer',
      user: { id: 2, email: 'obs@test.com', role: 'observer', run_mode: 'standard' } as NonNullable<typeof authStore.user>
    })
    expect(authStore.isAdminObserver).toBe(true)
    const observerWrapper = mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })
    try {
      await flushPromises()

      expect(getUpstreamMonitorOverview).not.toHaveBeenCalled()
      expect(observerWrapper.find('[data-testid="admin-dashboard-upstream-balance"]').exists()).toBe(false)
    } finally {
      authStore.clearAuth()
      observerWrapper.unmount()
    }
  })

  it('shows deduplicated upstream count badge when multiple accounts share fewer upstreams (#1368)', async () => {
    getUpstreamMonitorOverview.mockResolvedValueOnce({
      generated_at: '2026-12-22T00:00:00Z',
      total_accounts: 80,
      with_balance: 80,
      unique_wallets: 6,
      unique_sites: 6,
      dedup_mode: 'site',
      healthy: 80,
      stale: 0,
      failed: 0,
      unsupported: 0,
      rate_known: 80,
      rate_changes_24h: 0,
      currencies: [
        { unit: 'USD', total: 2850, accounts: 80, unique_wallets: 6, unique_sites: 6, collapsed_accounts: 74, dedup_mode: 'site' }
      ],
      attention: [],
      spend: [],
      open_alerts: 0
    })

    const wrapper = mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })
    await flushPromises()

    const card = wrapper.get('[data-testid="admin-dashboard-upstream-balance"]')
    expect(card.text()).toContain('$2,850.00')
    expect(wrapper.find('[data-testid="admin-dashboard-upstream-unique-badge"]').exists()).toBe(true)
    expect(card.text()).toContain('admin.dashboard.upstreamBalance.dedupedBalanceCount')
    wrapper.unmount()
  })
})
