/**
 * Badge components — returns a <span> element, no inner HTML manipulation.
 */

function badge(cls, text) {
  const el = document.createElement('span')
  el.className = `badge ${cls}`
  el.textContent = text
  return el
}

/** Coloured agent label: claude | copilot | vscode | cursor */
export function AgentBadge(agent) {
  const a = (agent || 'unknown').toLowerCase()
  return badge(`badge-agent--${a}`, a)
}

/** Coloured risk level: low | medium | high | critical */
export function RiskBadge(risk) {
  const r = (risk || 'unknown').toLowerCase()
  const labels = { low: 'LOW', medium: 'MED', high: 'HIGH', critical: 'CRIT', unknown: '—' }
  return badge(`badge-risk--${r}`, labels[r] ?? r.toUpperCase())
}

/** Active / Ended status badge. */
export function StatusBadge(isActive) {
  return badge(
    isActive ? 'badge-status--active' : 'badge-status--ended',
    isActive ? 'Active' : 'Ended',
  )
}

/** Decision badge: allow | deny | warn */
export function DecisionBadge(decision) {
  const d = (decision || '—').toLowerCase()
  return badge(`badge-decision--${d}`, d)
}
