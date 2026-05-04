import { route, navigate } from './router.js'
import { api } from './api.js'
import { SessionsView }       from './views/sessions.js'
import { SessionDetailView }  from './views/session-detail.js'
import { LiveFeedView }       from './views/live-feed.js'
import { BranchesView }       from './views/branches.js'
import { BranchDetailView }   from './views/branch-detail.js'

const content = document.getElementById('main-content')

// ── Routes ──────────────────────────────────────────────────
route('/sessions',      () => mount(SessionsView))
route('/sessions/:id',  ({ id })   => mount(SessionDetailView, { id }))
route('/branches',      () => mount(BranchesView))
route('/branches/:name', ({ name }) => mount(BranchDetailView, { name }))
route('/live',          () => mount(LiveFeedView))

function mount(View, params) {
  content.innerHTML = ''
  const cleanup = View(content, params)
  updateNav()
  return cleanup
}

function mountStub(title, message) {
  content.innerHTML = `
    <div class="view-stub">
      <h1 class="page-title">${title}</h1>
      <div class="stub-notice">
        <strong>${title}</strong><br>
        ${message}
      </div>
    </div>
  `
  updateNav()
}

// ── Active nav highlight ─────────────────────────────────────
function updateNav() {
  const hash = window.location.hash.slice(1) || '/sessions'
  document.querySelectorAll('.nav-item').forEach(el => {
    const view = el.dataset.view
    const active = hash.startsWith('/' + view)
    el.classList.toggle('active', active)
  })
}

window.addEventListener('hashchange', updateNav)

// ── Daemon status polling ────────────────────────────────────
const dotEl   = document.getElementById('status-dot')
const labelEl = document.getElementById('status-label')
const portEl  = document.getElementById('status-port')

async function pollDaemon() {
  try {
    await api.health()
    dotEl.className   = 'status-dot live'
    labelEl.textContent = 'live'
    // Extract port from current location
    portEl.textContent = window.location.port
      ? `· port ${window.location.port}`
      : ''
  } catch {
    dotEl.className   = 'status-dot offline'
    labelEl.textContent = 'offline'
    portEl.textContent  = ''
  }
}

pollDaemon()
setInterval(pollDaemon, 10_000)

// ── Redirect bare # to #/sessions ───────────────────────────
if (!window.location.hash || window.location.hash === '#') {
  navigate('/sessions')
}
