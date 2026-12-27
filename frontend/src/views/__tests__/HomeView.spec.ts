import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'

import HomeView from '../HomeView.vue'
import zh from '@/i18n/locales/zh'
import en from '@/i18n/locales/en'
import { INTERNAL_DOCS_URL } from '@/utils/docsUrl'
import type { ModelPlazaResponse } from '@/api/modelPlaza'

const { appStore, authStore, plazaApi } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    apiBaseUrl: '',
    subsiteId: 0,
    get isSubsite() {
      return this.subsiteId > 0
    },
    subsiteFooterText: '',
    subsiteContactUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
    showSuccess: vi.fn(),
    showError: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isSubsiteUser: false,
    isAdmin: false,
    user: null as { email?: string; balance?: number } | null,
    checkAuth: vi.fn(),
  },
  plazaApi: {
    getModelPlaza: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/api/modelPlaza', () => ({
  getModelPlaza: plazaApi.getModelPlaza,
}))

// The real i18n instance is only initialised by the app bootstrap; specs get a stable locale
// (English formatting) and the copy toast key instead of intlify "missing key" warnings.
vi.mock('@/i18n', () => ({
  getLocale: () => 'en',
  i18n: { global: { t: (key: string) => key } },
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

// The SFC source powers the "every referenced i18n key exists in both locales" check.
const homeViewSources = import.meta.glob('../HomeView.vue', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>
const homeViewSource = Object.values(homeViewSources)[0] ?? ''

enableAutoUnmount(afterEach)

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:pathMatch(.*)*', name: 'any', component: { template: '<div />' } }],
  })
}

async function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  const router = createTestRouter()
  await router.push('/home')
  await router.isReady()

  const wrapper = mount(HomeView, {
    global: {
      plugins: [router],
      stubs: {
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
      },
    },
  })
  await flushPromises()
  return wrapper
}

type HomeWrapper = Awaited<ReturnType<typeof mountHome>>

const byTestId = (wrapper: HomeWrapper, id: string) => wrapper.get(`[data-testid="${id}"]`)

function hrefs(wrapper: HomeWrapper) {
  return wrapper.findAll('a').map((link) => link.attributes('href') ?? '')
}

function linkHref(wrapper: HomeWrapper, id: string) {
  return byTestId(wrapper, id).attributes('href')
}

function modelPlazaDestination(wrapper: HomeWrapper) {
  return wrapper
    .findAll('a')
    .some((link) => link.attributes('href') === '/model-plaza')
}

function plazaResponse(): ModelPlazaResponse {
  const base = {
    description: '',
    subscription_type: 'standard',
    rate_multiplier: 1,
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    long_context_pricing_enabled: false,
  }
  const model = (name: string, platform: string) => ({
    name,
    platform,
    pricing: null,
    official_pricing: null,
  })
  return {
    description: '',
    groups: [
      {
        ...base,
        id: 1,
        name: 'Anthropic',
        platform: 'anthropic',
        models: [model('claude-a', 'anthropic'), model('claude-b', 'anthropic')],
      },
      {
        ...base,
        id: 2,
        name: 'OpenAI',
        platform: 'openai',
        models: [model('gpt-a', 'openai')],
      },
    ],
  } as ModelPlazaResponse
}

beforeEach(() => {
  authStore.isAuthenticated = false
  authStore.isAdmin = false
  authStore.user = null
  authStore.checkAuth.mockClear()
  appStore.apiBaseUrl = ''
  appStore.fetchPublicSettings.mockClear()
  appStore.showSuccess.mockClear()
  appStore.showError.mockClear()
  plazaApi.getModelPlaza.mockReset()
  plazaApi.getModelPlaza.mockRejectedValue(new Error('model plaza unavailable'))
  localStorage.clear()
  vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  Object.defineProperty(window, 'isSecureContext', { configurable: true, value: true })
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText: vi.fn().mockResolvedValue(undefined) },
  })
})

