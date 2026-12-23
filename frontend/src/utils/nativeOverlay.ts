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
let lastScan = 0
const THROTTLE_MS = 150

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
    // Tooltips are .el-popper too but are tiny and don't overlap the browser
    // area meaningfully — don't hide/snapshot for them (over-trigger).
    if (el.getAttribute('role') === 'tooltip' || el.classList.contains('el-tooltip__popper')) continue
    if (isVisible(el)) {
      open = true
      break
    }
  }
  nativeOverlayOpen.value = open
}

// Throttle: terminal/xterm DOM churn also fires the observer; coalesce scans
// to at most one per THROTTLE_MS instead of one per animation frame.
function schedule() {
  if (scheduled) return
  scheduled = true
  const wait = Math.max(0, lastScan + THROTTLE_MS - performance.now())
  setTimeout(() => {
    lastScan = performance.now()
    scan()
  }, wait)
}

/** Start observing body for visible overlays. Idempotent. */
export function startNativeOverlayWatch() {
  if (started || typeof document === 'undefined') return
  started = true
  const mo = new MutationObserver(schedule)
  mo.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['style', 'class'] })
  scan()
}