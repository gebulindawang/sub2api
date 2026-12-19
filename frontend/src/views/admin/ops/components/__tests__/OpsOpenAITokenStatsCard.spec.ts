import { describe, it, expect, beforeEach, vi } from 'vitest'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import OpsOpenAITokenStatsCard from '../OpsOpenAITokenStatsCard.vue'

const mockGetOpenAITokenStats = vi.fn()

vi.mock('@/api/admin/ops', () => ({
  opsAPI: {
    getOpenAITokenStats: (...args: any[]) => mockGetOpenAITokenStats(...args),
  },
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, any>) => {
        if (key === 'admin.ops.openaiTokenStats.pageInfo' && params) {
          return `第 ${params.page}/${params.total} 页`
        }
        return key
      },
    }),
  }
})

const SelectStub = defineComponent({
  name: 'SelectControlStub',
  props: {
    modelValue: {
      type: [String, Number],
      default: '',
    },
  },
  emits: ['update:modelValue'],
  template: '<div class="select-stub" />',
})

const EmptyStateStub = defineComponent({
  name: 'EmptyState',
  props: {
    title: { type: String, default: '' },
    description: { type: String, default: '' },
  },
  template: '<div class="empty-state">{{ title }}|{{ description }}</div>',
})

const sampleResponse = {
  time_range: '30d' as const,
  start_time: '2026-01-01T00:00:00Z',
  end_time: '2026-01-31T00:00:00Z',
  platform: 'openai',
  group_id: 7,
  items: [
    {
      model: 'gpt-4o-mini',
      request_count: 12,
      avg_tokens_per_sec: 22.5,
      avg_first_token_ms: 123.45,
      total_output_tokens: 1234,
      avg_duration_ms: 321,
      requests_with_first_token: 10,
    },
  ],
  total: 40,
  page: 1,
  page_size: 20,
  top_n: null,
}

describe('OpsOpenAITokenStatsCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('默认加载并透传 platform/group 过滤，支持时间窗口切换', async () => {
    mockGetOpenAITokenStats.mockResolvedValue(sampleResponse)

    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: {
        platformFilter: 'openai',
        groupIdFilter: 7,
        refreshToken: 0,
      },
      global: {
        stubs: {
          Select: SelectStub,
          EmptyState: EmptyStateStub,
        },
      },
    })

    await flushPromises()
    expect(mockGetOpenAITokenStats).toHaveBeenCalledWith(
      expect.objectContaining({
        time_range: '30d',
        platform: 'openai',
        group_id: 7,
        top_n: 20,
      }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )

    const selects = wrapper.findAllComponents(SelectStub)
    await selects[0].vm.$emit('update:modelValue', '1h')
    await flushPromises()

    expect(mockGetOpenAITokenStats).toHaveBeenCalledWith(
      expect.objectContaining({
        time_range: '1h',
        platform: 'openai',
        group_id: 7,
      }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
  })

  it('支持分页与 TopN 模式切换并按参数请求', async () => {
    mockGetOpenAITokenStats.mockImplementation(async (params: Record<string, any>) => ({
      ...sampleResponse,
      time_range: params.time_range ?? '30d',
      page: params.page ?? 1,
      page_size: params.page_size ?? 20,
      top_n: params.top_n ?? null,
      total: 40,
    }))

    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: {
        refreshToken: 0,
      },
      global: {
        stubs: {
          Select: SelectStub,
          EmptyState: EmptyStateStub,
        },
      },
    })
    await flushPromises()

    let selects = wrapper.findAllComponents(SelectStub)
    await selects[1].vm.$emit('update:modelValue', 'pagination')
    await flushPromises()

    expect(mockGetOpenAITokenStats).toHaveBeenCalledWith(
      expect.objectContaining({
        page: 1,
        page_size: 20,
      }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )

    const buttons = wrapper.findAll('button')
    expect(buttons.length).toBeGreaterThanOrEqual(2)
    await buttons[1].trigger('click')
    await flushPromises()

    expect(mockGetOpenAITokenStats).toHaveBeenCalledWith(
      expect.objectContaining({
        page: 2,
        page_size: 20,
      }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )

    selects = wrapper.findAllComponents(SelectStub)
    await selects[1].vm.$emit('update:modelValue', 'topn')
    await flushPromises()
    selects = wrapper.findAllComponents(SelectStub)
    await selects[2].vm.$emit('update:modelValue', 50)
    await flushPromises()

    expect(mockGetOpenAITokenStats).toHaveBeenCalledWith(
      expect.objectContaining({
        top_n: 50,
      }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
  })

  it('接口返回空数据时显示空态', async () => {
    mockGetOpenAITokenStats.mockResolvedValue({
      ...sampleResponse,
      items: [],
      total: 0,
    })

    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: { refreshToken: 0 },
      global: {
        stubs: {
          Select: SelectStub,
          EmptyState: EmptyStateStub,
        },
      },
    })
    await flushPromises()

    expect(wrapper.find('.empty-state').exists()).toBe(true)
  })

  it('数据表使用固定高度滚动容器，避免纵向无限增长', async () => {
    mockGetOpenAITokenStats.mockResolvedValue(sampleResponse)

    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: { refreshToken: 0 },
      global: {
        stubs: {
          Select: SelectStub,
          EmptyState: EmptyStateStub,
        },
      },
    })
    await flushPromises()

    expect(wrapper.find('.max-h-\\[420px\\]').exists()).toBe(true)
  })

  it('skips overlapping polls, aborts on filter changes and marks stale results', async () => {
    let finish!: (response: unknown) => void
    mockGetOpenAITokenStats.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
      .mockResolvedValueOnce(sampleResponse).mockRejectedValueOnce({ status: 504, code: 504, message: 'Report timed out' })
    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: { refreshToken: 0 }, global: { stubs: { Select: SelectStub, EmptyState: EmptyStateStub } }
    })
    await wrapper.setProps({ refreshToken: 1 })
    expect(mockGetOpenAITokenStats).toHaveBeenCalledTimes(1)
    await wrapper.setProps({ groupIdFilter: 7 })
    await flushPromises()
    expect(mockGetOpenAITokenStats.mock.calls[0][1].signal.aborted).toBe(true)
    finish({ ...sampleResponse, items: [] })
    await wrapper.setProps({ refreshToken: 2 })
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('common.reportStale')
    expect(wrapper.text()).toContain('gpt-4o-mini')
    wrapper.unmount()
  })

  it('marks previous data while polling or retrying and clears it on a scope change', async () => {
    const failure = { status: 500, code: 500, message: 'Report failed' }
    let failPoll!: (reason: unknown) => void
    let finishRetry!: (response: unknown) => void
    let finishScope!: (response: unknown) => void
    mockGetOpenAITokenStats.mockResolvedValueOnce(sampleResponse).mockRejectedValueOnce(failure)
      .mockImplementationOnce(() => new Promise((_, reject) => { failPoll = reject }))
      .mockImplementationOnce(() => new Promise(resolve => { finishRetry = resolve }))
      .mockImplementationOnce(() => new Promise(resolve => { finishScope = resolve }))
    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: { refreshToken: 0 }, global: { stubs: { Select: SelectStub, EmptyState: EmptyStateStub } }
    })
    await flushPromises()
    await wrapper.setProps({ refreshToken: 1 })
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain(failure.message)
    await wrapper.setProps({ refreshToken: 2 })
    expect(wrapper.get('[role="status"]').text()).toContain('common.reportStale')
    expect(wrapper.text()).toContain('gpt-4o-mini')
    await wrapper.setProps({ refreshToken: 3 })
    expect(mockGetOpenAITokenStats).toHaveBeenCalledTimes(3)
    failPoll(failure)
    await flushPromises()
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(wrapper.get('[role="status"]').text()).toContain('common.reportStale')
    finishRetry({ ...sampleResponse, items: [], total: 0 })
    await flushPromises()
    expect(wrapper.find('.empty-state').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('common.reportStale')
    await wrapper.setProps({ groupIdFilter: 7 })
    expect(wrapper.find('.empty-state').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('common.reportStale')
    finishScope(sampleResponse)
    await flushPromises()
    expect(wrapper.text()).toContain('gpt-4o-mini')
    wrapper.unmount()
  })

  it('keeps healthy polls silent and preserves failed data through retry', async () => {
    let failPoll!: (reason: unknown) => void
    let finishRetry!: (response: unknown) => void
    mockGetOpenAITokenStats.mockResolvedValueOnce(sampleResponse)
      .mockImplementationOnce(() => new Promise((_, reject) => { failPoll = reject }))
      .mockImplementationOnce(() => new Promise(resolve => { finishRetry = resolve }))
    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: { refreshToken: 0 }, global: { stubs: { Select: SelectStub, EmptyState: EmptyStateStub } }
    })
    try {
      await flushPromises()
      await wrapper.setProps({ refreshToken: 1 })
      expect(wrapper.text()).toContain('gpt-4o-mini')
      expect(wrapper.text()).not.toContain('admin.ops.loadingText')
      expect(wrapper.find('[role="status"]').exists()).toBe(false)
      failPoll({ status: 500, code: 500, message: 'Synthetic polling failure' })
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toContain('common.reportStale')
      await wrapper.get('[role="alert"] button').trigger('click')
      expect(wrapper.get('[role="status"]').text()).toContain('common.reportStale')
      expect(wrapper.text()).toContain('gpt-4o-mini')
      finishRetry({ ...sampleResponse, items: [], total: 0 })
      await flushPromises()
      expect(wrapper.find('.empty-state').exists()).toBe(true)
      expect(wrapper.text()).not.toContain('common.reportStale')
    } finally {
      wrapper.unmount()
    }
  })

  it('接口异常时显示错误提示', async () => {
    mockGetOpenAITokenStats.mockRejectedValue({ status: 500, code: 500, message: '加载失败' })

    const wrapper = mount(OpsOpenAITokenStatsCard, {
      props: { refreshToken: 0 },
      global: {
        stubs: {
          Select: SelectStub,
          EmptyState: EmptyStateStub,
        },
      },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('加载失败')
  })
})


