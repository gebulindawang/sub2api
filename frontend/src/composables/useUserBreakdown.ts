import { onScopeDispose, ref, watch } from 'vue'
import type { UserBreakdownParams } from '@/api/admin/dashboard'
import type { UserBreakdownItem } from '@/types'
import { isReportCanceled } from '@/utils/adminReport'
import { getViewCacheGeneration, isViewCacheGenerationCurrent } from '@/utils/viewCache'

export function useUserBreakdown(scope: () => unknown) {
  const expandedKey = ref<string | null>(null)
  const breakdownItems = ref<UserBreakdownItem[]>([])
  const breakdownLoading = ref(false)
  const breakdownFailed = ref(false)
  let controller: AbortController | undefined
  let params: UserBreakdownParams | undefined

  function collapse() {
    controller?.abort()
    params = undefined
    expandedKey.value = null
    breakdownItems.value = []
    breakdownLoading.value = false
    breakdownFailed.value = false
  }

  async function retryBreakdown() {
    if (!params || breakdownLoading.value) return
    controller = new AbortController()
    const { signal } = controller
    const generation = getViewCacheGeneration()
    const current = () => !signal.aborted && isViewCacheGenerationCurrent(generation)
    breakdownLoading.value = true
    breakdownFailed.value = false
    try {
      const { getUserBreakdown } = await import('@/api/admin/dashboard')
      if (!current()) return
      const result = await getUserBreakdown({ ...params, signal })
      if (current()) breakdownItems.value = result.users ?? []
    } catch (error) {
      if (!current()) return
      if (isReportCanceled(error)) collapse()
      else breakdownFailed.value = true
    } finally {
      if (!signal.aborted) breakdownLoading.value = false
    }
  }

  function toggle(key: string, query: UserBreakdownParams) {
    const wasOpen = key === expandedKey.value
    collapse()
    if (wasOpen) return
    expandedKey.value = key
    params = query
    return retryBreakdown()
  }

  watch(scope, collapse, { deep: true })
  onScopeDispose(collapse)
  return { expandedKey, breakdownItems, breakdownLoading, breakdownFailed, toggle, retryBreakdown }
}