describe('HomeView custom and compact modes', () => {
  it('renders custom HTML ahead of compact mode', async () => {
    const wrapper = await mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode (case-insensitive scheme and safe URL gate)', async () => {
    const wrapper = await mountHome({
      compact_home_enabled: true,
      home_content: ' HTTPS://example.com/home ',
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    wrapper.unmount()

    const unsafeWrapper = await mountHome({
      home_content: 'https://example.com/bad\\path',
    })
    expect(unsafeWrapper.find('iframe').exists()).toBe(false)
    unsafeWrapper.unmount()
  })

  it('treats whitespace-only custom content as empty and selects compact mode', async () => {
    const wrapper = await mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
    expect(wrapper.get('[data-testid="compact-home-agent-setup-cta"]').attributes('href')).toBe('/docs?page=agent-setup')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', async (enabled) => {
    const wrapper = await mountHome(enabled === undefined ? {} : { compact_home_enabled: enabled })

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-hero"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Test subtitle')
  })
})

describe('HomeView default home structure', () => {
  it('no longer renders the removed feature cards or tag pills', async () => {
    const wrapper = await mountHome()

    expect(wrapper.text()).not.toContain('home.features')
    expect(wrapper.text()).not.toContain('home.tags')
    expect(wrapper.find('.home-feature-mark').exists()).toBe(false)
    expect(wrapper.find('.terminal-container').exists()).toBe(false)
  })

  it('drops the removed i18n keys from both locales', () => {
    for (const locale of [zh.home, en.home]) {
      expect(Object.prototype.hasOwnProperty.call(locale, 'features')).toBe(false)
      expect(Object.prototype.hasOwnProperty.call(locale, 'tags')).toBe(false)
    }
  })

  it('keeps the six sections, pricing shortcuts and legal footer in the new order', async () => {
    plazaApi.getModelPlaza.mockResolvedValue(plazaResponse())
    const wrapper = await mountHome({ model_plaza_enabled: true })
    expect(byTestId(wrapper, 'home-gateway-scene').exists()).toBe(true)
    expect(wrapper.findAll('[data-home-chapter]').map(section => section.attributes('id'))).toEqual([
      'home-intro', 'home-models', 'home-routing', 'home-tools', 'home-quickstart', 'home-faq'
    ])
    expect(hrefs(wrapper)).toEqual(expect.arrayContaining(['#home-models', '#home-quickstart', '#home-tools', '/legal/disclaimer']))
    expect(wrapper.get('h1').text()).toContain('home.landing.headline')
    expect(wrapper.get('#home-faq').findAll('details')).toHaveLength(3)
    await wrapper.get('#home-routing button:last-child').trigger('click')
    expect(wrapper.get('#home-routing').text()).toContain('home.landing.failoverHint')
  })

  it('opens the matching guide after choosing a client', async () => {
    const wrapper = await mountHome()
    expect(linkHref(wrapper, 'home-header-agent-setup')).toBe('/docs?page=agent-setup')
    expect(linkHref(wrapper, 'home-agent-setup-all')).toBe('/docs?page=agent-setup')
    const clients = wrapper.findAll('#home-tools .client')
    expect(clients.length).toBeGreaterThanOrEqual(8)
    expect(clients.slice(0, 4).map(client => client.text())).toEqual(['Codex', 'Claude Code', 'Gemini CLI', 'Cursor'])
    for (const [index, id] of ['codex', 'claude-code', 'gemini-cli', 'cursor', 'vscode', 'opencode'].entries()) {
      await clients[index].trigger('click')
      expect(linkHref(wrapper, 'home-agent-guide')).toBe('/docs?page=agent-setup&agent=' + id)
    }
  })

  it('routes the one-click import buttons to guides or the signed-in connector pages', async () => {
    const visitor = await mountHome()
    expect(linkHref(visitor, 'home-direct-import-ccswitch')).toBe('/docs?page=agent-setup#site-ccswitch-workflow')
    expect(linkHref(visitor, 'home-direct-import-magpie')).toBe('/docs?page=agent-setup')

    authStore.isAuthenticated = true
    const signedIn = await mountHome()
    expect(linkHref(signedIn, 'home-direct-import-ccswitch')).toBe('/connect/cc-switch')
    expect(linkHref(signedIn, 'home-direct-import-magpie')).toBe('/connect/magpie')
  })

  it('renders the three quick-start steps in order', async () => {
    const wrapper = await mountHome()
    const steps = wrapper.findAll('[data-testid="home-agent-setup"] ol > li')

    expect(steps).toHaveLength(3)
    expect(steps[0].text()).toContain('home.landing.makeKey')
    expect(steps[1].text()).toContain('home.landing.import')
    expect(steps[2].text()).toContain('home.landing.verify')
  })

  it('falls back to the generic one-liner when the subtitle repeats the promise', async () => {
    // useI18n is mocked to echo keys, so the configured subtitle is literally the hero key.
    const wrapper = await mountHome({ site_subtitle: 'home.heroSubtitle' })

    expect(byTestId(wrapper, 'home-hero').text()).toContain('home.landing.tagline')
    expect(byTestId(wrapper, 'home-hero').text()).not.toContain('home.heroSubtitlehome.heroSubtitle')
  })

  it('keeps the built-in docs link when the admin configured no external docs URL', async () => {
    const wrapper = await mountHome()

    expect(linkHref(wrapper, 'home-hero-docs')).toBe(INTERNAL_DOCS_URL)
    expect(linkHref(wrapper, 'home-docs-link')).toBe(INTERNAL_DOCS_URL)
  })

  it('prefers the configured docs URL for both docs links', async () => {
    const wrapper = await mountHome({ doc_url: 'https://docs.example.com' })

    expect(linkHref(wrapper, 'home-hero-docs')).toBe('https://docs.example.com/')
    expect(byTestId(wrapper, 'home-hero-docs').attributes('target')).toBe('_blank')
    expect(linkHref(wrapper, 'home-docs-link')).toBe('https://docs.example.com/')
  })
})

describe('HomeView call to action by auth state', () => {
  it('sends anonymous visitors to login and keeps the login label', async () => {
    const wrapper = await mountHome()

    expect(linkHref(wrapper, 'home-hero-cta')).toBe('/login')
    expect(byTestId(wrapper, 'home-hero-cta').text()).toContain('home.login')
    expect(linkHref(wrapper, 'home-header-cta')).toBe('/login')
    expect(byTestId(wrapper, 'home-header-cta').text()).toContain('home.login')
  })

  it('offers registration when the site enables it', async () => {
    const wrapper = await mountHome({ registration_enabled: true })

    expect(linkHref(wrapper, 'home-hero-cta')).toBe('/register')
    expect(byTestId(wrapper, 'home-hero-cta').text()).toContain('home.getStarted')
    expect(linkHref(wrapper, 'home-key-action')).toBe('/register')
  })

  it('shows the console instead of login for authenticated users', async () => {
    authStore.isAuthenticated = true
    authStore.user = { email: 'user@example.com', balance: 0 }

    const wrapper = await mountHome()

    expect(hrefs(wrapper)).not.toContain('/login')
    expect(linkHref(wrapper, 'home-hero-cta')).toBe('/dashboard')
    expect(byTestId(wrapper, 'home-hero-cta').text()).toContain('home.goToDashboard')
    expect(linkHref(wrapper, 'home-header-cta')).toBe('/dashboard')
    expect(byTestId(wrapper, 'home-header-cta').text()).toContain('home.goToDashboard')
    expect(linkHref(wrapper, 'home-key-action')).toBe('/keys')
  })

  it('links administrators to the admin dashboard', async () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = await mountHome()

    expect(linkHref(wrapper, 'home-hero-cta')).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })
})

describe('HomeView model discovery', () => {
  it('filters by model ID, passes the query to the plaza, and clears the search', async () => {
    plazaApi.getModelPlaza.mockResolvedValue(plazaResponse())
    const wrapper = await mountHome({ model_plaza_enabled: true })
    expect(plazaApi.getModelPlaza).toHaveBeenCalledOnce()
    const input = wrapper.get('input[type=search]')
    await input.setValue(' GPT-A ')
    await wrapper.get('form').trigger('submit')
    expect(hrefs(wrapper)).toContain('/model-plaza?q=gpt-a')
    expect(hrefs(wrapper)).not.toContain('/model-plaza?q=claude-a')
    await input.setValue('missing')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.text()).toContain('home.landing.noSearchResult')
    await wrapper.get('#home-models .filters button').trigger('click')
    expect(hrefs(wrapper)).toContain('/model-plaza?q=claude-a')
  })

  it('shows official unit price and signed-in lowest group multiplier for unit-priced tools', async () => {
    const data = plazaResponse()
    const group = data.groups[0]
    group.user_rate_multiplier = 0.5
    group.models[0].pricing = {
      billing_mode: 'per_request', per_request_price: 0.04, intervals: [],
      input_price: null, output_price: null, cache_write_price: null, cache_read_price: null,
      image_input_price: null, image_output_price: null,
    }
    plazaApi.getModelPlaza.mockResolvedValue(data)
    authStore.isAuthenticated = true
    const wrapper = await mountHome({ model_plaza_enabled: true })
    await wrapper.get('.filters button:last-child').trigger('click')
    const previewText = byTestId(wrapper, 'home-pricing-preview').text()
    expect(previewText).toContain('$0.04 home.landing.perUnitRequest')
    expect(previewText).toContain('0.5x')
  })

  it('shows up to 10 latest models with official prices, lowest group multiplier, and expand-more plaza link', async () => {
    const baseGroup = {
      description: '',
      subscription_type: 'standard',
      peak_rate_enabled: false,
      peak_start: '',
      peak_end: '',
      peak_rate_multiplier: 1,
      is_exclusive: false,
      image_rate_independent: false,
      image_rate_multiplier: 1,
      long_context_pricing_enabled: false,
    }
    const makeModel = (name: string, platform: string, release_date: string, input: number, output: number) => ({
      name,
      platform,
      release_date,
      pricing: {
        billing_mode: 'token',
        input_price: input,
        output_price: output,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: null,
        intervals: [],
      },
      official_pricing: {
        input_price: input,
        output_price: output,
        cache_write_price: null,
        cache_read_price: null,
      },
    })

    plazaApi.getModelPlaza.mockResolvedValue({
      description: '',
      groups: [
        {
          ...baseGroup,
          id: 1,
          name: 'HighRate',
          platform: 'openai',
          rate_multiplier: 0.5,
          models: [
            makeModel('gpt-old-1', 'openai', '2025-01-01', 0.000001, 0.000002),
            makeModel('gpt-old-2', 'openai', '2025-02-01', 0.000001, 0.000002),
            makeModel('gpt-6.3-astra', 'openai', '2026-12-11', 0.000008, 0.00004),
          ],
        },
        {
          ...baseGroup,
          id: 2,
          name: 'LowRate',
          platform: 'openai',
          rate_multiplier: 0.03,
          models: [
            makeModel('gpt-6.3-astra', 'openai', '2026-12-11', 0.000008, 0.00004),
            makeModel('gpt-6.2-astra', 'openai', '2026-11-17', 0.000008, 0.00004),
            makeModel('gpt-6.2-sol', 'openai', '2026-11-16', 0.000002, 0.00001),
            makeModel('gpt-6.1-terra', 'openai', '2026-10-26', 0.000001, 0.000005),
            makeModel('gpt-6.1-sol', 'openai', '2026-09-29', 0.000002, 0.00001),
          ],
        },
        {
          ...baseGroup,
          id: 3,
          name: 'Anthropic',
          platform: 'anthropic',
          rate_multiplier: 0.05,
          models: [
            makeModel('claude-sonnet-5-6', 'anthropic', '2026-12-21', 0.000002, 0.00001),
            makeModel('claude-opus-5-6', 'anthropic', '2026-12-21', 0.000004, 0.00002),
            makeModel('claude-fable-5-2', 'anthropic', '2026-11-09', 0.000008, 0.00004),
          ],
        },
        {
          ...baseGroup,
          id: 4,
          name: 'Gemini',
          platform: 'gemini',
          rate_multiplier: 0.25,
          models: [
            makeModel('gemini-helium', 'gemini', '2026-12-18', 0.0000015, 0.0000075),
            makeModel('gemini-4-neon', 'gemini', '2026-11-18', 0.000003, 0.000015),
          ],
        },
        {
          ...baseGroup,
          id: 5,
          name: 'DeepSeek',
          platform: 'deepseek',
          rate_multiplier: 0.1,
          models: [
            makeModel('deepseek-v4.1-flash-1214', 'deepseek', '2026-12-14', 0.000002, 0.000008),
            makeModel('deepseek-v4.1-flash-1214-abliterated', 'deepseek', '2026-12-17', 0.000002, 0.000008),
          ],
        },
        {
          ...baseGroup,
          id: 6,
          name: 'Grok',
          platform: 'grok',
          rate_multiplier: 0.05,
          models: [
            makeModel('grok-4.7', 'grok', '2026-09-21', 0.000002, 0.000006),
          ],
        },
      ],
    } as ModelPlazaResponse)

    const wrapper = await mountHome({ model_plaza_enabled: true })
    const preview = byTestId(wrapper, 'home-pricing-preview')
    const rows = preview.findAll('.model-row')
    expect(rows).toHaveLength(10)

    const rowNames = rows.map(row => row.get('.model-name').text())
    expect(rowNames[0]).toBe('claude-sonnet-5-6')
    expect(rowNames).toContain('gpt-6.3-astra')
    expect(rowNames).toContain('gemini-helium')
    expect(rowNames).toContain('deepseek-v4.1-flash-1214')
    expect(rowNames).toContain('grok-4.7')
    expect(rowNames).not.toContain('gpt-old-1')
    expect(rowNames).not.toContain('deepseek-v4.1-flash-1214-abliterated')

    const astraRow = rows.find(row => row.get('.model-name').text() === 'gpt-6.3-astra')!
    expect(astraRow.text()).toContain('$8.00')
    expect(astraRow.text()).toContain('$40.00')
    expect(astraRow.get('[data-testid="home-model-rate"]').text()).toBe('0.03x')

    const moreLink = byTestId(wrapper, 'home-models-more')
    expect(moreLink.attributes('href')).toBe('/model-plaza')
    expect(moreLink.text()).toContain('home.landing.expandMoreModels')
  })

  it('displays per-call image pricing, image output fallback, mixed headers, and independent image rates', async () => {
    const baseGroup = {
      description: '',
      subscription_type: 'standard',
      rate_multiplier: 1,
      peak_rate_enabled: false,
      peak_start: '',
      peak_end: '',
      peak_rate_multiplier: 1,
      is_exclusive: false,
      image_rate_independent: false,
      image_rate_multiplier: 1,
      long_context_pricing_enabled: false,
    }
    plazaApi.getModelPlaza.mockResolvedValue({
      description: '',
      groups: [
        {
          ...baseGroup,
          id: 1,
          name: 'Gemini Image',
          platform: 'gemini',
          rate_multiplier: 1,
          image_rate_independent: true,
          image_rate_multiplier: 0.25,
          models: [
            {
              name: 'gemini-3-pro-image-preview',
              platform: 'gemini',
              output_modalities: ['image'],
              pricing: {
                billing_mode: 'token',
                input_price: 2e-6,
                output_price: 1.2e-5,
                image_output_price: 0.00012,
                per_request_price: 0.134,
              },
              official_pricing: {
                input_price: 2e-6,
                output_price: 1.2e-5,
                cache_write_price: null,
                cache_read_price: null,
              },
            },
          ],
        },
        {
          ...baseGroup,
          id: 2,
          name: 'Grok Image',
          platform: 'grok',
          rate_multiplier: 0.15,
          models: [
            {
              name: 'grok-imagine-image-2.0',
              platform: 'grok',
              output_modalities: ['image'],
              pricing: {
                billing_mode: 'image',
                intervals: [
                  { tier_label: '1K', per_request_price: 0.06, sort_order: 0 },
                  { tier_label: '2K', per_request_price: 0.08, sort_order: 1 },
                ],
              },
              official_pricing: null,
            },
          ],
        },
        {
          ...baseGroup,
          id: 3,
          name: 'OpenAI Image',
          platform: 'openai',
          rate_multiplier: 0.03,
          models: [
            {
              name: 'gpt-image-2.6-flare',
              platform: 'openai',
              output_modalities: ['image'],
              pricing: {
                billing_mode: 'token',
                input_price: 5e-6,
                output_price: null,
                image_output_price: 3e-5,
                per_request_price: null,
              },
              official_pricing: {
                input_price: 5e-6,
                output_price: null,
                cache_write_price: null,
                cache_read_price: null,
              },
            },
          ],
        },
      ],
    } as ModelPlazaResponse)

    const wrapper = await mountHome({ model_plaza_enabled: true })
    const preview = byTestId(wrapper, 'home-pricing-preview')
    expect(preview.get('.columns').text()).toContain('home.landing.officialInputOrUnit')
    expect(preview.get('.footnote').text()).toBe('home.landing.mixedPriceNote')

    const rows = preview.findAll('.model-row')
    const geminiRow = rows.find(row => row.get('.model-name').text() === 'gemini-3-pro-image-preview')!
    expect(geminiRow.text()).toContain('$0.134')
    expect(geminiRow.text()).toContain('home.landing.perUnitRequest')
    expect(geminiRow.get('[data-testid="home-model-rate"]').text()).toBe('0.25x')

    const grokRow = rows.find(row => row.get('.model-name').text() === 'grok-imagine-image-2.0')!
    expect(grokRow.text()).toContain('$0.06')
    expect(grokRow.text()).toContain('home.landing.perUnitRequest')
    expect(grokRow.get('[data-testid="home-model-rate"]').text()).toBe('0.15x')

    const gptRow = rows.find(row => row.get('.model-name').text() === 'gpt-image-2.6-flare')!
    expect(gptRow.text()).toContain('$5.00')
    expect(gptRow.text()).toContain('$30.00')
    expect(gptRow.get('[data-testid="home-model-rate"]').text()).toBe('0.03x')
  })

  it('retries the price request after a failure without inventing prices', async () => {
    plazaApi.getModelPlaza.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(plazaResponse())
    const wrapper = await mountHome({ model_plaza_enabled: true })
    expect(wrapper.text()).toContain('home.landing.loadFailed')
    expect(wrapper.find('[data-testid="home-pricing-preview"]').exists()).toBe(false)
    await wrapper.get('#home-models .message button').trigger('click')
    await flushPromises()
    expect(byTestId(wrapper, 'home-pricing-preview').text()).toContain('claude-a')
  })

  it.each([
    { model_plaza_enabled: false },
    { model_plaza_enabled: true, model_plaza_require_auth: true }
  ])('hides catalog search and skips fetching for restricted visitors %o', async settings => {
    const wrapper = await mountHome(settings)
    expect(plazaApi.getModelPlaza).not.toHaveBeenCalled()
    expect(wrapper.find('[role=search]').exists()).toBe(false)
    expect(wrapper.find('#home-models').exists()).toBe(false)
    expect(modelPlazaDestination(wrapper)).toBe(false)
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', async () => {
    const wrapper = await mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe(true)
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', async () => {
    const wrapper = await mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe(false)
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', async () => {
    authStore.isAuthenticated = true

    const wrapper = await mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe(true)
  })

  it('shows the model plaza link in the default home header', async () => {
    const wrapper = await mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe(true)
  })

  it('hides the model plaza link when the feature is disabled', async () => {
    const wrapper = await mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe(false)
  })
})

