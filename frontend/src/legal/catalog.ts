import privacyZh from '../../../docs/legal/privacy.zh.md?raw'
import privacyEn from '../../../docs/legal/privacy.en.md?raw'
import aboutZh from '../../../docs/legal/about.zh.md?raw'
import aboutEn from '../../../docs/legal/about.en.md?raw'
import termsZh from '../../../docs/legal/terms.zh.md?raw'
import termsEn from '../../../docs/legal/terms.en.md?raw'
import aupZh from '../../../docs/legal/aup.zh.md?raw'
import aupEn from '../../../docs/legal/aup.en.md?raw'
import disclaimerZh from '../../../docs/legal/disclaimer.zh.md?raw'
import disclaimerEn from '../../../docs/legal/disclaimer.en.md?raw'
import refundZh from '../../../docs/legal/refund.zh.md?raw'
import refundEn from '../../../docs/legal/refund.en.md?raw'
import dpaZh from '../../../docs/legal/dpa.zh.md?raw'
import dpaEn from '../../../docs/legal/dpa.en.md?raw'
import complianceZh from '../../../docs/legal/compliance.zh.md?raw'
import complianceEn from '../../../docs/legal/compliance.en.md?raw'
import supportedRegionsZh from '../../../docs/legal/supported-regions.zh.md?raw'
import supportedRegionsEn from '../../../docs/legal/supported-regions.en.md?raw'
import type { LoginAgreementDocument } from '@/types'

export const LEGAL_UPDATED_AT = '2026-12-01'

export const LEGAL_DOCUMENT_IDS = [
  'privacy',
  'about',
  'terms',
  'aup',
  'disclaimer',
  'refund',
  'dpa',
  'compliance',
  'supported-regions',
] as const

export type LegalDocumentId = (typeof LEGAL_DOCUMENT_IDS)[number]

const ALIASES: Record<string, LegalDocumentId> = {
  'privacy-policy': 'privacy',
  'about-us': 'about',
  'terms-of-service': 'terms',
  'usage-policy': 'aup',
  'acceptable-use': 'aup',
  'acceptable-use-policy': 'aup',
  'service-specific-terms': 'disclaimer',
  'refund-policy': 'refund',
  'supported-countries': 'supported-regions',
  'supported-countries-and-regions': 'supported-regions',
}

type BundledBody = Record<LegalDocumentId, { zh: string; en: string }>

const BODIES: BundledBody = {
  privacy: { zh: privacyZh, en: privacyEn },
  about: { zh: aboutZh, en: aboutEn },
  terms: { zh: termsZh, en: termsEn },
  aup: { zh: aupZh, en: aupEn },
  disclaimer: { zh: disclaimerZh, en: disclaimerEn },
  refund: { zh: refundZh, en: refundEn },
  dpa: { zh: dpaZh, en: dpaEn },
  compliance: { zh: complianceZh, en: complianceEn },
  'supported-regions': { zh: supportedRegionsZh, en: supportedRegionsEn },
}

const SUBSITE_ABOUT = {
  zh: '欢迎访问 {{site_name}}（{{site_domain}}）。如需了解服务或获得技术支持，请通过本站提供的联系渠道与我们沟通。',
  en: 'Welcome to {{site_name}} ({{site_domain}}). For questions about the service or for technical support, please use the contact channels on this site.',
}

export const LEGAL_TITLES: Record<LegalDocumentId, { zh: string; en: string }> = {
  privacy: { zh: '隐私政策', en: 'Privacy Policy' },
  about: { zh: '关于', en: 'About' },
  terms: { zh: '服务条款', en: 'Terms of Service' },
  aup: { zh: '可接受使用政策', en: 'Acceptable Use Policy' },
  disclaimer: { zh: '免责条款', en: 'Disclaimer' },
  refund: { zh: '退款政策', en: 'Refund Policy' },
  dpa: { zh: '数据处理协议', en: 'Data Processing Agreement' },
  compliance: { zh: '合规与业务说明', en: 'Compliance Statement' },
  'supported-regions': { zh: '支持的国家和地区', en: 'Supported Countries and Regions' },
}

