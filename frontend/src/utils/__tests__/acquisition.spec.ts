import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const post = vi.hoisted(() => vi.fn())
const get = vi.hoisted(() => vi.fn())

vi.mock('@/api/client', () => ({
  apiClient: { post, get }
}))

import {
  acceptAcquisitionConsent,
  acquisitionConsentPrompt,
  acquisitionUtils,
  captureAcquisitionTouch,
  getAcquisitionStatus,
  rejectAcquisitionConsent,
  resetAcquisitionForTests,
  withdrawAcquisitionConsent
} from '@/utils/acquisition'

const TOKEN_A = 'cHJvZmlsZQ.c2lnbmF0dXJl'
const TOKEN_B = 'cGlubmVk.c2lnbmF0dXJl'
const PROFILE_URL =
  '?utm_source=x&utm_medium=social&utm_campaign=menghuan_202612&utm_content=profile'
const PINNED_URL =
  '?utm_source=x&utm_medium=social&utm_campaign=menghuan_202612&utm_content=pinned'

function deferredResponse() {
  let resolve!: (response: { data: unknown }) => void
  const promise = new Promise<{ data: unknown }>((resolvePromise) => {
    resolve = resolvePromise
  })
  return { promise, resolve }
}

describe('acquisition parameters', () => {
  it('accepts only the exact X campaign and maps missing content to unmarked', () => {
    expect(acquisitionUtils.parseAcquisitionParameters(PROFILE_URL)).toEqual({
      source: 'x',
      medium: 'social',
      campaign: 'menghuan_202612',
      content: 'profile'
    })
    expect(
      acquisitionUtils.parseAcquisitionParameters(
        '?utm_source=x&utm_medium=social&utm_campaign=menghuan_202612'
      )
    ).toEqual({
      source: 'x',
      medium: 'social',
      campaign: 'menghuan_202612',
      content: 'unmarked'
    })

    for (const search of [
      '?utm_source=google&utm_medium=social&utm_campaign=menghuan_202612',
      '?utm_source=x&utm_medium=paid&utm_campaign=menghuan_202612',
      '?utm_source=x&utm_medium=social&utm_campaign=other',
      '?utm_source=x&utm_medium=social&utm_campaign=menghuan_202612&utm_content=reply'
    ]) {
      expect(acquisitionUtils.parseAcquisitionParameters(search)).toBeNull()
    }
  })

  it('matches only the normalized first-party host', () => {
    expect(acquisitionUtils.normalizeHost(' MENGHUAN.SI. ')).toBe('menghuan.si')
    for (const host of ['www.menghuan.si', 'menghuan.si.evil.example', 'evil.example']) {
      expect(acquisitionUtils.normalizeHost(host)).not.toBe('menghuan.si')
    }
  })
})

