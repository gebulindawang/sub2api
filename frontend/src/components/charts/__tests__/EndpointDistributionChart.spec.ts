import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import EndpointDistributionChart from '../EndpointDistributionChart.vue'

const getUserBreakdown = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/dashboard', () => ({ getUserBreakdown }))
vi.mock('vue-chartjs', () => ({ Doughnut: { template: '<div />' } }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }),
}))

function mountChart(endpoint: string) {
  return mount(EndpointDistributionChart, {
    props: {
      endpointStats: [{ endpoint, requests: 3, total_tokens: 10, cost: 0, actual_cost: 0 }],
      startDate: '2026-12-18', endDate: '2026-12-19', enableBreakdown: true,
    },
  })
}

const breakdownUser = { user_id: 27, email: 'endpoint-user@example.test', requests: 1, total_tokens: 10, actual_cost: 0, account_cost: 0, cost: 0 }

describe('EndpointDistributionChart', () => {
  beforeEach(() => getUserBreakdown.mockReset())

  it('expands the endpoint, retries an HTTP failure and treats a successful empty range as empty', async () => {
    getUserBreakdown.mockRejectedValueOnce({ status: 500, code: 500, message: 'Report failed' })
      .mockResolvedValueOnce({ users: [breakdownUser] }).mockResolvedValueOnce({ users: [] })
    const wrapper = mountChart('/v1/responses')
    await wrapper.get('tbody tr').trigger('click')
    await flushPromises()
    expect(getUserBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({
      endpoint: '/v1/responses', endpoint_type: 'inbound', start_date: '2026-12-18', end_date: '2026-12-19',
    }))
    expect(wrapper.get('[role="alert"]').text()).toContain('common.reportFailed')
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain(breakdownUser.email)
    await wrapper.setProps({ startDate: '2026-12-17' })
    expect(wrapper.text()).not.toContain(breakdownUser.email)
    await wrapper.get('tbody tr').trigger('click')
    await flushPromises()
    expect(getUserBreakdown.mock.lastCall?.[0].start_date).toBe('2026-12-17')
    expect(wrapper.text()).toContain('admin.dashboard.noDataAvailable')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps simultaneous chart instances isolated when one range changes', async () => {
    let finishFirst!: (response: unknown) => void
    let finishSecond!: (response: unknown) => void
    getUserBreakdown.mockImplementationOnce(() => new Promise(resolve => { finishFirst = resolve }))
      .mockImplementationOnce(() => new Promise(resolve => { finishSecond = resolve }))
    const first = mountChart('/v1/responses')
    const second = mountChart('/v1/embeddings')
    await first.get('tbody tr').trigger('click')
    await flushPromises()
    await second.get('tbody tr').trigger('click')
    await flushPromises()
    const [firstCall, secondCall] = getUserBreakdown.mock.calls
    expect(firstCall[0].signal.aborted).toBe(false)
    expect(secondCall[0].signal.aborted).toBe(false)
    await first.setProps({ endDate: '2026-12-20' })
    expect(firstCall[0].signal.aborted).toBe(true)
    expect(secondCall[0].signal.aborted).toBe(false)
    finishFirst({ users: [breakdownUser] })
    finishSecond({ users: [breakdownUser] })
    await flushPromises()
    expect(first.text()).not.toContain(breakdownUser.email)
    expect(second.text()).toContain(breakdownUser.email)
    first.unmount()
    second.unmount()
  })
})
