import { reactive } from 'vue'
import { apiClient } from '@/api/client'

const ALLOWED_HOST = 'menghuan.si'
const MAX_TOKEN_LENGTH = 192

const SOURCE = 'x'
const MEDIUM = 'social'
const CAMPAIGN = 'menghuan_202612'
const CONTENT_VALUES = new Set(['profile', 'pinned', 'unmarked'])

interface AcquisitionParameters {
  source: string
  medium: string
  campaign: string
  content: string
}

interface AcquisitionEnvironment {
  hostname: string
  search: string
  privacyPreference: boolean
}

export type AcquisitionConsentState = 'pending' | 'granted' | 'denied' | 'blocked' | ''

interface AcquisitionResponse {
  enabled?: boolean
  window_days?: number
  state?: AcquisitionConsentState
  token?: string
}

export interface AcquisitionStatus {
  enabled: boolean
  windowDays: number
  state: AcquisitionConsentState
}

/** The pending token lives in this page's memory only, never in web storage. */
export const acquisitionConsentPrompt = reactive({
  visible: false,
  windowDays: 30,
  submitting: false
})

let pendingToken = ''
let pageChoice: AcquisitionConsentState = ''
let consentVersion = 0
let touchQueue: Promise<void> = Promise.resolve()

function enqueueTouch(task: () => Promise<void>): Promise<void> {
  const result = touchQueue.then(task, task)
  touchQueue = result.catch(() => undefined)
  return result
}

function resolveEnvironment(overrides?: Partial<AcquisitionEnvironment>): AcquisitionEnvironment {
  const navigatorWithPrivacy = typeof navigator !== 'undefined'
    ? (navigator as Navigator & {
        globalPrivacyControl?: boolean
        msDoNotTrack?: string
      })
    : undefined
  const windowWithPrivacy = typeof window !== 'undefined'
    ? (window as Window & { doNotTrack?: string })
    : undefined
  const dnt = navigatorWithPrivacy?.doNotTrack ?? windowWithPrivacy?.doNotTrack

  return {
    hostname:
      overrides?.hostname ??
      (typeof window !== 'undefined' ? window.location.hostname : ''),
    search:
      overrides?.search ??
      (typeof window !== 'undefined' ? window.location.search : ''),
    privacyPreference:
      overrides?.privacyPreference ??
      (navigatorWithPrivacy?.globalPrivacyControl === true ||
        dnt === '1' ||
        navigatorWithPrivacy?.msDoNotTrack === '1')
  }
}

function normalizeHost(hostname: string): string {
  return hostname.trim().toLowerCase().replace(/\.$/, '')
}

function parseAcquisitionParameters(search: string): AcquisitionParameters | null {
  const params = new URLSearchParams(search)
  const source = (params.get('utm_source') || '').trim().toLowerCase()
  const medium = (params.get('utm_medium') || '').trim().toLowerCase()
  const campaign = (params.get('utm_campaign') || '').trim().toLowerCase()
  const rawContent = (params.get('utm_content') || '').trim().toLowerCase()
  const content = rawContent || 'unmarked'

  if (source !== SOURCE || medium !== MEDIUM || campaign !== CAMPAIGN) {
    return null
  }
  if (!CONTENT_VALUES.has(content)) {
    return null
  }
  return { source, medium, campaign, content }
}

function validateIssuedToken(token: unknown): token is string {
  return (
    typeof token === 'string' &&
    token.length > 0 &&
    token.length <= MAX_TOKEN_LENGTH &&
    /^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/.test(token)
  )
}

function clearPrompt(): void {
  pendingToken = ''
  acquisitionConsentPrompt.visible = false
  acquisitionConsentPrompt.submitting = false
}

