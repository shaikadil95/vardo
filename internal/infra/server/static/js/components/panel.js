/**
 * Slide-in right-side panel.
 * Only one panel is active at a time — calling show() while one is open
 * replaces its content immediately (no double animation).
 */

let panelEl   = null
let overlayEl = null

/**
 * @param {{
 *   title: string,
 *   renderBody: (container: HTMLElement) => void,
 *   actions?: Array<{ icon: string, label: string, cls?: string, onClick: () => void }>,
 *   onClose?: () => void,
 * }} opts
 */
export function showPanel({ title, renderBody, actions = [], onClose } = {}) {
  // Replace in-place if already open (avoids double slide animation)
  if (panelEl) {
    _updateContent({ title, renderBody, actions, onClose })
    return
  }

  // Overlay
  overlayEl = document.createElement('div')
  overlayEl.className = 'panel-overlay'
  overlayEl.addEventListener('click', closePanel)

  // Panel shell
  panelEl = document.createElement('div')
  panelEl.className = 'panel'
  panelEl.setAttribute('role', 'dialog')
  panelEl.setAttribute('aria-modal', 'true')
  panelEl.setAttribute('aria-label', title)

  _updateContent({ title, renderBody, actions, onClose })

  document.getElementById('app').append(overlayEl, panelEl)

  // Trigger enter animation on next frame
  requestAnimationFrame(() => {
    overlayEl?.classList.add('panel-overlay--visible')
    panelEl?.classList.add('panel--open')
  })

  // Keyboard: Escape closes
  panelEl._keyHandler = (e) => { if (e.key === 'Escape') closePanel() }
  document.addEventListener('keydown', panelEl._keyHandler)
}

export function closePanel() {
  if (!panelEl) return

  panelEl.classList.remove('panel--open')
  overlayEl?.classList.remove('panel-overlay--visible')

  document.removeEventListener('keydown', panelEl._keyHandler)

  const p = panelEl
  const o = overlayEl
  panelEl = null
  overlayEl = null

  setTimeout(() => { p.remove(); o?.remove() }, 220)
}

function _updateContent({ title, renderBody, actions, onClose }) {
  const header = document.createElement('div')
  header.className = 'panel-header'

  const titleEl = document.createElement('span')
  titleEl.className = 'panel-title'
  titleEl.textContent = title

  const actionsEl = document.createElement('div')
  actionsEl.className = 'panel-actions'

  for (const action of actions) {
    const btn = document.createElement('button')
    btn.className = `btn-icon ${action.cls ?? ''}`.trim()
    btn.setAttribute('title', action.label)
    btn.setAttribute('aria-label', action.label)
    btn.innerHTML = action.icon
    btn.addEventListener('click', action.onClick)
    actionsEl.appendChild(btn)
  }

  const closeBtn = document.createElement('button')
  closeBtn.className = 'btn-icon'
  closeBtn.setAttribute('title', 'Close')
  closeBtn.setAttribute('aria-label', 'Close panel')
  closeBtn.innerHTML = `<svg viewBox="0 0 16 16" stroke="currentColor" stroke-width="1.5" width="14" height="14">
    <path d="M3 3l10 10M13 3L3 13" stroke-linecap="round"/>
  </svg>`
  closeBtn.addEventListener('click', () => { onClose?.(); closePanel() })

  actionsEl.appendChild(closeBtn)
  header.append(titleEl, actionsEl)

  const body = document.createElement('div')
  body.className = 'panel-body'
  renderBody(body)

  panelEl.innerHTML = ''
  panelEl.append(header, body)
}
