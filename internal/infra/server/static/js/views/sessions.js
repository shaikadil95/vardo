import { api } from '../api.js'
import { AgentBadge, StatusBadge } from '../components/badge.js'
import { EmptyState, ErrorState, SkeletonRows } from '../components/empty.js'
import { formatRelative, formatDuration, truncateID, sessionDuration } from '../utils.js'

export function SessionsView(container) {
  let sessions = []
  let filterStatus = 'all'
  let filterAgent  = 'all'
  let filterBranch = 'all'
  let agentOptionsBuilt  = false
  let branchOptionsBuilt = false

  container.innerHTML = `
    <div class="view-sessions">
      <div class="view-header">
        <h1 class="page-title">Sessions</h1>
        <span id="active-count"></span>
      </div>
      <div class="filter-bar">
        <select class="filter-select" id="filter-status">
          <option value="all">All</option>
          <option value="active">Active</option>
          <option value="ended">Ended</option>
        </select>
        <select class="filter-select" id="filter-agent">
          <option value="all">Any agent</option>
        </select>
        <select class="filter-select" id="filter-branch">
          <option value="all">Any branch</option>
        </select>
      </div>
      <div id="sessions-body"></div>
    </div>
  `

  const statusSel = container.querySelector('#filter-status')
  const agentSel  = container.querySelector('#filter-agent')
  const branchSel = container.querySelector('#filter-branch')
  statusSel.addEventListener('change', () => { filterStatus = statusSel.value; renderRows() })
  agentSel.addEventListener('change',  () => { filterAgent  = agentSel.value;  renderRows() })
  branchSel.addEventListener('change', () => { filterBranch = branchSel.value; renderRows() })

  function filtered() {
    return sessions.filter(s => {
      const active = s.ended_at === null
      if (filterStatus === 'active' && !active)  return false
      if (filterStatus === 'ended'  &&  active)  return false
      if (filterAgent !== 'all' && s.agent !== filterAgent) return false
      if (filterBranch !== 'all' && (s.branch || '') !== filterBranch) return false
      return true
    })
  }

  function renderRows() {
    const body = container.querySelector('#sessions-body')
    const list = filtered()

    if (sessions.length === 0) {
      body.innerHTML = ''
      body.appendChild(EmptyState({
        title: 'No sessions yet',
        description: 'Run sentinel start to begin recording.',
        code: 'sentinel start',
      }))
      return
    }

    if (list.length === 0) {
      body.innerHTML = ''
      body.appendChild(EmptyState({ title: 'No sessions match this filter' }))
      return
    }

    // Reuse existing table body if structure is already there
    let tbody = body.querySelector('tbody')
    if (!tbody) {
      body.innerHTML = `
        <table class="data-table">
          <thead>
            <tr>
              <th>ID</th>
              <th>Agent</th>
              <th>Branch</th>
              <th>Started</th>
              <th>Duration</th>
              <th>Actions</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody></tbody>
        </table>
      `
      tbody = body.querySelector('tbody')
    }

    tbody.innerHTML = ''
    for (const s of list) {
      tbody.appendChild(buildRow(s))
    }
  }

  function buildRow(s) {
    const isActive = s.ended_at === null
    const tr = document.createElement('tr')
    tr.className = 'data-row clickable'

    const idCell = document.createElement('td')
    idCell.className = 'font-mono text-muted text-sm'
    idCell.title = s.id
    idCell.textContent = truncateID(s.id)

    const agentCell = document.createElement('td')
    agentCell.appendChild(AgentBadge(s.agent))

    const branchCell = document.createElement('td')
    branchCell.className = 'text-sm'
    branchCell.textContent = s.branch || '—'

    const startedCell = document.createElement('td')
    startedCell.className = 'text-muted text-sm'
    startedCell.textContent = formatRelative(s.started_at)

    const durationCell = document.createElement('td')
    durationCell.className = 'font-mono text-sm'
    durationCell.textContent = formatDuration(sessionDuration(s))

    const actionsCell = document.createElement('td')
    actionsCell.className = 'text-sm'
    actionsCell.textContent = s.stats?.total_actions ?? 0

    const statusCell = document.createElement('td')
    statusCell.appendChild(StatusBadge(isActive))

    tr.append(idCell, agentCell, branchCell, startedCell, durationCell, actionsCell, statusCell)
    tr.addEventListener('click', () => { window.location.hash = `#/sessions/${s.id}` })
    return tr
  }

  function updateActiveCount() {
    const n = sessions.filter(s => s.ended_at === null).length
    const el = container.querySelector('#active-count')
    el.innerHTML = n > 0 ? `<span class="live-pill">${n} active</span>` : ''
  }

  function buildAgentOptions() {
    if (agentOptionsBuilt) return
    const agents = [...new Set(sessions.map(s => s.agent).filter(Boolean))]
    for (const a of agents) {
      const opt = document.createElement('option')
      opt.value = opt.textContent = a
      agentSel.appendChild(opt)
    }
    agentOptionsBuilt = true
  }

  function buildBranchOptions() {
    if (branchOptionsBuilt) return
    const branches = [...new Set(sessions.map(s => s.branch).filter(Boolean))].sort()
    for (const b of branches) {
      const opt = document.createElement('option')
      opt.value = opt.textContent = b
      branchSel.appendChild(opt)
    }
    branchOptionsBuilt = true
  }

  async function load() {
    try {
      sessions = await api.getSessions({ limit: 100 })
      updateActiveCount()
      buildAgentOptions()
      buildBranchOptions()
      renderRows()
    } catch (err) {
      container.querySelector('#sessions-body').innerHTML = ''
      container.querySelector('#sessions-body').appendChild(ErrorState(err.message))
    }
  }

  // Show skeleton while first load completes
  const body = container.querySelector('#sessions-body')
  body.innerHTML = `<table class="data-table"><thead><tr>
    <th>ID</th><th>Agent</th><th>Branch</th><th>Started</th><th>Duration</th><th>Actions</th><th>Status</th>
  </tr></thead><tbody id="skeleton-tbody"></tbody></table>`
  body.querySelector('#skeleton-tbody').appendChild(SkeletonRows(6))

  load()

  // Refresh every 10 s while any session is active
  const interval = setInterval(() => {
    if (sessions.some(s => s.ended_at === null)) load()
  }, 10_000)

  return () => clearInterval(interval)
}
