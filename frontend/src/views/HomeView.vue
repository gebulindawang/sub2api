<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-dvh">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl && safeHomeUrl"
      :src="safeHomeUrl"
      sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-popups-to-escape-sandbox allow-downloads allow-modals"
      referrerpolicy="no-referrer"
      class="h-dvh w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="safeHomeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-svh flex-col bg-(--app-page-bg) text-default"
  >
    <header class="border-b border-default px-4 py-4 sm:px-6">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold text-highlighted">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <router-link
            v-if="docUrl && !docsLink.external"
            :to="docsLink.to"
            class="flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-full text-muted transition-colors hover:bg-elevated hover:text-highlighted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:min-h-10 sm:min-w-10"
            :title="t('home.viewDocs')"
            :aria-label="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </router-link>
          <a
            v-else-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-full text-muted transition-colors hover:bg-elevated hover:text-highlighted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:min-h-10 sm:min-w-10"
            :title="t('home.viewDocs')"
            :aria-label="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            to="/docs?page=agent-setup"
            data-testid="compact-home-agent-setup"
            class="flex min-h-11 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-muted transition-colors hover:bg-elevated hover:text-highlighted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:min-h-10"
            :title="t('home.agentSetup.navLabel')"
          >
            <Icon name="terminal" size="md" />
            <span class="hidden sm:inline">{{ t('home.agentSetup.navLabel') }}</span>
          </router-link>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex min-h-11 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-muted transition-colors hover:bg-elevated hover:text-highlighted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:min-h-10"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            type="button"
            class="flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-lg text-muted transition-colors hover:bg-elevated hover:text-highlighted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:min-h-10 sm:min-w-10"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-11 shrink-0 items-center justify-center rounded-lg bg-inverted px-4 py-2 text-sm font-medium text-inverted transition-opacity hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:min-h-10"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="wrap-anywhere text-4xl font-semibold tracking-[-0.03em] text-highlighted md:text-5xl">{{ siteName }}</h1>
        <p class="mt-5 whitespace-pre-wrap wrap-anywhere text-[17px] leading-relaxed text-muted">{{ siteSubtitle }}</p>
        <div class="mt-9 flex flex-wrap items-center justify-center gap-3.5">
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-12 items-center justify-center rounded-full bg-primary px-7 py-3 text-[15px] font-medium text-inverted transition-[opacity,transform] hover:opacity-90 active:scale-[0.97] motion-reduce:active:scale-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
          </router-link>
          <router-link
            to="/docs?page=agent-setup"
            data-testid="compact-home-agent-setup-cta"
            class="inline-flex min-h-12 items-center justify-center gap-2 rounded-full border border-default bg-default px-6 py-3 text-[15px] font-medium text-default transition-[background-color,transform] hover:bg-elevated active:scale-[0.97] motion-reduce:active:scale-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <Icon name="terminal" size="sm" />
            <span>{{ t('home.agentSetup.navLabel') }}</span>
          </router-link>
        </div>
      </div>
    </main>

    <footer class="min-w-0 border-t border-default px-4 py-5 text-center text-sm text-muted wrap-anywhere sm:px-6">
      <p class="mx-auto max-w-3xl text-xs leading-6">{{ t('home.footer.riskStrip') }}</p>
      <p v-if="subsiteFooterText" data-testid="home-subsite-footer" class="mx-auto mt-2 max-w-3xl text-xs leading-6 wrap-anywhere">
        {{ subsiteFooterText }}
      </p>
      <p v-if="subsiteContactUrl" class="mt-2 text-xs">
        <a
          :href="subsiteContactUrl"
          target="_blank"
          rel="noopener noreferrer"
          data-testid="home-subsite-contact"
          class="font-medium text-primary transition-colors hover:text-primary/80"
        >
          {{ t('common.contactSupport') }}
        </a>
      </p>
      <p v-else-if="subsiteContactText" data-testid="home-subsite-contact-text" class="mt-2 text-xs wrap-anywhere">
        {{ t('common.contactSupport') }}: <span class="font-medium text-default select-all">{{ subsiteContactText }}</span>
      </p>
      <p class="mt-3">&copy; {{ currentYear }} {{ siteName }}</p>
      <div class="mt-3">
        <LegalFooterLinks />
      </div>
    </footer>
  </div>

  <!-- Default Home Page -->
  <div
    v-else
    data-testid="default-home"
    class="home-page"
    :class="landingIsDark ? 'dark' : 'home-page--light'"
  >
    <header class="masthead" @keydown.esc="menuOpen = false">
      <nav class="wrap nav-inner" :aria-label="t('home.chapters.navigation')">
        <a href="#home-intro" class="brand" @click.prevent="jump('home-intro')">
          <img v-if="siteLogo || isSubsite" :src="siteLogo || '/logo.svg'" alt="" />
          <span v-else class="folded-logo" aria-hidden="true"></span>
          <span>{{ siteName }}</span>
        </a>
        <div id="home-navigation" class="nav-links" :class="{ 'is-open': menuOpen }" @click="menuOpen = false">
          <a v-if="showModelPlazaEntry" href="#home-models" @click.prevent="jump('home-models')">{{ t('home.landing.models') }}</a>
          <a href="#home-tools" @click.prevent="jump('home-tools')">{{ t('home.landing.tools') }}</a>
          <UButton
            data-testid="home-hero-docs"
            :to="docsLink.to"
            :target="docsLink.external ? '_blank' : undefined"
            :rel="docsLink.external ? 'noopener noreferrer' : undefined"
            variant="link"
            class="plain-link"
          >{{ t('home.landing.docs') }}</UButton>
        </div>
        <div class="nav-actions">
          <LocaleSwitcher />
          <button
            class="theme-toggle"
            :aria-label="landingIsDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleLandingTheme"
          ><Icon :name="landingIsDark ? 'sun' : 'moon'" size="md" /></button>
          <RouterLink
            data-testid="home-header-cta"
            :to="headerCta.to"
            :class="registrationEnabled && !isAuthenticated ? 'nav-login' : 'action'"
          >{{ headerCta.label }}</RouterLink>
          <RouterLink v-if="registrationEnabled && !isAuthenticated" to="/register" class="action">{{ t('home.landing.register') }}</RouterLink>
          <button class="menu-toggle" :aria-label="t('home.chapters.navigation')" :aria-expanded="menuOpen" aria-controls="home-navigation" @click="menuOpen = !menuOpen">
            <Icon :name="menuOpen ? 'x' : 'menu'" size="md" />
          </button>
        </div>
      </nav>
    </header>

    <main ref="chapterList" @click="menuOpen = false">
      <section id="home-intro" class="intro" data-testid="home-hero" data-home-chapter tabindex="-1" aria-labelledby="home-intro-title">
        <HomeGatewayArt v-if="isSubsite" />
        <div class="wrap intro-layout" :class="{ 'intro-subsite': isSubsite }">
          <div class="intro-copy">
            <h1 id="home-intro-title">
              {{ t('home.landing.headline') }}<br />
              {{ t('home.landing.verb') }}<span>{{ t('home.landing.subject') }}</span>
            </h1>
            <p>{{ heroDescription }}</p>
            <form v-if="showModelPlazaEntry" class="model-search" role="search" @submit.prevent="findModels">
              <Icon name="search" size="md" aria-hidden="true" />
              <input v-model="modelSearch" type="search" :placeholder="t('home.landing.search')" :aria-label="t('home.landing.search')" />
              <button type="submit" class="action">{{ t('home.landing.price') }} <Icon name="arrowRight" size="sm" /></button>
            </form>
            <RouterLink v-else :to="primaryCta.to" class="action start" data-testid="home-hero-cta">
              {{ primaryCta.label }} <Icon name="arrowRight" size="sm" />
            </RouterLink>
            <div class="intro-links">
              <a href="#home-tools" @click.prevent="jump('home-tools')">{{ t('home.landing.configure') }} <Icon name="arrowRight" size="sm" /></a>
              <a href="#home-quickstart" @click.prevent="jump('home-quickstart')">{{ t('home.landing.api') }} <Icon name="arrowRight" size="sm" /></a>
            </div>
          </div>
          <div v-if="!isSubsite" class="polar-art" aria-hidden="true" data-testid="home-gateway-scene">
            <img src="@/assets/home/hero.webp" alt="" width="1402" height="1122" fetchpriority="high" draggable="false" />
            <HomeAuroraCanvas variant="hero" />
          </div>
        </div>
      </section>

      <HomeModelPrices
        v-if="showModelPlazaEntry"
        :plaza="plaza"
        :search="appliedSearch"
        :failed="plazaFailed"
        @clear="modelSearch = appliedSearch = ''"
        @retry="loadPlaza"
      />

      <HomeRouting :subsite="isSubsite" />

      <section id="home-tools" class="wrap section-block pair tools" data-home-chapter data-testid="home-agent-setup" tabindex="-1" aria-labelledby="tools-title">
        <div>
          <h2 id="tools-title">{{ t('home.landing.connect') }}</h2>
          <p class="description">{{ t('home.landing.choose') }}</p>
          <div class="clients">
            <button
              v-for="client in clients"
              :key="client.id"
              class="client"
              :aria-pressed="client.id === selectedClient.id"
              @click="clientId = client.id"
            >
              <span class="client-icon">
                <AgentBrandIcon :icon-key="client.iconKey" :platform="client.platform" size="sm" />
              </span>
              <span class="client-name">{{ client.name }}</span>
            </button>
          </div>
          <RouterLink data-testid="home-agent-setup-all" to="/docs?page=agent-setup" class="text-link">
            {{ t('home.landing.more') }} <Icon name="arrowRight" size="sm" />
          </RouterLink>
        </div>
        <div class="setup-panel" aria-live="polite">
          <div class="setup-title">
            <div>
              <h3>{{ t('home.landing.setup', { name: selectedClient.name }) }}</h3>
              <p v-if="selectedClient.summary" class="setup-summary">{{ selectedClient.summary }}</p>
            </div>
            <span class="keycap" aria-hidden="true">⌘</span>
          </div>
          <ol class="setup-steps">
            <li><Icon name="key" /><RouterLink :to="keyAction.to">{{ t('home.landing.makeKey') }}</RouterLink></li>
            <li>
              <Icon name="terminal" />
              <RouterLink
                v-if="!hideCcsImport && selectedClient.supportsCcSwitch"
                data-testid="home-direct-import-ccswitch"
                :to="isAuthenticated ? '/connect/cc-switch' : '/docs?page=agent-setup#site-ccswitch-workflow'"
              >{{ t('home.landing.import') }}</RouterLink>
              <RouterLink v-else :to="clientGuide">{{ t('home.landing.manual') }}</RouterLink>
            </li>
            <li><Icon name="check" />{{ t('home.landing.verify') }}</li>
          </ol>
          <div class="setup-actions">
            <RouterLink :to="clientGuide" class="action" data-testid="home-agent-guide">
              {{ t('home.landing.wizard') }} <Icon name="arrowRight" size="sm" />
            </RouterLink>
            <RouterLink data-testid="home-direct-import-magpie" :to="isAuthenticated ? '/connect/magpie' : '/docs?page=agent-setup'" class="text-link">
              {{ t('home.agentSetup.openMagpieConnect') }} <Icon name="arrowRight" size="xs" />
            </RouterLink>
          </div>
        </div>
      </section>

      <section id="home-quickstart" class="wrap section-block pair quickstart" data-testid="home-quickstart" data-home-chapter tabindex="-1" aria-labelledby="api-title">
        <div>
          <h2 id="api-title">{{ t('home.landing.request') }}</h2>
          <p class="description">{{ t('home.landing.chooseProtocol') }}</p>
          <USelect
            v-model="activeCodeProtocol" class="protocol-select" value-key="id" :items="codeProtocols"
            :aria-label="t('home.quickStart.request.protocolLabel')" data-testid="home-code-protocols"
          />
          <RouterLink class="action" data-testid="home-key-action" :to="keyAction.to">
            {{ isAuthenticated || registrationEnabled ? t('home.landing.makeKey') : keyAction.label }}
            <Icon name="arrowRight" size="sm" />
          </RouterLink>
        </div>
        <div class="examples">
          <div class="editor">
            <div class="editor-bar">
              <USelect
                v-model="activeCodeLang" class="language-select" value-key="id" :items="codeLanguages"
                variant="ghost" :aria-label="t('home.quickStart.request.languageLabel')" data-testid="home-code-languages"
              />
              <button class="copy" data-testid="home-copy-request" @click="copyExample('request', requestExample)">
                <Icon :name="copiedField === 'request' ? 'check' : 'copy'" size="sm" />
                <span aria-live="polite">{{ copiedField === 'request' ? t('common.copied') : t('home.landing.copy') }}</span>
              </button>
            </div>
            <pre data-testid="home-request-example" tabindex="0"><code><template v-for="(line, i) in codeLines" :key="i"><span
              v-for="(part, j) in line" :key="j" :class="part.kind"
            >{{ part.text }}</span>{{ i < codeLines.length - 1 ? '\n' : '' }}</template></code></pre>
          </div>
          <details class="response">
            <summary>{{ t('home.landing.response') }} <Icon name="chevronDown" size="sm" /></summary>
            <pre><code>{{ exampleResponse }}</code></pre>
          </details>
          <details class="endpoints">
            <summary>Base URL <Icon name="chevronDown" size="sm" /></summary>
            <div class="endpoint">
              <code data-testid="home-base-url-example">{{ sdkBaseUrl }}</code>
              <button class="copy" data-testid="home-copy-base-url" @click="copyExample('baseUrl', sdkBaseUrl)">
                <Icon name="copy" size="sm" />{{ copiedField === 'baseUrl' ? t('common.copied') : t('common.copy') }}
              </button>
            </div>
            <button
              class="copy"
              :aria-label="t('home.quickStart.request.copyEndpoint')"
              data-testid="home-code-endpoint-copy"
              @click="copyExample('endpoint', activeProtocolEndpointUrl)"
            >
              {{ activeProtocolEndpointPath }} <Icon :name="copiedField === 'endpoint' ? 'check' : 'copy'" size="sm" />
            </button>
          </details>
        </div>
      </section>

      <section id="home-faq" class="wrap section-block pair faq" data-home-chapter tabindex="-1" aria-labelledby="faq-title">
        <div>
          <h2 id="faq-title">{{ t('home.landing.faq') }}</h2>
          <RouterLink v-if="showMonitor" class="text-link" :to="isAuthenticated ? '/monitor' : '/login?redirect=/monitor'">
            <UIcon name="i-kubai-activity" class="size-5 text-[var(--home-accent)]" />
            {{ t('home.landing.service') }} <Icon name="arrowRight" size="sm" />
          </RouterLink>
        </div>
        <div class="questions">
          <details v-for="question in questions" :key="question.id">
            <summary>{{ t(`home.landing.${question.id}Question`) }} <Icon name="plus" size="md" /></summary>
            <p>{{ t(`home.landing.${question.id}Answer`) }}</p>
            <RouterLink :to="question.to" class="text-link">{{ t(question.label) }} <Icon name="arrowRight" size="sm" /></RouterLink>
          </details>
        </div>
      </section>
    </main>

    <footer class="ending">
      <div class="horizon-scene" aria-hidden="true">
        <img class="horizon" src="@/assets/home/footer.webp" width="1800" height="600" loading="lazy" alt="" draggable="false" />
        <HomeAuroraCanvas variant="footer" />
      </div>
      <div class="wrap footer-row">
        <div>
          <a href="#home-intro" class="brand" @click.prevent="jump('home-intro')">
            <img v-if="siteLogo || isSubsite" :src="siteLogo || '/logo.svg'" alt="" />
            <span v-else class="folded-logo" aria-hidden="true"></span>
            <span>{{ siteName }}</span>
          </a>
          <p>© {{ currentYear }} {{ isSubsite ? siteName : 'MENGHUAN CLOUD LLC' }}</p>
          <p v-if="subsiteFooterText" data-testid="home-subsite-footer">{{ subsiteFooterText }}</p>
          <a v-if="subsiteContactUrl" :href="subsiteContactUrl" target="_blank" rel="noopener noreferrer" data-testid="home-subsite-contact">
            {{ t('common.contactSupport') }}
          </a>
          <p v-else-if="subsiteContactText" data-testid="home-subsite-contact-text">
            {{ t('common.contactSupport') }}: <span class="select-all">{{ subsiteContactText }}</span>
          </p>
        </div>
        <div class="footer-links">
          <UButton
            data-testid="home-docs-link"
            :to="docsLink.to"
            :target="docsLink.external ? '_blank' : undefined"
            :rel="docsLink.external ? 'noopener noreferrer' : undefined"
            variant="link" class="plain-link"
          >{{ t('home.landing.docs') }}</UButton>
          <RouterLink to="/docs?page=agent-setup" data-testid="home-header-agent-setup">{{ t('home.landing.guides') }}</RouterLink>
          <LegalFooterLinks />
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import { useHomeChapters } from '@/composables/useHomeChapters'
import { toggleColorMode, useSiteColorMode } from '@/composables/useSiteTheme'
import { useClipboard } from '@/composables/useClipboard'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import HomeRouting from '@/components/home/HomeRouting.vue'
import HomeModelPrices from '@/components/home/HomeModelPrices.vue'
import HomeAuroraCanvas from '@/components/home/HomeAuroraCanvas.vue'
import AgentBrandIcon from '@/components/docs/AgentBrandIcon.vue'
import LegalFooterLinks from '@/components/legal/LegalFooterLinks.vue'
import HomeGatewayArt from '@/components/home/HomeGatewayArt.vue'
import { hasUnsafeControlOrBackslash, sanitizeHttpsUrl, sanitizeSupportContactText, sanitizeUrl } from '@/utils/url'
import { sanitizeHtml } from '@/utils/sanitize'
import { INTERNAL_DOCS_URL, resolveDocsUrl } from '@/utils/docsUrl'
import { apiSiteRoot } from '@/utils/apiBaseUrl'
import { resolveEffectiveApiBaseUrl, resolveSiteDisplayName } from '@/utils/siteBrand'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { getModelPlaza, type ModelPlazaResponse } from '@/api/modelPlaza'
import { getAgentSetupCatalog } from '@/data/agentSetupGuides'
import { tokenizeDocsCode } from '@/utils/docsHighlight'