describe('HomeView code examples', () => {
  it('derives the base URL from the configured API endpoint', async () => {
    appStore.apiBaseUrl = 'https://api.example.com'

    const wrapper = await mountHome()

    expect(byTestId(wrapper, 'home-base-url-example').text()).toBe('https://api.example.com/v1')
    expect(byTestId(wrapper, 'home-request-example').text()).toContain('https://api.example.com/v1/chat/completions')
  })

  it('falls back to the current origin and never repeats /v1', async () => {
    const wrapper = await mountHome()
    expect(byTestId(wrapper, 'home-base-url-example').text()).toBe(`${window.location.origin}/v1`)

    appStore.apiBaseUrl = 'https://api.example.com/v1'
    const configured = await mountHome()
    expect(byTestId(configured, 'home-base-url-example').text()).toBe('https://api.example.com/v1')
  })

  it('writes /v1 once in the curl example however the endpoint was configured', async () => {
    // The admin setting is normally saved with its /v1 suffix; the example used to append another one.
    for (const configured of ['https://api.example.com', 'https://api.example.com/', 'https://api.example.com/v1', 'https://api.example.com/v1/', 'https://api.example.com/v1/v1']) {
      appStore.apiBaseUrl = configured
      const wrapper = await mountHome()
      const curl = byTestId(wrapper, 'home-request-example').text()

      expect(curl, configured).toContain('curl https://api.example.com/v1/chat/completions')
      expect(curl, configured).not.toContain('/v1/v1')
      expect(byTestId(wrapper, 'home-base-url-example').text(), configured).toBe('https://api.example.com/v1')
      wrapper.unmount()
    }
  })

  it('reads the public setting when the store has no endpoint of its own', async () => {
    appStore.apiBaseUrl = ''
    const wrapper = await mountHome({ api_base_url: 'https://gateway.example/v1' })

    expect(byTestId(wrapper, 'home-request-example').text()).toContain('curl https://gateway.example/v1/chat/completions')
    expect(byTestId(wrapper, 'home-request-example').text()).not.toContain('/v1/v1')
  })

  it('normalizes endpointBase via URL, strips credentials/query/hash, and falls back on unsafe schemes or quotes', async () => {
    appStore.apiBaseUrl = 'https://user:secret@api.example.com/v1?foo=bar#frag'
    const stripped = await mountHome()
    expect(byTestId(stripped, 'home-base-url-example').text()).toBe('https://api.example.com/v1')
    expect(byTestId(stripped, 'home-request-example').text()).not.toContain('user:')
    expect(byTestId(stripped, 'home-request-example').text()).not.toContain('foo=bar')
    expect(byTestId(stripped, 'home-request-example').text()).not.toContain('#frag')
    stripped.unmount()

    for (const bad of [
      'javascript:alert(1)',
      'https://evil.test" ; rm -rf /',
      'https://evil.test\\path',
      'https://evil.test/$(id);whoami',
    ]) {
      appStore.apiBaseUrl = bad
      const fallback = await mountHome()
      expect(byTestId(fallback, 'home-base-url-example').text(), bad).toBe(`${window.location.origin}/v1`)
      expect(byTestId(fallback, 'home-request-example').text(), bad).not.toContain('evil.test')
      expect(byTestId(fallback, 'home-request-example').text(), bad).not.toContain('$(id)')
      fallback.unmount()
    }
  })

  it('builds the curl example with real field names and a listed model', async () => {
    plazaApi.getModelPlaza.mockResolvedValue(plazaResponse())

    const wrapper = await mountHome({ model_plaza_enabled: true, model_plaza_require_auth: false })
    const curl = byTestId(wrapper, 'home-request-example').text()

    expect(curl).toContain('/v1/chat/completions')
    expect(curl).toContain('Authorization: Bearer $API_KEY')
    expect(curl).toContain('"model":"claude-a"')
    expect(curl).toContain('"messages":[{"role":"user","content":"Hello!"}]')
  })

  it('keeps the model placeholder when the plaza gives no model list', async () => {
    const wrapper = await mountHome()

    expect(byTestId(wrapper, 'home-request-example').text()).toContain('"model":"YOUR_MODEL_ID"')
  })

  it('copies the base URL and flips the button to the copied state', async () => {
    const wrapper = await mountHome()
    const button = () => byTestId(wrapper, 'home-copy-base-url')

    expect(button().text()).toContain('common.copy')

    await button().trigger('click')
    await flushPromises()

    expect(navigator.clipboard.writeText).toHaveBeenCalledWith(`${window.location.origin}/v1`)
    expect(button().text()).toContain('common.copied')
    expect(appStore.showSuccess).toHaveBeenCalledOnce()
  })

  it('copies the curl example too', async () => {
    const wrapper = await mountHome()

    await byTestId(wrapper, 'home-copy-request').trigger('click')
    await flushPromises()

    const copied = vi.mocked(navigator.clipboard.writeText).mock.calls[0]?.[0] as string
    expect(copied).toContain('curl')
    expect(copied).toContain('/v1/chat/completions')
    expect(byTestId(wrapper, 'home-copy-request').text()).toContain('common.copied')
  })

  it('switches between OpenAI, Anthropic, and Gemini wire formats and languages cleanly', async () => {
    appStore.apiBaseUrl = 'https://api.example.com'
    plazaApi.getModelPlaza.mockResolvedValue(plazaResponse())
    const wrapper = await mountHome({ model_plaza_enabled: true, model_plaza_require_auth: false })

    // Endpoint copy pill copies the full HTTP request URL for the selected protocol
    await byTestId(wrapper, 'home-code-endpoint-copy').trigger('click')
    await flushPromises()
    expect(navigator.clipboard.writeText).toHaveBeenLastCalledWith('https://api.example.com/v1/chat/completions')

    const [protocolSelect, languageSelect] = wrapper.findAllComponents({ name: 'Select' })
    await protocolSelect.setValue('anthropic')
    expect(byTestId(wrapper, 'home-base-url-example').text()).toBe('https://api.example.com')
    expect(byTestId(wrapper, 'home-request-example').text()).toContain('https://api.example.com/v1/messages')
    expect(byTestId(wrapper, 'home-request-example').text()).toContain('"model":"claude-a"')
    await byTestId(wrapper, 'home-code-endpoint-copy').trigger('click')
    await flushPromises()
    expect(navigator.clipboard.writeText).toHaveBeenLastCalledWith('https://api.example.com/v1/messages')

    await languageSelect.setValue('python')
    expect(byTestId(wrapper, 'home-request-example').text()).toContain('anthropic.Anthropic(base_url="https://api.example.com"')

    // Fixture has no Gemini group, so Gemini native example must keep YOUR_MODEL_ID instead of claude-a
    await protocolSelect.setValue('gemini')
    expect(byTestId(wrapper, 'home-request-example').text()).toContain('genai.Client(')
    expect(byTestId(wrapper, 'home-request-example').text()).toContain('model="YOUR_MODEL_ID"')
    await byTestId(wrapper, 'home-code-endpoint-copy').trigger('click')
    await flushPromises()
    expect(navigator.clipboard.writeText).toHaveBeenLastCalledWith(
      'https://api.example.com/v1beta/models/YOUR_MODEL_ID:generateContent',
    )

    await languageSelect.setValue('javascript')
    expect(byTestId(wrapper, 'home-request-example').text()).toContain('import { GoogleGenAI } from "@google/genai"')
    await byTestId(wrapper, 'home-copy-request').trigger('click')
    await flushPromises()
    expect(navigator.clipboard.writeText).toHaveBeenLastCalledWith(byTestId(wrapper, 'home-request-example').text())
  })

  it('renders live pricing preview strictly from returned plaza pricing data', async () => {
    const base = plazaResponse()
    base.groups[0].models[0].official_pricing = {
      input_price: 0.000003,
      output_price: 0.000015,
      cache_write_price: null,
      cache_read_price: 0.0000003,
    }
    plazaApi.getModelPlaza.mockResolvedValue(base)

    const wrapper = await mountHome({ model_plaza_enabled: true, model_plaza_require_auth: false })
    const preview = byTestId(wrapper, 'home-pricing-preview')
    expect(preview.text()).toContain('claude-a')
    expect(preview.text()).toContain('$3.00')
    expect(preview.text()).toContain('$15.00')
  })
})

