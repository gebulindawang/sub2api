import { effectScope, nextTick, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { useUserBreakdown } from '../useUserBreakdown'
import { lastDayRange } from '@/utils/adminReport'

const load = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/dashboard', () => ({ getUserBreakdown: load }))

describe('admin report state', () => {
  it('isolates repeated expansions, retry and scope changes', async () => {
    const scope = effectScope()
    const group = ref(1)
    const report = scope.run(() => useUserBreakdown(() => group.value))!
    let finish!: (value: unknown) => void
    load.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
      .mockRejectedValueOnce(new Error('500')).mockResolvedValueOnce({ users: [] })
    const first = report.toggle('model', { group_id: 1 })
    await flushPromises()
    report.toggle('model', {})
    await report.toggle('model', { group_id: 1 })
    expect(load.mock.calls[0][0].signal.aborted).toBe(true)
    finish({ users: [{ user_id: 99 }] })
    await first
    expect(report.breakdownFailed.value).toBe(true)
    await report.retryBreakdown()
    expect(report.breakdownFailed.value).toBe(false)
    expect(report.breakdownItems.value).toEqual([])
    group.value++
    await nextTick()
    expect(report.expandedKey.value).toBeNull()
    load.mockRejectedValueOnce({ code: 'ERR_CANCELED' })
    await report.toggle('model', { group_id: 2 })
    expect(report.breakdownFailed.value).toBe(false)
    expect(report.expandedKey.value).toBeNull()
    scope.stop()
  })

  it('keeps time of day when crossing midnight or year end', () => {
    expect(lastDayRange(new Date(2026, 0, 1, 0, 0, 12))).toEqual({
      start: '2025-12-31T00:00:12', end: '2026-01-01T00:00:12'
    })
  })
})