// Older settings store these default titles under the canonical document's aliases.
const LEGACY_DEFAULT_TITLES: Partial<Record<LegalDocumentId, readonly string[]>> = {
  aup: ['使用政策', 'Usage Policy'],
  disclaimer: ['服务特定条款', 'Service-Specific Terms'],
}

function isDefaultLegalTitle(id: LegalDocumentId, title: string): boolean {
  const { zh, en } = LEGAL_TITLES[id]
  return [zh, en, ...(LEGACY_DEFAULT_TITLES[id] ?? [])].some(
    (defaultTitle) => defaultTitle.toLowerCase() === title.toLowerCase(),
  )
}

export function normalizeLegalDocumentId(raw: string): string {
  return raw
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/[-_]{2,}/g, '-')
    .replace(/^[-_]+|[-_]+$/g, '')
}

export function resolveLegalDocumentId(raw: string): LegalDocumentId | null {
  const id = normalizeLegalDocumentId(raw)
  if ((LEGAL_DOCUMENT_IDS as readonly string[]).includes(id)) {
    return id as LegalDocumentId
  }
  return ALIASES[id] ?? null
}

export function bundledLegalTitle(id: LegalDocumentId, locale: string): string {
  return locale.toLowerCase().startsWith('zh') ? LEGAL_TITLES[id].zh : LEGAL_TITLES[id].en
}

export function bundledLegalMarkdown(id: LegalDocumentId, locale: string, isSubsite = false): string {
  const body = isSubsite && id === 'about' ? SUBSITE_ABOUT : BODIES[id]
  return locale.toLowerCase().startsWith('zh') ? body.zh : body.en
}

export function bundledLegalDocuments(locale: string, isSubsite = false): LoginAgreementDocument[] {
  return LEGAL_DOCUMENT_IDS.map((id) => ({
    id,
    title: bundledLegalTitle(id, locale),
    content_md: bundledLegalMarkdown(id, locale, isSubsite),
  }))
}

export interface LegalTemplateVars {
  siteName?: string | null
  siteDomain?: string | null
  locale?: string
}

export function interpolateLegalMarkdown(content: string, vars: LegalTemplateVars = {}): string {
  if (!content) return ''
  const isZh = (vars.locale ?? '').toLowerCase().startsWith('zh')
  const rawDomain = (vars.siteDomain ?? '').trim()
  const browserHost = typeof window !== 'undefined' ? (window.location?.hostname || '').trim() : ''
  const domain = rawDomain || browserHost || (isZh ? '本站域名' : 'this domain')
  const name = (vars.siteName ?? '').trim() || domain || (isZh ? '本服务' : 'AI API Gateway')
  return content
    .replace(/\{\{\s*site_domain\s*\}\}/gi, domain)
    .replace(/\{\{\s*site_name\s*\}\}/gi, name)
}

export function mergeLegalDocuments(
  locale: string,
  adminDocuments: LoginAgreementDocument[] | undefined,
  isSubsite = false,
): LoginAgreementDocument[] {
  const bundled = bundledLegalDocuments(locale, isSubsite)
  const extras: LoginAgreementDocument[] = []
  for (const doc of adminDocuments ?? []) {
    const canonical = resolveLegalDocumentId(doc.id || '')
    const title = doc.title?.trim()
    if (!canonical) {
      if (doc.id && title) extras.push(doc)
      continue
    }

    const document = bundled.find((item) => item.id === canonical)
    if (!document) continue

    if (title && !isDefaultLegalTitle(canonical, title)) document.title = title
    if (doc.content_md?.trim()) document.content_md = doc.content_md
  }
  return [...bundled, ...extras]
}