function applyResponse(response: AcquisitionResponse | undefined, allowPrompt: boolean): void {
  const state = response?.state || ''
  const windowDays = Number(response?.window_days)
  if (response?.enabled && Number.isInteger(windowDays) && windowDays >= 1 && windowDays <= 90) {
    acquisitionConsentPrompt.windowDays = windowDays
  }
  if (state === 'granted' || state === 'denied' || state === 'blocked') {
    pageChoice = state
    clearPrompt()
    return
  }
  if (state === 'pending' && allowPrompt && validateIssuedToken(response?.token)) {
    pendingToken = response.token
    acquisitionConsentPrompt.visible = true
    return
  }
  if (!response?.enabled || state === '') {
    clearPrompt()
  }
}

export async function captureAcquisitionTouch(
  overrides?: Partial<AcquisitionEnvironment>
): Promise<void> {
  const environment = resolveEnvironment(overrides)
  if (environment.privacyPreference || normalizeHost(environment.hostname) !== ALLOWED_HOST) {
    clearPrompt()
    return
  }
  const parameters = parseAcquisitionParameters(environment.search)
  if (!parameters) {
    return
  }

  return enqueueTouch(async () => {
    if (pageChoice === 'denied' || pageChoice === 'blocked') {
      return
    }
    const requestConsentVersion = consentVersion
    try {
      const { data } = await apiClient.post<AcquisitionResponse>(
        '/acquisition/touch',
        { ...parameters, previous_token: pendingToken || undefined },
        { timeout: 1500 }
      )
      if (requestConsentVersion !== consentVersion) {
        return
      }
      applyResponse(data, pageChoice !== 'granted')
    } catch {
      // Attribution is best-effort and never blocks browsing or authentication.
    }
  })
}

export async function acceptAcquisitionConsent(): Promise<boolean> {
  if (!validateIssuedToken(pendingToken) || acquisitionConsentPrompt.submitting) {
    return false
  }
  acquisitionConsentPrompt.submitting = true
  const requestConsentVersion = consentVersion
  try {
    const { data } = await apiClient.post<AcquisitionResponse>(
      '/acquisition/claim',
      { token: pendingToken, consent: true },
      { timeout: 1500 }
    )
    if (requestConsentVersion !== consentVersion || data?.state !== 'granted') {
      return false
    }
    consentVersion += 1
    pageChoice = 'granted'
    clearPrompt()
    return true
  } catch {
    return false
  } finally {
    acquisitionConsentPrompt.submitting = false
  }
}

export async function rejectAcquisitionConsent(): Promise<void> {
  consentVersion += 1
  pageChoice = 'denied'
  clearPrompt()
  try {
    await apiClient.post('/acquisition/reject', {}, { timeout: 1500 })
  } catch {
    // The current page remains opted out even if persistence must retry later.
  }
}

export async function withdrawAcquisitionConsent(): Promise<boolean> {
  consentVersion += 1
  pageChoice = 'denied'
  clearPrompt()
  try {
    const { data } = await apiClient.post<AcquisitionResponse>(
      '/acquisition/reject',
      {},
      { timeout: 1500 }
    )
    return data?.state === 'denied'
  } catch {
    return false
  }
}

export async function getAcquisitionStatus(): Promise<AcquisitionStatus> {
  try {
    const { data } = await apiClient.get<AcquisitionResponse>('/acquisition/status', {
      timeout: 1500
    })
    const windowDays = Number(data?.window_days)
    return {
      enabled: data?.enabled === true,
      windowDays:
        Number.isInteger(windowDays) && windowDays >= 1 && windowDays <= 90
          ? windowDays
          : 30,
      state: data?.state || ''
    }
  } catch {
    return { enabled: false, windowDays: 30, state: '' }
  }
}

export function resetAcquisitionForTests(): void {
  consentVersion += 1
  pageChoice = ''
  touchQueue = Promise.resolve()
  acquisitionConsentPrompt.visible = false
  acquisitionConsentPrompt.windowDays = 30
  acquisitionConsentPrompt.submitting = false
  clearPrompt()
}

export const acquisitionUtils = {
  parseAcquisitionParameters,
  normalizeHost
}