const i18nContext = useI18n()
const t = i18nContext.t
const activeLocale = computed(() => i18nContext.locale?.value || 'zh')
const { chapterList, goToChapter } = useHomeChapters()
const menuOpen = ref(false)
const modelSearch = ref('')
const appliedSearch = ref('')

function jump(id: string) {
  menuOpen.value = false
  goToChapter(id)
}

function findModels() {
  appliedSearch.value = modelSearch.value.trim()
  jump('home-models')
}

const authStore = useAuthStore()
const appStore = useAppStore()

// Site settings - directly from appStore (already initialized from injected config)
const isHostSubsite = computed(() => appStore.isSubsite)
const isSubsite = computed(() => isHostSubsite.value || authStore.isSubsiteUser)
const siteName = computed(() => {
  if (!isHostSubsite.value && authStore.isSubsiteUser) {
    return resolveSiteDisplayName(
      authStore.user?.tenant_profile?.site_name || appStore.effectiveSiteName || '',
      { isSubsite: true },
    )
  }
  return resolveSiteDisplayName(
    appStore.effectiveSiteName || appStore.cachedPublicSettings?.site_name || appStore.siteName,
    {
      isSubsite: isHostSubsite.value,
      subsiteDomain: appStore.subsiteDomain,
    },
  )
})
const siteLogo = computed(() => {
  const rawLogo =
    !isHostSubsite.value && authStore.isSubsiteUser
      ? (authStore.user?.tenant_profile?.site_logo ?? appStore.effectiveSiteLogo ?? '')
      : (appStore.effectiveSiteLogo ?? appStore.cachedPublicSettings?.site_logo ?? appStore.siteLogo ?? '')
  return sanitizeUrl(rawLogo, { allowRelative: true, allowDataUrl: true, forbidSvg: true })
})
const siteSubtitle = computed(() => {
  const subtitle =
    !isHostSubsite.value && authStore.isSubsiteUser
      ? (authStore.user?.tenant_profile?.site_subtitle ?? appStore.effectiveSiteSubtitle ?? '')
      : (appStore.effectiveSiteSubtitle ?? appStore.cachedPublicSettings?.site_subtitle ?? '')
  return subtitle || t('auth.defaultSubtitle')
})
const heroDescription = computed(() => {
  if (isSubsite.value) return siteSubtitle.value
  const subtitle = appStore.cachedPublicSettings?.site_subtitle?.trim()
  // Main sites with a public catalog use the short localized intro in place of the SEO paragraph.
  if (!showModelPlazaEntry.value && subtitle && subtitle !== t('auth.defaultSubtitle') && subtitle !== t('home.heroSubtitle')) {
    return subtitle
  }
  return t('home.landing.tagline')
})
const docUrl = computed(() =>
  isSubsite.value
    ? INTERNAL_DOCS_URL
    : resolveDocsUrl(appStore.effectiveDocUrl || appStore.cachedPublicSettings?.doc_url || appStore.docUrl),
)
const subsiteFooterText = computed(() => {
  if (!isHostSubsite.value && authStore.isSubsiteUser) {
    return (authStore.user?.tenant_profile?.footer_text ?? appStore.effectiveFooterText ?? '').trim()
  }
  return (appStore.effectiveFooterText ?? appStore.subsiteFooterText ?? '').trim()
})
const subsiteContactUrl = computed(() => {
  if (!isHostSubsite.value && authStore.isSubsiteUser) {
    return sanitizeHttpsUrl(authStore.user?.tenant_profile?.contact_url ?? appStore.effectiveContactUrl ?? '')
  }
  return sanitizeHttpsUrl(appStore.effectiveContactUrl ?? appStore.subsiteContactUrl ?? '')
})
const subsiteContactText = computed(() => {
  if (subsiteContactUrl.value) return ''
  if (!isHostSubsite.value && authStore.isSubsiteUser) {
    return sanitizeSupportContactText(authStore.user?.tenant_profile?.contact_url ?? appStore.effectiveContactText ?? '')
  }
  return sanitizeSupportContactText(appStore.effectiveContactText ?? appStore.subsiteContactUrl ?? '')
})
const homeContent = computed(() => (isSubsite.value ? '' : appStore.cachedPublicSettings?.home_content || ''))
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const hideCcsImport = computed(() => appStore.cachedPublicSettings?.hide_ccs_import_button === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
// Check if homeContent is a URL (for iframe display)
const safeHomeContent = computed(() => sanitizeHtml(homeContent.value))
const safeHomeUrl = computed(() => sanitizeUrl(homeContent.value.trim(), { allowRelative: false, allowDataUrl: false }))

const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return /^https?:\/\//i.test(content) && Boolean(safeHomeUrl.value)
})

