import { api } from '../api.js'
import { AgentBadge } from '../components/badge.js'
import { EmptyState, ErrorState, SkeletonRows } from '../components/empty.js'
import { showPanel, closePanel } from '../components/panel.js'
import { formatRelative, formatDuration, truncateID } from '../utils.js'

// Similarity weights — must match internal/adapter/capsule/similarity/evaluator.go
const WEIGHTS = {
  Branch:  0.40,
  Project: 0.25,
  Files:   0.20,
  Agent:   0.10,
  Recency: 0.05,
}
const ACTIVATION_THRESHOLD = 0.55

export function CapsulesView(container) {
  let capsules = []
  let filterBranch = 'all'
  let filterAgent  = 'all'
  let branchOptionsBuilt = false
  let agentOptionsBuilt  = false

  container.innerHTML = `
    <div class="view-capsules">
      <div class="view-header">
        <h1 class="page-title">Capsules</h1>
        <span id="capsule-count" class="capsule-count"></span>
      </div>
      <p class="view-description">
        Context capsules are auto-created when a session ends. They activate in future
        sessions when the branch, project, and files overlap above the
        <span class="threshold-badge">${ACTIVATION_THRESHOLD} threshold</span>.
      </p>
      <div class="filter-bar" style="margin-top: var(--space-4);">
        <select class="filter-select" id="filter-branch">
          <option value="all">Any branch</option>
        </select>
        <select class="filter-select" id="filter-agent">
          <option value="all">Any agent</option>
        </select>
      </div>
      <div id="capsules-body"></div>
    </div>
  `

  const branchSel = container.querySelector('#filter-branch')
  const agentSel  = container.querySelector('#filter-agent')
  branchSel.addEventListener('change', () => { filterBranch = branchSel.value; renderRows() })
  agentSel.addEventListener('change',  () => { filterAgent  = agentSel.value;  renderRows() })

  function filtered() {
    return capsules.filter(c => {
      if (filterBranch !== 'all' && c.sci.branch !== filterBranch)  return false
      if (filterAgent  !== 'all' && c.sci.agent  !== filterAgent)   return false
      return true
    })
  }

  function renderRows() {
    const body = container.querySelector('#capsules-body')
    const list = filtered()

    if (capsules.length === 0) {
      body.innerHTML = ''
      body.appendChild(EmptyState({
        title: 'No capsules yet',
        description: 'Capsules are created automatically when a session ends.',
        code: 'sentinel end',
      }))
      return
    }

    if (list.length === 0) {
      body.innerHTML = ''
      body.appendChild(EmptyState({ title: 'No capsules match this filter' }))
      return
    }

    let tbody = body.querySelector('tbody')
    if (!tbody) {
      body.innerHTML = `
        <table class="data-table">
          <thead>
            <tr>
              <th>ID</th>
              <th>Agent</th>
              <th>Branch</th>
              <th>Files</th>
              <th>Created</th>
              <th>Summary</th>
            </tr>
          </thead>
          <tbody></tbody>
        </table>
      `
      tbody = body.querySelector('tbody')
    }

    tbody.innerHTML = ''
    for (const c of list) {
      tbody.appendChild(buildRow(c))
    }
  }

  function buildRow(c) {
    const tr = document.createElement('tr')
    tr.className = 'data-row clickable'
    tr.title = 'View capsule details'

    const idCell = document.createElement('td')
    idCell.className = 'font-mono text-muted text-sm'
    idCell.title = c.id
    idCell.textContent = truncateID(c.id)

    const agentCell = document.createElement('td')
    agentCell.appendChild(AgentBadge(c.sci.agent))

    const branchCell = document.createElement('td')
    branchCell.className = 'text-sm'
    branchCell.textContent = c.sci.branch || '—'

    const filesCell = document.createElement('td')
    filesCell.className = 'text-sm text-muted font-mono'
    filesCell.textContent = (c.sci.files?.length ?? 0)

    const createdCell = document.createElement('td')
    createdCell.className = 'text-sm text-muted'
    createdCell.textContent = formatRelative(c.created_at)

    const summaryCell = document.createElement('td')
    summaryCell.className = 'capsule-summary-cell text-sm text-muted'
    summaryCell.textContent = c.artifact?.action_summary ?? '—'

    tr.append(idCell, agentCell, branchCell, filesCell, createdCell, summaryCell)
    tr.addEventListener('click', () => openDetailPanel(c))
    return tr
  }

  function buildOptions() {
    if (!branchOptionsBuilt) {
      const branches = [...new Set(capsules.map(c => c.sci.branch).filter(Boolean))]
      for (const b of branches) {
        const opt = document.createElement('option')
        opt.value = opt.textContent = b
        branchSel.appendChild(opt)
      }
      branchOptionsBuilt = true
    }
    if (!agentOptionsBuilt) {
      const agents = [...new Set(capsules.map(c => c.sci.agent).filter(Boolean))]
      for (const a of agents) {
        const opt = document.createElement('option')
        opt.value = opt.textContent = a
        agentSel.appendChild(opt)
      }
      agentOptionsBuilt = true
    }
  }

  function updateCount() {
    const el = container.querySelector('#capsule-count')
    if (capsules.length > 0) {
      el.textContent = `${capsules.length} capsule${capsules.length !== 1 ? 's' : ''}`
    } else {
      el.textContent = ''
    }
  }

  function openDetailPanel(capsule) {
    showPanel({
      title: 'Context Capsule',
      actions: [
        {
          icon: `<svg viewBox="0 0 16 16" stroke="currentColor" stroke-width="1.5" width="14" height="14">
            <path d="M2 4h3l2-2h6v10h-2M2 4v8h6V4H2z" stroke-linejoin="round"/>
            <path d="M7 12l2 2 4-5" stroke-linecap="round" stroke-linejoin="round"/>
          </svg>`,
          label: 'Delete capsule',
          cls: 'btn-icon--danger',
          onClick: () => confirmDelete(capsule),
        },
      ],
      renderBody: (body) => renderPanelBody(body, capsule),
    })
  }

  function confirmDelete(capsule) {
    showPanel({
      title: 'Delete Capsule?',
      renderBody: (body) => {
        body.innerHTML = `
          <div class="delete-confirm-box">
            <p class="text-sm" style="color: var(--text-secondary); margin-bottom: var(--space-4);">
              This will permanently remove the capsule
              <code class="inline-code">${truncateID(capsule.id)}</code>.
              It cannot be undone.
            </p>
            <div style="display: flex; gap: var(--space-2);">
              <button class="btn btn-danger" id="confirm-delete-btn">Delete</button>
              <button class="btn btn-ghost" id="cancel-delete-btn">Cancel</button>
            </div>
            <p class="delete-error text-sm" id="delete-error" style="display:none; margin-top:var(--space-3);"></p>
          </div>
        `
        body.querySelector('#cancel-delete-btn').addEventListener('click', () => {
          openDetailPanel(capsule)
        })
        body.querySelector('#confirm-delete-btn').addEventListener('click', async () => {
          const btn = body.querySelector('#confirm-delete-btn')
          const errEl = body.querySelector('#delete-error')
          btn.disabled = true
          btn.textContent = 'Deleting…'
          try {
            await api.deleteCapsule(capsule.id)
            // Remove from local list and re-render
            capsules = capsules.filter(c => c.id !== capsule.id)
            updateCount()
            renderRows()
            closePanel()
          } catch (err) {
            btn.disabled = false
            btn.textContent = 'Delete'
            errEl.textContent = err.message
            errEl.style.display = 'block'
            errEl.style.color = 'var(--color-error)'
          }
        })
      },
    })
  }

  async function load() {
    try {
      capsules = await api.getCapsules({ limit: 200 })
      updateCount()
      buildOptions()
      renderRows()
    } catch (err) {
      container.querySelector('#capsules-body').innerHTML = ''
      container.querySelector('#capsules-body').appendChild(ErrorState(err.message))
    }
  }

  // Skeleton while loading
  const body = container.querySelector('#capsules-body')
  body.innerHTML = `<table class="data-table"><thead><tr>
    <th>ID</th><th>Agent</th><th>Branch</th><th>Files</th><th>Created</th><th>Summary</th>
  </tr></thead><tbody></tbody></table>`
  body.querySelector('tbody').appendChild(SkeletonRows(5))

  load()

  return () => closePanel()
}