describe('HomeView footer', () => {
  it('exposes legal policy links in compact and default footers', async () => {
    appStore.subsiteId = 0
    appStore.subsiteFooterText = ''
    appStore.subsiteContactUrl = ''
    const compact = await mountHome({ compact_home_enabled: true })
    expect(hrefs(compact)).toContain('/legal/privacy')
    expect(compact.text()).toContain('home.footer.riskStrip')

    const home = await mountHome()
    expect(hrefs(home)).toContain('/legal/disclaimer')
    for (const wrapper of [compact, home]) {
      expect(hrefs(wrapper).some((href) => href.includes('github.com'))).toBe(false)
    }
  })

  it('renders tenant footer and support links with white-label branding', async () => {
    try {
      appStore.subsiteId = 101
      appStore.subsiteFooterText = 'Powered by Partner AI'
      appStore.subsiteContactUrl = 'https://support.partner.test/help'

      const home = await mountHome()
      expect(hrefs(home).some((h) => h.includes('github.com'))).toBe(false)
      expect(home.text()).not.toContain('MENGHUAN CLOUD LLC')
      expect(byTestId(home, 'home-subsite-footer').text()).toBe('Powered by Partner AI')
      expect(byTestId(home, 'home-subsite-contact').attributes('href')).toBe('https://support.partner.test/help')

      const compact = await mountHome({ compact_home_enabled: true })
      expect(byTestId(compact, 'home-subsite-footer').text()).toBe('Powered by Partner AI')
      expect(byTestId(compact, 'home-subsite-contact').attributes('href')).toBe('https://support.partner.test/help')

      // Plain-text contact renders as safe text without an anchor href.
      appStore.subsiteContactUrl = 'QQ群: 123456789'
      const plainHome = await mountHome()
      expect(plainHome.find('[data-testid="home-subsite-contact"]').exists()).toBe(false)
      expect(byTestId(plainHome, 'home-subsite-contact-text').text()).toContain('QQ群: 123456789')

      const plainCompact = await mountHome({ compact_home_enabled: true })
      expect(plainCompact.find('[data-testid="home-subsite-contact"]').exists()).toBe(false)
      expect(byTestId(plainCompact, 'home-subsite-contact-text').text()).toContain('QQ群: 123456789')
    } finally {
      appStore.subsiteId = 0
      appStore.subsiteFooterText = ''
      appStore.subsiteContactUrl = ''
    }
  })

  it('forces internal docs link, subsite endpoint, and non-Sub2API brand fallback on subsites', async () => {
    const prevSiteName = appStore.siteName
    const prevDocUrl = appStore.docUrl
    const prevApiBaseUrl = appStore.apiBaseUrl
    try {
      appStore.subsiteId = 101
      ;(appStore as Record<string, unknown>).subsiteDomain = 'partner.example.test'
      appStore.siteName = 'Sub2API'
      appStore.docUrl = 'https://docs.main-platform.test'
      appStore.apiBaseUrl = 'https://api.main-platform.test/v1'

      const home = await mountHome({ site_name: '' })
      expect(home.text()).toContain('partner.example.test')
      expect(home.text()).not.toContain('Sub2API')
      expect(hrefs(home).some((h) => h.includes('docs.main-platform.test'))).toBe(false)
      expect(hrefs(home)).toContain(INTERNAL_DOCS_URL)
      expect(byTestId(home, 'home-base-url-example').text()).toBe('https://partner.example.test/v1')
      expect(byTestId(home, 'home-request-example').text()).not.toContain('main-platform.test')
    } finally {
      appStore.subsiteId = 0
      delete (appStore as Record<string, unknown>).subsiteDomain
      appStore.siteName = prevSiteName
      appStore.docUrl = prevDocUrl
      appStore.apiBaseUrl = prevApiBaseUrl
    }
  })
})