// Theme
const isDark = ref(typeof document !== 'undefined' && document.documentElement.classList.contains('dark'))

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')
const registrationEnabled = computed(() => appStore.cachedPublicSettings?.registration_enabled === true)

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// One primary action per state: visitors start an account, signed-in users return to the console.
const primaryCta = computed(() => {
  if (isAuthenticated.value) return { to: dashboardPath.value, label: t('home.goToDashboard') }
  return registrationEnabled.value
    ? { to: '/register', label: t('home.getStarted') }
    : { to: '/login', label: t('home.login') }
})
const headerCta = computed(() => isAuthenticated.value
  ? { to: dashboardPath.value, label: t('home.goToDashboard') }
  : { to: '/login', label: t('home.login') })
const keyAction = computed(() => isAuthenticated.value
  ? { to: '/keys', label: t('home.quickStart.createKey.openKeys') }
  : primaryCta.value)

const showMonitor = computed(() => isFeatureFlagEnabled(FeatureFlags.channelMonitor))
const questions = computed(() => [
  { id: 'choose', to: showModelPlazaEntry.value ? '/model-plaza' : '/docs?page=models', label: showModelPlazaEntry.value ? 'home.landing.models' : 'home.landing.guides' },
  { id: 'fee', to: '/docs?page=pricing', label: 'home.landing.pricingGuide' },
  { id: 'help', to: isAuthenticated.value ? '/usage' : '/docs?page=quick-start', label: isAuthenticated.value ? 'home.landing.usage' : 'home.landing.guides' }
])

