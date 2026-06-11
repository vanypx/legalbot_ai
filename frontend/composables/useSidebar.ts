import { ref, readonly, nextTick } from 'vue'

export type SidebarMode = 'chat' | 'analyze'

// Sync read before first render — prevents layout shift on load
const sidebarOpen = ref(
  typeof window !== 'undefined'
    ? (localStorage.getItem('lb-sidebar') ?? 'open') !== 'closed'
    : true
)
const sidebarReady = ref(false)

// ─── Мобильный режим (drawer) ───────────────────────────────────
// На <768px сайдбар не живёт в потоке (съедал бы 260px из 375px экрана),
// а становится off-canvas drawer'ом поверх контента.
const MOBILE_QUERY = '(max-width: 767px)'
const isMobile = ref(
  typeof window !== 'undefined' ? window.matchMedia(MOBILE_QUERY).matches : false
)
const mobileOpen = ref(false)
let mediaWatcherBound = false

// Последний активный режим сайдбара (chat / analyze). Sticky context для
// settings / subscription / admin — чтобы юзер не терял ориентир.
const lastMode = ref<SidebarMode>(
  typeof window !== 'undefined'
    ? ((localStorage.getItem('lb-sidebar-mode') as SidebarMode | null) || 'chat')
    : 'chat'
)

export function useSidebar() {
  function init() {
    if (typeof window === 'undefined') return
    if (!mediaWatcherBound) {
      mediaWatcherBound = true
      const mq = window.matchMedia(MOBILE_QUERY)
      mq.addEventListener('change', (e) => {
        isMobile.value = e.matches
        if (!e.matches) mobileOpen.value = false
      })
    }
    nextTick(() => { sidebarReady.value = true })
  }

  function toggle() {
    sidebarOpen.value = !sidebarOpen.value
    localStorage.setItem('lb-sidebar', sidebarOpen.value ? 'open' : 'closed')
  }

  function openMobile() {
    mobileOpen.value = true
  }

  function closeMobile() {
    mobileOpen.value = false
  }

  function setLastMode(m: SidebarMode) {
    if (lastMode.value === m) return
    lastMode.value = m
    localStorage.setItem('lb-sidebar-mode', m)
  }

  return {
    sidebarOpen: readonly(sidebarOpen),
    sidebarReady: readonly(sidebarReady),
    isMobile: readonly(isMobile),
    mobileOpen: readonly(mobileOpen),
    lastMode: readonly(lastMode),
    toggle,
    openMobile,
    closeMobile,
    init,
    setLastMode,
  }
}
