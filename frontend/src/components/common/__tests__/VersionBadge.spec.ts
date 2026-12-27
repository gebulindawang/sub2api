import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import VersionBadge from '../VersionBadge.vue'
import type { ReleaseInfo } from '@/api/admin/system'

const { auth, app, performUpdate, restartService, openChangelog } = vi.hoisted(() => ({
  auth: { isAdmin: false, isAdminObserver: false, isDelegatedAdmin: false },
  app: {
    subsiteId: 0,
    isSubsite: false,
    versionLoading: false,
    currentVersion: '2.0.0',
    latestVersion: '',
    hasUpdate: false,
    updateStrategy: 'disabled',
    buildType: 'release',
    releaseInfo: null as ReleaseInfo | null,
    fetchVersion: vi.fn(),
    clearVersionCache: vi.fn(),
    setMobileOpen: vi.fn(),
  },
  performUpdate: vi.fn(),
  restartService: vi.fn(),
  openChangelog: vi.fn(),
}))

vi.mock('@/stores', () => ({ useAuthStore: () => auth, useAppStore: () => app }))
vi.mock('@/composables/useReleaseChangelog', () => ({
  useReleaseChangelog: () => ({ openChangelog }),
}))
vi.mock('@/api/admin/system', () => ({
  performUpdate,
  restartService,
  getRollbackVersions: vi.fn(),
  rollback: vi.fn(),
}))
vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copied: false, copyToClipboard: vi.fn() }),
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  auth.isAdmin = false
  auth.isAdminObserver = false
  auth.isDelegatedAdmin = false
  app.subsiteId = 0
  app.isSubsite = false
  app.buildType = 'release'
  app.hasUpdate = false
  app.latestVersion = ''
  app.releaseInfo = null
})

