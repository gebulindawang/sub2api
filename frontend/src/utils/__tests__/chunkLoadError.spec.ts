import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  isChunkLoadError,
  pushOrReload,
  recoverFromChunkLoadError,
} from '../chunkLoadError'

describe('chunkLoadError', () => {
  afterEach(() => {
    window.sessionStorage.clear()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('detects dynamic import failures', () => {
    expect(isChunkLoadError(new Error('Failed to fetch dynamically imported module: https://kedaya.ai/assets/DashboardView-CRpF0aUO.js'))).toBe(true)
    expect(isChunkLoadError(Object.assign(new Error('Loading chunk failed'), { name: 'ChunkLoadError' }))).toBe(true)
    expect(isChunkLoadError(new Error('auth.loginFailed'))).toBe(false)
    expect(isChunkLoadError(null)).toBe(false)
  })

  it('recognizes Vite CSS preload failures without matching unrelated errors', () => {
    expect(isChunkLoadError(new Error('Unable to preload CSS for /assets/HomeView-CptIRTAG.css'))).toBe(true)
    expect(isChunkLoadError(new Error('Unable to preload settings'))).toBe(false)
  })

  it('reloads the same document with its query and fragment only once', () => {
    const replace = vi.fn()
    const reload = vi.fn()
    vi.stubGlobal('location', {
      ...window.location,
      pathname: '/register',
      search: '?utm_source=x',
      hash: '#signup',
      replace,
      reload,
    })
    const target = '/register?utm_source=x#signup'
    expect(recoverFromChunkLoadError(target)).toBe(true)
    expect(recoverFromChunkLoadError(target)).toBe(false)
    expect(reload).toHaveBeenCalledTimes(1)
    expect(replace).not.toHaveBeenCalled()
  })

  it('hard-navigates only once within the ten-second cooldown', () => {
    const replace = vi.fn()
    const now = vi.spyOn(Date, 'now').mockReturnValue(100_000)
    vi.stubGlobal('location', { ...window.location, replace, pathname: '/login', search: '', hash: '' })
    expect(recoverFromChunkLoadError('/dashboard')).toBe(true)
    expect(replace).toHaveBeenCalledWith('/dashboard')
    expect(recoverFromChunkLoadError('/dashboard')).toBe(false)
    now.mockReturnValue(109_999)
    expect(recoverFromChunkLoadError('/register')).toBe(false)
    expect(replace).toHaveBeenCalledTimes(1)
    now.mockReturnValue(110_000)
    expect(recoverFromChunkLoadError('/register')).toBe(true)
    expect(replace).toHaveBeenCalledTimes(2)
    expect(replace).toHaveBeenLastCalledWith('/register')
  })

  it('recovers chunk failures from router.push instead of throwing', async () => {
    const replace = vi.fn()
    vi.stubGlobal('location', { ...window.location, replace, pathname: '/login', search: '', hash: '' })
    const router = {
      push: vi.fn().mockRejectedValue(new Error('Failed to fetch dynamically imported module')),
    }
    await expect(pushOrReload(router, '/dashboard')).resolves.toBeUndefined()
    expect(replace).toHaveBeenCalledWith('/dashboard')
  })

  it.each([
    '//evil.example/phish',
    '/\\evil.example/phish',
    '/\t/evil.example/phish',
    '/\n/evil.example/phish',
    'https://evil.example/phish',
  ])('refuses unsafe redirect target (%s) during chunk recovery', (maliciousTarget) => {
    const replace = vi.fn()
    const reload = vi.fn()
    vi.stubGlobal('location', {
      ...window.location,
      origin: 'https://app.example.com',
      replace,
      reload,
      pathname: '/login',
      search: '',
      hash: '',
    })
    expect(recoverFromChunkLoadError(maliciousTarget)).toBe(true)
    expect(reload).toHaveBeenCalledOnce()
    expect(replace).not.toHaveBeenCalled()
  })
})
