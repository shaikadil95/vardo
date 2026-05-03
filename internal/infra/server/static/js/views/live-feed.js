import { openEventStream } from '../api.js'
import { AgentBadge, DecisionBadge } from '../components/badge.js'
import { formatTime } from '../utils.js'

const MAX_EVENTS = 500

// Metadata for each SSE event type: display label + CSS class.
const EVENT_META = {
  'hook.decision':   { label: 'Decision', cls: 'ef-decision' },
  'action.recorded': { label: 'Action',   cls: 'ef-action'   },
  'session.started': { label: 'Start',    cls: 'ef-start'    },
  'session.ended':   { label: 'End',      cls: 'ef-end'      },
}

export function LiveFeedView(container) {
  let es           = null
  let paused       = false
  let pending      = 0
  let autoScroll   = true
  let allEvents    = []
  let activeFilter = 'all'

  // ── Scaffold ──────────────────────────────────────────────────
  container.innerHTML = `
    <div class="view-live">
      <div class="view-header">
        <h1 class="page-title">Live Feed</h1>
        <span id="lf-status" class="lf-status lf-status--connecting">connecting</span>
      </div>

      <div class="lf-toolbar">
        <div class="lf-filters" id="lf-filters">
          <button class="lf-chip lf-chip--active" data-filter="all">All</button>
          <button class="lf-chip" data-filter="hook.decision">Decisions</button>
          <button class="lf-chip" data-filter="action.recorded">Actions</button>
          <button class="lf-chip" data-filter="session.started session.ended">Sessions</button>
        </div>
        <div class="lf-toolbar-right">
          <span id="lf-count" class="lf-event-count">0 events</span>
          <button id="lf-pause" class="btn btn-ghost">Pause</button>
          <button id="lf-clear" class="btn btn-ghost">Clear</button>
        </div>
      </div>

      <div class="lf-feed-wrapper" id="lf-wrapper">
        <div class="lf-feed" id="lf-feed">
          <div class="lf-empty" id="lf-empty">
            <div class="lf-empty-icon">◎</div>
            <div class="lf-empty-title">Waiting for activity</div>
            <div class="lf-empty-desc">Events from AI agents will stream here in real time.</div>
          </div>
        </div>
        <button id="lf-resume-btn" class="lf-resume-btn" style="display:none">
          ↑ <span id="lf-pending-label">0 new</span> — resume
        </button>
      </div>
    </div>
  `

  const feedEl       = container.querySelector('#lf-feed')
  const wrapperEl    = container.querySelector('#lf-wrapper')
  const statusEl     = container.querySelector('#lf-status')
  const pauseBtn     = container.querySelector('#lf-pause')
  const clearBtn     = container.querySelector('#lf-clear')
  const resumeBtn    = container.querySelector('#lf-resume-btn')
  const pendingLabel = container.querySelector('#lf-pending-label')
  const countEl      = container.querySelector('#lf-count')
  const filtersEl    = container.querySelector('#lf-filters')
  const emptyEl      = container.querySelector('#lf-empty')

  // ── Filters ───────────────────────────────────────────────────
  filtersEl.addEventListener('click', e => {
    const chip = e.target.closest('.lf-chip')
    if (!chip) return
    filtersEl.querySelectorAll('.lf-chip').forEach(c => c.classList.remove('lf-chip--active'))
    chip.classList.add('lf-chip--active')
    activeFilter = chip.dataset.filter
    rebuildFeed()
  })

  function matchesFilter(type) {
    return activeFilter === 'all' || activeFilter.split(' ').includes(type)
  }

  // ── Pause / Resume ────────────────────────────────────────────
  pauseBtn.addEventListener('click', () => paused ? resume() : pause())
  resumeBtn.addEventListener('click', resume)

  function pause() {
    paused = true
    pending = 0
    pauseBtn.textContent = 'Resume'
    resumeBtn.style.display = 'flex'
  }

  function resume() {
    paused = false
    pending = 0
    pauseBtn.textContent = 'Pause'
    resumeBtn.style.display = 'none'
    rebuildFeed()
    scrollToBottom()
  }

  // ── Clear ─────────────────────────────────────────────────────
  clearBtn.addEventListener('click', () => {
    allEvents = []
    feedEl.innerHTML = ''
    feedEl.appendChild(emptyEl)
    updateCount()
  })

  // ── Auto-scroll detection ─────────────────────────────────────
  wrapperEl.addEventListener('scroll', () => {
    autoScroll = wrapperEl.scrollTop + wrapperEl.clientHeight >= wrapperEl.scrollHeight - 60
  })

  function scrollToBottom() {
    wrapperEl.scrollTop = wrapperEl.scrollHeight
  }

  // ── Feed rendering ────────────────────────────────────────────
  function rebuildFeed() {
    feedEl.innerHTML = ''
    const visible = allEvents.filter(ev => matchesFilter(ev.type))
    if (visible.length === 0) {
      feedEl.appendChild(emptyEl)
    } else {
      for (const ev of visible) feedEl.appendChild(buildRow(ev))
    }
    updateCount()
    if (autoScroll) scrollToBottom()
  }

  function appendRow(ev) {
    if (!matchesFilter(ev.type)) return
    if (emptyEl.parentNode === feedEl) emptyEl.remove()
    feedEl.appendChild(buildRow(ev))
    while (feedEl.children.length > MAX_EVENTS) feedEl.removeChild(feedEl.firstChild)
    if (autoScroll) scrollToBottom()
  }

  function updateCount() {
    const n = allEvents.length
    countEl.textContent = `${n} event${n === 1 ? '' : 's'}`
  }

  function buildRow(ev) {
    const meta = EVENT_META[ev.type] ?? { label: ev.type, cls: 'ef-unknown' }

    const row = document.createElement('div')
    row.className = 'lf-row'

    const ts = document.createElement('span')
    ts.className = 'lf-ts font-mono text-muted text-xs'
    ts.textContent = formatTime(ev.receivedAt)

    const badge = document.createElement('span')
    badge.className = `lf-type-badge ${meta.cls}`
    badge.textContent = meta.label

    const body = document.createElement('span')
    body.className = 'lf-body'
    renderBody(body, ev.type, ev.data)

    row.append(ts, badge, body)
    return row
  }

  function renderBody(el, type, data) {
    function text(str, cls) {
      const s = document.createElement('span')
      if (cls) s.className = cls
      s.textContent = str
      el.appendChild(s)
    }

    switch (type) {
      case 'hook.decision':
        text(data.tool || '?', 'lf-tool font-mono')
        text('  ·  ', 'text-muted')
        el.appendChild(DecisionBadge(data.decision))
        if (data.hook) text('  ' + data.hook.replaceAll('_', ' '), 'text-muted text-xs')
        break

      case 'action.recorded':
        text(data.tool || '?', 'lf-tool font-mono')
        text('  by ', 'text-muted')
        el.appendChild(AgentBadge(data.agent))
        if (data.session_id) text('  ' + data.session_id.slice(0, 8) + '…', 'text-muted text-xs font-mono')
        break

      case 'session.started':
        el.appendChild(AgentBadge(data.agent))
        text('  session started', 'text-muted')
        if (data.session_id) text('  ' + data.session_id.slice(0, 8) + '…', 'text-muted text-xs font-mono')
        break

      case 'session.ended':
        el.appendChild(AgentBadge(data.agent))
        text('  session ended', 'text-muted')
        if (data.session_id) text('  ' + data.session_id.slice(0, 8) + '…', 'text-muted text-xs font-mono')
        break

      default:
        text(JSON.stringify(data), 'text-muted text-xs font-mono')
    }
  }

  // ── SSE connection ────────────────────────────────────────────
  function setStatus(state) {
    const labels = {
      connecting:    'connecting',
      connected:     'connected',
      reconnecting:  'reconnecting',
      disconnected:  'disconnected',
    }
    statusEl.className   = `lf-status lf-status--${state}`
    statusEl.textContent = labels[state] ?? state
  }

  function onEvent(type, rawData) {
    let data = {}
    try { data = JSON.parse(rawData) } catch {}

    const ev = { type, data, receivedAt: new Date().toISOString() }
    allEvents.push(ev)
    if (allEvents.length > MAX_EVENTS) allEvents.shift()

    if (paused) {
      pending++
      pendingLabel.textContent = `${pending} new`
      return
    }

    appendRow(ev)
    updateCount()
  }

  function connect() {
    setStatus('connecting')
    es = openEventStream()
    es.onopen  = () => setStatus('connected')
    es.onerror = () => setStatus('reconnecting')
    for (const type of Object.keys(EVENT_META)) {
      es.addEventListener(type, e => onEvent(type, e.data))
    }
  }

  connect()

  // Return cleanup function — called by the router when navigating away.
  return () => es?.close()
}
