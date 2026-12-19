import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises, enableAutoUnmount } from '@vue/test-utils'
import { reactive } from 'vue'

import UserTokenRanking from '../UserTokenRanking.vue'

enableAutoUnmount(afterEach)

const rankingAuth = vi.hoisted(() => ({ current: null as unknown as { isAdminObserver: boolean; accountDataEpoch: number } }))
const auth = reactive({ isAdminObserver: false, accountDataEpoch: 0 })
rankingAuth.current = auth
vi.mock('@/stores/auth', () => ({ useAuthStore: () => rankingAuth.current }))
const getUserBreakdown = vi.fn()

vi.mock('@/api/admin/dashboard', () => ({
  getUserBreakdown: (...args: unknown[]) => getUserBreakdown(...args),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

const item = (id: number, tokens: number) => ({
  user_id: id,
  email: `u${id}@test.com`,
  requests: 1,
  input_tokens: tokens,
  output_tokens: 0,
  cache_tokens: 0,
  total_tokens: tokens,
  actual_cost: 0.5,
})

const mountRanking = (props: Record<string, unknown> = {}) =>
  mount(UserTokenRanking, {
    props: {
      startDate: '2026-07-01',
      endDate: '2026-07-08',
      filters: {},
      ...props,
    },
    global: { stubs: { Select: true, LoadingSpinner: true } },
  })

describe('UserTokenRanking', () => {
  beforeEach(() => {
    auth.isAdminObserver = false
    auth.accountDataEpoch = 0
    getUserBreakdown.mockReset()
    getUserBreakdown.mockResolvedValue({ users: [item(1, 100), item(2, 50)] })
  })

  it('loads on mount with shared filters and emits select-user with id + email on row click', async () => {
    const wrapper = mountRanking({ filters: { group_id: 3 }, model: 'claude-fable-5' })
    await flushPromises()

    expect(getUserBreakdown).toHaveBeenCalledWith(expect.objectContaining({
      group_id: 3,
      model: 'claude-fable-5',
      start_date: '2026-07-01',
      end_date: '2026-07-08',
      sort_by: 'total_tokens',
      limit: 50,
    }))

    const rows = wrapper.findAll('tbody tr')
    expect(rows).toHaveLength(2)

    await rows[0].trigger('click')
    expect(wrapper.emitted('select-user')![0]).toEqual([1, 'u1@test.com'])
  })

  it('reloads when shared filters change', async () => {
    const wrapper = mountRanking()
    await flushPromises()
    expect(getUserBreakdown).toHaveBeenCalledTimes(1)

    await wrapper.setProps({ filters: { user_id: 9 } })
    await flushPromises()

    expect(getUserBreakdown).toHaveBeenCalledTimes(2)
    expect(getUserBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({ user_id: 9 }))
  })

  it('supports masked customer mode with custom fetchFn, self badge, and no click emission', async () => {
    const fetchFn = vi.fn().mockResolvedValue({
      self_rank: 2,
      users: [
        {
          rank: 1,
          display_label: 'w***e@s***.com',
          is_self: false,
          requests: 20,
          input_tokens: 1000,
          output_tokens: 500,
          cache_tokens: 100,
          total_tokens: 1600,
          actual_cost: 2.5,
        },
        {
          rank: 2,
          display_label: 'v***r@k***.test',
          is_self: true,
          requests: 5,
          input_tokens: 200,
          output_tokens: 100,
          cache_tokens: 50,
          total_tokens: 350,
          actual_cost: 0.4,
        },
      ],
    })

    const wrapper = mountRanking({ masked: true, fetchFn })
    await flushPromises()

    expect(fetchFn).toHaveBeenCalledTimes(1)
    expect(getUserBreakdown).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('w***e@s***.com')
    expect(wrapper.text()).toContain('v***r@k***.test')
    expect(wrapper.find('[data-testid="usage-ranking-self-badge"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="usage-ranking-self-rank"]').exists()).toBe(true)

    const rows = wrapper.findAll('tbody tr')
    await rows[0].trigger('click')
    expect(wrapper.emitted('select-user')).toBeUndefined()
  })
})


describe('UserTokenRanking identity isolation', () => {
  beforeEach(() => {
    auth.isAdminObserver = false
    auth.accountDataEpoch = 0
    getUserBreakdown.mockReset().mockResolvedValue({ users: [item(1, 100)] })
  })

  it('clears displayed rows on downgrade, prevents observer requests and reloads after regrant', async () => {
    const wrapper = mountRanking()
    await flushPromises()
    expect(wrapper.text()).toContain('u1@test.com')
    auth.isAdminObserver = true
    auth.accountDataEpoch += 1
    await flushPromises()
    expect(wrapper.text()).not.toContain('u1@test.com')
    const calls = getUserBreakdown.mock.calls.length
    await (wrapper.vm as any).reload()
    await wrapper.setProps({ filters: { user_id: 4 } })
    await flushPromises()
    expect(getUserBreakdown).toHaveBeenCalledTimes(calls)
    auth.isAdminObserver = false
    auth.accountDataEpoch += 1
    await flushPromises()
    expect(wrapper.text()).toContain('u1@test.com')
    await wrapper.findAll('th')[2].trigger('click')
    await flushPromises()
    expect(getUserBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({ sort_by: 'requests' }))
    wrapper.unmount()
  })

  it('rejects late rows after downgrade and a later regrant', async () => {
    let finish!: (data: unknown) => void
    getUserBreakdown.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mountRanking()
    await flushPromises()
    auth.isAdminObserver = true
    auth.accountDataEpoch += 1
    await flushPromises()
    auth.isAdminObserver = false
    auth.accountDataEpoch += 1
    await flushPromises()
    expect(wrapper.text()).toContain('u1@test.com')
    finish({ users: [item(99, 999)] })
    await flushPromises()
    expect(wrapper.text()).not.toContain('u99@test.com')
    expect(wrapper.text()).toContain('u1@test.com')
    wrapper.unmount()
  })

  it('preserves masked custom fetch behavior across identity changes', async () => {
    const fetchFn = vi.fn().mockResolvedValue({ users: [{ ...item(1, 100), display_label: 'masked-self', is_self: true }], self_rank: 1 })
    const wrapper = mountRanking({ masked: true, fetchFn })
    await flushPromises()
    auth.isAdminObserver = true
    auth.accountDataEpoch += 1
    await flushPromises()
    expect(fetchFn).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('masked-self')
    expect(getUserBreakdown).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})


describe('UserTokenRanking superseded requests', () => {
  beforeEach(() => {
    auth.isAdminObserver = false
    auth.accountDataEpoch = 0
    getUserBreakdown.mockReset().mockResolvedValue({ users: [item(2, 50)] })
  })
  it('rejects a late sort response after a newer filter response', async () => {
    let finish!: (data: unknown) => void
    getUserBreakdown.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mountRanking()
    await flushPromises()
    await wrapper.setProps({ filters: { user_id: 2 } })
    await flushPromises()
    finish({ users: [item(99, 999)] })
    await flushPromises()
    expect(wrapper.text()).toContain(item(2, 50).email)
    expect(wrapper.text()).not.toContain(item(99, 999).email)
    wrapper.unmount()
  })
  it('discards an in-flight custom fetch after unmount', async () => {
    let finish!: (data: unknown) => void
    const fetchFn = vi.fn().mockImplementation(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mountRanking({ masked: true, fetchFn })
    await flushPromises()
    const vm = wrapper.vm as any
    wrapper.unmount()
    finish({ users: [item(99, 999)] })
    await flushPromises()
    expect(vm.items).toEqual([])
  })
})