describe('explicit first-visit consent', () => {
  beforeEach(() => {
    resetAcquisitionForTests()
    post.mockReset()
    get.mockReset()
    localStorage.clear()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('keeps a pending first touch only in page memory and opens one optional prompt', async () => {
    const storageWrite = vi.spyOn(Storage.prototype, 'setItem')
    post.mockResolvedValue({
      data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
    })

    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PROFILE_URL,
      privacyPreference: false
    })

    expect(acquisitionConsentPrompt.visible).toBe(true)
    expect(storageWrite).not.toHaveBeenCalled()
    expect(post).toHaveBeenCalledWith(
      '/acquisition/touch',
      {
        source: 'x',
        medium: 'social',
        campaign: 'menghuan_202612',
        content: 'profile',
        previous_token: undefined
      },
      { timeout: 1500 }
    )
    expect(post.mock.calls.some(([path]) => path === '/acquisition/claim')).toBe(false)
  })

  it('reuses the same in-memory first touch across client-side links', async () => {
    post
      .mockResolvedValueOnce({
        data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
      })
      .mockResolvedValueOnce({
        data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
      })

    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PROFILE_URL,
      privacyPreference: false
    })
    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PINNED_URL,
      privacyPreference: false
    })

    expect(post.mock.calls[1]?.[1]).toEqual(expect.objectContaining({ previous_token: TOKEN_A }))
    expect(acquisitionConsentPrompt.visible).toBe(true)
  })

  it('does not retain or prompt when disabled, rejected, or privacy-protected', async () => {
    const storageWrite = vi.spyOn(Storage.prototype, 'setItem')
    post.mockResolvedValueOnce({ data: { enabled: false } })
    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PROFILE_URL,
      privacyPreference: false
    })
    expect(acquisitionConsentPrompt.visible).toBe(false)

    post.mockReset()
    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PROFILE_URL,
      privacyPreference: true
    })
    expect(post).not.toHaveBeenCalled()
    expect(storageWrite).not.toHaveBeenCalled()
  })

  it('sends a claim only after the visitor explicitly allows statistics', async () => {
    post
      .mockResolvedValueOnce({
        data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
      })
      .mockResolvedValueOnce({ data: { enabled: true, state: 'granted' } })

    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PROFILE_URL,
      privacyPreference: false
    })
    expect(await acceptAcquisitionConsent()).toBe(true)

    expect(post).toHaveBeenLastCalledWith(
      '/acquisition/claim',
      { token: TOKEN_A, consent: true },
      { timeout: 1500 }
    )
    expect(acquisitionConsentPrompt.visible).toBe(false)
  })

  it('remembers a refusal in page memory even when persistence is temporarily unavailable', async () => {
    post
      .mockResolvedValueOnce({
        data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
      })
      .mockRejectedValueOnce(new Error('offline'))

    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PROFILE_URL,
      privacyPreference: false
    })
    await rejectAcquisitionConsent()
    await captureAcquisitionTouch({
      hostname: 'menghuan.si',
      search: PROFILE_URL,
      privacyPreference: false
    })

    expect(post).toHaveBeenCalledTimes(2)
    expect(post.mock.calls[1]?.[0]).toBe('/acquisition/reject')
    expect(acquisitionConsentPrompt.visible).toBe(false)
  })

  it('offers an explicit withdrawal and reports only the high-level browser state', async () => {
    get.mockResolvedValue({
      data: { enabled: true, state: 'granted', window_days: 30 }
    })
    post.mockResolvedValue({ data: { enabled: true, state: 'denied' } })

    await expect(getAcquisitionStatus()).resolves.toEqual({
      enabled: true,
      windowDays: 30,
      state: 'granted'
    })
    await expect(withdrawAcquisitionConsent()).resolves.toBe(true)
    expect(post).toHaveBeenCalledWith('/acquisition/reject', {}, { timeout: 1500 })
  })

  it.each(['pending', 'denied', 'blocked'])(
    'ignores a delayed %s touch after consent is granted and allows later touches',
    async (state) => {
      const delayedTouch = deferredResponse()
      post
        .mockResolvedValueOnce({
          data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
        })
        .mockReturnValueOnce(delayedTouch.promise)
        .mockResolvedValueOnce({ data: { enabled: true, state: 'granted' } })

      await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
      const touch = captureAcquisitionTouch({ hostname: 'menghuan.si', search: PINNED_URL })
      await Promise.resolve()
      expect(post).toHaveBeenCalledTimes(2)
      expect(await acceptAcquisitionConsent()).toBe(true)

      delayedTouch.resolve({
        data: { enabled: true, state, token: TOKEN_B, window_days: 90 }
      })
      await touch
      expect(acquisitionConsentPrompt.visible).toBe(false)
      expect(acquisitionConsentPrompt.windowDays).toBe(30)

      post.mockResolvedValueOnce({
        data: { enabled: true, state: 'pending', token: TOKEN_B, window_days: 45 }
      })
      await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
      expect(post).toHaveBeenCalledTimes(4)
      expect(post.mock.calls[3]?.[1]).toEqual(expect.objectContaining({ previous_token: undefined }))
      expect(acquisitionConsentPrompt.visible).toBe(false)
      expect(acquisitionConsentPrompt.windowDays).toBe(45)
      expect(await acceptAcquisitionConsent()).toBe(false)
    }
  )

  it('keeps a delayed claim single-flight and permits a retry after failure', async () => {
    const delayedClaim = deferredResponse()
    post
      .mockResolvedValueOnce({
        data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
      })
      .mockReturnValueOnce(delayedClaim.promise)

    await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
    const claim = acceptAcquisitionConsent()
    expect(acquisitionConsentPrompt.submitting).toBe(true)
    expect(await acceptAcquisitionConsent()).toBe(false)
    expect(post).toHaveBeenCalledTimes(2)

    delayedClaim.resolve({ data: { enabled: true, state: 'pending' } })
    expect(await claim).toBe(false)
    expect(acquisitionConsentPrompt.visible).toBe(true)
    expect(acquisitionConsentPrompt.submitting).toBe(false)

    post.mockRejectedValueOnce(new Error('offline'))
    expect(await acceptAcquisitionConsent()).toBe(false)
    expect(acquisitionConsentPrompt.visible).toBe(true)
    expect(acquisitionConsentPrompt.submitting).toBe(false)

    post.mockResolvedValueOnce({ data: { enabled: true, state: 'granted' } })
    expect(await acceptAcquisitionConsent()).toBe(true)
    expect(post).toHaveBeenLastCalledWith(
      '/acquisition/claim',
      { token: TOKEN_A, consent: true },
      { timeout: 1500 }
    )
    expect(acquisitionConsentPrompt.visible).toBe(false)
    expect(acquisitionConsentPrompt.submitting).toBe(false)
  })

  describe.each([
    { choice: 'refusal', optOut: rejectAcquisitionConsent },
    { choice: 'withdrawal', optOut: withdrawAcquisitionConsent }
  ])('after $choice', ({ optOut }) => {
    it.each(['pending', 'granted'])(
      'ignores a delayed %s touch and skips queued and subsequent touches',
      async (state) => {
        const delayedTouch = deferredResponse()
        post
          .mockResolvedValueOnce({
            data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
          })
          .mockReturnValueOnce(delayedTouch.promise)
          .mockResolvedValueOnce({ data: { enabled: true, state: 'denied' } })

        await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
        const touch = captureAcquisitionTouch({ hostname: 'menghuan.si', search: PINNED_URL })
        await Promise.resolve()
        expect(post).toHaveBeenCalledTimes(2)
        const queuedTouch = captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
        await optOut()
        expect(acquisitionConsentPrompt.visible).toBe(false)

        delayedTouch.resolve({
          data: { enabled: true, state, token: TOKEN_B, window_days: 90 }
        })
        await Promise.all([touch, queuedTouch])
        expect(acquisitionConsentPrompt.visible).toBe(false)
        expect(acquisitionConsentPrompt.windowDays).toBe(30)
        expect(await acceptAcquisitionConsent()).toBe(false)
        await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
        expect(post).toHaveBeenCalledTimes(3)
        expect(post.mock.calls[2]?.[0]).toBe('/acquisition/reject')
      }
    )

    it('keeps the local opt-out when persistence fails and an old touch completes', async () => {
      const delayedTouch = deferredResponse()
      post
        .mockResolvedValueOnce({
          data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
        })
        .mockReturnValueOnce(delayedTouch.promise)
        .mockRejectedValueOnce(new Error('offline'))

      await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
      const touch = captureAcquisitionTouch({ hostname: 'menghuan.si', search: PINNED_URL })
      await Promise.resolve()
      expect(post).toHaveBeenCalledTimes(2)
      await optOut()
      delayedTouch.resolve({
        data: { enabled: true, state: 'pending', token: TOKEN_B, window_days: 30 }
      })
      await touch

      expect(acquisitionConsentPrompt.visible).toBe(false)
      expect(await acceptAcquisitionConsent()).toBe(false)
      await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
      expect(post).toHaveBeenCalledTimes(3)
    })

    it('ignores a delayed successful claim and keeps the local opt-out', async () => {
      const delayedClaim = deferredResponse()
      post
        .mockResolvedValueOnce({
          data: { enabled: true, state: 'pending', token: TOKEN_A, window_days: 30 }
        })
        .mockReturnValueOnce(delayedClaim.promise)
        .mockResolvedValueOnce({ data: { enabled: true, state: 'denied' } })

      await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
      const claim = acceptAcquisitionConsent()
      expect(acquisitionConsentPrompt.submitting).toBe(true)
      await optOut()
      delayedClaim.resolve({ data: { enabled: true, state: 'granted' } })

      expect(await claim).toBe(false)
      expect(acquisitionConsentPrompt.visible).toBe(false)
      expect(acquisitionConsentPrompt.submitting).toBe(false)
      await captureAcquisitionTouch({ hostname: 'menghuan.si', search: PROFILE_URL })
      expect(post).toHaveBeenCalledTimes(3)
    })
  })
})
