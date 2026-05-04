import { api } from '../api.js'
import { AgentBadge, StatusBadge } from '../components/badge.js'
import { EmptyState, ErrorState } from '../components/empty.js'
import { formatRelative, formatDuration, truncateID, sessionDuration } from '../utils.js'

export function BranchDetailView(container, { name }) {
  container.innerHTML = `
    <div class="view-detail">
      <a class="breadcrumb" href="#/branches">← Branches</a>
      <div id="branch-detail-body"></div>
    </div>
  `

  async function load() {
    const body = container.querySelector('#branch-detail-body')
    try {
      const sessions = await api.getSessions({ branch: name, limit: 100 })
      render(sessions, body)
    } catch (err) {
      body.innerHTML = ''
      body.appendChild(ErrorState(err.message))
    }
  }

  function render(sessions, body) {
    body.innerHTML = ''

    // Header — branch name + checkpoint note
    const header = document.createElement('div')
    header.className = 'detail-header'

    const metaRow = document.createElement('div')
    metaRow.className = 'detail-meta-row'

    const nameSpan = document.createElement('span')
    nameSpan.className = 'font-mono text-sm'
    nameSpan.textContent = name

    metaRow.appendChild(nameSpan)

    if (sessions.length > 0) {
      const sorted = [...sessions].sort((a, b) =>
        new Date(a.started_at) - new Date(b.started_at))
      const earliest = sorted[0]

      function sep() {
        const s = document.createElement('span')
        s.className = 'detail-meta-sep'
        s.textContent = '·'
        return s
      }

      if (earliest.checkpoint) {
        const shaSpan = document.createElement('span')
        shaSpan.className = 'font-mono text-muted text-xs'
        shaSpan.title = 'Earliest checkpoint (branch baseline for git diff)'
        shaSpan.textContent = earliest.checkpoint.slice(0, 8)
        metaRow.append(sep(), shaSpan)
      }

      const sinceSpan = document.createElement('span')
      sinceSpan.className = 'text-muted text-sm'
      sinceSpan.textContent = `since ${formatRelative(earliest.started_at)}`
      metaRow.append(sep(), sinceSpan)
    }

    header.appendChild(metaRow)

    // Aggregate stats
    const totalActions   = sessions.reduce((n, s) => n + (s.stats?.total_actions   ?? 0), 0)
    const totalMutations = sessions.reduce((n, s) => n + (s.stats?.mutations       ?? 0), 0)
    const totalCommands  = sessions.reduce((n, s) => n + (s.stats?.commands_run    ?? 0), 0)
    const totalPackages  = sessions.reduce((n, s) => n + (s.stats?.packages_added  ?? 0), 0)

    const statsEl = document.createElement('div')
    statsEl.className = 'stats-row'
    for (const [val, label] of [
      [sessions.length, 'sessions'],
      [totalActions,    'actions'],
      [totalMutations,  'mutations'],
      [totalCommands,   'commands'],
    ]) {
      const card = document.createElement('div')
      card.className = 'stat-card'
      card.innerHTML = `<div class="stat-value">${val}</div><div class="stat-label">${label}</div>`
      statsEl.appendChild(card)
    }

    // Sessions table
    const section = document.createElement('div')
    section.className = 'detail-section'

    const sectionTitle = document.createElement('div')
    sectionTitle.className = 'detail-section-title'
    sectionTitle.textContent = 'Sessions'
    section.appendChild(sectionTitle)

    if (sessions.length === 0) {
      section.appendChild(EmptyState({ title: 'No sessions on this branch' }))
    } else {
      const table = document.createElement('table')
      table.className = 'data-table'
      table.innerHTML = `
        <thead>
          <tr>
            <th>ID</th>
            <th>Agent</th>
            <th>Started</th>
            <th>Duration</th>
            <th>Actions</th>
            <th>Status</th>
          </tr>
        </thead>
        <tbody></tbody>
      `
      const tbody = table.querySelector('tbody')
      for (const s of sessions) {
        tbody.appendChild(buildRow(s))
      }
      section.appendChild(table)
    }

    body.append(header, statsEl, section)
  }

  function buildRow(s) {
    const tr = document.createElement('tr')
    tr.className = 'data-row clickable'

    const idCell = document.createElement('td')
    idCell.className = 'font-mono text-muted text-sm'
    idCell.title = s.id
    idCell.textContent = truncateID(s.id)

    const agentCell = document.createElement('td')
    agentCell.appendChild(AgentBadge(s.agent))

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
    statusCell.appendChild(StatusBadge(s.ended_at === null))

    tr.append(idCell, agentCell, startedCell, durationCell, actionsCell, statusCell)
    tr.addEventListener('click', () => { window.location.hash = `#/sessions/${s.id}` })
    return tr
  }

  load()
}
