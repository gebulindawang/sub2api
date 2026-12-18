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
    @wheel="onChapterWheel"
  >
    <header class="home-topbar">
      <nav class="home-topbar-inner" :aria-label="t('home.chapters.navigation')">
        <a href="#home-intro" class="home-brand" @click.prevent="goToChapter('home-intro', true)">
          <img :src="siteLogo || '/logo.svg'" alt="" />
          <span>{{ siteName }}</span>
        </a>

        <div class="home-topbar-links">
          <a
            v-for="chapter in chapters.slice(1)"
            :key="chapter.id"
            :href="`#${chapter.id}`"
            :aria-current="activeChapter === chapter.id ? 'location' : undefined"
            @click.prevent="goToChapter(chapter.id, true)"
          >{{ chapter.label }}</a>
        </div>

        <div class="home-topbar-actions">
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="home-topbar-utility"
            :title="t('nav.modelPlaza')"
            :aria-label="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="sm" aria-hidden="true" />
          </router-link>
          <router-link
            data-testid="home-header-agent-setup"
            to="/docs?page=agent-setup"
            class="home-topbar-utility"
            :title="t('home.agentSetup.navLabel')"
            :aria-label="t('home.agentSetup.navLabel')"
          >
            <Icon name="terminal" size="sm" aria-hidden="true" />
          </router-link>
          <LocaleSwitcher />
          <UButton
            color="neutral"
            variant="ghost"
            square
            :icon="landingIsDark ? 'i-lucide-sun' : 'i-lucide-moon'"
            :title="landingIsDark ? t('home.switchToLight') : t('home.switchToDark')"
            :aria-label="landingIsDark ? t('home.switchToLight') : t('home.switchToDark')"
            class="home-theme-button min-h-10"
            @click="toggleLandingTheme"
          />
          <UButton data-testid="home-header-cta" :to="headerCta.to" color="neutral" variant="outline" class="home-header-cta">
            {{ headerCta.label }}
          </UButton>
        </div>
      </nav>
    </header>

    <nav class="home-chapter-nav" :aria-label="t('home.chapters.navigation')">
      <a
        v-for="chapter in chapters"
        :key="chapter.id"
        :href="`#${chapter.id}`"
        :aria-label="chapter.label"
        :aria-current="activeChapter === chapter.id ? 'location' : undefined"
        @click.prevent="goToChapter(chapter.id, true)"
      >
        <span class="home-chapter-label" aria-hidden="true">{{ chapter.label }}</span>
        <span class="home-chapter-dot" aria-hidden="true"></span>
      </a>
    </nav>

    <main ref="chapterList">
      <section
        id="home-intro"
        class="home-chapter home-hero"
        data-testid="home-hero"
        data-home-chapter
        tabindex="-1"
        aria-labelledby="home-intro-title"
      >
        <HomeGatewayArt />
        <div class="home-chapter-inner home-hero-inner">
          <div data-home-reveal class="home-hero-copy">
            <p class="home-eyebrow">{{ t('home.chapters.gateway') }}</p>
            <h1 id="home-intro-title" class="home-hero-title">
              <template v-if="usePublicSeoCopy">{{ homeSeo.heading }}</template>
              <template v-else>{{ t('home.heroSubtitle') }} <span>{{ t('home.chapters.heroAccent') }}</span></template>
            </h1>
            <p class="home-hero-description">{{ usePublicSeoCopy ? homeSeo.intro : heroDescription }}</p>
            <div class="home-actions">
              <UButton data-testid="home-hero-cta" :to="primaryCta.to" class="home-primary-button">
                {{ primaryCta.label }}
              </UButton>
              <UButton
                data-testid="home-hero-docs"
                :to="docsLink.to"
                :target="docsLink.external ? '_blank' : undefined"
                :rel="docsLink.external ? 'noopener noreferrer' : undefined"
                color="neutral"
                variant="outline"
                class="home-secondary-button"
              >{{ t('home.viewDocs') }}</UButton>
            </div>
            <nav v-if="usePublicSeoCopy" aria-label="模型和 API 接入" class="mt-4 flex flex-wrap gap-3 text-sm">
              <RouterLink to="/model-plaza" class="underline">查看全部模型与价格</RouterLink>
              <RouterLink to="/docs?page=codex" class="underline">Codex 接入</RouterLink>
              <RouterLink to="/docs?page=claude-code" class="underline">Claude Code 接入</RouterLink>
              <RouterLink to="/docs?page=gemini" class="underline">Gemini API 接入</RouterLink>
              <RouterLink to="/docs?page=deepseek" class="underline">DeepSeek API 接入</RouterLink>
            </nav>
          </div>
          <a href="#home-models" class="home-next-chapter" @click.prevent="goToChapter('home-models', true)">
            <span class="home-scroll-mark" aria-hidden="true"></span>
            {{ t('home.chapters.models') }}
          </a>
        </div>
      </section>

      <section
        id="home-models"
        class="home-chapter home-models"
        data-testid="home-status"
        data-home-chapter
        tabindex="-1"
        aria-labelledby="home-ecosystem-title"
      >
        <div class="home-chapter-inner home-models-inner">
          <div data-home-reveal class="home-ecosystem-heading">
            <div class="home-section-copy">
              <h2 id="home-ecosystem-title" class="home-section-title">{{ t('home.ecosystem.title') }}</h2>
              <p class="home-section-description">{{ t('home.ecosystem.subtitle') }}</p>
            </div>
            <UButton
              v-if="showModelPlazaEntry"
              to="/model-plaza"
              color="neutral"
              variant="outline"
              class="home-secondary-button"
            >{{ t('nav.modelPlaza') }}</UButton>
          </div>

          <div data-home-reveal class="home-reveal-later">
            <div class="home-client-rail" data-testid="home-client-rail" :data-scroll-paused="clientScrollPaused || undefined">
              <div
                v-for="row in homeClientRows"
                :key="row.id"
                class="home-client-viewport"
                :class="{ 'home-client-viewport--reverse': row.id === 'apps' }"
              >
                <div class="home-client-track">
                  <ul
                    v-for="copy in 2"
                    :key="copy"
                    class="home-client-items"
                    :class="{ 'home-client-items--duplicate': copy === 2 }"
                    :aria-label="copy === 1 ? t(row.label) : undefined"
                    :aria-hidden="copy === 2 ? 'true' : undefined"
                  >
                    <li v-for="client in row.items" :key="client.id">
                      <router-link
                        :to="{ path: '/docs', query: { page: 'agent-setup', agent: client.guideId } }"
                        :tabindex="copy === 2 ? -1 : undefined"
                        class="home-client-link"
                      >
                        <AgentBrandIcon :icon-key="client.iconKey" :platform="client.platform" size="sm" />
                        <span>{{ client.name }}</span>
                      </router-link>
                    </li>
                  </ul>
                </div>
              </div>
              <button
                type="button"
                class="home-client-scroll-toggle"
                :aria-label="t('home.ecosystem.pauseScroll')"
                :aria-pressed="clientScrollPaused"
                @click="clientScrollPaused = !clientScrollPaused"
              >
                <UIcon v-if="clientScrollPaused" name="i-lucide-play" class="size-4" aria-hidden="true" />
                <UIcon v-else name="i-lucide-pause" class="size-4" aria-hidden="true" />
              </button>
            </div>

            <div class="home-actions home-direct-import">
              <span>{{ t('home.ecosystem.directImport') }}</span>
              <router-link
                v-if="!hideCcsImport"
                :to="isAuthenticated ? '/connect/cc-switch' : '/docs?page=agent-setup#site-ccswitch-workflow'"
                data-testid="home-direct-import-ccswitch"
                class="home-secondary-button"
              >
                <AgentBrandIcon icon-key="ccswitch" size="sm" />
                <span>CC Switch</span>
              </router-link>
              <router-link
                :to="isAuthenticated ? '/connect/magpie' : '/docs?page=agent-setup'"
                data-testid="home-direct-import-magpie"
                class="home-secondary-button"
              >
                <AgentBrandIcon icon-key="magpie" size="sm" />
                <span>magpie</span>
              </router-link>
            </div>
          </div>

          <div v-if="stats.length" data-home-reveal class="home-stats home-reveal-later">
            <h3 class="home-stats-title">{{ t('home.stats.title') }}</h3>
            <ul data-testid="home-stats" class="home-stat-list">
              <li v-for="stat in stats" :key="stat.key">
                <span data-stat-value>{{ stat.value }}</span>
                <span data-stat-label>{{ stat.label }}</span>
              </li>
            </ul>
          </div>

          <details v-if="plazaPricingRows.length" class="home-pricing" data-testid="home-pricing-preview">
            <summary>{{ t('home.pricing.title') }}</summary>
            <p>{{ t('home.pricing.subtitle') }}</p>
            <div class="home-pricing-scroll">
              <table>
                <thead>
                  <tr>
                    <th scope="col">{{ t('home.pricing.model') }}</th>
                    <th scope="col">{{ t('home.pricing.input') }}</th>
                    <th scope="col" class="home-pricing-cache">{{ t('home.pricing.cacheRead') }}</th>
                    <th scope="col">{{ t('home.pricing.output') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in plazaPricingRows" :key="row.name">
                    <th scope="row">
                      <PlatformIcon :platform="row.platform" size="sm" aria-hidden="true" />
                      <span>{{ row.name }}</span>
                    </th>
                    <td>{{ row.inputPerMillion }}</td>
                    <td class="home-pricing-cache">{{ row.cacheReadPerMillion }}</td>
                    <td>{{ row.outputPerMillion }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </details>
        </div>
      </section>

      <section
        id="home-quickstart"
        class="home-chapter home-quickstart"
        data-testid="home-quickstart"
        data-home-chapter
        tabindex="-1"
        aria-labelledby="home-quickstart-title"
      >
        <div class="home-chapter-inner home-quick-layout">
          <div data-home-reveal class="home-section-copy">
            <p class="home-eyebrow">{{ t('home.chapters.quickStart') }}</p>
            <h2 id="home-quickstart-title" class="home-section-title">{{ t('home.quickStart.title') }}</h2>
            <p class="home-section-description">{{ t('home.quickStart.description') }}</p>
            <ol class="home-steps">
              <li v-for="(step, index) in quickStartSteps" :key="step.title">
                <span class="home-step-number" aria-hidden="true">{{ index + 1 }}</span>
                <div>
                  <h3>{{ step.title }}</h3>
                  <p>{{ step.description }}</p>
                </div>
              </li>
            </ol>
            <div class="home-actions">
              <UButton data-testid="home-key-action" :to="keyAction.to" class="home-primary-button">
                {{ keyAction.label }}
              </UButton>
              <UButton
                data-testid="home-docs-link"
                :to="docsLink.to"
                :target="docsLink.external ? '_blank' : undefined"
                :rel="docsLink.external ? 'noopener noreferrer' : undefined"
                color="neutral"
                variant="ghost"
                class="home-secondary-button"
              >{{ t('home.quickStart.request.docs') }}</UButton>
            </div>
          </div>

          <div data-home-reveal class="home-code home-reveal-later">
            <div class="home-code-title">
              <Icon name="terminal" size="sm" aria-hidden="true" />
              {{ t('home.chapters.requestExample') }}
            </div>
            <div class="home-code-block">
              <div class="home-code-toolbar">
                <span>Base URL</span>
                <UButton
                  data-testid="home-copy-base-url"
                  size="xs"
                  color="neutral"
                  variant="ghost"
                  :icon="copiedField === 'baseUrl' ? 'i-lucide-check' : 'i-lucide-copy'"
                  :aria-label="copiedField === 'baseUrl' ? t('common.copied') : t('common.copy')"
                  @click="copyExample('baseUrl', sdkBaseUrl)"
                >
                  <span aria-live="polite">{{ copiedField === 'baseUrl' ? t('common.copied') : t('common.copy') }}</span>
                </UButton>
              </div>
              <pre data-testid="home-base-url-example"><code>{{ sdkBaseUrl }}</code></pre>
            </div>
            <div class="home-code-block">
              <div class="home-code-toolbar">
                <div role="group" :aria-label="t('home.quickStart.request.protocolLabel')" class="home-code-options" data-testid="home-code-protocols">
                  <button
                    v-for="protocol in codeProtocols"
                    :key="protocol.id"
                    :data-testid="`home-code-proto-${protocol.id}`"
                    :aria-pressed="activeCodeProtocol === protocol.id"
                    type="button"
                    @click="activeCodeProtocol = protocol.id"
                  >{{ protocol.label }}</button>
                </div>
                <button
                  v-if="activeProtocolEndpointUrl"
                  type="button"
                  data-testid="home-code-endpoint-copy"
                  :aria-label="copiedField === 'endpoint' ? t('common.copied') : t('home.quickStart.request.copyEndpoint')"
                  class="home-code-endpoint"
                  @click="copyExample('endpoint', activeProtocolEndpointUrl)"
                >
                  <span class="min-w-0 wrap-anywhere">{{ activeProtocolEndpointPath }}</span>
                  <Icon :name="copiedField === 'endpoint' ? 'check' : 'copy'" size="xs" class="shrink-0" aria-hidden="true" />
                </button>
              </div>
              <div class="home-code-toolbar">
                <div role="group" :aria-label="t('home.quickStart.request.languageLabel')" class="home-code-options" data-testid="home-code-languages">
                  <button
                    v-for="language in codeLanguages"
                    :key="language.id"
                    :data-testid="`home-code-lang-${language.id}`"
                    :aria-pressed="activeCodeLang === language.id"
                    type="button"
                    @click="activeCodeLang = language.id"
                  >{{ language.label }}</button>
                </div>
                <UButton
                  data-testid="home-copy-request"
                  size="xs"
                  color="neutral"
                  variant="ghost"
                  :icon="copiedField === 'request' ? 'i-lucide-check' : 'i-lucide-copy'"
                  :aria-label="copiedField === 'request' ? t('common.copied') : t('common.copy')"
                  @click="copyExample('request', requestExample)"
                >
                  <span aria-live="polite">{{ copiedField === 'request' ? t('common.copied') : t('common.copy') }}</span>
                </UButton>
              </div>
              <pre data-testid="home-request-example"><code>{{ requestExample }}</code></pre>
            </div>
          </div>
        </div>
      </section>

      <section
        id="home-tools"
        class="home-chapter home-tools"
        data-testid="home-agent-setup"
        data-home-chapter
        tabindex="-1"
        aria-labelledby="home-agent-setup-title"
      >
        <div class="home-chapter-inner">
          <div data-home-reveal class="home-tools-heading">
            <div class="home-section-copy">
              <p class="home-eyebrow">{{ t('home.chapters.tools') }}</p>
              <h2 id="home-agent-setup-title" class="home-section-title">{{ t('home.agentSetup.title') }}</h2>
              <p class="home-section-description">{{ t('home.agentSetup.description') }}</p>
            </div>
            <UButton
              data-testid="home-agent-setup-all"
              to="/docs?page=agent-setup"
              color="neutral"
              variant="outline"
              class="home-secondary-button"
            >{{ t('home.agentSetup.viewAll') }}</UButton>
          </div>

          <ul data-home-reveal class="home-agent-list home-reveal-later">
            <li v-for="agent in homeAgentHighlights" :key="agent.id">
              <router-link
                :to="{ path: '/docs', query: { page: 'agent-setup', agent: agent.id } }"
                :data-testid="`home-agent-card-${agent.id}`"
                class="home-agent-card"
              >
                <span class="home-agent-icon">
                  <AgentBrandIcon :icon-key="agent.iconKey" :platform="agent.platform" size="md" />
                </span>
                <span class="home-agent-details">
                  <span class="home-agent-name">{{ agent.name }}</span>
                  <span class="home-agent-summary">{{ agent.summary }}</span>
                </span>
                <span v-if="agent.openSource" class="home-project-badge">{{ t('home.agentSetup.openSource') }}</span>
              </router-link>
            </li>
          </ul>

          <div data-home-reveal class="home-ccs home-reveal-later">
            <div class="home-connect-icons">
              <AgentBrandIcon v-if="!hideCcsImport" icon-key="ccswitch" size="sm" />
              <AgentBrandIcon icon-key="magpie" size="sm" />
            </div>
            <p>{{ hideCcsImport ? t('home.ecosystem.directImport') : t('home.agentSetup.ccSwitchStrip') }}</p>
            <div v-if="isAuthenticated || !hideCcsImport" class="home-connect-actions">
              <UButton
                v-if="isAuthenticated"
                data-testid="home-agent-setup-magpie"
                to="/connect/magpie"
                color="neutral"
                variant="outline"
                class="home-secondary-button"
              >{{ t('home.agentSetup.openMagpieConnect') }}</UButton>
              <UButton
                v-if="!hideCcsImport"
                data-testid="home-agent-setup-ccs"
                to="/docs?page=agent-setup#site-ccswitch-workflow"
                color="neutral"
                variant="outline"
                class="home-secondary-button"
              >{{ t('home.agentSetup.openCcSwitchGuide') }}</UButton>
            </div>
          </div>
        </div>
      </section>
    </main>

    <!-- Footer -->
    <footer class="home-footer relative z-10 border-t border-default px-5 py-10 sm:px-8">
      <div class="mx-auto max-w-6xl text-center">
        <LegalFooterLinks />
        <p v-if="subsiteFooterText" data-testid="home-subsite-footer" class="mt-3 wrap-anywhere">
          {{ subsiteFooterText }}
        </p>
        <p v-if="subsiteContactUrl" class="mt-2">
          <a
            :href="subsiteContactUrl"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="home-subsite-contact"
            class="underline decoration-current/45 underline-offset-4 transition-colors hover:text-primary"
          >{{ t('common.contactSupport') }}</a>
        </p>
        <p v-else-if="subsiteContactText" data-testid="home-subsite-contact-text" class="mt-2 wrap-anywhere">
          {{ t('common.contactSupport') }}: <span class="font-medium text-default select-all">{{ subsiteContactText }}</span>
        </p>
        <p v-if="docUrl" class="mt-2">
          <router-link
            v-if="!docsLink.external"
            :to="docsLink.to"
            class="underline decoration-current/45 underline-offset-4 transition-colors hover:text-primary"
          >{{ t('home.docs') }}</router-link>
          <a
            v-else
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="underline decoration-current/45 underline-offset-4 transition-colors hover:text-primary"
          >{{ t('home.docs') }}</a>
        </p>
        <p class="home-footer-copyright">
          <template v-if="isSubsite">&copy; {{ currentYear }} {{ siteName }}</template>
          <template v-else>© 2026 MENGHUAN CLOUD LLC</template>
        </p>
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
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import AgentBrandIcon from '@/components/docs/AgentBrandIcon.vue'
import LegalFooterLinks from '@/components/legal/LegalFooterLinks.vue'
import HomeGatewayArt from '@/components/home/HomeGatewayArt.vue'
import { hasUnsafeControlOrBackslash, sanitizeHttpsUrl, sanitizeSupportContactText, sanitizeUrl } from '@/utils/url'
import { sanitizeHtml } from '@/utils/sanitize'
import { INTERNAL_DOCS_URL, resolveDocsUrl } from '@/utils/docsUrl'
import { publicHomepage } from '@/data/publicSeo'
import { apiSiteRoot } from '@/utils/apiBaseUrl'
import { resolveEffectiveApiBaseUrl, resolveSiteDisplayName } from '@/utils/siteBrand'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { formatCurrency, formatNumber } from '@/utils/format'
import { getModelPlaza, type ModelPlazaResponse } from '@/api/modelPlaza'
import { getHomeAgentHighlights } from '@/data/homeAgentHighlights'
import type { GroupPlatform } from '@/types'

const i18nContext = useI18n()
const t = i18nContext.t
const activeLocale = computed(() => i18nContext.locale?.value || 'zh')
const { chapterList, activeChapter, goToChapter, onChapterWheel } = useHomeChapters()

const chapters = computed(() => [
  { id: 'home-intro', label: t('home.chapters.intro') },
  { id: 'home-models', label: t('home.chapters.models') },
  { id: 'home-quickstart', label: t('home.chapters.quickStart') },
  { id: 'home-tools', label: t('home.chapters.tools') },
])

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
const homeSeo = computed(() => publicHomepage(siteName.value))
const usePublicSeoCopy = computed(() => !isSubsite.value && !hasHomeContent.value &&
  activeLocale.value.startsWith('zh') && modelPlazaEnabled.value && appStore.cachedPublicSettings?.model_plaza_require_auth !== true)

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

// Hero copy: the product promise is the heading, and the admin-configured subtitle carries the
// detail. When the subtitle repeats the promise verbatim (a copy/paste in site settings), fall
// back to the generic one-liner instead of printing the same sentence twice.
const heroDescription = computed(() => {
  const subtitle = appStore.cachedPublicSettings?.site_subtitle?.trim()
  if (subtitle && subtitle !== t('home.heroSubtitle') && subtitle !== t('auth.defaultSubtitle')) return subtitle
  return t('home.heroDescription')
})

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

const quickStartSteps = computed(() => [
  { title: t('home.quickStart.createKey.title'), description: t('home.quickStart.createKey.description') },
  { title: t('home.quickStart.config.title'), description: t('home.quickStart.config.description') },
  { title: t('home.quickStart.request.title'), description: t('home.quickStart.request.description') },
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
const sdkBaseUrl = computed(() => (endpointBase.value ? `${endpointBase.value}/v1` : ''))
const homeAgentHighlights = computed(() => getHomeAgentHighlights(activeLocale.value, endpointBase.value || 'http://localhost'))
const clientScrollPaused = ref(false)

type HomeClient = { id: string; guideId: string; name: string; iconKey: string; platform?: GroupPlatform }

const homeClientRows = computed(() => {
  const guides = new Map<string, Pick<HomeClient, 'name' | 'iconKey' | 'platform'>>([
    ...homeAgentHighlights.value,
    { id: 'cursor', name: 'Cursor', iconKey: 'cursor' },
    { id: 'claude-desktop', name: 'Claude Desktop', iconKey: 'anthropic', platform: 'anthropic' as const },
    { id: 'chatbox', name: 'Chatbox', iconKey: 'chatbox' },
    { id: 'kelivo', name: 'Kelivo', iconKey: 'kelivo' },
    { id: 'rikkahub', name: 'RikkaHub', iconKey: 'rikkahub' },
    { id: 'cherry-studio-mobile', name: 'Cherry Studio Mobile', iconKey: 'cherry-studio' },
  ].map(guide => [guide.id, guide]))
  const clients = (ids: string[]): HomeClient[] => ids.flatMap(id => {
    const guide = guides.get(id)
    return guide ? [{ id, guideId: id, name: guide.name, iconKey: guide.iconKey, platform: guide.platform }] : []
  })

  return [
    {
      id: 'coding',
      label: 'home.ecosystem.coding',
      items: [
        ...clients(['codex', 'claude-code']),
        { id: 'deepseek-harness', guideId: 'ccswitch-ecosystem', name: 'DeepSeek Harness', iconKey: 'deepseek-harness' },
        { id: 'pi', guideId: 'ccswitch-ecosystem', name: 'Pi', iconKey: 'pi' },
        ...clients(['gemini-cli', 'opencode', 'grok-build', 'openclaw']),
      ],
    },
    {
      id: 'apps',
      label: 'home.ecosystem.apps',
      items: clients(['cursor', 'vscode', 'claude-desktop', 'chatbox', 'kelivo', 'rikkahub', 'cherry-studio-mobile']),
    },
  ] satisfies { id: string; label: string; items: HomeClient[] }[]
})

// Model plaza doubles as the public source for model/platform counts. It is only fetched when
// the feature is on and anonymous visitors are allowed to read it; any failure simply hides the
// figures instead of inventing them.
const plaza = ref<ModelPlazaResponse | null>(null)
let plazaRequested = false

async function loadPlazaStats() {
  if (plazaRequested || !modelPlazaEnabled.value) return
  if (!isAuthenticated.value && modelPlazaRequiresAuth.value) return
  plazaRequested = true
  try {
    plaza.value = await getModelPlaza()
  } catch {
    plaza.value = null
  }
}

const plazaTotals = computed(() => {
  const models = new Set<string>()
  const platforms = new Set<string>()
  const groups = plaza.value?.groups ?? []
  for (const group of groups) {
    if (group.platform) platforms.add(group.platform)
    for (const model of group.models ?? []) {
      if (model.name) models.add(model.name)
    }
  }
  return { models: models.size, platforms: platforms.size, groups: groups.length }
})

const exampleModelId = computed(() => {
  for (const group of plaza.value?.groups ?? []) {
    const model = group.models?.[0]?.name
    if (model) return model
  }
  return 'YOUR_MODEL_ID'
})

interface HomeStat {
  key: 'models' | 'platforms' | 'groups' | 'balance' | 'requests' | 'uptime'
  label: string
  value: string
}

const stats = computed<HomeStat[]>(() => {
  // Demo-stage showcase figures; replace with an approved live source before production.
  const items: HomeStat[] = [
    { key: 'requests', label: t('home.stats.requests'), value: t('home.stats.requestsValue') },
    { key: 'uptime', label: t('home.stats.uptime'), value: t('home.stats.uptimeValue') },
  ]
  if (plaza.value) {
    items.push(
      { key: 'models', label: t('home.stats.models'), value: formatNumber(plazaTotals.value.models) },
      { key: 'platforms', label: t('home.stats.platforms'), value: formatNumber(plazaTotals.value.platforms) },
    )
    if (isAuthenticated.value) {
      items.push({ key: 'groups', label: t('home.stats.groups'), value: formatNumber(plazaTotals.value.groups) })
    }
  }
  const balance = authStore.user?.balance
  if (isAuthenticated.value && typeof balance === 'number') {
    items.push({ key: 'balance', label: t('home.stats.balance'), value: formatCurrency(balance) })
  }
  return items
})

interface HomePricingRow {
  name: string
  platform: GroupPlatform
  inputRaw: number
  inputPerMillion: string
  cacheReadPerMillion: string
  outputPerMillion: string
}

function formatMillionPrice(
  perToken: number | null | undefined,
  multiplier: number,
  currency?: 'USD' | 'CNY',
): string {
  if (perToken == null || !Number.isFinite(perToken) || perToken < 0) return '—'
  const sym = currency === 'CNY' ? '¥' : '$'
  const perMillion = perToken * 1_000_000 * multiplier
  if (perMillion === 0) return `${sym}0.00`
  if (perMillion >= 0.1) return `${sym}${perMillion.toFixed(2)}`
  if (perMillion >= 0.01) return `${sym}${perMillion.toFixed(3).replace(/0$/, '')}`
  return `${sym}${perMillion.toFixed(4).replace(/0+$/, '').replace(/\.$/, '.00')}`
}

const plazaPricingRows = computed<HomePricingRow[]>(() => {
  const groups = plaza.value?.groups ?? []
  if (!groups.length) return []
  const bestByModel = new Map<string, HomePricingRow>()
  for (const group of groups) {
    const mult = Number(group.user_rate_multiplier ?? group.rate_multiplier ?? 1)
    if (!Number.isFinite(mult) || mult <= 0) continue
    for (const model of group.models ?? []) {
      const inputToken = model.pricing?.input_price ?? model.official_pricing?.input_price ?? null
      const outputToken = model.pricing?.output_price ?? model.official_pricing?.output_price ?? null
      const cacheToken = model.pricing?.cache_read_price ?? model.official_pricing?.cache_read_price ?? null
      if (inputToken == null || outputToken == null || !Number.isFinite(inputToken) || !Number.isFinite(outputToken)) {
        continue
      }
      const effectiveInput = inputToken * mult
      const prev = bestByModel.get(model.name)
      if (!prev || effectiveInput < prev.inputRaw) {
        const plat = (model.platform || group.platform || 'openai') as GroupPlatform
        const currency: 'USD' | 'CNY' =
          (model.pricing_currency ?? model.pricing?.pricing_currency) === 'CNY' ? 'CNY' : 'USD'
        bestByModel.set(model.name, {
          name: model.name,
          platform: plat,
          inputRaw: effectiveInput,
          inputPerMillion: formatMillionPrice(inputToken, mult, currency),
          cacheReadPerMillion: formatMillionPrice(cacheToken, mult, currency),
          outputPerMillion: formatMillionPrice(outputToken, mult, currency),
        })
      }
    }
  }
  return Array.from(bestByModel.values()).slice(0, 8)
})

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

const activeProtocolModelId = computed(() => {
  const protocol = activeCodeProtocol.value
  if (protocol === 'openai') return exampleModelId.value
  for (const group of plaza.value?.groups ?? []) {
    for (const model of group.models ?? []) {
      const platform = (model.platform || group.platform || '').toLowerCase()
      if (platform === protocol && model.name) return model.name
    }
  }
  return 'YOUR_MODEL_ID'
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

// Copy feedback lives on the button itself (icon + label) so it is visible without a toast in
// the corner; useClipboard also surfaces the site's standard success toast.
const { copyToClipboard } = useClipboard()
const copiedField = ref<'' | 'baseUrl' | 'request' | 'endpoint'>('')
let copiedTimer: ReturnType<typeof setTimeout> | null = null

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

  void loadPlazaStats()
})

// Settings and authentication may change after mount.
watch(showModelPlazaEntry, (visible) => {
  if (visible) void loadPlazaStats()
})
</script>

<style scoped>
.home-page {
  --home-bg: #080b11;
  --home-surface: #101722;
  --home-surface-raised: #151e2b;
  --home-ink: #f1f5ff;
  --home-muted: #aebbd1;
  --home-line: rgb(159 184 219 / 20%);
  --home-accent: #90c3ff;
  --home-button: #b3d5ff;
  --home-button-ink: #081729;
  --home-gutter: clamp(1.25rem, 6vw, 6rem);
  --home-header-height: 4.5rem;
  background: var(--home-bg);
  color: var(--home-ink);
}

.home-page--light {
  --home-bg: #f1f5fb;
  --home-surface: #f8faff;
  --home-surface-raised: #fff;
  --home-ink: #14233a;
  --home-muted: #4c5c73;
  --home-line: rgb(47 76 118 / 21%);
  --home-accent: #17569b;
  --home-button: #174f93;
  --home-button-ink: #fff;
}

.home-page :is(a, button):focus-visible {
  outline: 2px solid var(--home-accent);
  outline-offset: 4px;
}

.home-topbar {
  position: fixed;
  inset: 0 0 auto;
  z-index: 30;
  border-bottom: 1px solid var(--home-line);
  background: color-mix(in srgb, var(--home-bg) 86%, transparent);
  backdrop-filter: blur(16px);
}
.home-topbar-inner {
  display: flex;
  min-height: var(--home-header-height);
  max-width: 100rem;
  margin-inline: auto;
  padding-inline: var(--home-gutter);
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}
.home-brand, .home-topbar-actions, .home-topbar-links {
  display: flex;
  align-items: center;
  gap: .6rem;
}
.home-brand {
  min-width: 0;
  font-size: .95rem;
  font-weight: 700;
}
.home-brand img {
  width: 2.15rem;
  height: 2.15rem;
  flex: none;
  border-radius: .55rem;
  object-fit: contain;
}
.home-brand span {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.home-topbar-links {
  gap: clamp(1rem, 2.6vw, 2.65rem);
  font-size: .9rem;
  white-space: nowrap;
  color: var(--home-muted);
}
.home-topbar-links a {
  position: relative;
  padding-block: .65rem;
}
.home-topbar-links a:is([aria-current], :hover) { color: var(--home-ink); }
.home-topbar-links a[aria-current]::after {
  position: absolute;
  inset: auto 0 0;
  height: 1px;
  background: var(--home-accent);
  content: '';
}
.home-topbar-actions { flex: none; }
.home-topbar-utility {
  display: grid;
  width: 2.2rem;
  height: 2.2rem;
  place-items: center;
  border-radius: 50%;
  color: var(--home-muted);
}
.home-topbar-utility:hover { background: var(--home-surface-raised); color: var(--home-ink); }
.home-theme-button { color: var(--home-muted); }
.home-theme-button:hover { background: var(--home-surface-raised); color: var(--home-ink); }
.home-header-cta {
  min-height: 2.5rem;
  padding-inline: 1.1rem;
  border-radius: 999px;
  background: var(--home-surface-raised);
  color: var(--home-ink);
  box-shadow: inset 0 0 0 1px var(--home-line);
  white-space: nowrap;
}
.home-header-cta:hover { background: var(--home-surface); color: var(--home-ink); }

.home-chapter-nav {
  position: fixed;
  z-index: 20;
  inset: 50% 1.2rem auto auto;
  display: grid;
  transform: translateY(-50%);
}
.home-chapter-nav a {
  position: relative;
  display: grid;
  width: 2.25rem;
  height: 2.25rem;
  place-items: center;
  border-radius: 50%;
}
.home-chapter-dot {
  display: block;
  width: .55rem;
  height: .55rem;
  border: 1px solid var(--home-muted);
  border-radius: 50%;
  background: var(--home-bg);
}
.home-chapter-nav a[aria-current] .home-chapter-dot {
  border-color: var(--home-accent);
  background: var(--home-accent);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--home-accent) 20%, transparent);
}
.home-chapter-label {
  position: absolute;
  right: calc(100% + .3rem);
  width: max-content;
  padding: .3rem .65rem;
  border: 1px solid var(--home-line);
  border-radius: .45rem;
  background: var(--home-surface);
  opacity: 0;
  font-size: .85rem;
  pointer-events: none;
}
.home-chapter-nav a:is(:hover, :focus-visible) .home-chapter-label { opacity: 1; }

.home-chapter {
  position: relative;
  display: grid;
  min-height: 100svh;
  padding: calc(var(--home-header-height) + 1.65rem) var(--home-gutter) 2.15rem;
  align-items: center;
  border-bottom: 1px solid var(--home-line);
  isolation: isolate;
}
.home-chapter:focus { outline: none; }
.home-chapter-inner {
  position: relative;
  width: 100%;
  max-width: 77rem;
  margin-inline: auto;
  min-width: 0;
}
.home-hero {
  --home-hero-muted: #c3cfe1;
  overflow: clip;
  background: #080e18;
  padding-bottom: 5rem;
  color: #f2f6ff;
}
.home-hero-copy { max-width: 47rem; }
.home-eyebrow {
  margin: 0 0 1.25rem;
  color: var(--home-accent);
  font-size: .875rem;
  font-weight: 700;
  letter-spacing: .085em;
}
.home-hero .home-eyebrow { color: #9bcaff; }
.home-hero-title, .home-section-title {
  margin: 0;
  font-weight: 700;
  line-height: 1.12;
  letter-spacing: -.04em;
  text-wrap: balance;
}
.home-hero-title {
  font-size: clamp(3.1rem, 6vw, 6.05rem);
  letter-spacing: -.052em;
}
.home-hero-title span { display: block; color: #a4ccff; }
.home-hero-description, .home-section-description {
  margin: 1.35rem 0 0;
  max-width: 37rem;
  color: var(--home-muted);
  font-size: clamp(1rem, 1.45vw, 1.1875rem);
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.home-hero-description { color: var(--home-hero-muted); }
.home-section-title { font-size: clamp(2.25rem, 4.45vw, 4.25rem); }
.home-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: .7rem;
  margin-top: 1.75rem;
}
.home-primary-button, .home-secondary-button {
  min-height: 2.7rem;
  justify-content: center;
  padding-inline: 1.15rem;
  border-radius: .6rem;
  font-size: .9rem;
}
.home-primary-button {
  background: var(--home-button);
  color: var(--home-button-ink);
}
.home-primary-button:hover {
  background: color-mix(in srgb, var(--home-button) 87%, var(--home-bg));
  color: var(--home-button-ink);
}
.home-secondary-button {
  background: transparent;
  color: var(--home-ink);
  box-shadow: inset 0 0 0 1px var(--home-line);
}
.home-secondary-button:hover { background: var(--home-surface-raised); color: var(--home-ink); }
.home-hero .home-primary-button { --home-button: #b3d5ff; --home-button-ink: #081729; }
.home-hero .home-secondary-button {
  --home-ink: #edf5ff;
  --home-line: rgb(187 213 247 / 32%);
  --home-surface-raised: #15283e;
}
@media (max-width: 640px) {
  .home-hero .home-secondary-button:not(:hover) { background: rgb(8 14 24 / 72%); }
}
.home-direct-import {
  margin-top: 1rem;
  color: var(--home-muted);
  font-size: .875rem;
}
.home-direct-import .home-secondary-button {
  display: inline-flex;
  align-items: center;
  gap: .5rem;
  padding-inline: .8rem;
}
.home-next-chapter {
  position: absolute;
  top: calc(100% + clamp(1.25rem, 5vh, 3.25rem));
  left: 0;
  display: inline-flex;
  align-items: center;
  gap: .65rem;
  color: var(--home-hero-muted);
  font-size: .875rem;
}
.home-next-chapter:hover { color: #fff; }
.home-scroll-mark {
  display: grid;
  width: .9rem;
  height: 1.4rem;
  place-items: start center;
  padding-top: .25rem;
  border: 1px solid #80a7d5;
  border-radius: 1rem;
}
.home-scroll-mark::before {
  width: 2px;
  height: .35rem;
  border-radius: 2px;
  background: #a4ccff;
  content: '';
}

.home-models {
  background: radial-gradient(ellipse at 75% 30%, color-mix(in srgb, var(--home-accent) 12%, transparent), transparent 52%), var(--home-bg);
}
.home-quick-layout {
  display: grid;
  grid-template-columns: minmax(0, .82fr) minmax(0, 1.18fr);
  align-items: center;
  gap: clamp(2rem, 5vw, 5rem);
}
.home-code {
  overflow: hidden;
  border: 1px solid var(--home-line);
  border-radius: 1rem;
  background: var(--home-surface);
}
.home-ecosystem-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  justify-content: space-between;
  gap: 1.25rem;
}
.home-client-rail {
  --home-client-gap: .65rem;
  display: grid;
  gap: .7rem;
  margin-top: clamp(1.35rem, 4vh, 2.4rem);
  padding: .9rem 0 .45rem;
  border-block: 1px solid var(--home-line);
  background: linear-gradient(90deg, transparent, color-mix(in srgb, var(--home-accent) 6%, transparent), transparent);
}
.home-client-viewport { min-width: 0; overflow: clip; }
.home-client-track { display: flex; width: max-content; }
.home-client-items {
  display: flex;
  flex: 1 0 auto;
  justify-content: space-between;
  gap: var(--home-client-gap);
  margin: 0;
  padding: .2rem var(--home-client-gap) .2rem 0;
  list-style: none;
}
.home-client-link {
  display: flex;
  min-height: 2.9rem;
  align-items: center;
  gap: .55rem;
  padding: .5rem .8rem;
  border: 1px solid var(--home-line);
  border-radius: .65rem;
  background: var(--home-surface-raised);
  color: var(--home-ink);
  font-size: .875rem;
  font-weight: 600;
  white-space: nowrap;
}
.home-client-link:is(:hover, :focus-visible) {
  border-color: var(--home-accent);
  color: var(--home-accent);
}
.home-client-link:focus-visible, .home-client-scroll-toggle:focus-visible {
  outline: 2px solid var(--home-accent);
  outline-offset: -3px;
}
.home-client-scroll-toggle {
  display: grid;
  width: 2rem;
  height: 2rem;
  place-items: center;
  justify-self: end;
  border-radius: .35rem;
  color: var(--home-muted);
}
.home-client-scroll-toggle:hover, .home-client-scroll-toggle[aria-pressed='true'] {
  background: var(--home-surface-raised);
  color: var(--home-accent);
}
@media (min-width: 900px) and (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) {
  .home-client-viewport { mask-image: linear-gradient(90deg, transparent, black 3.5%, black 96.5%, transparent); }
  .home-client-track {
    min-width: 200%;
    animation: home-client-scroll 38s linear infinite;
  }
  .home-client-viewport--reverse .home-client-track {
    animation-direction: reverse;
    animation-duration: 44s;
  }
  .home-client-viewport:is(:hover, :focus-within) .home-client-track,
  [data-scroll-paused] .home-client-track { animation-play-state: paused; }
  .home-client-viewport:has(:focus-visible) {
    overflow-x: auto;
    mask-image: none;
  }
  .home-client-viewport:has(:focus-visible) .home-client-track {
    min-width: 0;
    animation: none;
  }
  .home-client-viewport:has(:focus-visible) .home-client-items--duplicate { display: none; }
}
@keyframes home-client-scroll {
  to { transform: translateX(-50%); }
}
@media (max-width: 899px), (hover: none), (pointer: coarse), (prefers-reduced-motion: reduce) {
  .home-client-viewport {
    overflow-x: auto;
    overscroll-behavior-inline: contain;
    scrollbar-width: thin;
  }
  .home-client-items--duplicate, .home-client-scroll-toggle { display: none; }
}
.home-stats {
  margin-top: clamp(1.75rem, 5vh, 3.2rem);
  border-top: 1px solid var(--home-line);
  padding-top: 1.2rem;
}
.home-stats-title {
  margin: 0 0 .8rem;
  color: var(--home-muted);
  font-size: .875rem;
  font-weight: 600;
}
.home-stat-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(8.5rem, 1fr));
  gap: .75rem;
  margin: 0;
  padding: 0;
  list-style: none;
}
.home-stat-list li {
  display: flex;
  min-width: 0;
  flex-direction: column;
  align-items: flex-start;
  padding: .65rem .9rem;
  border-left: 1px solid var(--home-line);
}
.home-stat-list [data-stat-value] {
  color: var(--home-accent);
  font-size: clamp(1.45rem, 3vw, 2.4rem);
  font-weight: 650;
  font-variant-numeric: tabular-nums;
  line-height: 1.15;
  overflow-wrap: anywhere;
}
.home-stat-list [data-stat-label] { margin-top: .3rem; color: var(--home-muted); font-size: .875rem; }
.home-pricing { margin-top: 1.2rem; border-top: 1px solid var(--home-line); }
.home-pricing summary { padding-block: .8rem; color: var(--home-accent); cursor: pointer; }
.home-pricing summary:focus-visible { outline: 2px solid var(--home-accent); }
.home-pricing p { margin: 0 0 .6rem; color: var(--home-muted); font-size: .875rem; }
.home-pricing-scroll { overflow-x: auto; }
.home-pricing table { width: 100%; border-collapse: collapse; font-size: .875rem; }
.home-pricing :is(th, td) {
  padding: .55rem .75rem;
  border-bottom: 1px solid var(--home-line);
  text-align: right;
}
.home-pricing th:first-child { text-align: left; overflow-wrap: anywhere; }
.home-pricing tbody th > :first-child { display: inline-block; margin-right: .4rem; }
.home-pricing td { white-space: nowrap; font-variant-numeric: tabular-nums; }
@media (max-width: 540px) {
  .home-pricing :is(th, td) { padding-inline: .35rem; }
  .home-pricing-cache { display: none; }
}

.home-quickstart {
  background: radial-gradient(ellipse at 15% 85%, color-mix(in srgb, var(--home-accent) 9%, transparent), transparent 53%), var(--home-bg);
}
.home-quick-layout { grid-template-columns: minmax(0, 1fr) minmax(0, 1.12fr); }
.home-steps {
  margin: 1.45rem 0 0;
  padding: 0;
  list-style: none;
}
.home-steps li {
  display: grid;
  grid-template-columns: 1.65rem minmax(0, 1fr);
  align-items: start;
  gap: .7rem;
  padding: .65rem 0;
  border-bottom: 1px solid var(--home-line);
}
.home-step-number {
  display: grid;
  min-height: 1.65rem;
  place-items: center;
  border-radius: .4rem;
  background: color-mix(in srgb, var(--home-accent) 11%, transparent);
  color: var(--home-accent);
  font-size: .8rem;
  font-weight: 650;
}
.home-steps h3 { margin: 0 0 .2rem; font-size: 1rem; font-weight: 650; }
.home-steps p { margin: 0; color: var(--home-muted); font-size: 1rem; line-height: 1.5; }
.home-code-title, .home-code-toolbar {
  display: flex;
  min-height: 2.8rem;
  padding: .55rem 1rem;
  align-items: center;
  gap: .6rem;
  border-bottom: 1px solid var(--home-line);
}
.home-code-title {
  color: var(--home-ink);
  background: var(--home-surface-raised);
  font-size: .9rem;
  font-weight: 650;
}
.home-code-toolbar {
  flex-wrap: wrap;
  justify-content: space-between;
  color: var(--home-muted);
  font: .875rem var(--font-mono, monospace);
}
.home-code-options {
  display: flex;
  flex-wrap: wrap;
  gap: .25rem;
}
.home-code-options button, .home-code-endpoint {
  min-height: 2.25rem;
  padding: .25rem .45rem;
  border-radius: .4rem;
  font-size: .8125rem;
}
.home-code-options button:is([aria-pressed="true"], :hover), .home-code-endpoint:hover {
  color: var(--home-ink);
  background: var(--home-surface-raised);
}
.home-code-options button[aria-pressed="true"] {
  box-shadow: inset 0 -2px var(--home-accent);
}
.home-code-endpoint {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: .45rem;
  border: 1px solid var(--home-line);
  text-align: left;
}
.home-code-block + .home-code-block { border-top: 1px solid var(--home-line); }
.home-code pre {
  margin: 0;
  padding: 1rem;
  color: var(--home-accent);
  font: .875rem/1.65 var(--font-mono, monospace);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.home-tools {
  background: radial-gradient(ellipse at 70% 65%, color-mix(in srgb, var(--home-accent) 10%, transparent), transparent 63%), var(--home-bg);
}
.home-tools-heading {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1.2rem;
}
.home-tools-heading > :last-child { flex-shrink: 0; }
.home-agent-list {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: .8rem;
  margin: clamp(1.2rem, 4vh, 2rem) 0 0;
  padding: 0;
  list-style: none;
}
.home-agent-card {
  position: relative;
  display: flex;
  min-height: 5.25rem;
  height: 100%;
  padding: .85rem;
  align-items: center;
  gap: .7rem;
  border: 1px solid var(--home-line);
  border-radius: .7rem;
  background: var(--home-surface);
  transition: transform 180ms ease, border-color 180ms ease;
}
.home-agent-card:hover {
  transform: translateY(-2px);
  border-color: var(--home-accent);
}
.home-agent-icon {
  display: grid;
  width: 2.2rem;
  height: 2.2rem;
  flex: none;
  place-items: center;
  border: 1px solid var(--home-line);
  border-radius: .55rem;
  background: var(--home-surface-raised);
}
.home-agent-details { display: grid; min-width: 0; gap: .25rem; }
.home-agent-name { font-size: 1rem; font-weight: 650; }
.home-agent-summary {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  color: var(--home-muted);
  font-size: .875rem;
  line-height: 1.4;
}
.home-project-badge {
  align-self: start;
  margin-left: auto;
  padding: .15rem .35rem;
  border: 1px solid var(--home-line);
  border-radius: .35rem;
  color: var(--home-accent);
  font-size: .75rem;
  white-space: nowrap;
}
.home-ccs {
  display: flex;
  margin-top: 1.25rem;
  padding: .85rem 0 0;
  align-items: center;
  gap: .75rem;
  border-top: 1px solid var(--home-line);
  color: var(--home-muted);
}
.home-ccs p { flex: 1 1 14rem; margin: 0; font-size: .9rem; }
.home-connect-icons, .home-connect-actions {
  display: flex;
  align-items: center;
  gap: .5rem;
}
.home-connect-actions { flex-wrap: wrap; }

[data-home-motion] {
  --home-reveal-distance: clamp(1.85rem, 6vh, 3.5rem);
  --home-reveal-duration: 720ms;
  --home-reveal-interval: 65ms;
  --home-reveal-pause: 160ms;
}
.home-reveal-later { --home-reveal-offset: var(--home-reveal-pause); }
[data-home-reveal] > :nth-child(2) { --home-reveal-order: 1; }
[data-home-reveal] > :nth-child(3) { --home-reveal-order: 2; }
[data-home-reveal] > :nth-child(4) { --home-reveal-order: 3; }
[data-home-reveal] > :nth-child(n+5) { --home-reveal-order: 4; }
[data-home-motion] [data-home-reveal]:not([data-home-visible], :focus-within) > * {
  opacity: 0;
  translate: 0 var(--home-reveal-distance);
}
[data-home-motion] [data-home-visible] > * {
  transition: opacity var(--home-reveal-duration) cubic-bezier(.22, 1, .36, 1),
    translate var(--home-reveal-duration) cubic-bezier(.22, 1, .36, 1);
  transition-delay: calc(var(--home-reveal-offset, 0ms) + var(--home-reveal-order, 0) * var(--home-reveal-interval));
}
[data-home-motion] [data-home-reveal]:focus-within > * { transition-delay: 0ms; }

@media (max-width: 1100px) {
  .home-chapter-nav { right: .5rem; }
  .home-topbar-actions { gap: .25rem; }
  .home-project-badge { display: none; }
}
@media (min-width: 1101px) {
  .home-agent-list { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}
@media (max-width: 899px) {
  .home-topbar-links, .home-chapter-nav { display: none; }
  .home-chapter { min-height: auto; }
  .home-hero { min-height: 100svh; }
  .home-quick-layout { grid-template-columns: minmax(0, 1fr); }
  .home-agent-list { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 540px) {
  .home-page { --home-header-height: 4rem; }
  .home-topbar-inner { padding-inline: .75rem; gap: .5rem; }
  .home-topbar-utility { display: none; }
  .home-header-cta { padding-inline: .65rem; }
  .home-hero-title { font-size: clamp(2.45rem, 9.2vw, 3.25rem); }
  .home-tools-heading, .home-ccs { align-items: flex-start; flex-wrap: wrap; }
  .home-agent-list { grid-template-columns: minmax(0, 1fr); }
}
@media (prefers-reduced-motion: reduce) {
  [data-home-motion] {
    --home-reveal-distance: 0px;
    --home-reveal-duration: 240ms;
    --home-reveal-interval: 20ms;
    --home-reveal-pause: 65ms;
  }
  .home-agent-card { transition: none; }
  .home-agent-card:hover { transform: none; }
}

.home-footer { color: var(--ui-text-muted); font-size: .82rem; line-height: 1.8; }
.home-footer-copyright { margin-top: .7rem; color: var(--ui-text-dimmed); font-size: .75rem; }
</style>
