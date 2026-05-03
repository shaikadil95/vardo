import { api } from '../api.js'
import { AgentBadge, RiskBadge, StatusBadge, DecisionBadge } from '../components/badge.js'
import { EmptyState, ErrorState } from '../components/empty.js'
import { formatRelative, formatDuration, formatTime, truncateID, fmtActionType, sessionDuration } from '../utils.js'

export function SessionDetailView(container, { id }) {
  container.innerHTML = `
    <div class="view-detail">
      <a class="breadcrumb" href="#/sessions">← Sessions</a>
      <div id="detail-body"></div>
    </div>
  `

  async function load() {
    const body = container.querySelector('#detail-body')
    try {
      const [session, actions] = await Promise.all([
        api.getSession(id),
        api.getActions(id).catch(() => []),
      ])
      render(session, actions ?? [])
    } catch (err) {
      body.appendChild(ErrorState(`Session not found — ${err.message}`))
    }
  }

  function render(session, actions) {
    const body = container.querySelector('#detail-body')
    body.innerHTML = ''

    const isActive = session.ended_at === null
    const stats    = session.stats ?? {}

    // ── Header ──
    const header = document.createElement('div')
    header.className = 'detail-header'

    const metaRow = document.createElement('div')
    metaRow.className = 'detail-meta-row'

    const idSpan = document.createElement('span')
    idSpan.className = 'font-mono text-muted text-sm'
    idSpan.title = session.id
    idSpan.textContent = truncateID(session.id, 16)

    function sep() {
      const s = document.createElement('span')
      s.className = 'detail-meta-sep'
      s.textContent = '·'
      return s
    }

    const branchSpan = document.createElement('span')
    branchSpan.className = 'text-sm'
    branchSpan.textContent = session.branch || '—'

    const startedSpan = document.createElement('span')
    startedSpan.className = 'text-muted text-sm'
    startedSpan.textContent = formatRelative(session.started_at)

    const durationSpan = document.createElement('span')
    durationSpan.className = 'font-mono text-sm'
    durationSpan.textContent = formatDuration(sessionDuration(session))

    metaRow.append(idSpan, sep(), AgentBadge(session.agent), sep(), branchSpan,
                   sep(), startedSpan, sep(), durationSpan, sep(), StatusBadge(isActive))
    header.appendChild(metaRow)

    // ── Stats ──
    const statsEl = document.createElement('div')
    statsEl.className = 'stats-row'
    for (const [val, label] of [
      [stats.total_actions  ?? 0, 'actions'],
      [stats.mutations      ?? 0, 'mutations'],
      [stats.commands_run   ?? 0, 'commands'],
      [stats.packages_added ?? 0, 'packages'],
    ]) {
      const card = document.createElement('div')
      card.className = 'stat-card'
      card.innerHTML = `<div class="stat-value">${val}</div><div class="stat-label">${label}</div>`
      statsEl.appendChild(card)
    }

    // ── Actions table ──
    const actionsSection = document.createElement('div')
    actionsSection.className = 'detail-section'
    const sectionTitle = document.createElement('div')
    sectionTitle.className = 'detail-section-title'
    sectionTitle.textContent = 'Actions'
    actionsSection.appendChild(sectionTitle)

    if (actions.length === 0) {
      actionsSection.appendChild(EmptyState({ title: 'No actions recorded yet' }))
    } else {
      const table = document.createElement('table')
      table.className = 'data-table'
      table.innerHTML = `
        <thead>
          <tr>
            <th>Time</th>
            <th>Type</th>
            <th>Target</th>
            <th>Risk</th>
            <th>Decision</th>
          </tr>
        </thead>
        <tbody></tbody>
      `
      const tbody = table.querySelector('tbody')
      for (const action of actions) {
        tbody.appendChild(buildActionRow(action))
      }
      actionsSection.appendChild(table)
    }

    body.append(header, statsEl, actionsSection)
  }

  function buildActionRow(action) {
    const tr = document.createElement('tr')
    tr.className = 'data-row'

    const timeCell = document.createElement('td')
    timeCell.className = 'font-mono text-muted text-sm'
    timeCell.textContent = formatTime(action.timestamp)

    const typeCell = document.createElement('td')
    typeCell.className = 'text-sm'
    typeCell.textContent = fmtActionType(action.action_type)

    const targetCell = document.createElement('td')
    targetCell.className = 'font-mono text-sm'
    targetCell.style.maxWidth = '320px'
    targetCell.style.overflow = 'hidden'
    targetCell.style.textOverflow = 'ellipsis'
    targetCell.style.whiteSpace = 'nowrap'
    targetCell.title = action.target || ''
    targetCell.textContent = action.target || '—'

    const riskCell = document.createElement('td')
    riskCell.appendChild(RiskBadge(action.risk_class))

    const decisionCell = document.createElement('td')
    decisionCell.appendChild(DecisionBadge(action.decision))

    tr.append(timeCell, typeCell, targetCell, riskCell, decisionCell)
    return tr
  }

  load()
}
