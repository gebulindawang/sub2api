import { ref, watch } from 'vue'

export function useHomeChapters() {
  const chapterList = ref<HTMLElement | null>(null)

  // Let the browser handle wheel, touch, keyboard and interruption of smooth scrolling.
  function goToChapter(id: string) {
    const chapter = chapterList.value?.querySelector<HTMLElement>('#' + id)
    if (!chapter) return
    chapter.focus({ preventScroll: true })
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    chapter.scrollIntoView?.({ behavior: reduce ? 'instant' : 'smooth', block: 'start' })
  }

  watch(chapterList, (list, _previous, onCleanup) => {
    if (!list || typeof IntersectionObserver === 'undefined') return
    const observer = new IntersectionObserver(entries => {
      for (const entry of entries) {
        entry.target.toggleAttribute('data-in-view', entry.isIntersecting)
      }
    })
    list.querySelectorAll('[data-home-chapter]').forEach(section => observer.observe(section))
    onCleanup(() => observer.disconnect())
  }, { flush: 'post' })

  return { chapterList, goToChapter }
}