describe('version controls follow the owner permission', () => {
  it('shows clickable changelog trigger without admin version APIs to a delegated administrator', async () => {
    auth.isAdmin = true
    auth.isAdminObserver = false
    auth.isDelegatedAdmin = true
    const wrapper = mount(VersionBadge, { props: { version: '2.1.0' } })
    await flushPromises()

    expect(wrapper.text()).toBe('v2.1.0')
    const trigger = wrapper.get('[data-testid="version-badge-changelog-trigger"]')
    await trigger.trigger('click')
    expect(openChangelog).toHaveBeenCalledTimes(1)
    expect(app.setMobileOpen).toHaveBeenCalledWith(false)
    expect(app.fetchVersion).not.toHaveBeenCalled()

    // Non-numeric preview/build labels must not receive a stray leading "v".
    const labelWrapper = mount(VersionBadge, { props: { version: '本地预览 · 演示数据' } })
    await flushPromises()
    expect(labelWrapper.text()).toBe('本地预览 · 演示数据')

    // A stale callback from an earlier owner session cannot start a mutation.
    await (wrapper.vm as unknown as { handleUpdate: () => Promise<void> }).handleUpdate()
    await (wrapper.vm as unknown as { handleRestart: () => Promise<void> }).handleRestart()
    expect(performUpdate).not.toHaveBeenCalled()
    expect(restartService).not.toHaveBeenCalled()
  })

  it.each([
    { label: 'regular user', isAdmin: false, isAdminObserver: false },
    { label: 'observer administrator', isAdmin: true, isAdminObserver: true },
  ])('renders plain version text without changelog trigger or admin APIs for a $label', async ({ isAdmin, isAdminObserver }) => {
    auth.isAdmin = isAdmin
    auth.isAdminObserver = isAdminObserver
    const wrapper = mount(VersionBadge, { props: { version: '2.1.0' } })
    await flushPromises()

    expect(wrapper.text()).toBe('v2.1.0')
    expect(wrapper.find('[data-testid="version-badge-changelog-trigger"]').exists()).toBe(false)
    expect(wrapper.find('button').exists()).toBe(false)
    expect(app.fetchVersion).not.toHaveBeenCalled()

    const labelWrapper = mount(VersionBadge, { props: { version: '本地预览 · 演示数据' } })
    await flushPromises()
    expect(labelWrapper.text()).toBe('本地预览 · 演示数据')

    await (wrapper.vm as unknown as { handleUpdate: () => Promise<void> }).handleUpdate()
    await (wrapper.vm as unknown as { handleRestart: () => Promise<void> }).handleRestart()
    expect(performUpdate).not.toHaveBeenCalled()
    expect(restartService).not.toHaveBeenCalled()
    expect(openChangelog).not.toHaveBeenCalled()
  })

  it('keeps the version check, refresh, and in-app changelog controls for the owner', async () => {
    auth.isAdmin = true
    const wrapper = mount(VersionBadge, { props: { version: '2.1.0' } })
    await flushPromises()
    expect(app.fetchVersion).toHaveBeenCalledWith(false)

    await wrapper.get('button').trigger('click')
    await flushPromises()
    // The details open in a popover teleported to <body>.
    document.body.querySelector<HTMLButtonElement>('[title="version.refresh"]')!.click()
    expect(app.fetchVersion).toHaveBeenCalledWith(true)

    const changelogBtn = document.body.querySelector<HTMLButtonElement>('[data-testid="version-badge-open-changelog"]')
    expect(changelogBtn).not.toBeNull()
    changelogBtn!.click()
    expect(openChangelog).toHaveBeenCalledTimes(1)
    wrapper.unmount()
    document.body.innerHTML = ''
  })

  it('shows in-app changelog button in Priority 3 source-build update popover', async () => {
    auth.isAdmin = true
    app.hasUpdate = true
    app.buildType = 'source'
    app.latestVersion = '2.5.11'
    try {
      const wrapper = mount(VersionBadge, { props: { version: '2.5.10' } })
      await flushPromises()

      await wrapper.get('button').trigger('click')
      await flushPromises()

      const changelogBtn = document.body.querySelector<HTMLButtonElement>('[data-testid="version-badge-open-changelog"]')
      expect(changelogBtn).not.toBeNull()
      changelogBtn!.click()
      expect(openChangelog).toHaveBeenCalledTimes(1)
      wrapper.unmount()
      document.body.innerHTML = ''
    } finally {
      app.hasUpdate = false
      app.buildType = 'release'
      app.latestVersion = ''
    }
  })

  it.each([
    { buildType: 'source', hasUpdate: true, expectedControl: 'version.sourceModeHint' },
    { buildType: 'release', hasUpdate: true, expectedControl: 'version.updateDisabledHint' },
    { buildType: 'release', hasUpdate: false, expectedControl: 'version.rollback' },
  ])('omits the project release link for $buildType builds (hasUpdate=$hasUpdate)', async ({ buildType, hasUpdate, expectedControl }) => {
    auth.isAdmin = true
    app.buildType = buildType
    app.hasUpdate = hasUpdate
    app.latestVersion = '2.1.0'
    app.releaseInfo = {
      name: '2.1.0',
      body: 'Release notes',
      published_at: '2026-12-04',
      html_url: 'https://github.com/kiss-kedaya/sub2api/releases/tag/v2.1.0',
    }

    const wrapper = mount(VersionBadge)
    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(document.body.textContent).toContain(expectedControl)
    expect(document.body.querySelector('a[href*="github.com"]')).toBeNull()
    wrapper.unmount()
  })

  it.each([
    { label: 'regular user', admin: false },
    { label: 'owner administrator', admin: true },
  ])('hides the version badge and skips version checks on subsites for a $label', async ({ admin }) => {
    auth.isAdmin = admin
    app.subsiteId = 101
    app.isSubsite = true
    const wrapper = mount(VersionBadge, { props: { version: '2.4.7' } })
    await flushPromises()

    expect(wrapper.html()).toBe('<!--v-if-->')
    expect(wrapper.text()).toBe('')
    expect(wrapper.find('button').exists()).toBe(false)
    expect(app.fetchVersion).not.toHaveBeenCalled()

    await (wrapper.vm as unknown as { handleUpdate: () => Promise<void> }).handleUpdate()
    await (wrapper.vm as unknown as { handleRestart: () => Promise<void> }).handleRestart()
    expect(performUpdate).not.toHaveBeenCalled()
    expect(restartService).not.toHaveBeenCalled()
  })

  it('surfaces HTTP 4xx/500 restart failures via restartError without counting down or reloading', async () => {
    vi.useFakeTimers()
    const reloadSpy = vi.fn()
    const originalLocation = window.location
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...originalLocation, reload: reloadSpy },
    })
    auth.isAdmin = true
    restartService.mockRejectedValueOnce({ status: 403, message: 'Forbidden restart' })
    try {
      const wrapper = mount(VersionBadge, { props: { version: '2.1.0' } })
      await flushPromises()

      const vm = wrapper.vm as unknown as {
        updateSuccess: boolean
        needRestart: boolean
        restarting: boolean
        restartError: string
        handleRestart: () => Promise<void>
      }
      vm.updateSuccess = true
      vm.needRestart = true
      await vm.handleRestart()
      await flushPromises()

      expect(vm.restarting).toBe(false)
      expect(vm.restartError).toBe('Forbidden restart')
      await wrapper.get('button').trigger('click')
      await flushPromises()
      expect(document.body.querySelector('[data-testid="version-badge-restart-error"]')?.textContent).toContain('Forbidden restart')

      await vi.advanceTimersByTimeAsync(20000)
      expect(reloadSpy).not.toHaveBeenCalled()
      wrapper.unmount()
      document.body.innerHTML = ''
    } finally {
      Object.defineProperty(window, 'location', { configurable: true, value: originalLocation })
      vi.useRealTimers()
    }
  })

  it('clears countdown and health-retry timers on unmount after an expected restart disconnect', async () => {
    vi.useFakeTimers()
    const reloadSpy = vi.fn()
    const fetchSpy = vi.fn().mockRejectedValue(new Error('offline'))
    const originalLocation = window.location
    const originalFetch = globalThis.fetch
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...originalLocation, reload: reloadSpy },
    })
    globalThis.fetch = fetchSpy as unknown as typeof fetch
    auth.isAdmin = true
    restartService.mockRejectedValueOnce({ status: 502 })
    try {
      const wrapper = mount(VersionBadge, { props: { version: '2.1.0' } })
      await flushPromises()

      const vm = wrapper.vm as unknown as { handleRestart: () => Promise<void> }
      await vm.handleRestart()
      await vi.advanceTimersByTimeAsync(9000)
      expect(fetchSpy).toHaveBeenCalled()

      wrapper.unmount()
      await vi.advanceTimersByTimeAsync(20000)
      expect(reloadSpy).not.toHaveBeenCalled()
    } finally {
      globalThis.fetch = originalFetch
      Object.defineProperty(window, 'location', { configurable: true, value: originalLocation })
      vi.useRealTimers()
    }
  })
})