// ── Panel body renderer ─────────────────────────────────────────────────────

function renderPanelBody(body, c) {
  const sci = c.sci ?? {}
  const artifact = c.artifact ?? {}

  // Metadata grid
  const metaSection = section('Identity')
  const grid = document.createElement('div')
  grid.className = 'panel-meta-grid'

  const sessionLink = document.createElement('a')
  sessionLink.href = `#/sessions/${c.session_id}`
  sessionLink.className = 'panel-link font-mono'
  sessionLink.textContent = truncateID(c.session_id)
  sessionLink.title = c.session_id
  sessionLink.addEventListener('click', () => closePanel())

  appendMetaRow(grid, 'Capsule',   mono(truncateID(c.id, 16), c.id))
  appendMetaRow(grid, 'Session',   sessionLink)
  appendMetaRow(grid, 'Created',   text(formatRelative(c.created_at)))
  metaSection.appendChild(grid)

  // SCI context
  const sciSection = section('Context')
  const sciGrid = document.createElement('div')
  sciGrid.className = 'panel-meta-grid'

  const sessionDurationMs = sci.ended_at && sci.started_at
    ? new Date(sci.ended_at).getTime() - new Date(sci.started_at).getTime()
    : null

  appendMetaRow(sciGrid, 'Agent',   AgentBadge(sci.agent))
  appendMetaRow(sciGrid, 'Branch',  text(sci.branch || '—'))
  appendMetaRow(sciGrid, 'Project', mono(shortenPath(sci.project), sci.project))
  if (sessionDurationMs !== null) {
    appendMetaRow(sciGrid, 'Duration', text(formatDuration(sessionDurationMs)))
  }
  sciSection.appendChild(sciGrid)

  // Similarity factors
  const simSection = section('Similarity Factors')
  simSection.appendChild(buildSimBars(sci))

  // Action summary
  const summarySection = section('Action Summary')
  const summaryEl = document.createElement('p')
  summaryEl.className = 'panel-summary-text text-sm'
  summaryEl.style.color = 'var(--text-secondary)'
  summaryEl.style.lineHeight = 'var(--leading-normal)'
  summaryEl.textContent = artifact.action_summary || 'No summary available.'
  summarySection.appendChild(summaryEl)

  // Files touched
  if (sci.files?.length) {
    const filesSection = section(`Files Touched (${sci.files.length})`)
    filesSection.appendChild(buildFileList(sci.files))
    body.append(metaSection, sciSection, simSection, summarySection, filesSection)
  } else {
    body.append(metaSection, sciSection, simSection, summarySection)
  }
}

