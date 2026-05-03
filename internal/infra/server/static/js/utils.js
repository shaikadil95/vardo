/**
 * Formatting utilities.
 */

/** Format an ISO timestamp as a relative "2m ago" / "3d ago" label. */
export function formatRelative(iso) {
  const diff = Date.now() - new Date(iso).getTime()
  const s = Math.floor(diff / 1000)
  if (s < 60)         return 'just now'
  if (s < 3600)       return `${Math.floor(s / 60)}m ago`
  if (s < 86400)      return `${Math.floor(s / 3600)}h ago`
  if (s < 86400 * 7)  return `${Math.floor(s / 86400)}d ago`
  return new Date(iso).toLocaleDateString()
}

/** Format a duration in milliseconds as "4m 23s" / "1h 12m". */
export function formatDuration(ms) {
  if (ms < 0) ms = 0
  const s = Math.floor(ms / 1000)
  const m = Math.floor(s / 60)
  const h = Math.floor(m / 60)
  if (h > 0)  return `${h}h ${m % 60}m`
  if (m > 0)  return `${m}m ${s % 60}s`
  return `${s}s`
}

/** Format an ISO timestamp as HH:MM:SS (local time). */
export function formatTime(iso) {
  const d = new Date(iso)
  return d.toLocaleTimeString('en-US', {
    hour12: false,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

/** Return the first `n` characters of a ULID with an ellipsis. */
export function truncateID(id, n = 8) {
  if (!id) return '—'
  return id.length > n ? id.slice(0, n) + '…' : id
}

/** Map domain action_type to a short human label. */
export function fmtActionType(type) {
  const map = {
    write_file:     'WriteFile',
    edit_file:      'EditFile',
    delete_file:    'DeleteFile',
    move_file:      'MoveFile',
    read_file:      'ReadFile',
    list_directory: 'ListDir',
    install_package:'InstallPkg',
    remove_package: 'RemovePkg',
    run_command:    'Bash',
    run_script:     'Script',
    fetch_url:      'FetchURL',
    user_prompt:    'UserPrompt',
  }
  return map[type] ?? type
}

/** Compute session duration in ms (live session uses current time). */
export function sessionDuration(session) {
  const start = new Date(session.started_at).getTime()
  const end = session.ended_at ? new Date(session.ended_at).getTime() : Date.now()
  return end - start
}
