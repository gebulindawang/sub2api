import { beforeEach, describe, expect, it } from 'vitest'
import { applyRouteSeoMeta, expandSeoDescription, syncRouteSeo } from '../seo'

describe('router/seo', () => {
  beforeEach(() => {
    document.head.innerHTML = ''
    document.head.removeAttribute('data-site-noindex')
    document.title = ''
  })

  it('expands short endpoint descriptions to substantive >=55-char summaries', () => {
    const expanded = expandSeoDescription('POST /v1/messages', 'Anthropic Messages', 'Acme Gateway')
    expect(expanded.length).toBeGreaterThanOrEqual(55)
    expect(expanded).toContain('POST /v1/messages')
    expect(expanded).toContain('Anthropic Messages')
    expect(expanded).toContain('Acme Gateway')
  })

  it('keeps already-long descriptions intact', () => {
    const longDesc = '提供多模型统一 AI API 网关服务，原生兼容 OpenAI Chat/Responses、Anthropic Messages 与 Gemini 协议，配备完整开发文档与透明计费。'
    expect(expandSeoDescription(longDesc, 'Home', 'Acme Gateway')).toBe(longDesc)
  })

  it('writes canonical, robots, OG, and Twitter tags for public indexable routes', () => {
    syncRouteSeo({ path: '/home', meta: { requiresAuth: false } }, 'Acme Gateway', '', 'Acme Gateway')

    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('index, follow')
    expect(document.head.querySelector('link[rel="canonical"]')?.getAttribute('href')).toBe(`${window.location.origin}/`)
    expect(document.head.querySelector('meta[property="og:title"]')?.getAttribute('content')).toBe('Acme Gateway')
    const desc = document.head.querySelector('meta[name="description"]')?.getAttribute('content') ?? ''
    expect(desc.length).toBeGreaterThanOrEqual(55)
  })

  it('sets noindex and clears canonical/OG tags on auth and private routes', () => {
    applyRouteSeoMeta({
      title: 'Public Page',
      description: 'A long enough public page description covering API gateway documentation and multi-model capabilities.',
      canonicalPath: '/model-plaza',
      indexable: true,
      siteName: 'Acme Gateway',
    })
    expect(document.head.querySelector('link[rel="canonical"]')).not.toBeNull()

    syncRouteSeo({ path: '/login', meta: { requiresAuth: false } }, 'Acme Gateway', '', 'Login - Acme Gateway')
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex, nofollow')
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull()
    expect(document.head.querySelector('meta[property="og:title"]')).toBeNull()
  })

  it('preserves an explicit site indexing restriction when the public view mounts', () => {
    document.head.setAttribute('data-site-noindex', '')
    applyRouteSeoMeta({ indexable: true, canonicalPath: '/docs?page=codex', title: 'Codex' })
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex, nofollow')
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull()
  })

  it('preserves per-family canonical, title, description, and image tags on /model-plaza?family=*', () => {
    syncRouteSeo(
      { path: '/model-plaza', query: { family: 'claude' }, meta: { requiresAuth: false } },
      'Acme Gateway',
      '',
      '模型广场 - Acme Gateway',
      { isSubsite: false, locale: 'zh', siteLogo: 'data:image/png;base64,iVBORw0KGgo=' },
    )

    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('index, follow')
    expect(document.head.querySelector('link[rel="canonical"]')?.getAttribute('href')).toBe(
      `${window.location.origin}/model-plaza?family=claude`,
    )
    expect(document.head.querySelector('meta[property="og:title"]')?.getAttribute('content')).toBe(
      'Claude 模型目录与价格 - Acme Gateway',
    )
    expect(document.head.querySelector('meta[name="description"]')?.getAttribute('content')).toContain('Claude')
    expect(document.head.querySelector('meta[property="og:image"]')?.getAttribute('content')).toBe(
      `${window.location.origin}/site-logo`,
    )
    expect(document.head.querySelector('meta[name="twitter:image"]')?.getAttribute('content')).toBe(
      `${window.location.origin}/site-logo`,
    )
  })

  it('marks unknown family, embedded plaza, and auth-required plaza as noindex', () => {
    syncRouteSeo(
      { path: '/model-plaza', query: { family: 'unknown-family' }, meta: { requiresAuth: false } },
      'Acme Gateway',
      '',
      '模型广场 - Acme Gateway',
    )
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex, nofollow')
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull()

    syncRouteSeo(
      { path: '/model-plaza', query: { embedded: '1' }, meta: { requiresAuth: false } },
      'Acme Gateway',
      '',
      '模型广场 - Acme Gateway',
    )
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex, nofollow')

    syncRouteSeo(
      { path: '/model-plaza', query: {}, meta: { requiresAuth: false } },
      'Acme Gateway',
      '',
      '模型广场 - Acme Gateway',
      { plazaRequiresAuth: true },
    )
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex, nofollow')
  })

  it('aligns main-site Chinese homepage description with publicHomepage copy', () => {
    syncRouteSeo(
      { path: '/', meta: { requiresAuth: false } },
      '梦幻云',
      '',
      '梦幻云｜AI API 聚合平台与模型目录',
      { isSubsite: false, locale: 'zh' },
    )
    const desc = document.head.querySelector('meta[name="description"]')?.getAttribute('content') ?? ''
    expect(desc).toContain('在梦幻云查看 GPT、Claude、Gemini')
  })
})