function buildSimBars(sci) {
  const container = document.createElement('div')
  container.className = 'sim-bars'

  const recencyScore = computeRecency(sci.ended_at)

  const rows = [
    { label: 'Branch',  weight: WEIGHTS.Branch,  hint: sci.branch  || '—' },
    { label: 'Project', weight: WEIGHTS.Project,  hint: shortenPath(sci.project) },
    { label: 'Files',   weight: WEIGHTS.Files,    hint: `${sci.files?.length ?? 0} file${sci.files?.length !== 1 ? 's' : ''}` },
    { label: 'Agent',   weight: WEIGHTS.Agent,    hint: sci.agent   || '—' },
    { label: 'Recency', weight: WEIGHTS.Recency,  hint: `${(recencyScore * WEIGHTS.Recency).toFixed(3)} actual` },
  ]

  const maxWeight = WEIGHTS.Branch // 0.40 is the maximum single-factor weight

  for (const row of rows) {
    const el = document.createElement('div')
    el.className = 'sim-row'

    const labelEl = document.createElement('span')
    labelEl.className = 'sim-label text-muted'
    labelEl.textContent = row.label

    const track = document.createElement('div')
    track.className = 'sim-bar-track'
    const fill = document.createElement('div')
    fill.className = 'sim-bar-fill'
    // Defer fill width so CSS transition plays
    requestAnimationFrame(() => {
      fill.style.width = `${(row.weight / maxWeight) * 100}%`
    })
    track.appendChild(fill)

    const valueEl = document.createElement('span')
    valueEl.className = 'sim-value'
    valueEl.textContent = row.weight.toFixed(2)

    const hintEl = document.createElement('span')
    hintEl.className = 'sim-hint text-muted text-xs'
    hintEl.textContent = row.hint

    el.append(labelEl, track, valueEl, hintEl)
    container.appendChild(el)
  }

  // Threshold note
  const note = document.createElement('p')
  note.className = 'sim-threshold-note text-xs text-muted'
  note.innerHTML = `Activation threshold: <strong style="color:var(--text-secondary)">${ACTIVATION_THRESHOLD}</strong> of 1.00`
  container.appendChild(note)

  return container
}

