import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { AxiosError, AxiosHeaders } from 'axios'
import USelect from '@nuxt/ui/components/Select.vue'
import UTable from '@nuxt/ui/components/Table.vue'
import { apiClient } from '@/api/client'
import ChannelOperationsView from '../ChannelOperationsView.vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import * as channels from '@/api/admin/channels'
import * as ops from '@/api/admin/channelOperations'

const state = vi.hoisted(() => ({ query: {} as Record<string, string>, replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: state.query }), useRouter: () => ({ replace: state.replace }), RouterLink: { props: ['to'], template: '<a><slot /></a>' } }))
vi.mock('@/i18n', () => ({ getLocale: () => 'zh-CN' }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/components/common/BaseDialog.vue', () => ({ default: { props: ['show'], template: '<div v-if="show" data-testid="dialog"><slot /><slot name="footer" /></div>' } }))
vi.mock('@/api/admin/channels', () => ({ list: vi.fn(), getById: vi.fn(), create: vi.fn(), update: vi.fn(), remove: vi.fn() }))
vi.mock('@/api/admin/channelOperations', () => ({ catalog: vi.fn(), snapshot: vi.fn(), mutate: vi.fn() }))
const channel = { id: 7, name: 'Canonical', description: 'Keep pricing', status: 'active', group_ids: [11], model_mapping: { openai: { public: 'routing' } }, model_pricing: [{ models: ['public'] }] } as unknown as channels.Channel
const catalog: ops.Catalog = { revision: 42, upstreams: [{ id: 3, name: 'Provider', members: 1 }], upstream_total: 1, accounts: [{ id: 9, name: 'Account', platform: 'openai', status: 'active', schedulable: true, concurrency: 5, upstream_id: 3, eligible: true }], total: 1 }
const now = '2026-10-27T00:00:00Z'
const metrics: ops.Metrics = { requests: 3, samples: 1, unknown_samples: 2, duration_samples: 3, p50_ms: 123, p90_ms: 123, p95_ms: 123, duration_p90_ms: 456, latest_sample_at: now }
function snapshot(): ops.Snapshot {
  return { scope: { channel_id: 7, upstream_id: 0, account_id: 0, group_id: 0, model: '', model_scope: 'public', dimension: 'upstream' }, from: now, until: now, model_scope: 'public', usage: { status: 'ready', queried_at: now, data: { source: 'usage_logs', attribution: 'current', latency_measurement: 'legacy_forward', summary: { ...metrics }, total: 1, rows: [{ ...metrics, dimension_id: 0, name: 'Unassigned' }], lineage: [], lineage_total: 0, error_rate: null, error_scope: 'unsupported' } }, quality: { status: 'ready', queried_at: now, data: { source: 'scheduled_test_results', scope: 'current accounts', summary: { rounds: 1, passed: 0, degraded: 1, inconclusive: 0, latest_sample_at: now }, rows: [{ id: 99, plan_id: 8, account_id: 9, measured_model: 'provider-model', observed_at: now, probes: 2, passed_probes: 1, expected: 2, outcome: 'degraded', round_complete: true, round_probes: 2, round_expected: 2, actions: ['failure_counted:1/2'] }], has_more: true } }, errors: { status: 'ready', queried_at: now, data: { source: 'ops_error_logs', scope: 'current accounts', records: 1, upstream_5xx: 1, latest_sample_at: now, rows: [{ error_type: 'upstream', error_phase: 'forward', status_code: 502, records: 1 }], bucket_total: 1, error_rate: null } }, capacity: { status: 'ready', queried_at: now, data: { source: 'accounts', scope: 'current', accounts: 1, schedulable: 1, configured_concurrency: 5 } } }
}
function button(wrapper: ReturnType<typeof mount>, text: string) { const found = wrapper.findAll('button').find(b => b.text() === text); if (!found) throw new Error(`Button missing: ${text}`); return found }
beforeEach(() => {
  vi.resetAllMocks(); state.query = { channel_id: '7' }
  vi.mocked(channels.list).mockResolvedValue({ items: [channel], total: 1 }); vi.mocked(channels.getById).mockResolvedValue(channel)
  vi.mocked(channels.update).mockResolvedValue(channel); vi.mocked(channels.create).mockResolvedValue(channel)
  vi.mocked(ops.catalog).mockResolvedValue(structuredClone(catalog)); vi.mocked(ops.snapshot).mockImplementation(async () => snapshot()); vi.mocked(ops.mutate).mockResolvedValue({ revision: 43 })
})

async function enterPagedAccountDrilldown(w: ReturnType<typeof mount>) {
  const form = w.findAll('form')[1]
  await form.get('input[type="number"]').setValue(11); await form.trigger('submit'); await flushPromises()
  await button(w, 'channelOps.byAccount').trigger('click'); await flushPromises()
  await button(w, 'Provider (#3) · 1').trigger('click'); await flushPromises()
  await button(w, '#9').trigger('click'); await flushPromises()
  await w.get('[data-testid="usage-next"]').trigger('click'); await flushPromises()
  await w.get('[data-testid="upstream-next"]').trigger('click'); await flushPromises()
  await w.get('[data-testid="member-next"]').trigger('click'); await flushPromises()
  await button(w, 'channelOps.older').trigger('click'); await flushPromises()
  expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ channel_id: 7, upstream_id: 3, account_id: 9, group_id: 11, page: 2, quality_before: 99 }), expect.anything())
}
function mockPagedScope() {
  vi.mocked(ops.catalog).mockResolvedValue({ ...structuredClone(catalog), total: 100, upstream_total: 100 })
  vi.mocked(ops.snapshot).mockImplementation(async query => {
    const value = snapshot(); value.usage.data!.total = 100
    value.scope = { channel_id: query.channel_id, upstream_id: query.upstream_id, account_id: query.account_id, group_id: query.group_id, model: query.model, model_scope: query.model_scope, dimension: query.dimension }
    return value
  })
}

