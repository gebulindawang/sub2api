import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { getActivePinia } from 'pinia'
import { i18n } from '@/i18n'
import { findModelFamily, plazaFamilySeo, plazaSeo, publicHomepage } from '@/data/publicSeo'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { CustomMenuItem } from '@/types'
import { resolveRouteDocumentTitle } from './title'
import { syncRouteSeo } from './seo'

/**
 * Read admin-only custom menu items from Pinia's state map without statically
 * importing `useAdminSettingsStore` (and its admin API dependency) into boot.
 */
export function readLoadedAdminCustomMenuItems(): CustomMenuItem[] {
  const pinia = getActivePinia()
  const adminSettings = pinia?.state.value?.adminSettings as
    | { customMenuItems?: CustomMenuItem[] }
    | undefined
  return Array.isArray(adminSettings?.customMenuItems) ? adminSettings.customMenuItems : []
}

/**
 * The one place that writes `document.title` for a route: translated title key, custom-menu page labels and the site name.
 * The navigation guard, the locale switch, the App shell and the boot sequence all call this, so they cannot drift apart.
 * Safe to call again whenever its inputs change (messages arrived, settings arrived, locale switched).
 */
function readCurrentLocale(): string {
  const raw = (i18n?.global as { locale?: { value?: unknown } | unknown } | undefined)?.locale
  if (typeof raw === 'string') return raw
  if (raw && typeof raw === 'object' && 'value' in raw && typeof raw.value === 'string') {
    return raw.value
  }
  return 'zh'
}

function resolvePublicSeoTitle(
  route: Partial<Pick<RouteLocationNormalizedLoaded, 'path' | 'query'>>,
  siteName: string,
  options: { isSubsite: boolean; locale: string; hasCustomHome: boolean; backendMode: boolean; plazaRequiresAuth: boolean },
): string | null {
  if (options.isSubsite || !options.locale.startsWith('zh')) return null
  const brand = siteName.trim() || 'AI API Gateway'
  const rawPath = typeof route.path === 'string' && route.path.trim() ? route.path.trim() : ''
  const path = rawPath.length > 1 ? rawPath.replace(/\/+$/, '') : rawPath
  if ((path === '/' || path === '/home') && !options.hasCustomHome && !options.backendMode) {
    return publicHomepage(brand).title
  }
  if (path === '/model-plaza' && route.query?.embedded !== '1' && !options.plazaRequiresAuth) {
    const rawFamily = typeof route.query?.family === 'string' ? route.query.family.trim() : ''
    if (rawFamily) {
      const matched = findModelFamily(rawFamily)
      return matched ? plazaFamilySeo(matched.name, brand).title : null
    }
    return `${plazaSeo.title} - ${brand}`
  }
  return null
}

export function applyDocumentTitle(
  route: Pick<RouteLocationNormalizedLoaded, 'name' | 'params' | 'meta'> &
    Partial<Pick<RouteLocationNormalizedLoaded, 'path' | 'query'>>,
): void {
  if (typeof document === 'undefined') return
  const appStore = useAppStore()
  const authStore = useAuthStore()
  const isTenantIsolated = Boolean(appStore.isSubsite || authStore.isSubsiteUser)
  const publicCustomMenuItems = isTenantIsolated
    ? []
    : (appStore.effectiveCustomMenuItems ?? appStore.cachedPublicSettings?.custom_menu_items ?? [])
  const customMenuItems = [
    ...publicCustomMenuItems,
    ...(authStore.isAdmin && !isTenantIsolated ? readLoadedAdminCustomMenuItems() : []),
  ]
  const siteName =
    appStore.effectiveSiteName ||
    (!appStore.isSubsite && authStore.isSubsiteUser ? authStore.user?.tenant_profile?.site_name || '' : '') ||
    appStore.siteName
  const siteSubtitle =
    appStore.effectiveSiteSubtitle !== undefined
      ? appStore.effectiveSiteSubtitle
      : !appStore.isSubsite && authStore.isSubsiteUser
        ? (authStore.user?.tenant_profile?.site_subtitle ?? '')
        : appStore.cachedPublicSettings?.site_subtitle
  const siteLogo =
    appStore.effectiveSiteLogo ||
    (!appStore.isSubsite && authStore.isSubsiteUser ? authStore.user?.tenant_profile?.site_logo || '' : '') ||
    appStore.cachedPublicSettings?.site_logo ||
    appStore.siteLogo
  const locale = readCurrentLocale()
  const hasCustomHome = Boolean(appStore.cachedPublicSettings?.home_content?.trim())
  const backendMode = appStore.cachedPublicSettings?.backend_mode_enabled === true
  const plazaRequiresAuth = appStore.cachedPublicSettings?.model_plaza_require_auth === true
  const resolvedTitle =
    resolvePublicSeoTitle(route, siteName, {
      isSubsite: isTenantIsolated,
      locale,
      hasCustomHome,
      backendMode,
      plazaRequiresAuth,
    }) ?? resolveRouteDocumentTitle(route, siteName, customMenuItems)
  document.title = resolvedTitle
  syncRouteSeo(route, siteName, siteSubtitle, resolvedTitle, {
    isSubsite: isTenantIsolated,
    siteLogo,
    locale,
    plazaRequiresAuth,
  })
}