// Docs target: resolveDocsUrl already falls back to the built-in docs page.
const docsLink = computed(() => {
  const to = docUrl.value
  return { to, external: /^https?:\/\//i.test(to) }
})

// API examples follow this site: the admin-configured endpoint when set, otherwise the current origin.
// The configured address is usually written with its /v1 suffix (OpenAI SDK style), so it is reduced to the
// site root first and /v1 is appended exactly once below; building from it as-is produced .../v1/v1/chat/completions.
const UNSAFE_ENDPOINT_CHARS_RE = /[\s"'`<>\\$();|&{}!]/

function normalizeEndpointBase(raw: string | null | undefined): string {
  const candidate = (raw ?? '').trim()
  if (!candidate || hasUnsafeControlOrBackslash(candidate) || UNSAFE_ENDPOINT_CHARS_RE.test(candidate)) {
    return ''
  }
  try {
    const parsed = new URL(candidate)
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
      return ''
    }
    parsed.username = ''
    parsed.password = ''
    parsed.search = ''
    parsed.hash = ''
    const pathname = parsed.pathname === '/' ? '' : parsed.pathname
    const normalized = apiSiteRoot(`${parsed.origin}${pathname}`)
    if (!normalized || hasUnsafeControlOrBackslash(normalized) || UNSAFE_ENDPOINT_CHARS_RE.test(normalized)) {
      return ''
    }
    return normalized
  } catch {
    return ''
  }
}

function browserEndpointOrigin(): string {
  if (typeof window === 'undefined' || !window.location?.origin) return ''
  return normalizeEndpointBase(window.location.origin)
}

const endpointBase = computed(() => {
  const effective = resolveEffectiveApiBaseUrl(
    appStore.apiBaseUrl || appStore.cachedPublicSettings?.api_base_url,
    {
      isHostSubsite: isHostSubsite.value,
      subsiteDomain: appStore.subsiteDomain,
    },
  )
  return normalizeEndpointBase(effective) || browserEndpointOrigin()
})
const HOME_TOOL_IDS = [
  'codex',
  'claude-code',
  'gemini-cli',
  'cursor',
  'vscode',
  'opencode',
  'openclaw',
  'claude-desktop',
  'grok-build',
  'ccswitch-ecosystem',
] as const
const clientId = ref('codex')
const clients = computed(() => {
  const catalog = getAgentSetupCatalog(activeLocale.value, endpointBase.value || 'http://localhost')
  const byId = new Map(catalog.agents.map(agent => [agent.id, agent]))
  return HOME_TOOL_IDS.flatMap(id => {
    const agent = byId.get(id)
    if (!agent) return []
    return [{
      id: agent.id,
      name: agent.name,
      iconKey: agent.iconKey,
      platform: agent.platform,
      summary: agent.summary,
      supportsCcSwitch: agent.ccSwitch.supported,
    }]
  })
})
const selectedClient = computed(() => clients.value.find(item => item.id === clientId.value) ?? clients.value[0])
const clientGuide = computed(() => ({ path: '/docs', query: { page: 'agent-setup', agent: selectedClient.value.id } }))

const plaza = ref<ModelPlazaResponse | null>(null)
const plazaFailed = ref(false)
let plazaController: AbortController | undefined

async function loadPlaza() {
  plazaController?.abort()
  plaza.value = null
  plazaFailed.value = false
  if (!showModelPlazaEntry.value || hasHomeContent.value || compactHomeEnabled.value) return
  const controller = new AbortController()
  plazaController = controller
  try {
    const result = await getModelPlaza({ signal: controller.signal })
    if (!controller.signal.aborted) plaza.value = result
  } catch {
    if (!controller.signal.aborted) plazaFailed.value = true
  }
}

const SECONDARY_EXAMPLE_MODEL_RE = /(?:^|[-/_])(abliterated|thinking|exact|1k|eco|santa|ultrafast|build-fast)(?:$|[-/_])/i

function pickLatestExampleModel(targetPlatform?: string): string {
  let bestName = ''
  let bestSecondary = true
  let bestDate = ''
  let bestHasPrice = false
  for (const group of plaza.value?.groups ?? []) {
    for (const model of group.models ?? []) {
      if (!model.name) continue
      if (model.pricing && model.pricing.billing_mode !== 'token') continue
      const platform = (model.platform || group.platform || '').toLowerCase()
      if (targetPlatform && platform !== targetPlatform) continue
      const secondary = SECONDARY_EXAMPLE_MODEL_RE.test(model.name)
      const date = model.release_date ?? ''
      const hasPrice = Boolean(
        model.official_pricing?.input_price != null ||
        model.pricing?.input_price != null,
      )
      const better = !bestName
        || (secondary !== bestSecondary && !secondary)
        || (secondary === bestSecondary && date !== bestDate && date > bestDate)
        || (secondary === bestSecondary && date === bestDate && hasPrice && !bestHasPrice)
      if (better) {
        bestName = model.name
        bestSecondary = secondary
        bestDate = date
        bestHasPrice = hasPrice
      }
    }
  }
  return bestName || 'YOUR_MODEL_ID'
}

const exampleModelId = computed(() => pickLatestExampleModel())

type CodeProtocol = 'openai' | 'anthropic' | 'gemini'
type CodeLanguage = 'curl' | 'python' | 'javascript'

const codeProtocols: Array<{ id: CodeProtocol; label: string }> = [
  { id: 'openai', label: 'OpenAI' },
  { id: 'anthropic', label: 'Anthropic' },
  { id: 'gemini', label: 'Gemini' },
]

const codeLanguages: Array<{ id: CodeLanguage; label: string }> = [
  { id: 'curl', label: 'cURL' },
  { id: 'python', label: 'Python' },
  { id: 'javascript', label: 'JavaScript' },
]

const activeCodeProtocol = ref<CodeProtocol>('openai')
const activeCodeLang = ref<CodeLanguage>('curl')
const sdkBaseUrl = computed(() => {
  const base = endpointBase.value
  return base && activeCodeProtocol.value === 'openai' ? base + '/v1' : base
})

const activeProtocolModelId = computed(() => {
  const protocol = activeCodeProtocol.value
  if (protocol === 'openai') return exampleModelId.value
  return pickLatestExampleModel(protocol)
})

const activeProtocolPath = computed(() => {
  if (activeCodeProtocol.value === 'anthropic') return '/v1/messages'
  if (activeCodeProtocol.value === 'gemini') {
    const model = encodeURIComponent(activeProtocolModelId.value).replace(/[!'()*]/g, (char) => (
      `%${char.charCodeAt(0).toString(16).toUpperCase()}`
    ))
    return `/v1beta/models/${model}:generateContent`
  }
  return '/v1/chat/completions'
})
const activeProtocolEndpointPath = computed(() => `POST ${activeProtocolPath.value}`)
const activeProtocolEndpointUrl = computed(() => (
  endpointBase.value ? `${endpointBase.value}${activeProtocolPath.value}` : ''
))

// First request example: real field names, the site's real endpoint, and a model ID that this
// site actually lists when the plaza is available. Default (OpenAI + cURL) preserves existing contract.
const requestExample = computed(() => {
  const base = endpointBase.value
  if (!base) return ''
  const model = activeProtocolModelId.value
  const modelLiteral = JSON.stringify(model)
  const url = activeProtocolEndpointUrl.value

  if (activeCodeProtocol.value === 'openai') {
    if (activeCodeLang.value === 'python') {
      return [
        'from openai import OpenAI',
        '',
        `client = OpenAI(base_url="${base}/v1", api_key="YOUR_API_KEY")`,
        'resp = client.chat.completions.create(',
        `    model=${modelLiteral},`,
        '    messages=[{"role": "user", "content": "Hello!"}],',
        ')',
        'print(resp.choices[0].message.content)',
      ].join('\n')
    }
    if (activeCodeLang.value === 'javascript') {
      return [
        'import OpenAI from "openai";',
        '',
        `const client = new OpenAI({ baseURL: "${base}/v1", apiKey: process.env.API_KEY });`,
        'const resp = await client.chat.completions.create({',
        `  model: ${modelLiteral},`,
        '  messages: [{ role: "user", content: "Hello!" }],',
        '});',
        'console.log(resp.choices[0].message.content);',
      ].join('\n')
    }
    const body = JSON.stringify({
      model,
      messages: [{ role: 'user', content: 'Hello!' }],
    })
    return [
      `curl ${url} \\`,
      '  -H "Authorization: Bearer $API_KEY" \\',
      '  -H "Content-Type: application/json" \\',
      `  -d '${body.replace(/'/g, "'\"'\"'")}'`,
    ].join('\n')
  }

  if (activeCodeProtocol.value === 'anthropic') {
    if (activeCodeLang.value === 'python') {
      return [
        'import anthropic',
        '',
        `client = anthropic.Anthropic(base_url="${base}", api_key="YOUR_API_KEY")`,
        'msg = client.messages.create(',
        `    model=${modelLiteral},`,
        '    max_tokens=1024,',
        '    messages=[{"role": "user", "content": "Hello!"}],',
        ')',
        'print(msg.content[0].text)',
      ].join('\n')
    }
    if (activeCodeLang.value === 'javascript') {
      return [
        'import Anthropic from "@anthropic-ai/sdk";',
        '',
        `const client = new Anthropic({ baseURL: "${base}", apiKey: process.env.API_KEY });`,
        'const msg = await client.messages.create({',
        `  model: ${modelLiteral},`,
        '  max_tokens: 1024,',
        '  messages: [{ role: "user", content: "Hello!" }],',
        '});',
        'console.log(msg.content[0]);',
      ].join('\n')
    }
    const body = JSON.stringify({
      model,
      max_tokens: 1024,
      messages: [{ role: 'user', content: 'Hello!' }],
    })
    return [
      `curl ${url} \\`,
      '  -H "x-api-key: $API_KEY" \\',
      '  -H "anthropic-version: 2023-06-01" \\',
      '  -H "Content-Type: application/json" \\',
      `  -d '${body.replace(/'/g, "'\"'\"'")}'`,
    ].join('\n')
  }

  // Gemini native
  if (activeCodeLang.value === 'python') {
    return [
      'from google import genai',
      '',
      'client = genai.Client(',
      '    api_key="YOUR_API_KEY",',
      `    http_options={"base_url": "${base}"},`,
      ')',
      `resp = client.models.generate_content(model=${modelLiteral}, contents="Hello!")`,
      'print(resp.text)',
    ].join('\n')
  }
  if (activeCodeLang.value === 'javascript') {
    return [
      'import { GoogleGenAI } from "@google/genai";',
      '',
      'const ai = new GoogleGenAI({',
      '  apiKey: process.env.API_KEY,',
      `  httpOptions: { baseUrl: "${base}" },`,
      '});',
      `const resp = await ai.models.generateContent({ model: ${modelLiteral}, contents: "Hello!" });`,
      'console.log(resp.text);',
    ].join('\n')
  }
  const body = JSON.stringify({
    contents: [{ parts: [{ text: 'Hello!' }] }],
  })
  return [
    `curl "${url}" \\`,
    '  -H "x-goog-api-key: $API_KEY" \\',
    '  -H "Content-Type: application/json" \\',
    `  -d '${body.replace(/'/g, "'\"'\"'")}'`,
  ].join('\n')
})

const codeLines = computed(() => tokenizeDocsCode(
  requestExample.value,
  activeCodeLang.value === 'javascript' ? 'node' : activeCodeLang.value,
))
const exampleResponse = computed(() => {
  const text = 'Hello! How can I help you?'
  const samples = {
    openai: { choices: [{ message: { role: 'assistant', content: text } }] },
    anthropic: { content: [{ type: 'text', text }] },
    gemini: { candidates: [{ content: { parts: [{ text }] } }] },
  }
  return JSON.stringify(samples[activeCodeProtocol.value], null, 2)
})

// Copy feedback lives on the button itself (icon + label) so it is visible without a toast in
// the corner; useClipboard also surfaces the site's standard success toast.
const { copyToClipboard } = useClipboard()
const copiedField = ref<'' | 'baseUrl' | 'request' | 'endpoint'>('')
let copiedTimer: ReturnType<typeof setTimeout> | null = null
watch([activeCodeProtocol, activeCodeLang], () => { copiedField.value = '' })

async function copyExample(field: 'baseUrl' | 'request' | 'endpoint', text: string) {
  if (!text) return
  const ok = await copyToClipboard(text)
  if (!ok) return
  copiedField.value = field
  if (copiedTimer) clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => {
    copiedField.value = ''
    copiedTimer = null
  }, 2000)
}