describe('channel operations workflow', () => {
  it('shows the catalog before the statistics query completes', async () => {
    let done!: (result: ops.Snapshot) => void
    vi.mocked(ops.snapshot).mockImplementationOnce(() => new Promise(resolve => { done = resolve }))
    const wrapper = mount(ChannelOperationsView)
    await flushPromises()
    expect(wrapper.text()).toContain('Canonical')
    expect(wrapper.findAll('fieldset').some(field => field.element.disabled)).toBe(false)
    expect(wrapper.find('[data-testid="catalog-loading"]').exists()).toBe(false)
    expect(wrapper.findAllComponents(UTable).map(table => table.props('loading'))).toEqual([false, false])
    expect(wrapper.find('[data-testid="applied-scope"]').exists()).toBe(false)
    done(snapshot())
    await flushPromises()
    expect(wrapper.find('[data-testid="applied-scope"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows directory loading and retries only the directory without hiding valid statistics', async () => {
    let failFirst!: (reason: unknown) => void
    let finishRetry!: (result: ops.Catalog) => void
    let finishRefresh!: (result: ops.Catalog) => void
    vi.mocked(ops.catalog)
      .mockImplementationOnce(() => new Promise((_, reject) => { failFirst = reject }))
      .mockImplementationOnce(() => new Promise(resolve => { finishRetry = resolve }))
      .mockRejectedValueOnce({ status: 504, code: 504, message: 'Directory timed out' })
      .mockImplementationOnce(() => new Promise(resolve => { finishRefresh = resolve }))
    const wrapper = mount(ChannelOperationsView)
    await flushPromises()
    const loading = '[data-testid="catalog-loading"]'
    const error = '[data-testid="catalog-error"]'
    expect(wrapper.get(loading).text()).toContain('channelOps.loadingCatalog')
    expect(wrapper.get('[data-testid="applied-scope"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('channelOps.noUpstream')
    failFirst({ status: 500, code: 500, message: 'Directory failed' })
    await flushPromises()
    expect(wrapper.get(error).text()).toContain('channelOps.catalogFailed')
    expect(wrapper.find(loading).exists()).toBe(false)
    await wrapper.get(error + ' button').trigger('click')
    expect(wrapper.find(loading).exists()).toBe(true)
    expect(ops.snapshot).toHaveBeenCalledTimes(1)
    finishRetry(catalog)
    await flushPromises()
    expect(button(wrapper, 'Provider (#3) · 1').exists()).toBe(true)
    expect(wrapper.find(loading).exists()).toBe(false)

    await button(wrapper, 'channelOps.refresh').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('channelOps.previousCatalog')
    await wrapper.get(error + ' button').trigger('click')
    expect(wrapper.text()).toContain('channelOps.previousCatalog')
    expect(wrapper.findAll('fieldset').some(field => field.element.disabled)).toBe(true)
    expect(wrapper.get('[data-testid="applied-scope"]').exists()).toBe(true)
    expect(ops.snapshot).toHaveBeenCalledTimes(2)
    finishRefresh({ ...catalog, upstreams: [], accounts: [], upstream_total: 0, total: 0 })
    await flushPromises()
    expect(wrapper.text()).toContain('channelOps.noUpstream')
    expect(wrapper.text()).not.toContain('channelOps.previousCatalog')
    expect(wrapper.find(error).exists()).toBe(false)
    expect(wrapper.find(loading).exists()).toBe(false)
    wrapper.unmount()
  })

  it.each(['another channel', 'overview'])('ends the old directory load when selecting %s with an invalid statistics window', async target => {
    const otherChannel = { ...channel, id: 17, name: 'Secondary channel' }
    vi.mocked(channels.list).mockResolvedValue({ items: [channel, otherChannel], total: 2 })
    vi.mocked(channels.getById).mockImplementation(async id => id === 7 ? channel : otherChannel)
    let finishOld!: (result: ops.Catalog) => void
    vi.mocked(ops.catalog).mockImplementationOnce(() => new Promise(resolve => { finishOld = resolve }))
      .mockRejectedValueOnce({ status: 500, code: 500, message: 'Directory failed' })
      .mockResolvedValue({ ...catalog, upstreams: [{ id: 8, name: 'Secondary provider', members: 1 }] })
    const wrapper = mount(ChannelOperationsView)
    try {
      await flushPromises()
      const oldSignal = vi.mocked(ops.catalog).mock.calls[0][2]
      expect(wrapper.find('[data-testid="catalog-loading"]').exists()).toBe(true)
      await button(wrapper, 'channelOps.advancedFilters').trigger('click')
      const [from, until] = wrapper.findAll<HTMLInputElement>('input[type="datetime-local"]')
      const priorEnd = until.element.value
      await until.setValue(from.element.value)
      if (target === 'overview') {
        await button(wrapper, 'channelOps.overview').trigger('click')
      } else {
        await wrapper.findAll('button[aria-pressed]').find(control => control.text().includes(otherChannel.name))!.trigger('click')
      }
      finishOld(catalog)
      await flushPromises()
      expect(oldSignal?.aborted).toBe(true)
      expect(wrapper.text()).toContain('channelOps.invalidWindow')
      expect(wrapper.find('[data-testid="catalog-loading"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="applied-scope"]').exists()).toBe(false)
      expect(button(wrapper, 'channelOps.refresh').element.disabled).toBe(false)
      expect(wrapper.text()).not.toContain('Provider (#3)')
      expect(ops.snapshot).toHaveBeenCalledTimes(1)
      if (target === 'overview') {
        expect(ops.catalog).toHaveBeenCalledTimes(1)
      } else {
        expect(ops.catalog).toHaveBeenLastCalledWith(17, expect.anything(), expect.anything())
        await wrapper.get('[data-testid="catalog-error"] button').trigger('click')
        await flushPromises()
        expect(wrapper.text()).toContain('Secondary provider')
        expect(wrapper.find('[data-testid="catalog-error"]').exists()).toBe(false)
        expect(ops.snapshot).toHaveBeenCalledTimes(1)
      }
      await until.setValue(priorEnd)
      await wrapper.findAll('form')[1].trigger('submit')
      await flushPromises()
      expect(ops.snapshot).toHaveBeenCalledTimes(2)
      expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ channel_id: target === 'overview' ? 0 : 17 }), expect.anything())
    } finally {
      wrapper.unmount()
    }
  })

  it('allows scope changes during slow statistics and suppresses stale results from the previous scope', async () => {
    let finishOld!: (result: ops.Snapshot) => void
    vi.mocked(ops.snapshot).mockImplementationOnce(() => new Promise(resolve => { finishOld = resolve }))
      .mockRejectedValueOnce({ status: 500, code: 500, message: 'Report failed' })
    const wrapper = mount(ChannelOperationsView)
    await flushPromises()
    const oldSignal = vi.mocked(ops.snapshot).mock.calls[0][1]
    await button(wrapper, 'channelOps.overview').trigger('click')
    await flushPromises()
    expect(oldSignal?.aborted).toBe(true)
    expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ channel_id: 0 }), expect.anything())
    finishOld(snapshot())
    await flushPromises()
    expect(wrapper.text()).toContain('channelOps.failed')
    expect(wrapper.find('[data-testid="applied-scope"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('channelOps.previousData')
    wrapper.unmount()
  })

  it('renders applied scope badges from the returned snapshot rather than unsaved filter fields', async () => {
    const value = snapshot(); value.scope = { channel_id: 17, upstream_id: -1, account_id: 19, group_id: 21, model: 'returned-model', model_scope: 'recorded', dimension: 'account' }
    vi.mocked(ops.snapshot).mockResolvedValue(value)
    const w = mount(ChannelOperationsView); await flushPromises()
    const form = w.findAll('form')[1]
    await form.get('input[type="number"]').setValue(999)
    await form.get('input[maxlength="200"]').setValue('unsaved-model')
    const scope = w.get('[data-testid="applied-scope"]')
    expect(scope.findAll('[data-slot="base"]').length).toBeGreaterThanOrEqual(6)
    expect(scope.text()).toContain('#17'); expect(scope.text()).toContain('#19'); expect(scope.text()).toContain('#21')
    expect(scope.text()).toContain('channelOps.unassigned'); expect(scope.text()).toContain('channelOps.recorded'); expect(scope.text()).toContain('returned-model')
    expect(scope.text()).not.toContain('#999'); expect(scope.text()).not.toContain('unsaved-model'); expect(scope.text()).not.toContain('#*'); expect(scope.text()).not.toContain('#-1')
    w.unmount()
  })
  it('labels unrestricted returned scope as all and keeps table headings and empty states', async () => {
    const value = snapshot(); value.scope = { ...value.scope, channel_id: 0 }; value.usage.data!.rows = []; value.usage.data!.summary.requests = 0; value.quality.data!.rows = []; value.errors.data!.rows = []
    vi.mocked(ops.snapshot).mockResolvedValue(value)
    const w = mount(ChannelOperationsView); await flushPromises()
    expect(w.get('[data-testid="applied-scope"]').text()).toContain('channelOps.all')
    expect(w.get('[data-testid="usage-section"] thead').text()).toContain('channelOps.requests')
    expect(w.get('[data-testid="usage-section"]').text()).toContain('channelOps.empty')
    expect(w.get('[data-testid="quality-section"]').text()).toContain('channelOps.noQuality')
    expect(w.get('[data-testid="errors-section"]').text()).toContain('channelOps.noErrors')
    w.unmount()
  })
  it('shows quality plan IDs without linking to the nonexistent quality editor', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    expect(w.get('[data-testid="quality-section"]').text()).toContain('#8')
    expect(w.get('[data-testid="quality-section"]').text()).not.toContain('channelOps.qualityEditor')
    w.unmount()
  })
  it('shows measured samples, current data scope and allows unassigned account drilldown without losing the channel denominator', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    expect(w.text()).toContain('channelOps.unknown'); expect(w.text()).toContain('123 ms')
    expect(w.findAllComponents(HelpTooltip).some(c => c.props('content') === 'channelOps.qualityNote')).toBe(true)
    expect(w.text()).toContain('channelOps.degraded'); expect(w.text()).toContain('failure_counted:1/2')
    await button(w, 'Unassigned').trigger('click'); await flushPromises()
    expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ channel_id: 7, upstream_id: -1, dimension: 'account' }), expect.anything())
    w.unmount()
  })
  it('keeps query failure separate from successful no-data and never displays a zero metric for failure', async () => {
    const failed = snapshot(); failed.usage = { status: 'query_failed', data: null, queried_at: now, error: 'read failed' }
    vi.mocked(ops.snapshot).mockResolvedValue(failed)
    const w = mount(ChannelOperationsView); await flushPromises()
    expect(w.get('[data-testid="usage-section"]').text()).toContain('read failed'); expect(w.find('[data-testid="no-usage"]').exists()).toBe(false)
    expect(w.get('[data-testid="usage-section"]').find('dl').exists()).toBe(false)
    const empty = snapshot(); empty.usage.data!.summary.requests = 0; empty.usage.data!.rows = []
    vi.mocked(ops.snapshot).mockResolvedValue(empty); await button(w, 'channelOps.refresh').trigger('click'); await flushPromises()
    expect(w.get('[data-testid="no-usage"]').text()).toBe('channelOps.noUsage'); w.unmount()
  })
  it('keeps successful data visible when the refresh transport fails and disables stale membership edits', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    expect(w.get('[data-testid="usage-section"]').text()).toContain('123')
    vi.mocked(ops.snapshot).mockRejectedValueOnce(new Error('network unavailable'))
    vi.mocked(ops.catalog).mockRejectedValueOnce(new Error('network unavailable'))
    await button(w, 'channelOps.refresh').trigger('click'); await flushPromises()
    expect(w.get('[data-testid="usage-section"]').text()).toContain('123')
    expect(w.text()).toContain('channelOps.previousData')
    expect(button(w, 'channelOps.detach').element.closest('fieldset')?.disabled).toBe(true)
    expect(channels.list).toHaveBeenCalledTimes(2)
    w.unmount()
  })
  it('retains a previous section only within the same scope when a section refresh fails', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    const partial = snapshot(); partial.usage = { status: 'query_failed', data: null, queried_at: now, error: 'temporary query failure' }
    vi.mocked(ops.snapshot).mockResolvedValueOnce(partial)
    await button(w, 'channelOps.refresh').trigger('click'); await flushPromises()
    expect(w.get('[data-testid="usage-section"]').text()).toContain('123')
    expect(w.text()).toContain('channelOps.previousData')
    w.unmount()
  })
  it('requires a separate confirmation and submits both revision and previous upstream for detachment', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    await button(w, 'channelOps.detach').trigger('click'); expect(ops.mutate).not.toHaveBeenCalled()
    await button(w, 'channelOps.confirm').trigger('click'); await flushPromises()
    expect(ops.mutate).toHaveBeenCalledWith(7, { action: 'detach', account_id: 9, expected_upstream_id: 3, confirm: true, revision: 42 })
    expect(channels.remove).not.toHaveBeenCalled(); w.unmount()
  })
  it('refreshes catalog after conflicts and leaves an actionable error instead of silently overwriting', async () => {
    const realOps = await vi.importActual<typeof import('@/api/admin/channelOperations')>('@/api/admin/channelOperations')
    const originalAdapter = apiClient.defaults.adapter
    const normalized: unknown[] = []
    const interceptor = apiClient.interceptors.response.use(undefined, error => { normalized.push(error); return Promise.reject(error) })
    apiClient.defaults.adapter = async config => {
      throw new AxiosError('Conflict', AxiosError.ERR_BAD_REQUEST, config, undefined, {
        status: 409, statusText: 'Conflict', config, headers: new AxiosHeaders(),
        data: { code: 409, reason: 'CHANNEL_OPERATIONS_CONFLICT', message: 'Configuration changed' }
      })
    }
    vi.mocked(ops.mutate).mockImplementation(realOps.mutate)
    const w = mount(ChannelOperationsView)
    try {
      await flushPromises()
      await button(w, 'channelOps.detach').trigger('click'); await button(w, 'channelOps.confirm').trigger('click'); await flushPromises()
      expect(normalized).toHaveLength(1)
      expect(normalized[0]).toMatchObject({ status: 409, reason: 'CHANNEL_OPERATIONS_CONFLICT' })
      expect(normalized[0]).not.toHaveProperty('response')
      expect(w.text()).toContain('channelOps.conflict')
      expect(ops.catalog).toHaveBeenCalledTimes(2); expect(ops.mutate).toHaveBeenCalledTimes(1)
    } finally { w.unmount(); apiClient.defaults.adapter = originalAdapter; apiClient.interceptors.response.eject(interceptor) }
  })
  it('updates only edited canonical basic fields and preserves billing/mappings/groups by omitting them', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    await w.get('[data-testid="edit-channel"]').trigger('click')
    const form = w.get('[data-testid="dialog"] form'); await form.get('input').setValue('Renamed'); await form.trigger('submit'); await flushPromises()
    expect(channels.update).toHaveBeenCalledWith(7, { name: 'Renamed', description: 'Keep pricing', status: 'active' }); w.unmount()
  })
  it('keeps the channel selection and editor when a save response omits its identity', async () => {
    vi.mocked(channels.update).mockResolvedValue({} as channels.Channel)
    const w = mount(ChannelOperationsView); await flushPromises()
    // Initial loading canonicalizes the URL. Only saving must preserve it.
    state.replace.mockClear()
    await w.get('[data-testid="edit-channel"]').trigger('click')
    const form = w.get('[data-testid="dialog"] form')
    await form.get('input').setValue('Renamed')
    await form.trigger('submit'); await flushPromises()
    expect(w.get('[data-testid="dialog"]').text()).toContain('channelOps.failed')
    expect(form.get('input').element.value).toBe('Renamed')
    expect(w.text()).toContain('Canonical')
    expect(state.replace).not.toHaveBeenCalled()
    w.unmount()
  })
  it('uses exact selected model identity and group, paginates quality history by cursor', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    const form = w.findAll('form')[1]
    form.getComponent(USelect).vm.$emit('update:modelValue', 'upstream'); await flushPromises(); await form.get('input[maxlength="200"]').setValue('upstream-alias'); await form.get('input[type="number"]').setValue(11); await form.trigger('submit'); await flushPromises()
    expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ model_scope: 'upstream', model: 'upstream-alias', group_id: 11 }), expect.anything())
    await button(w, 'channelOps.older').trigger('click'); await flushPromises()
    expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ quality_before: 99 }), expect.anything()); w.unmount()
  })
  it('supports a searched upstream picker and confirms reassignment against the previous membership', async () => {
    const targets = structuredClone(catalog); targets.upstreams.push({ id: 4, name: 'Provider B', members: 0 }); targets.upstream_total = 2
    vi.mocked(ops.catalog).mockResolvedValue(targets)
    const w = mount(ChannelOperationsView); await flushPromises()
    await button(w, 'channelOps.assign').trigger('click')
    const picker = w.get('[data-testid="dialog"]')
    await picker.get('input[type="radio"][value="4"]').setValue()
    await picker.get('input[maxlength="100"]').setValue('Provider'); await picker.get('form').trigger('submit'); await flushPromises()
    expect(ops.catalog).toHaveBeenLastCalledWith(7, expect.objectContaining({ upstream_search: 'Provider', upstream_page: 1 }), expect.anything())
    await button(w, 'channelOps.save').trigger('click'); expect(ops.mutate).not.toHaveBeenCalled()
    await button(w, 'channelOps.confirm').trigger('click'); await flushPromises()
    expect(ops.mutate).toHaveBeenCalledWith(7, expect.objectContaining({ action: 'assign', account_id: 9, upstream_id: 4, expected_upstream_id: 3, revision: 42, confirm: true })); w.unmount()
  })
  it('creates a real upstream mutation and requires confirmation before deleting the canonical channel', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    await button(w, 'channelOps.createUpstream').trigger('click')
    await w.get('[data-testid="dialog"] input').setValue('New Provider'); await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    expect(ops.mutate).toHaveBeenCalledWith(7, { action: 'create_upstream', upstream_id: 0, name: 'New Provider', revision: 42 })
    await w.get('[data-testid="delete-channel"]').trigger('click'); expect(channels.remove).not.toHaveBeenCalled()
    await button(w, 'channelOps.confirm').trigger('click'); await flushPromises()
    expect(channels.remove).toHaveBeenCalledWith(7); w.unmount()
  })
  it('disables assignment for an ineligible member while retaining a confirmed detach path', async () => {
    const invalid = structuredClone(catalog); invalid.accounts[0].eligible = false
    vi.mocked(ops.catalog).mockResolvedValue(invalid)
    const w = mount(ChannelOperationsView); await flushPromises()
    expect(button(w, 'channelOps.assign').attributes('disabled')).toBeDefined()
    expect(button(w, 'channelOps.detach').attributes('disabled')).toBeUndefined()
    expect(w.text()).toContain('channelOps.ineligible'); w.unmount()
  })
  it('awaits a clean channel switch when creating from a paged upstream/account drilldown', async () => {
    mockPagedScope()
    const created = { ...channel, id: 17, name: 'New channel', group_ids: [] }
    vi.mocked(channels.create).mockResolvedValue(created)
    vi.mocked(channels.getById).mockImplementation(async id => id === 17 ? created : channel)
    const w = mount(ChannelOperationsView); await flushPromises()
    await enterPagedAccountDrilldown(w)
    await w.get('[data-testid="new-channel"]').trigger('click')
    await w.get('[data-testid="dialog"] input').setValue('New channel')
    const callCount = vi.mocked(ops.snapshot).mock.calls.length
    await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    const next = vi.mocked(ops.snapshot).mock.calls.slice(callCount)
    expect(next).toHaveLength(1)
    expect(next[0][0]).toMatchObject({ channel_id: 17, upstream_id: 0, account_id: 0, group_id: 0, page: 1, quality_before: 0, dimension: 'upstream' })
    expect(ops.catalog).toHaveBeenLastCalledWith(17, expect.objectContaining({ page: 1, upstream_page: 1 }), expect.anything())
    expect(w.get('[data-testid="applied-scope"]').text()).toContain('#17')
    // accountMode must also be clear when the old account/upstream are removed.
    expect(button(w, 'channelOps.byAccount').exists()).toBe(true)
    w.unmount()
  })
  it('keeps same-channel edit drilldown, group, pagination and quality cursor', async () => {
    mockPagedScope()
    const w = mount(ChannelOperationsView); await flushPromises()
    await enterPagedAccountDrilldown(w)
    await w.get('[data-testid="edit-channel"]').trigger('click')
    await w.get('[data-testid="dialog"] input').setValue('Renamed')
    await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ channel_id: 7, upstream_id: 3, account_id: 9, group_id: 11, page: 2, quality_before: 99, dimension: 'account' }), expect.anything())
    expect(ops.catalog).toHaveBeenLastCalledWith(7, expect.objectContaining({ page: 2, upstream_page: 2 }), expect.anything())
    w.unmount()
  })
  it('preserves account display mode when editing the current channel', async () => {
    const w = mount(ChannelOperationsView); await flushPromises()
    await button(w, 'channelOps.byAccount').trigger('click'); await flushPromises()
    await w.get('[data-testid="edit-channel"]').trigger('click')
    await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    expect(ops.snapshot).toHaveBeenLastCalledWith(expect.objectContaining({ channel_id: 7, upstream_id: 0, account_id: 0, dimension: 'account' }), expect.anything())
    expect(button(w, 'channelOps.byUpstream').exists()).toBe(true)
    w.unmount()
  })
  it('explains a missing peer model without showing a passing plan round', async () => {
    const value = snapshot(); value.quality.data!.summary = { rounds: 1, passed: 0, degraded: 0, inconclusive: 1, latest_sample_at: now }
    value.quality.data!.rows[0] = { ...value.quality.data!.rows[0], outcome: 'inconclusive', passed_probes: 1, probes: 1, expected: 1, round_complete: false, round_probes: 1, round_expected: 2 }
    vi.mocked(ops.snapshot).mockResolvedValue(value)
    const w = mount(ChannelOperationsView); await flushPromises()
    expect(w.get('[data-testid="quality-section"]').text()).toContain('channelOps.incompleteRound 1 / 2')
    expect(w.get('[data-testid="quality-section"]').text()).toContain('channelOps.inconclusive')
    w.unmount()
  })
  it('rejects a late response from the previous channel selection', async () => {
    let resolve!: (value: ops.Snapshot) => void
    vi.mocked(ops.snapshot).mockImplementationOnce(() => new Promise(r => { resolve = r }))
    const w = mount(ChannelOperationsView); await flushPromises()
    // A newer refresh can complete while a transport ignoring abort finishes late.
    const vm = w.vm as unknown as { refresh: () => Promise<void> }
    await vm.refresh(); await flushPromises()
    const late = snapshot(); late.usage.data!.summary.p50_ms = 999999; resolve(late); await flushPromises()
    expect(w.text()).not.toContain('999,999 ms'); expect(w.text()).toContain('123 ms'); w.unmount()
  })
})
