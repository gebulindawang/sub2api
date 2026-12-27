<template>
  <!-- 后台内嵌形态:?embedded=1 且已登录,套完整后台布局 -->
  <AppLayout v-if="isEmbedded">
    <ModelPlazaContent :response="data" :loading="loading" :error="loadFailed" @copy-model="copyToClipboard" embedded />
  </AppLayout>

  <!-- 独立形态:自带导航条(logo/站名 + 登录/回后台) -->
  <div v-else class="console-signal model-plaza-public min-h-dvh">
    <PlazaNavBar />
    <main class="mx-auto max-w-[1440px] px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
      <nav v-if="!appStore.isSubsite && familyLinks.length" :aria-label="t('modelPlaza.families')" class="mb-5 flex flex-wrap gap-2 text-sm">
        <RouterLink to="/model-plaza" class="rounded-md border border-default px-2 py-1" :aria-current="family ? undefined : 'page'">{{ t('modelPlaza.filters.all') }}</RouterLink>
        <RouterLink v-for="item in familyLinks" :key="item.id" :to="{ path: '/model-plaza', query: { family: item.id } }" class="rounded-md border border-default px-2 py-1" :aria-current="item.id === family?.id ? 'page' : undefined">{{ item.name }}</RouterLink>
      </nav>
      <ModelPlazaContent
        :response="filteredData"
        :initial-search="typeof route.query.q === 'string' ? route.query.q : ''"
        :loading="loading"
        :error="loadFailed"
        :title="pageTitle"
        :intro="pageIntro"
        @copy-model="copyToClipboard"
      />
      <nav v-if="!appStore.isSubsite" :aria-label="t('modelPlaza.resources')" class="mt-6 flex flex-wrap gap-4 text-sm">
        <RouterLink :to="{ path: '/docs', query: { page: family?.guide ?? 'models' } }" class="underline">{{ t('modelPlaza.integrationGuide') }}</RouterLink>
        <RouterLink to="/docs?page=pricing" class="underline">{{ t('modelPlaza.pricingGuide') }}</RouterLink>
      </nav>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { findModelFamily, modelFamilies, modelFamilyId, plazaFamilySeo, plazaSeo } from '@/data/publicSeo'
import '@/styles/console-signal.css'
import '@/styles/console-studio.css'
const AppLayout = defineAsyncComponent(() => import('@/components/layout/AppLayout.vue'))
import PlazaNavBar from '@/components/modelPlaza/PlazaNavBar.vue'
import ModelPlazaContent from '@/components/modelPlaza/ModelPlazaContent.vue'
import { getModelPlaza, type ModelPlazaResponse } from '@/api/modelPlaza'
import { applyRouteSeoMeta, resolveSeoImageUrl } from '@/router/seo'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'

const route = useRoute()
const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

// embedded=1 但未登录(如转发的链接)自动降级为独立形态。
const isEmbedded = computed(() => route.query.embedded === '1' && authStore.isAuthenticated)

const data = ref<ModelPlazaResponse | null>(null)
const loading = ref(true)
const loadFailed = ref(false)
const rawFamilyParam = computed(() => (typeof route.query.family === 'string' ? route.query.family.trim() : ''))
const family = computed(() => (appStore.isSubsite ? undefined : findModelFamily(rawFamilyParam.value)))
const familyLinks = computed(() => {
  const present = new Set(data.value?.groups.flatMap(group => group.models.map(model => modelFamilyId(model.name))))
  return modelFamilies.filter(item => present.has(item.id))
})
const filteredData = computed(() => {
  if (!family.value || !data.value) return data.value
  const id = family.value.id
  const groups = data.value.groups.map(group => ({ ...group, models: group.models.filter(model => modelFamilyId(model.name) === id) }))
    .filter(group => group.models.length > 0)
  return { ...data.value, groups }
})
const showSeoCopy = computed(() => !appStore.isSubsite && !appStore.cachedPublicSettings?.model_plaza_require_auth && locale.value.startsWith('zh'))
const pageTitle = computed(() => family.value ? family.value.name + ' · ' + t('modelPlaza.title') : showSeoCopy.value ? plazaSeo.heading : undefined)
const pageIntro = computed(() => showSeoCopy.value ? plazaSeo.intro : undefined)
const siteName = computed(() => {
  const resolved =
    appStore.effectiveSiteName ||
    (!appStore.isSubsite && authStore.isSubsiteUser ? authStore.user?.tenant_profile?.site_name || '' : '') ||
    appStore.siteName
  return resolved.trim() || 'AI API Gateway'
})
const siteLogo = computed(() =>
  appStore.effectiveSiteLogo ||
  (!appStore.isSubsite && authStore.isSubsiteUser ? authStore.user?.tenant_profile?.site_logo || '' : '') ||
  appStore.cachedPublicSettings?.site_logo ||
  appStore.siteLogo ||
  ''
)
const isPrivatePlaza = computed(() =>
  route.query.embedded === '1' ||
  appStore.cachedPublicSettings?.model_plaza_require_auth === true ||
  appStore.cachedPublicSettings?.backend_mode_enabled === true
)
const hasEmptyResolvedFamily = computed(() =>
  Boolean(family.value && !loading.value && data.value && filteredData.value && filteredData.value.groups.length === 0)
)

watch(
  [family, rawFamilyParam, isPrivatePlaza, hasEmptyResolvedFamily, showSeoCopy, siteName, siteLogo, () => appStore.isSubsite],
  () => {
    if (typeof document === 'undefined') return
    const brand = siteName.value
    const imageUrl = resolveSeoImageUrl(siteLogo.value)
    const defaultDesc = showSeoCopy.value
      ? plazaSeo.description
      : `浏览 ${brand} 模型广场：按平台与分组实时查看在线大语言模型、多模态与工具模型清单、上下文窗口及折后计费倍率，一键复制精确模型 ID。`

    if (isPrivatePlaza.value) {
      const title = `${t('modelPlaza.title')} - ${brand}`
      document.title = title
      applyRouteSeoMeta({ title, description: defaultDesc, indexable: false, siteName: brand })
      return
    }

    if (rawFamilyParam.value) {
      if (!family.value || hasEmptyResolvedFamily.value) {
        const title = `${t('modelPlaza.title')} - ${brand}`
        document.title = title
        applyRouteSeoMeta({ title, description: defaultDesc, indexable: false, siteName: brand })
        return
      }
      const familyMeta = plazaFamilySeo(family.value.name, brand)
      document.title = familyMeta.title
      applyRouteSeoMeta({
        title: familyMeta.title,
        description: familyMeta.description,
        canonicalPath: `/model-plaza?family=${encodeURIComponent(family.value.id)}`,
        indexable: true,
        siteName: brand,
        ogType: 'website',
        imageUrl,
      })
      return
    }

    const title = showSeoCopy.value ? `${plazaSeo.title} - ${brand}` : `${t('modelPlaza.title')} - ${brand}`
    document.title = title
    applyRouteSeoMeta({
      title,
      description: defaultDesc,
      canonicalPath: '/model-plaza',
      indexable: true,
      siteName: brand,
      ogType: 'website',
      imageUrl,
    })
  },
  { immediate: true }
)

onMounted(async () => {
  // 独立形态导航条需要站点名/Logo;有 __APP_CONFIG__ 注入时同步命中缓存。
  void appStore.fetchPublicSettings()
  try {
    data.value = await getModelPlaza()
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
})
</script>