function buildFileList(files) {
  const MAX_SHOWN = 12
  const shown = files.slice(0, MAX_SHOWN)
  const rest  = files.length - MAX_SHOWN

  const el = document.createElement('div')
  const ul = document.createElement('ul')
  ul.className = 'file-list'

  for (const f of shown) {
    const li = document.createElement('li')
    li.className = 'file-list-item'
    li.textContent = f
    ul.appendChild(li)
  }

  el.appendChild(ul)

  if (rest > 0) {
    const toggle = document.createElement('button')
    toggle.className = 'btn-text text-xs text-muted'
    toggle.style.cssText = 'margin-top: var(--space-2); cursor: pointer; background: none; border: none; padding: 0;'
    toggle.textContent = `+${rest} more`
    toggle.addEventListener('click', () => {
      for (const f of files.slice(MAX_SHOWN)) {
        const li = document.createElement('li')
        li.className = 'file-list-item'
        li.textContent = f
        ul.appendChild(li)
      }
      toggle.remove()
    })
    el.appendChild(toggle)
  }

  return el
}

// ── Helpers ─────────────────────────────────────────────────────────────────

function section(label) {
  const el = document.createElement('div')
  el.className = 'panel-section'
  const title = document.createElement('div')
  title.className = 'panel-section-label'
  title.textContent = label
  el.appendChild(title)
  return el
}

function appendMetaRow(grid, key, valueEl) {
  const k = document.createElement('span')
  k.className = 'panel-meta-key'
  k.textContent = key
  grid.append(k, valueEl)
}

function text(content) {
  const el = document.createElement('span')
  el.className = 'panel-meta-val'
  el.textContent = content
  return el
}

function mono(display, full) {
  const el = document.createElement('span')
  el.className = 'panel-meta-val font-mono text-sm'
  el.textContent = display
  if (full && full !== display) el.title = full
  return el
}

function shortenPath(p) {
  if (!p) return '—'
  // Show only last 2 path segments to save space
  const parts = p.replace(/\\/g, '/').split('/').filter(Boolean)
  if (parts.length <= 2) return p
  return '…/' + parts.slice(-2).join('/')
}

/**
 * Compute recency weight [0.0, 1.0] — mirrors recencyWeight() in evaluator.go.
 * 1.0 for sessions ended <1h ago, linear decay to 0.0 at 30 days.
 */
function computeRecency(endedAtISO) {
  if (!endedAtISO) return 0
  const hours = (Date.now() - new Date(endedAtISO).getTime()) / 3_600_000
  if (hours <= 1)   return 1.0
  if (hours >= 720) return 0.0  // 30 days
  return 1 - (hours - 1) / (720 - 1)
}
