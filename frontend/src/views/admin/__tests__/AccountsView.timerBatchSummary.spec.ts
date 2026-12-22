import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import AccountActionMenu from '@/components/admin/account/AccountActionMenu.vue'
import AccountDetailSlideover from '@/components/admin/account/AccountDetailSlideover.vue'

import AccountsView from '../AccountsView.vue'

const {
  listAccounts,
  listWithEtag,
  getBatchTodayStats,
  getUpstreamBillingProbeSettings,
  getAllProxies,
  getAllGroups,
  batchSummary,
  listTimers,
  previewTimer,
  saveTimer,
  cancelTimer,
  setSchedulable,
  confirmAction,
  authState
} = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getUpstreamBillingProbeSettings: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn(),
  batchSummary: vi.fn(),
  listTimers: vi.fn(),
  previewTimer: vi.fn(),
  saveTimer: vi.fn(),
  cancelTimer: vi.fn(),
  setSchedulable: vi.fn(),
  confirmAction: vi.fn(),
  authState: { isSimpleMode: false, isAdmin: true, isAdminObserver: false, isDelegatedAdmin: false }
}))

vi.mock('@/composables/useConfirmation', () => ({
  confirm: confirmAction
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      listWithEtag,
      getById: vi.fn(),
      refreshCredentials: vi.fn(),
      getBatchTodayStats,
      getUpstreamBillingProbeSettings,
      delete: vi.fn(),
      batchClearError: vi.fn(),
      batchRefresh: vi.fn(),
      setSchedulable
    },
    proxies: { getAll: getAllProxies },
    groups: { getAll: getAllGroups }
  }
}))

vi.mock('@/api/admin/schedulableTimers', () => ({
  schedulableTimersAPI: {
    batchSummary,
    list: listTimers,
    preview: previewTimer,
    save: saveTimer,
    cancel: cancelTimer
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showWarning: vi.fn(), showSuccess: vi.fn(), showInfo: vi.fn() })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] } },
  template: `
    <div>
      <div v-for="row in data" :key="row.id" :data-row-id="row.id">
        <slot name="cell-schedulable" :row="row" />
      </div>
    </div>
  `
})

const rows = Array.from({ length: 20 }, (_, index) => ({
  id: index + 1,
  name: `account-${index + 1}`,
  platform: 'openai',
  type: 'oauth',
  status: 'active',
  schedulable: true,
  concurrency: 2,
  priority: 1,
  group_ids: [7],
  extra: {},
  credentials: {}
}))