onUnmounted(() => {
  if (copiedTimer) clearTimeout(copiedTimer)
  plazaController?.abort()
})

// Toggle theme: the shared switch cross-fades the page and flips the class inside that transition, so follow it.
const colorMode = useSiteColorMode()
watch(colorMode.isDark, (dark) => { isDark.value = dark })
const landingIsDark = computed(() => colorMode.visitorPreference.value === null || colorMode.isDark.value)

function toggleLandingTheme() {
  colorMode.setPreference(landingIsDark.value ? 'light' : 'dark')
}

function toggleTheme() {
  toggleColorMode()
}

// The application theme is resolved before this page mounts. Keep the home-page toggle in sync
// with that site choice instead of resolving the operating system preference a second time.
function initTheme() {
  isDark.value = colorMode.isDark.value
}

onMounted(() => {
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }

  void loadPlaza()
})

watch([showModelPlazaEntry, isAuthenticated, hasHomeContent, compactHomeEnabled], loadPlaza)
</script>

<style scoped>
.home-page {
  --home-bg: #020812;
  --home-ink: #f5f8fc;
  --home-muted: #adbacb;
  --home-accent: #8af2ce;
  --home-blue: #5baeff;
  --home-surface: #09121f;
  --home-line: rgb(165 196 223 / 21%);
  --home-button: #a2f8da;
  --home-button-ink: #02251f;
  --header: 78px;
  background: var(--home-bg);
  color: var(--home-ink);
  overflow: clip;
  font-family: Inter, "PingFang SC", "Microsoft YaHei", sans-serif;
}
.home-page--light {
  --home-bg: #f7fbff;
  --home-ink: #0b192f;
  --home-muted: #455d72;
  --home-accent: #007a67;
  --home-blue: #1c59b3;
  --home-surface: #fff;
  --home-line: #ceddea;
  --home-button: #067366;
  --home-button-ink: #fff;
}
.home-page :is(a, button, select, summary) { cursor: pointer; }
.home-page :is(a, button, select, summary):focus-visible { outline: 2px solid var(--home-accent); outline-offset: 4px; }
.home-page :is(section, footer):focus { outline: none; }
.wrap { width: min(84%, 1200px); margin-inline: auto; }
.masthead {
  position: sticky;
  top: 0;
  z-index: 20;
  background: color-mix(in srgb, var(--home-bg) 88%, transparent);
  backdrop-filter: blur(20px);
}
.nav-inner, .brand, .nav-links, .nav-actions, .intro-links, .model-search, .intro-links a {
  display: flex;
  align-items: center;
}
.nav-inner { min-height: var(--header); gap: clamp(30px, 6vw, 90px); }
.nav-inner .brand { max-width: min(22vw, 260px); }
.nav-actions :deep(button) { color: var(--home-muted); }
.brand { gap: 12px; font-size: 1.3rem; font-weight: 720; letter-spacing: -.04em; min-width: 0; }
.brand span:last-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.brand img, .folded-logo { width: 36px; height: 36px; object-fit: contain; flex: none; }
.folded-logo {
  background: linear-gradient(125deg, #b8ffdf, #20dbae 36%, #3bcbfc 60%, #355cff 88%);
  clip-path: polygon(0 83%, 19% 17%, 36% 17%, 55% 42%, 83% 17%, 100% 17%, 100% 83%, 81% 83%, 81% 46%, 53% 69%, 32% 42%, 20% 83%);
}
.nav-links { gap: clamp(26px, 3vw, 48px); }
.nav-links, .nav-actions { font-size: .94rem; font-weight: 500; flex: none; }
.nav-actions { gap: 18px; margin-left: auto; }
.home-page :deep(.plain-link) { font: inherit; color: inherit; padding: 0; }
.home-page a:not(.action):hover, .theme-toggle:hover { color: var(--home-accent); }
.theme-toggle, .menu-toggle { display: grid; place-items: center; width: 32px; height: 40px; }
.menu-toggle { display: none; }
.action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: .55rem;
  background: var(--home-button);
  color: var(--home-button-ink);
  font-size: .94rem;
  font-weight: 600;
  border-radius: 9px;
  min-height: 44px;
  padding: 0 19px;
  transition: filter .18s ease, transform .18s ease;
}
.action:hover { filter: brightness(1.08); transform: translateY(-1px); }
.nav-actions .action { min-height: 37px; padding: 0 17px; }
.intro { position: relative; isolation: isolate; scroll-margin-top: var(--header); }
.home-page--light .intro:has(.intro-subsite) { --home-ink: white; --home-muted: #cad9ec; --home-accent: #8af2ce; --home-blue: #5baeff; color: var(--home-ink); }
.intro-layout {
  display: grid;
  grid-template-columns: 46% 54%;
  align-items: center;
  min-height: clamp(570px, calc(94svh - var(--header)), 840px);
  padding-block: 50px;
}
.intro-copy { z-index: 1; min-width: 0; padding-bottom: 2%; }
.intro-copy h1 {
  font-size: clamp(2.85rem, 4.9vw, 4.5rem);
  line-height: 1.21;
  font-weight: 700;
  letter-spacing: -.045em;
  margin: 0;
}
.intro-copy h1 span {
  background: linear-gradient(110deg, var(--home-accent) 15%, var(--home-blue));
  background-clip: text;
  color: transparent;
}
.intro-copy p { color: var(--home-muted); line-height: 1.7; margin: 24px 0 0; font-size: clamp(1rem, 1.3vw, 1.2rem); overflow-wrap: anywhere; }
.model-search {
  width: min(100%, 490px);
  margin-top: 42px;
  border: 1px solid color-mix(in srgb, var(--home-muted) 62%, transparent);
  border-radius: 14px;
  padding: 7px 7px 7px 18px;
  gap: 12px;
  color: var(--home-muted);
  background: color-mix(in srgb, var(--home-surface) 58%, transparent);
}
.model-search:focus-within { border-color: var(--home-accent); box-shadow: 0 0 18px #39f7b61a; }
.model-search input { flex: 1; min-width: 0; outline: none; background: transparent; color: var(--home-ink); font-size: 1rem; }
.model-search input::placeholder { color: var(--home-muted); }
.start { margin-top: 32px; }
.intro-links { gap: 32px; margin-top: 20px; }
.intro-links a { gap: 6px; font-size: .95rem; min-height: 38px; }
.intro-links svg { transform: rotate(-45deg); }
.polar-art {
  position: relative;
  width: 135%;
  margin-left: -9%;
  pointer-events: none;
  mask-image: radial-gradient(ellipse, #000 51%, transparent 74%);
}
.polar-art img { width: 100%; user-select: none; -webkit-user-drag: none; }
.home-page--light .polar-art { mix-blend-mode: multiply; filter: invert(1) hue-rotate(180deg) saturate(1.4); }
@media (max-width: 1020px) {
  .wrap { width: 89%; }
  .nav-inner { gap: 28px; }
  .nav-actions { gap: 10px; }
}
@media (max-width: 870px) {
  .home-page { --header: 66px; }
  .nav-links { display: none; }
  .nav-links.is-open {
    display: grid;
    position: absolute;
    inset: 100% 0 auto;
    padding: 20px 6% 26px;
    background: var(--home-bg);
    border-bottom: 1px solid var(--home-line);
    gap: 24px;
  }
  .menu-toggle { display: grid; }
  .intro-copy h1 { font-size: 5.9vw; }
  .intro-layout { min-height: 510px; }
  .model-search { gap: 8px; padding-left: 12px; }
  .model-search .action { padding-inline: 11px; }
}
@media (max-width: 700px) {
  .intro-layout.intro-subsite { padding-bottom: 200px; }
  .intro-layout { grid-template-columns: 1fr; padding-block: 8vh 0; min-height: 0; }
  .intro-copy h1 { font-size: clamp(2.5rem, 10.8vw, 3.45rem); }
  .intro-copy p { margin-top: 16px; }
  .model-search { margin-top: 26px; gap: 9px; padding: 6px 6px 6px 13px; }
  .model-search .action { min-height: 40px; padding-inline: 12px; }
  .intro-links { margin-top: 12px; }
  .polar-art { width: 128%; margin: -5% 0 -3% -14%; }
  .nav-inner, .nav-actions { gap: 6px; }
  .nav-inner { width: 94%; }
  .brand { gap: 7px; font-size: 1.08rem; }
  .nav-inner .brand { max-width: 42vw; }
  .brand img, .folded-logo { width: 28px; height: 28px; }
  .nav-actions .action { font-size: .85rem; padding: 0 11px; max-width: 108px; text-align: center; }
  .nav-actions .nav-login { font-size: .86rem; }
  .theme-toggle, .menu-toggle { width: 30px; }
}
@media (max-width: 375px) {
  .nav-actions { gap: 3px; }
  .nav-actions .action { padding-inline: 8px; }
  .nav-actions :deep(button) { padding-inline: 4px; }
}
@media (prefers-reduced-motion: reduce) {
  .action:hover { transform: none; }
}

.section-block { padding-block: clamp(96px, 9vw, 140px); scroll-margin-top: 16px; }
.section-block :deep(h2) {
  font-size: clamp(2rem, 3.1vw, 2.75rem);
  line-height: 1.25;
  letter-spacing: -.035em;
  font-weight: 650;
}
@media (max-width: 700px) {
  .section-block { padding-block: 64px; }
  .section-block :deep(h2) { font-size: 1.72rem; }
}
.pair {
  display: grid;
  grid-template-columns: minmax(0, 36%) minmax(0, 54%);
  justify-content: space-between;
  align-items: center;
  max-width: 1110px;
}
.description { color: var(--home-muted); margin-top: 18px; line-height: 1.7; font-size: 1.05rem; }
.tools { grid-template-columns: minmax(0, 46%) minmax(0, 48%); }
.clients {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin: 26px 0 12px;
}
.client, .setup-title, .setup-steps li, .setup-actions, .editor-bar, .copy, .endpoint, .footer-row {
  display: flex;
  align-items: center;
}
.client {
  width: 100%;
  min-width: 0;
  text-align: start;
  gap: 11px;
  padding: 12px 14px;
  border: 1px solid var(--home-line);
  border-radius: 12px;
  background: color-mix(in srgb, var(--home-surface) 45%, transparent);
  font-size: .92rem;
  font-weight: 500;
  transition: color .18s ease, border-color .18s ease, background-color .18s ease;
}
.client-icon { display: inline-flex; flex-shrink: 0; align-items: center; justify-content: center; width: 20px; height: 20px; }
.client-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.client:hover { color: var(--home-accent); border-color: color-mix(in srgb, var(--home-accent) 42%, var(--home-line)); }
.client[aria-pressed=true] {
  color: var(--home-accent);
  border-color: color-mix(in srgb, var(--home-accent) 68%, var(--home-line));
  background: color-mix(in srgb, var(--home-accent) 11%, var(--home-surface));
}
.copy:hover, .questions summary:hover { color: var(--home-accent); }
.text-link, .response summary, .endpoints summary {
  display: inline-flex;
  gap: 9px;
  align-items: center;
  color: var(--home-muted);
  font-size: .925rem;
  padding: 12px 0;
}
.text-link :deep(svg:last-child) { transform: rotate(-45deg); }
.setup-panel, .editor {
  background: linear-gradient(135deg, var(--home-surface), color-mix(in srgb, var(--home-bg) 84%, var(--home-surface)));
  border: 1px solid var(--home-line);
  border-radius: 20px;
}
.setup-panel { padding: clamp(30px, 3.6vw, 54px); }
.setup-title { justify-content: space-between; gap: 20px; }
.setup-title h3 { font-size: clamp(1.3rem, 2vw, 1.8rem); font-weight: 600; }
.setup-summary { margin-top: 8px; color: var(--home-muted); font-size: .92rem; line-height: 1.55; }
.keycap {
  display: grid;
  place-items: center;
  width: 70px;
  aspect-ratio: 1.1;
  transform: perspective(180px) rotateX(24deg) rotateZ(12deg);
  background: linear-gradient(140deg, #317d8b, #081924 42%, #0d3b4d 78%, #3acfc4);
  box-shadow: inset 0 0 8px #72faff60, 0 5px #0c5e69, 0 6px #92ffec, 0 13px 24px #25ffd52e;
  color: #c4fff8;
  font-size: 2rem;
  border: 1px solid #98fff4;
  border-radius: 14px;
}
.setup-steps { margin: 28px 0 32px; }
.setup-steps li { gap: 14px; margin-block: 18px; }
.setup-steps :deep(svg) { color: var(--home-accent); }
.setup-actions { gap: 8px 22px; flex-wrap: wrap; }
.quickstart, .faq { grid-template-columns: minmax(0, 33%) minmax(0, 60%); }
.quickstart :deep(.protocol-select) {
  display: flex;
  width: min(280px, 100%);
  margin-block: 32px 26px;
  padding: 12px 36px 12px 16px;
  border: 1px solid var(--home-line);
  border-radius: 10px;
  font-size: 1rem;
  color: var(--home-ink);
  background: transparent;
  box-shadow: none;
}
.editor-bar { padding: 4px 24px; border-bottom: 1px solid var(--home-line); justify-content: space-between; }
.editor-bar :deep(.language-select) { width: 132px; font-size: .95rem; padding-left: 0; color: var(--home-ink); }
.copy { font-size: .85rem; color: var(--home-muted); gap: 7px; min-height: 40px; text-align: left; overflow-wrap: anywhere; }
.copy svg { flex: none; }
.examples pre {
  padding: 26px;
  margin: 0;
  font-size: clamp(.84rem, 1.1vw, .95rem);
  min-height: 260px;
  line-height: 1.78;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  tab-size: 2;
}
.keyword, .flag { color: #d3acff; }
.string { color: #f8d598; }
.url, .var, .key { color: var(--home-accent); }
.home-page--light :is(.keyword, .flag) { color: #774b9a; }
.home-page--light .string { color: #964307; }
.response, .endpoints { display: inline-block; vertical-align: top; margin: 6px 22px 0 0; max-width: 100%; }
.examples details[open] { display: block; }
.response pre { min-height: 0; padding: 14px; background: var(--home-surface); border-radius: 10px; }
.endpoint { gap: 15px; flex-wrap: wrap; overflow-wrap: anywhere; font-size: .9rem; }
summary::-webkit-details-marker { display: none; }
details[open] summary :deep(svg) { transform: rotate(180deg); }
.faq { align-items: start; padding-bottom: 30px; }
.faq .text-link { margin-top: 12px; }
.questions details { border-top: 1px solid var(--home-line); }
.questions details:last-child { border-bottom: 1px solid var(--home-line); }
.questions summary { display: flex; align-items: center; justify-content: space-between; padding-block: 24px; gap: 14px; font-size: 1.05rem; }
.questions details[open] summary :deep(svg) { transform: rotate(45deg); }
.questions p { color: var(--home-muted); line-height: 1.85; }
.questions .text-link { color: var(--home-accent); margin-bottom: 10px; }
.ending { isolation: isolate; background: var(--home-bg); }
.horizon-scene { position: relative; height: clamp(160px, 22vw, 390px); overflow: hidden; isolation: isolate; pointer-events: none; user-select: none; mask-image: linear-gradient(transparent, black 25% 80%, transparent); mix-blend-mode: screen; }
.horizon-scene .horizon { position: absolute; inset: 0; height: 100%; }
.horizon { width: 100%; object-fit: cover; object-position: 50% 60%; pointer-events: none; user-select: none; -webkit-user-drag: none; }
.home-page--light .horizon-scene { mix-blend-mode: multiply; filter: invert(1) hue-rotate(180deg); }
.footer-row {
  justify-content: space-between;
  gap: 40px;
  border-top: 1px solid var(--home-line);
  padding-block: 40px 64px;
  color: var(--home-muted);
  font-size: .83rem;
}
.footer-row .brand { color: var(--home-ink); font-size: 1rem; }
.footer-row p { margin: 8px 0; overflow-wrap: anywhere; }
.footer-links { display: flex; gap: 15px 22px; flex-wrap: wrap; justify-content: flex-end; max-width: 60%; }
.footer-links :deep(.legal-footer-links) { justify-content: flex-end; }
.footer-links :deep(.legal-footer-link) { opacity: 1; }
@media (max-width: 800px) {
  .pair, .tools { grid-template-columns: minmax(0, 1fr); gap: 28px; }
  .setup-panel { padding: 24px; }
  .keycap { width: 48px; font-size: 1.4rem; }
  .editor-bar { padding: 3px 16px; }
  .examples pre { padding: 16px; }
  .footer-row { flex-direction: column; align-items: start; gap: 20px; }
  .footer-links, .footer-links :deep(.legal-footer-links) { max-width: 100%; justify-content: flex-start; }
}
@media (max-width: 520px) {
  .clients { grid-template-columns: minmax(0, 1fr); }
}
@media (prefers-reduced-motion: reduce) {
  .client { transition: none; }
}
</style>
