/**
 * Empty and error state components.
 */

/**
 * @param {{ title: string, description?: string, code?: string }} opts
 */
export function EmptyState({ title, description, code } = {}) {
  const el = document.createElement('div')
  el.className = 'empty-state'
  el.innerHTML = `
    <div class="empty-state-icon">○</div>
    <div class="empty-state-title">${title ?? 'Nothing here'}</div>
    ${description ? `<div class="empty-state-desc">${description}</div>` : ''}
    ${code       ? `<code class="empty-state-code">${code}</code>` : ''}
  `
  return el
}

/** Inline error message with optional retry. */
export function ErrorState(message) {
  const el = document.createElement('div')
  el.className = 'error-state'
  el.innerHTML = `<p class="text-muted">${message}</p>`
  return el
}

/** Loading skeleton for a table body — renders n placeholder rows. */
export function SkeletonRows(n = 5) {
  const frag = document.createDocumentFragment()
  const widths = [80, 60, 100, 70, 60, 40, 50]
  for (let i = 0; i < n; i++) {
    const tr = document.createElement('tr')
    tr.className = 'skeleton-row'
    tr.style.cssText = 'display: table-row;'
    for (const w of widths) {
      const td = document.createElement('td')
      const cell = document.createElement('div')
      cell.className = 'skeleton skeleton-cell'
      cell.style.width = w + 'px'
      td.appendChild(cell)
      tr.appendChild(td)
    }
    frag.appendChild(tr)
  }
  return frag
}
