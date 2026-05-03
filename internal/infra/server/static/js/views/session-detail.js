import { api } from '../api.js'
import { AgentBadge, RiskBadge, StatusBadge, DecisionBadge } from '../components/badge.js'
import { EmptyState, ErrorState } from '../components/empty.js'
import { formatRelative, formatDuration, formatTime, truncateID, fmtActionType, sessionDuration } from '../utils.js'

// Action types available as filter chips.
const TYPE_FILTERS = [
  { label: 'All',       value: 'all' },
  { label: 'Bash',      value: 'run_command' },
  { label: 'WriteFile', value: 'write_file' },
  { label: 'EditFile',  value: 'edit_file' },
  { label: 'ReadFile',  value: 'read_file' },
  { label: 'Install',   value: 'install_package' },
]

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

    function sep() {
      const s = document.createElement('span')
      s.className = 'detail-meta-sep'
      s.textContent = '·'
      return s
    }

    const idSpan = document.createElement('span')
    idSpan.className = 'font-mono text-muted text-sm'
    idSpan.title = session.id
    idSpan.textContent = truncateID(session.id, 16)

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

    // Project path (shown if available)
    if (session.project) {
      const proj = document.createElement('span')
      proj.className = 'font-mono text-muted text-xs'
      proj.title = session.project
      // Show last 2 path segments to keep it short
      const parts = session.project.replace(/\\/g, '/').split('/').filter(Boolean)
      proj.textContent = '…/' + parts.slice(-2).join('/')
      metaRow.append(sep(), proj)
    }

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

    // ── Actions section ──
    const actionsSection = document.createElement('div')
    actionsSection.className = 'detail-section'

    const sectionHeader = document.createElement('div')
    sectionHeader.className = 'detail-section-header'

    const sectionTitle = document.createElement('div')
    sectionTitle.className = 'detail-section-title'
    sectionTitle.textContent = 'Actions'
    sectionHeader.appendChild(sectionTitle)
    actionsSection.appendChild(sectionHeader)

    if (actions.length === 0) {
      actionsSection.appendChild(EmptyState({ title: 'No actions recorded yet' }))
    } else {
      // Filter + search toolbar
      const toolbar = buildActionsToolbar(actions, actionsSection)
      actionsSection.appendChild(toolbar)
    }

    body.append(header, statsEl, actionsSection)

    // Render the table (may be filtered)
    if (actions.length > 0) {
      renderActionsTable(actionsSection, actions, 'all', '')
    }
  }

  function buildActionsToolbar(actions, actionsSection) {
    const toolbar = document.createElement('div')
    toolbar.className = 'actions-toolbar'

    // Type filter chips
    const chips = document.createElement('div')
    chips.className = 'actions-chips'
    let activeType = 'all'

    // Search input
    const searchWrap = document.createElement('div')
    searchWrap.className = 'actions-search-wrap'
    const searchInput = document.createElement('input')
    searchInput.type = 'text'
    searchInput.placeholder = 'Filter target…'
    searchInput.className = 'actions-search'
    const searchIcon = document.createElement('span')
    searchIcon.className = 'actions-search-icon'
    searchIcon.textContent = '⌕'
    searchWrap.append(searchIcon, searchInput)

    // Count label
    const countLabel = document.createElement('span')
    countLabel.className = 'actions-count text-muted text-xs'

    for (const { label, value } of TYPE_FILTERS) {
      // Only show chip if there are matching actions (or it's "All")
      if (value !== 'all' && !actions.some(a => a.action_type === value)) continue

      const chip = document.createElement('button')
      chip.className = 'lf-chip' + (value === 'all' ? ' lf-chip--active' : '')
      chip.textContent = label
      chip.dataset.type = value
      chip.addEventListener('click', () => {
        chips.querySelectorAll('.lf-chip').forEach(c => c.classList.remove('lf-chip--active'))
        chip.classList.add('lf-chip--active')
        activeType = value
        renderActionsTable(actionsSection, actions, activeType, searchInput.value)
      })
      chips.appendChild(chip)
    }

    searchInput.addEventListener('input', () => {
      renderActionsTable(actionsSection, actions, activeType, searchInput.value)
    })

    toolbar.append(chips, searchWrap, countLabel)
    return toolbar
  }

  function renderActionsTable(actionsSection, actions, typeFilter, searchQuery) {
    // Remove previous table
    const existing = actionsSection.querySelector('.actions-table-wrap')
    if (existing) existing.remove()

    const query = searchQuery.toLowerCase().trim()
    const filtered = actions.filter(a => {
      if (typeFilter !== 'all' && a.action_type !== typeFilter) return false
      if (query && !(a.target || '').toLowerCase().includes(query)) return false
      return true
    })

    // Update count label
    const countLabel = actionsSection.querySelector('.actions-count')
    if (countLabel) {
      countLabel.textContent = filtered.length === actions.length
        ? `${actions.length} actions`
        : `${filtered.length} of ${actions.length}`
    }

    const wrap = document.createElement('div')
    wrap.className = 'actions-table-wrap'

    if (filtered.length === 0) {
      wrap.appendChild(EmptyState({ title: 'No matching actions' }))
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
      for (const action of filtered) {
        tbody.appendChild(buildActionRow(action))
      }
      wrap.appendChild(table)
    }

    actionsSection.appendChild(wrap)
  }

  function buildActionRow(action) {
    const tr = document.createElement('tr')
    tr.className = 'data-row action-row'

    const timeCell = document.createElement('td')
    timeCell.className = 'font-mono text-muted text-sm'
    timeCell.textContent = formatTime(action.timestamp)

    const typeCell = document.createElement('td')
    typeCell.className = 'text-sm'
    typeCell.textContent = fmtActionType(action.action_type)

    const targetCell = document.createElement('td')
    targetCell.className = 'font-mono text-sm action-target-cell'
    targetCell.textContent = action.target || '—'
    if (action.target) targetCell.title = action.target

    const riskCell = document.createElement('td')
    riskCell.appendChild(RiskBadge(action.risk_class))

    const decisionCell = document.createElement('td')
    decisionCell.appendChild(DecisionBadge(action.decision))

    tr.append(timeCell, typeCell, targetCell, riskCell, decisionCell)

    // Expand row on click to show full target + result
    tr.addEventListener('click', () => toggleExpand(tr, action))

    return tr
  }

  function toggleExpand(tr, action) {
    const existing = tr.nextElementSibling
    if (existing?.classList.contains('action-expand-row')) {
      existing.remove()
      tr.classList.remove('action-row--expanded')
      return
    }

    tr.classList.add('action-row--expanded')
    const expandRow = document.createElement('tr')
    expandRow.className = 'action-expand-row'

    const expandCell = document.createElement('td')
    expandCell.colSpan = 5
    expandCell.className = 'action-expand-cell'

    if (action.target) {
      const targetBlock = document.createElement('div')
      targetBlock.className = 'expand-field'
      const label = document.createElement('span')
      label.className = 'expand-label'
      label.textContent = 'Target'
      const val = document.createElement('code')
      val.className = 'expand-value font-mono text-xs'
      val.textContent = action.target
      targetBlock.append(label, val)
      expandCell.appendChild(targetBlock)
    }

    if (action.result?.output) {
      const outputBlock = document.createElement('div')
      outputBlock.className = 'expand-field'
      const label = document.createElement('span')
      label.className = 'expand-label'
      label.textContent = 'Output'
      const val = document.createElement('pre')
      val.className = 'expand-output code-block text-xs'
      val.textContent = action.result.output.slice(0, 1000) +
                        (action.result.output.length > 1000 ? '\n… (truncated)' : '')
      outputBlock.append(label, val)
      expandCell.appendChild(outputBlock)
    }

    if (!action.target && !action.result?.output) {
      const none = document.createElement('span')
      none.className = 'text-muted text-xs'
      none.textContent = 'No additional detail'
      expandCell.appendChild(none)
    }

    expandRow.appendChild(expandCell)
    tr.insertAdjacentElement('afterend', expandRow)
  }

  load()
}
