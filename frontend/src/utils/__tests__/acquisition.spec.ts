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
})
