import { api } from '../api.js'
import { StatusBadge } from '../components/badge.js'
import { EmptyState, ErrorState } from '../components/empty.js'
import { formatRelative } from '../utils.js'

export function BranchesView(container) {
  container.innerHTML = `
    <div class="view-branches">
      <div class="view-header">
        <h1 class="page-title">Branches</h1>
        <span id="branch-count"></span>
      </div>
      <div id="branches-body"></div>
    </div>
  `

  async function load() {
    const body = container.querySelector('#branches-body')
    try {
      const sessions = await api.getSessions({ limit: 100 })
      render(sessions, body)
    } catch (err) {
      body.innerHTML = ''
      body.appendChild(ErrorState(err.message))
    }
  }

  function render(sessions, body) {
    // Group by branch
    const map = new Map()
    for (const s of sessions) {
      const b = s.branch || ''
      if (!map.has(b)) map.set(b, [])
      map.get(b).push(s)
    }

    if (map.size === 0) {
      body.appendChild(EmptyState({
        title: 'No sessions yet',
        description: 'Run sentinel start to begin recording.',
        code: 'sentinel start',
      }))
      return
    }

    // Sort branches by most recent session start
    const branches = [...map.entries()].sort((a, b) => {
      const latestA = Math.max(...a[1].map(s => new Date(s.started_at).getTime()))
      const latestB = Math.max(...b[1].map(s => new Date(s.started_at).getTime()))
      return latestB - latestA
    })

    const countEl = container.querySelector('#branch-count')
    if (countEl) countEl.textContent = `${branches.length} branch${branches.length === 1 ? '' : 'es'}`

    body.innerHTML = `
      <table class="data-table">
        <thead>
          <tr>
            <th>Branch</th>
            <th>Sessions</th>
            <th>Actions</th>
            <th>Last active</th>
            <th>Status</th>
          </tr>
        </thead>
        <tbody></tbody>
      </table>
    `
    const tbody = body.querySelector('tbody')

    for (const [branch, branchSessions] of branches) {
      const tr = document.createElement('tr')
      tr.className = 'data-row' + (branch ? ' clickable' : '')

      const totalActions = branchSessions.reduce((sum, s) => sum + (s.stats?.total_actions ?? 0), 0)
      const latest = branchSessions.reduce((a, b) =>
        new Date(a.started_at) > new Date(b.started_at) ? a : b)
      const hasActive = branchSessions.some(s => s.ended_at === null)

      const nameCell = document.createElement('td')
      nameCell.className = 'font-mono text-sm'
      nameCell.textContent = branch || '—'

      const sessionsCell = document.createElement('td')
      sessionsCell.className = 'text-sm'
      sessionsCell.textContent = branchSessions.length

      const actionsCell = document.createElement('td')
      actionsCell.className = 'text-sm'
      actionsCell.textContent = totalActions

      const lastCell = document.createElement('td')
      lastCell.className = 'text-muted text-sm'
      lastCell.textContent = formatRelative(latest.started_at)

      const statusCell = document.createElement('td')
      statusCell.appendChild(StatusBadge(hasActive))

      tr.append(nameCell, sessionsCell, actionsCell, lastCell, statusCell)

      if (branch) {
        tr.addEventListener('click', () => {
          window.location.hash = '#/branches/' + encodeURIComponent(branch)
        })
      }

      tbody.appendChild(tr)
    }
  }

  load()
}
