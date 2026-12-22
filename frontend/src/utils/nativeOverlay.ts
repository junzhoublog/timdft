import { ref } from 'vue'

// True while an HTML overlay (menu / dialog / popper) is open inside the MAIN
// WebView2. The embedded device browser is a native child HWND painted above
// the main webview, so such overlays would otherwise open behind it (e.g. the
// header settings menu appearing hidden behind the browser page).
// BrowserTabContent watches this and hides the native child while true.
export const nativeOverlayOpen = ref(false)

const SELECTOR = '.conn-context-menu, .ctx-menu, .el-overlay, .el-popper, .el-message-box, .el-notification'
let started = false
let scheduled = false

function isVisible(el: Element): boolean {
  const r = el.getBoundingClientRect()
  if (r.width <= 0 || r.height <= 0) return false
  const st = getComputedStyle(el)
  return st.display !== 'none' && st.visibility !== 'hidden' && st.opacity !== '0'
}

function scan() {
  scheduled = false
  let open = false
  for (const el of document.querySelectorAll(SELECTOR)) {
    if (isVisible(el)) {
      open = true
      break
    }
  }
  nativeOverlayOpen.value = open
}

function schedule() {
  if (scheduled) return
  scheduled = true
  requestAnimationFrame(scan)
}

/** Start observing body for visible overlays. Idempotent. */
export function startNativeOverlayWatch() {
  if (started || typeof document === 'undefined') return
  started = true
  const mo = new MutationObserver(schedule)
  mo.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['style', 'class'] })
  scan()
}