describe('AccountsView schedulable timer batch summary', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    authState.isDelegatedAdmin = false
    authState.isAdminObserver = false
    listAccounts.mockResolvedValue({ items: rows, total: rows.length, page: 1, page_size: 20, pages: 1 })
    listWithEtag.mockResolvedValue({ notModified: true, etag: null, data: null })
    getBatchTodayStats.mockResolvedValue({
      stats: Object.fromEntries(rows.map(row => [row.id, { requests: 0, tokens: 0, cost: 0 }]))
    })
    getUpstreamBillingProbeSettings.mockResolvedValue({ enabled: false })
    getAllProxies.mockResolvedValue([])
    getAllGroups.mockResolvedValue([])
    batchSummary.mockResolvedValue({
      summaries: {
        '1': {
          account_id: 1,
          has_schedule: true,
          pending: [{
            account_id: 1,
            action: 'close',
            version: 1,
            execute_at: '2026-10-23T00:00:00Z',
            timezone: 'Asia/Shanghai',
            local_date: '2026-10-23',
            local_time: '08:00',
            offset: '+08:00',
            requested_by: 1,
            status: 'pending',
            attempts: 0,
            actual_at: null,
            reason: ''
          }],
          recurring: null
        }
      },
      server_now: '2026-10-22T00:00:00Z'
    })
    listTimers.mockResolvedValue({
      tasks: [],
      recurring: null,
      history: [],
      server_now: '2026-10-22T00:00:00Z',
      poll_seconds: 30,
      open_grace_seconds: 900,
      max_delay_minutes: 527040
    })
    setSchedulable.mockResolvedValue({ ...rows[1], schedulable: false })
    confirmAction.mockResolvedValue(false)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  function mountAccountsView() {
    return mount(AccountsView, {
      attachTo: document.body,
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' },
          DataTable: DataTableStub,
          BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /></div>' },
          AccountTableActions: {
            emits: ['refresh'],
            template: '<div><button data-test="manual-refresh" @click="$emit(\'refresh\')" /><slot name="after" /></div>'
          },
          AccountTableFilters: { template: '<div><slot name="actions" /></div>' },
          DropdownMenu: {
            props: ['items'],
            template: '<div><slot /><span v-for="item in items?.flat()" :key="item.label">{{ item.label }}</span></div>'
          },
          AccountBulkActionsBar: true,
          Pagination: true,
          ConfirmDialog: true,
          AccountActionMenu: true,
          ImportDataModal: true,
          ReAuthAccountModal: true,
          AccountTestModal: true,
          AccountBatchTestModal: true,
          AccountStatsModal: true,
          AccountDetailSlideover: true,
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
          AccountTodayStatsCell: true,
          AccountGroupsCell: true,
          AccountUsageCell: true,
          UpstreamBillingRateCell: true,
          HelpTooltip: true,
          Icon: true,
          Teleport: true
        }
      }
    })
  }

  it('loads 20 rows with 1 batch-summary call, 0 per-row timer GETs, and lazily loads only on click', async () => {
    const wrapper = mountAccountsView()
    await flushPromises()

    expect(batchSummary).toHaveBeenCalledTimes(1)
    expect(batchSummary).toHaveBeenCalledWith(rows.map(r => r.id))
    expect(listTimers).not.toHaveBeenCalled()

    const entries = wrapper.findAll('[data-test="timer-entry"]')
    expect(entries).toHaveLength(20)
    expect(wrapper.getComponent(AccountDetailSlideover).props('showTimer')).toBe(true)
    expect(wrapper.getComponent(AccountActionMenu).props('capabilities')?.allowCustomUsage).toBe(true)
    expect(wrapper.text()).toContain('admin.accounts.upstreamOpsImport')
    expect(entries[0].attributes('data-scheduled')).toBe('true')
    expect(entries[1].attributes('data-scheduled')).toBe('false')

    await entries[0].trigger('click')
    await flushPromises()
    expect(listTimers).toHaveBeenCalledTimes(1)
    expect(listTimers).toHaveBeenCalledWith(1)

    wrapper.unmount()
  })

  it('keeps delegated manual scheduling and allowable tools while hiding primary-only actions', async () => {
    authState.isDelegatedAdmin = true
    confirmAction.mockResolvedValue(true)
    const wrapper = mountAccountsView()
    try {
      await flushPromises()
      expect(wrapper.find('[data-test="timer-entry"]').exists()).toBe(false)
      expect(wrapper.getComponent(AccountDetailSlideover).props('showTimer')).toBe(false)
      expect(wrapper.getComponent(AccountActionMenu).props('capabilities')?.allowCustomUsage).toBe(false)
      expect(wrapper.text()).toContain('admin.accounts.syncFromCrs')
      expect(wrapper.text()).toContain('admin.errorPassthrough.title')
      expect(wrapper.text()).toContain('admin.tlsFingerprintProfiles.title')
      for (const label of ['dataImport', 'dataExport', 'upstreamOpsImport', 'balanceAlert.title']) {
        expect(wrapper.text()).not.toContain('admin.accounts.' + label)
      }

      await wrapper.get('[data-test="manual-refresh"]').trigger('click')
      await wrapper.get('[data-row-id="2"] button[role="switch"]').trigger('click')
      await flushPromises()
      expect(setSchedulable).toHaveBeenCalledWith(2, false)
      expect(batchSummary).not.toHaveBeenCalled()
      expect(listTimers).not.toHaveBeenCalled()
      expect(getUpstreamBillingProbeSettings).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
    }
  })

  it('preserves a newer local dialog summary update when an older in-flight batch resolves', async () => {
    let resolveBatch!: (value: unknown) => void
    batchSummary.mockReset().mockReturnValueOnce(new Promise(resolve => { resolveBatch = resolve }))
    listTimers.mockResolvedValueOnce({
      tasks: [{
        account_id: 2,
        action: 'open',
        version: 1,
        execute_at: '2026-10-23T00:00:00Z',
        timezone: 'Asia/Shanghai',
        local_date: '2026-10-23',
        local_time: '08:00',
        offset: '+08:00',
        requested_by: 1,
        status: 'pending',
        attempts: 0,
        actual_at: null,
        reason: ''
      }],
      recurring: null,
      history: [],
      server_now: '2026-10-22T00:00:00Z',
      poll_seconds: 30,
      open_grace_seconds: 900,
      max_delay_minutes: 527040
    })

    const wrapper = mountAccountsView()
    await flushPromises()

    // While batchSummary is still in flight, row 2 opens its dialog and receives a fresh scheduled summary.
    const entries = wrapper.findAll('[data-test="timer-entry"]')
    await entries[1].trigger('click')
    await flushPromises()
    expect(entries[1].attributes('data-scheduled')).toBe('true')

    // Stale batch resolves claiming row 2 has no schedule and row 1 has a schedule.
    resolveBatch({
      summaries: {
        '1': { account_id: 1, has_schedule: true, pending: [], recurring: null },
        '2': { account_id: 2, has_schedule: false, pending: [], recurring: null }
      },
      server_now: '2026-10-22T00:00:00Z'
    })
    await flushPromises()

    expect(entries[0].attributes('data-scheduled')).toBe('true')
    expect(entries[1].attributes('data-scheduled')).toBe('true')

    wrapper.unmount()
  })

  it('invalidates stale negative timerScheduleState on failed batch refresh so immediate toggle still confirms', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountAccountsView()
    await flushPromises()

    // Initial batch confirmed row 2 has no schedule; toggling succeeds without confirmation.
    await wrapper.get('[data-row-id="2"] button[role="switch"]').trigger('click')
    await flushPromises()
    expect(confirmAction).not.toHaveBeenCalled()
    expect(setSchedulable).toHaveBeenCalledTimes(1)

    // Subsequent refresh fails for batch summary; stale `false` must be cleared to fail-safe unknown.
    batchSummary.mockRejectedValueOnce(new Error('network down'))
    await wrapper.get('[data-test="manual-refresh"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-row-id="2"] button[role="switch"]').trigger('click')
    await flushPromises()
    expect(confirmAction).toHaveBeenCalledTimes(1)
    expect(confirmAction).toHaveBeenCalledWith('admin.accounts.timer.manualOverrideConfirm')
    expect(setSchedulable).toHaveBeenCalledTimes(1)

    errorSpy.mockRestore()
    wrapper.unmount()
  })
})
