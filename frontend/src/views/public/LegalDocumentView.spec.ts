import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { nextTick, ref } from 'vue'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import LegalDocumentView from './LegalDocumentView.vue'

const route = { params: { documentId: 'privacy' } }
const locale = ref('en')

const { appStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {
      site_name: 'Kedaya',
      site_logo: '',
      login_agreement_documents: [] as Array<{ id: string; title: string; content_md: string }>,
      login_agreement_updated_at: '',
    },
    fetchPublicSettings: vi.fn().mockResolvedValue(null),
  },
}))

vi.mock('vue-router', () => ({
  useRoute: () => route,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      locale,
      t: (key: string, values?: { date?: string }) =>
        values?.date ? `${key}:${values.date}` : key,
    }),
  }
})

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

function mountLegal(documentId = 'privacy') {
  route.params.documentId = documentId
  return mount(LegalDocumentView, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
      },
    },
  })
}

describe('LegalDocumentView', () => {
  beforeEach(() => {
    route.params.documentId = 'privacy'
    locale.value = 'en'
    appStore.cachedPublicSettings.login_agreement_documents = []
    appStore.fetchPublicSettings.mockClear()
    appStore.fetchPublicSettings.mockResolvedValue(null)
  })

  it('renders bundled privacy terms when admin content is empty', async () => {
    const wrapper = mountLegal('privacy')
    await flushPromises()
    expect(wrapper.text()).toContain('Privacy Policy')
    expect(wrapper.text()).toContain('API relay')
    expect(wrapper.findAllComponents(RouterLinkStub).some((link) => link.props('to') === '/legal/disclaimer')).toBe(true)
  })

  it('maps usage-policy to the bundled acceptable use policy', async () => {
    const wrapper = mountLegal('usage-policy')
    await flushPromises()
    expect(wrapper.text()).toContain('Acceptable Use Policy')
    expect(wrapper.text()).toContain('child sexual abuse')
  })

  it('updates legacy default sidebar titles when the site language changes', async () => {
    appStore.cachedPublicSettings.login_agreement_documents = [
      { id: 'terms', title: '服务条款', content_md: '' },
      { id: 'usage-policy', title: '使用政策', content_md: '' },
      { id: 'service-specific-terms', title: '服务特定条款', content_md: '' },
      { id: 'supported-regions', title: '支持的国家和地区', content_md: '' },
    ]
    locale.value = 'zh'
    const wrapper = mountLegal('terms')
    await flushPromises()
    expect(wrapper.get('.legal-title').text()).toBe('服务条款')

    locale.value = 'en'
    await nextTick()
    expect(wrapper.get('.legal-title').text()).toBe('Terms of Service')
    expect(wrapper.findAll('.legal-sidebar .legal-nav-link').map((link) => link.text())).toEqual([
      'Privacy Policy',
      'About',
      'Terms of Service',
      'Acceptable Use Policy',
      'Disclaimer',
      'Refund Policy',
      'Data Processing Agreement',
      'Compliance Statement',
      'Supported Countries and Regions',
    ])
  })

  it('uses admin markdown when the body is not empty', async () => {
    appStore.cachedPublicSettings.login_agreement_documents = [
      { id: 'privacy', title: 'Override title', content_md: 'Custom privacy body from admin' },
    ]
    const wrapper = mountLegal('privacy')
    await flushPromises()
    expect(wrapper.text()).toContain('Override title')
    expect(wrapper.text()).toContain('Custom privacy body from admin')
  })

  it('still shows bundled terms if public settings fail to load', async () => {
    appStore.fetchPublicSettings.mockRejectedValueOnce(new Error('network'))
    const wrapper = mountLegal('disclaimer')
    await flushPromises()
    expect(wrapper.text()).toContain('Disclaimer')
    expect(wrapper.text()).toContain('AS IS')
  })

  it('shows not found for unknown documents', async () => {
    const wrapper = mountLegal('not-a-real-doc')
    await flushPromises()
    expect(wrapper.text()).toContain('legal.notFound')
  })

  it('hides admin-compliance and never falls back to Sub2API on subsites', async () => {
    const prev = { ...appStore.cachedPublicSettings }
    const cached = appStore.cachedPublicSettings as Record<string, unknown>
    try {
      cached.subsite_id = 101
      cached.subsite_domain = 'partner.example.test'
      appStore.cachedPublicSettings.site_name = ''

      const complianceWrapper = mountLegal('admin-compliance')
      await flushPromises()
      expect(complianceWrapper.text()).toContain('legal.notFound')
      expect(complianceWrapper.text()).not.toContain('Sub2API')
      expect(complianceWrapper.text()).toContain('partner.example.test')
      complianceWrapper.unmount()
    } finally {
      Object.assign(appStore.cachedPublicSettings, prev)
      delete cached.subsite_id
      delete cached.subsite_domain
    }
  })

  it('enforces Studio Blue + Obsidian Graphite tokens, dvh, hover-gating, and reduced motion', () => {
    const source = readFileSync(resolve(__dirname, './LegalDocumentView.vue'), 'utf8')
    expect(source).toContain('min-height: 100dvh;')
    expect(source).toContain('height: calc(100dvh - 7rem);')
    expect(source).not.toContain('100vh')
    expect(source).not.toContain('legal-grid-drift')
    expect(source).toContain('legal-in 220ms var(--ease-out')
    expect(source).toContain('z-index: 40;')
    expect(source).toContain('@media (prefers-reduced-transparency: reduce)')
    expect(source).toContain('@media (hover: hover) and (pointer: fine)')
    expect(source).toContain('color: var(--ui-text-inverted);')
    expect(source).toContain('background: var(--ui-primary);')
    expect(source).not.toMatch(/#(?:f4f4f5|18181b|09090b|e4e4e7|27272a|2563eb|1d4ed8|3b82f6|71717a|52525b|a1a1aa|141416)/i)
  })
})