describe('HomeView i18n keys', () => {
  function resolveKey(locale: unknown, key: string): unknown {
    return key.split('.').reduce<unknown>((node, part) => {
      if (node && typeof node === 'object') return (node as Record<string, unknown>)[part]
      return undefined
    }, locale)
  }

  it('references only home.* keys that exist in both locales', () => {
    const keys = [...homeViewSource.matchAll(/\bt\(\s*'([^']+)'/g)]
      .map((match) => match[1])
      .filter((key) => key.startsWith('home.'))
    expect(new Set(keys).size).toBeGreaterThan(5)

    for (const key of new Set(keys)) {
      expect(typeof resolveKey(zh, key), `zh is missing ${key}`).toBe('string')
      expect(typeof resolveKey(en, key), `en is missing ${key}`).toBe('string')
    }
  })
})

describe('HomeView craft invariants', () => {
  it('hides CC Switch quick-import pills and guide link when hide_ccs_import_button is true', async () => {
    authStore.isAuthenticated = true
    const wrapper = await mountHome({ hide_ccs_import_button: true })

    expect(wrapper.find('[data-testid="home-direct-import-ccswitch"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('home.landing.manual')
    expect(wrapper.find('[data-testid="home-direct-import-magpie"]').exists()).toBe(true)
    expect(linkHref(wrapper, 'home-direct-import-magpie')).toBe('/connect/magpie')
  })

  it('uses dvh/svh viewports, semantic tokens in compact mode, and reduced motion for home animations', () => {
    expect(homeViewSource).toContain('min-h-dvh')
    expect(homeViewSource).toContain('h-dvh')
    expect(homeViewSource).toContain('min-h-svh')
    expect(homeViewSource).not.toContain('min-h-screen')
    expect(homeViewSource).not.toContain('h-screen')
    expect(homeViewSource).not.toContain('tokens-anywhere')
    expect(homeViewSource).not.toMatch(/\b(?:text|bg|border)-(?:gray|dark|slate)-/)
    expect(homeViewSource).toMatch(/@media \(prefers-reduced-motion: reduce\) \{[\s\S]*?\.client \{ transition: none; \}/)

    const styleMatch = homeViewSource.match(/<style scoped>([\s\S]*)<\/style>/)
    expect(styleMatch?.[1]).toBeTruthy()
    expect(styleMatch![1]).not.toMatch(/transition\s*:[^;]*box-shadow/)
  })
})
