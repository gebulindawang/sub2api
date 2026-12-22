import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn()
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, post }
}))

import { getBatchCacheStats, getGroupCacheSummary, getStats } from '@/api/admin/accounts'

describe('admin account stats API', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    get.mockResolvedValue({ data: { summary: {}, history: [] } })
  })

  it('reuses the request ETag only on a 304 when the response has no validator', async () => {
    for (const request of [get, post]) {
      request.mockResolvedValueOnce({ status: 304 }).mockResolvedValueOnce({ status: 200, data: {} })
    }
    const options = { etag: 'previous' }
    for (const load of [() => getBatchCacheStats([31], options), () => getGroupCacheSummary(7, options)]) {
      expect(await load()).toEqual({ notModified: true, etag: 'previous', data: null })
      expect(await load()).toEqual({ notModified: false, etag: null, data: {} })
    }
  })

  it('uses an endpoint-specific 180s timeout', async () => {
    await getStats(42, 30)

    expect(get).toHaveBeenCalledWith('/admin/accounts/42/stats', {
      silentStepUp: true,
      params: { days: 30 },
      timeout: 180000
    })
  })
})
