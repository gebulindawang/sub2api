import { ref, watch } from 'vue'

const ALIGNMENT_TOLERANCE = 3
const SCROLL_ANIMATION_MS = 840
const WHEEL_PAUSE_MS = 160
const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)'

export function useHomeChapters() {
  const chapterList = ref<HTMLElement | null>(null)
  const activeChapter = ref('home-intro')
  let wheelGesture: { direction: number; lastEventAt: number } | null = null
  let scrollFrame = 0

  function getChapters() {
    return Array.from(chapterList.value?.querySelectorAll<HTMLElement>('[data-home-chapter]') ?? [])
  }

  function updateChapters(list: HTMLElement) {
    const height = window.innerHeight
    for (const chapter of getChapters()) {
      if (chapter.getBoundingClientRect().top > height * 0.4) break
      activeChapter.value = chapter.id
    }

    const groups = Array.from(list.querySelectorAll<HTMLElement>('[data-home-reveal]'))
    // Measure the wrappers so their children's entrance transforms do not move the trigger.
    const bounds = groups.map((group) => group.getBoundingClientRect())
    groups.forEach((group, index) => {
      const { top, bottom } = bounds[index]
      if (top >= height || bottom <= 0) {
        group.toggleAttribute('data-home-visible', false)
      } else if (top < height * 0.8 && bottom > height * 0.16) {
        group.toggleAttribute('data-home-visible', true)
      }
    })
    list.toggleAttribute('data-home-motion', true)
  }

  watch(chapterList, (list, _previous, onCleanup) => {
    if (!list) return
    const mountedList = list

    let frame = 0
    function scheduleUpdate() {
      if (frame) return
      frame = window.requestAnimationFrame(() => {
        frame = 0
        updateChapters(mountedList)
      })
    }

    function interruptByInput(event: KeyboardEvent) {
      if (['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp', 'Home', 'End', ' ', 'Tab'].includes(event.key)) {
        cancelChapterScroll()
      }
    }

    const resizeObserver = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(scheduleUpdate)
    resizeObserver?.observe(list)
    window.addEventListener('scroll', scheduleUpdate, { passive: true })
    window.addEventListener('resize', scheduleUpdate)
    window.addEventListener('keydown', interruptByInput)
    window.addEventListener('touchstart', cancelChapterScroll, { passive: true })
    updateChapters(list)
    onCleanup(() => {
      window.removeEventListener('scroll', scheduleUpdate)
      window.removeEventListener('resize', scheduleUpdate)
      window.removeEventListener('keydown', interruptByInput)
      window.removeEventListener('touchstart', cancelChapterScroll)
      window.cancelAnimationFrame(frame)
      resizeObserver?.disconnect()
      cancelChapterScroll()
    })
  }, { flush: 'post' })

  function cancelChapterScroll() {
    if (scrollFrame) window.cancelAnimationFrame(scrollFrame)
    scrollFrame = 0
    wheelGesture = null
  }

  function scrollToChapter(chapter: HTMLElement, offset = 0) {
    const start = window.scrollY
    const distance = chapter.getBoundingClientRect().top + offset
    const motionPreference = window.matchMedia(REDUCED_MOTION_QUERY)
    const destination = start + distance
    if (motionPreference.matches || Math.abs(distance) <= ALIGNMENT_TOLERANCE) {
      window.scrollTo({ top: destination, behavior: 'instant' })
      return
    }

    let startedAt: number | undefined
    function animate(now: number) {
      startedAt ??= now
      const progress = Math.min((now - startedAt) / SCROLL_ANIMATION_MS, 1)
      if (progress === 1 || motionPreference.matches) {
        window.scrollTo({ top: destination, behavior: 'instant' })
        scrollFrame = 0
        return
      }

      // Cubic easing keeps the movement legible at the start and settles gently at the end.
      const eased = progress < 0.5 ? 4 * progress ** 3 : 1 - (-2 * progress + 2) ** 3 / 2
      window.scrollTo({ top: start + distance * eased, behavior: 'instant' })
      scrollFrame = window.requestAnimationFrame(animate)
    }
    scrollFrame = window.requestAnimationFrame(animate)
  }

  function goToChapter(id: string, focus = false) {
    const chapter = getChapters().find((item) => item.id === id)
    if (!chapter) return
    cancelChapterScroll()
    if (focus) chapter.focus({ preventScroll: true })
    scrollToChapter(chapter)
  }

  function onChapterWheel(event: WheelEvent) {
    if (event.defaultPrevented || !event.cancelable || event.ctrlKey || event.metaKey || event.shiftKey) return
    if (Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return
    if (!window.matchMedia('(min-width: 900px)').matches) return
    if (event.target instanceof Element && event.target.closest('input, textarea, select, [contenteditable], [role="dialog"]')) return

    const direction = Math.sign(event.deltaY)
    const now = performance.now()
    if (scrollFrame) {
      event.preventDefault()
      if (wheelGesture) wheelGesture.lastEventAt = now
      return
    }
    if (wheelGesture) {
      const inertia = direction === wheelGesture.direction && now - wheelGesture.lastEventAt < WHEEL_PAUSE_MS
      if (inertia) {
        event.preventDefault()
        wheelGesture.lastEventAt = now
        return
      }
      wheelGesture = null
    }

    const chapters = getChapters()
    const bounds = chapters.map((chapter) => chapter.getBoundingClientRect())
    const currentIndex = bounds.findIndex(({ top, bottom }) =>
      top <= ALIGNMENT_TOLERANCE && bottom > ALIGNMENT_TOLERANCE,
    )
    const next = chapters[currentIndex + direction]
    if (currentIndex < 0 || !next) return

    const current = bounds[currentIndex]
    const viewportHeight = window.innerHeight
    // On downward travel, let native scrolling expose all of a tall chapter before advancing.
    // Upward travel always returns to the previous chapter, including from the footer end of the page.
    if (direction > 0 && current.bottom > viewportHeight + ALIGNMENT_TOLERANCE) return

    event.preventDefault()
    wheelGesture = { direction, lastEventAt: now }
    const offset = direction < 0 ? Math.max(0, bounds[currentIndex - 1].height - viewportHeight) : 0
    scrollToChapter(next, offset)
  }

  return { chapterList, activeChapter, goToChapter, onChapterWheel }
}
