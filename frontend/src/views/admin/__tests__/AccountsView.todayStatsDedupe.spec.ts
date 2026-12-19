import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import UDropdownMenu from '@nuxt/ui/components/DropdownMenu.vue'
import AccountsView from '../AccountsView.vue'
import { stepUpGate } from '@/composables/useStepUpGate'

const { listAccounts, listWithEtag, getBatchTodayStats, getAllProxies, getAllGroups } = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      listWithEtag,
      getBatchTodayStats,
      getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({ enabled: true, interval_minutes: 30 }),
      delete: vi.fn(),
      batchClearError: vi.fn(),
      batchRefresh: vi.fn(),
      toggleSchedulable: vi.fn()
    },
    proxies: { getAll: getAllProxies },
    groups: { getAll: getAllGroups }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn(), showInfo: vi.fn() })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ token: 'test-token' })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

// Renders the usage cell of every row; the cell stub reports whether it was handed today's numbers.
const DataTableStub = {
  props: ['columns', 'data'],
  template: `<div><div v-for="row in data" :key="row.id">
    <div v-if="columns.some(col => col.key === 'today_stats')" data-testid="today-column"><slot name="cell-today_stats" :row="row" /></div>
    <div data-testid="usage-column"><slot name="cell-usage" :row="row" /></div>
  </div></div>`
}
const AccountUsageCellStub = {
  props: ['account', 'todayStats', 'todayStatsLoading'],
  template: `<span data-test="usage-cell" :data-today-stats="todayStats ? 'yes' : 'no'" />`
}

function mountView(realUsageCell = false) {
  return mount(AccountsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' },
        DataTable: DataTableStub,
        HelpTooltip: true,
        Pagination: { emits: ['update:page'], template: `<button data-testid="next-page" @click="$emit('update:page', 2)">next</button>` },
        ConfirmDialog: true,
        AccountTableActions: {
          emits: ['refresh'],
          template: `<div><button data-testid="refresh-accounts" @click="$emit('refresh')">refresh</button><slot name="beforeCreate" /><slot name="after" /></div>`
        },
        AccountTableFilters: { props: ['groups'], template: '<div><slot name="actions" /></div>' },
        AccountBulkActionsBar: true,
        AccountActionMenu: true,
        ImportDataModal: true,
        ReAuthAccountModal: true,
        AccountTestModal: true,
        AccountBatchTestModal: true,
        AccountStatsModal: true,
        ScheduledTestsPanel: true,
        SyncFromCrsModal: true,
        TempUnschedStatusModal: true,
        ErrorPassthroughRulesModal: true,
        TLSFingerprintProfilesModal: true,
        CreateAccountModal: true,
        EditAccountModal: true,
        BulkEditAccountModal: true,
        PlatformTypeBadge: true,
        AccountCapacityCell: true,
        AccountStatusIndicator: true,
        AccountGroupsCell: true,
        AccountUsageCell: realUsageCell ? false : AccountUsageCellStub,
        Icon: true
      }
    }
  })
}

const usageCellGetsStats = (wrapper: ReturnType<typeof mountView>) =>
  wrapper.get('[data-test="usage-cell"]').attributes('data-today-stats')

