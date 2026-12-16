import { sanitizeInternalRedirectPath } from './url'

const RELOAD_KEY = 'chunk_reload_attempted'
const RELOAD_COOLDOWN_MS = 10_000

export function isViteCssPreloadError(error: unknown): boolean {
  const message = (error as { message?: unknown } | null)?.message
  return typeof message === 'string' && message.startsWith('Unable to preload CSS for ')
}

export function isChunkLoadError(error: unknown): boolean {
  if (!error || typeof error !== 'object') return false
  const err = error as { message?: string; name?: string }
  const message = err.message ?? ''
  return (
    err.name === 'ChunkLoadError' ||
    message.includes('Failed to fetch dynamically imported module') ||
    message.includes('error loading dynamically imported module') ||
    message.includes('Loading chunk') ||
    message.includes('Loading CSS chunk') ||
    isViteCssPreloadError(error)
  )
}

export function recoverFromChunkLoadError(targetPath?: string): boolean {
  if (typeof window === 'undefined') return false
  const now = Date.now()
  const lastReload = window.sessionStorage.getItem(RELOAD_KEY)
  if (lastReload && now - Number.parseInt(lastReload, 10) < RELOAD_COOLDOWN_MS) {
    return false
  }
  window.sessionStorage.setItem(RELOAD_KEY, String(now))
  const safeTarget = sanitizeInternalRedirectPath(targetPath, '')
  const current = `${window.location.pathname}${window.location.search}${window.location.hash}`
  // Replacing the same URL with a fragment can leave the failed document in place.
  if (!safeTarget || safeTarget === current) {
    window.location.reload()
  } else {
    window.location.replace(safeTarget)
  }
  return true
}

export async function pushOrReload(
  router: { push: (path: string) => Promise<unknown> },
  path: string,
): Promise<void> {
  try {
    await router.push(path)
  } catch (error) {
    if (isChunkLoadError(error)) {
      recoverFromChunkLoadError(path)
      return
    }
    throw error
  }
}