describe('OpsOpenAITokenStatsCard effective server pagination', () => {
  beforeEach(() => { mockGetOpenAITokenStats.mockReset() })

  const mountCard = () => mount(OpsOpenAITokenStatsCard, {
    props: { refreshToken: 0 },
    global: { stubs: { Select: SelectStub, EmptyState: EmptyStateStub } },
  })
  const findNext = (wrapper: ReturnType<typeof mountCard>) => wrapper.findAll('button').find(button => button.text() === 'admin.ops.openaiTokenStats.nextPage')!

  it('uses the effective page_size so all 60 models remain reachable after requesting 100', async () => {
    const models = Array.from({ length: 60 }, (_, index) => ({ ...sampleResponse.items[0], model: 'gpt-synthetic-' + index }))
    mockGetOpenAITokenStats.mockImplementation(async (params: Record<string, number>) => {
      const page = params.page ?? 1
      const size = Math.min(params.page_size ?? params.top_n ?? 20, 50)
      return { ...sampleResponse, total: 60, page, page_size: size, items: models.slice((page - 1) * size, page * size) }
    })
    const wrapper = mountCard()
    await flushPromises()
    await wrapper.findAllComponents(SelectStub)[1].vm.$emit('update:modelValue', 'pagination')
    await flushPromises()
    await wrapper.findAllComponents(SelectStub)[2].vm.$emit('update:modelValue', 100)
    await flushPromises()
    expect(wrapper.text()).toContain('第 1/2 页')
    const first = wrapper.findAll('tbody tr').map(row => row.find('td').text())
    expect(first).toHaveLength(50)
    expect(findNext(wrapper).attributes('disabled')).toBeUndefined()
    await findNext(wrapper).trigger('click')
    await flushPromises()
    expect(mockGetOpenAITokenStats).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2, page_size: 100 }), expect.anything())
    expect(wrapper.text()).toContain('第 2/2 页')
    const last = wrapper.findAll('tbody tr').map(row => row.find('td').text())
    expect(last).toHaveLength(10)
    expect(new Set([...first, ...last]).size).toBe(60)
    expect([...first, ...last]).toEqual(models.map(model => model.model))
    expect(findNext(wrapper).attributes('disabled')).toBeDefined()
    await wrapper.setProps({ groupIdFilter: 7 })
    await flushPromises()
    expect(mockGetOpenAITokenStats).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, page_size: 100, group_id: 7 }), expect.anything())
    await findNext(wrapper).trigger('click')
    await flushPromises()
    await wrapper.findAllComponents(SelectStub)[0].vm.$emit('update:modelValue', '1h')
    await flushPromises()
    expect(mockGetOpenAITokenStats).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, page_size: 100, time_range: '1h' }), expect.anything())
    wrapper.unmount()
  })

  it('clamps to the last effective page and ignores an obsolete scope response', async () => {
    let finish!: (response: unknown) => void
    let delayOld = false
    mockGetOpenAITokenStats.mockImplementation((params: Record<string, number>) => {
      const value = { ...sampleResponse, page: params.page ?? 1, page_size: 50, total: params.group_id === 8 ? 51 : 101 }
      if (delayOld && params.group_id !== 8) return new Promise(resolve => { finish = resolve })
      return Promise.resolve(value)
    })
    const wrapper = mountCard()
    await flushPromises()
    await wrapper.findAllComponents(SelectStub)[1].vm.$emit('update:modelValue', 'pagination')
    await flushPromises()
    await wrapper.findAllComponents(SelectStub)[2].vm.$emit('update:modelValue', 100)
    await flushPromises()
    await findNext(wrapper).trigger('click')
    await flushPromises()
    await findNext(wrapper).trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('第 3/3 页')
    delayOld = true
    await wrapper.setProps({ refreshToken: 1 })
    await wrapper.setProps({ groupIdFilter: 8 })
    await flushPromises()
    expect(wrapper.text()).toContain('第 1/2 页')
    finish({ ...sampleResponse, items: [{ ...sampleResponse.items[0], model: 'obsolete-private' }], total: 999, page_size: 1 })
    await flushPromises()
    expect(wrapper.text()).not.toContain('obsolete-private')
    expect(wrapper.text()).toContain('第 1/2 页')
    delayOld = false
    mockGetOpenAITokenStats.mockResolvedValue({ ...sampleResponse, total: 1, page_size: 50, page: 2 })
    await findNext(wrapper).trigger('click')
    await flushPromises()
    expect(mockGetOpenAITokenStats).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, page_size: 100 }), expect.anything())
    expect(wrapper.text()).toContain('第 1/1 页')
    wrapper.unmount()
  })
})