describe('admin AccountsView today stats are shown once', () => {
  beforeEach(() => {
    localStorage.clear()
    listAccounts.mockReset().mockResolvedValue({
      items: [{
        id: 11, name: 'grok-key', platform: 'grok', type: 'apikey', status: 'active', schedulable: true,
        created_at: '2026-11-05T00:00:00Z', updated_at: '2026-11-05T00:00:00Z'
      }],
      total: 1, page: 1, page_size: 20, pages: 1
    })
    listWithEtag.mockReset().mockResolvedValue({ notModified: true, etag: null, data: null })
    getBatchTodayStats.mockReset().mockResolvedValue({
      stats: { '11': { requests: 5, tokens: 10, cost: 1, user_cost: 1 } }
    })
    getAllProxies.mockReset().mockResolvedValue([])
    getAllGroups.mockReset().mockResolvedValue([])
  })

  it('hands the numbers to the usage column while the dedicated column is hidden (the default layout)', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(usageCellGetsStats(wrapper)).toBe('yes')
  })

  it('holds them back when the dedicated column was already switched on', async () => {
    localStorage.setItem('account-hidden-columns', JSON.stringify([]))
    const wrapper = mountView()
    await flushPromises()
    expect(getBatchTodayStats).toHaveBeenCalled()
    expect(usageCellGetsStats(wrapper)).toBe('no')
  })

  it('moves the numbers out of the usage column the moment the dedicated column is switched on', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(usageCellGetsStats(wrapper)).toBe('yes')

    const menu = wrapper.findAllComponents(UDropdownMenu).find(m =>
      (m.props('items') as any[]).flat().some(item => item?.type === 'checkbox' && item?.label === 'admin.accounts.columns.todayStats'))
    expect(menu).toBeDefined()
    ;(menu!.props('items') as any[]).flat().find(item => item?.label === 'admin.accounts.columns.todayStats').onUpdateChecked(true)
    await flushPromises()

    expect(usageCellGetsStats(wrapper)).toBe('no')
  })

  it.each([false, true])('marks old stats through retries in both layouts (dedicated = %s)', async (dedicated) => {
    if (dedicated) localStorage.setItem('account-hidden-columns', '[]')
    const column = dedicated ? '[data-testid="today-column"]' : '[data-testid="usage-column"]'
    const status = '[data-testid="account-today-report-status"]'
    const httpError = { status: 500, code: 500, message: 'Report failed' }
    let rejectRetry!: (reason: unknown) => void
    let finishRetry!: (response: unknown) => void
    getBatchTodayStats.mockResolvedValueOnce({ stats: { '11': { requests: 5, tokens: 10, cost: 1, user_cost: 1 } } })
      .mockRejectedValueOnce(httpError)
      .mockImplementationOnce(() => new Promise((_, reject) => { rejectRetry = reject }))
      .mockImplementationOnce(() => new Promise(resolve => { finishRetry = resolve }))
    const wrapper = mountView(true)
    await flushPromises()
    expect(wrapper.get(column).text()).toContain('$1.00')
    await wrapper.get('[data-testid="refresh-accounts"]').trigger('click')
    await flushPromises()
    expect(wrapper.get(status).text()).toContain('common.reportFailed')
    expect(wrapper.get(status).text()).toContain('common.reportStale')
    await wrapper.get(status + ' button').trigger('click')
    expect(wrapper.get(status).text()).toContain('common.loading')
    expect(wrapper.get(status).text()).toContain('common.reportStale')
    expect(wrapper.get(column).text()).toContain('$1.00')
    await wrapper.get('[data-testid="refresh-accounts"]').trigger('click')
    await flushPromises()
    expect(getBatchTodayStats).toHaveBeenCalledTimes(3)
    rejectRetry(httpError)
    await flushPromises()
    expect(wrapper.get(status).text()).toContain('common.reportStale')
    await wrapper.get(status + ' button').trigger('click')
    expect(wrapper.get(status).text()).toContain('common.reportStale')
    finishRetry({ stats: { '11': { requests: 0, tokens: 0, cost: 0, user_cost: 0 } } })
    await flushPromises()
    expect(wrapper.get(column).text()).toContain('$0.00')
    expect(wrapper.find(status).exists()).toBe(false)
    wrapper.unmount()
  })

  it('distinguishes silent step-up, missing IDs and cancellation across account pages', async () => {
    const stepUp = { status: 403, code: 'STEP_UP_REQUIRED', reason: 'STEP_UP_REQUIRED', message: 'stepUp.required', silentStepUp: true }
    const status = '[data-testid="account-today-report-status"]'
    const prompt = vi.spyOn(stepUpGate, 'prompt')
    let finishOld!: (response: unknown) => void
    const row = { id: 11, name: 'first', platform: 'grok', type: 'apikey', status: 'active', schedulable: true }
    listAccounts.mockImplementation(async (page: number) => ({
      items: [{ ...row, id: page === 2 ? 12 : 11 }], total: 21, page, page_size: 20, pages: 2,
    }))
    getBatchTodayStats.mockRejectedValueOnce(stepUp).mockResolvedValueOnce({ stats: {} })
      .mockImplementationOnce(() => new Promise(resolve => { finishOld = resolve }))
      .mockRejectedValueOnce({ code: 'ERR_CANCELED', message: 'canceled' })
    const wrapper = mountView(true)
    await flushPromises()
    expect(wrapper.get(status).text()).toContain('stepUp.silentReadBlocked')
    expect(wrapper.get(status).text()).not.toContain('common.reportStale')
    expect(wrapper.get('[data-testid="usage-column"]').text()).not.toContain('$0.00')
    expect(prompt).not.toHaveBeenCalled()
    await wrapper.get(status + ' button').trigger('click')
    await flushPromises()
    expect(wrapper.get(status).text()).toContain('common.reportFailed')
    await wrapper.get(status + ' button').trigger('click')
    expect(wrapper.get(status).text()).toContain('common.loading')
    await wrapper.get('[data-testid="next-page"]').trigger('click')
    await flushPromises()
    expect(getBatchTodayStats.mock.calls[2][1].aborted).toBe(true)
    expect(getBatchTodayStats.mock.lastCall?.[0]).toEqual([12])
    finishOld({ stats: { '11': { requests: 19, tokens: 99, cost: 99 } } })
    await flushPromises()
    expect(wrapper.find(status).exists()).toBe(false)
    expect(wrapper.get('[data-testid="usage-column"]').text()).not.toContain('$99')
    prompt.mockRestore()
    wrapper.unmount()
  })
})
