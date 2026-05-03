/**
 * Typed fetch wrapper for the SentinelOS REST API.
 * All responses are { data: T } | { error: { code, message } } envelopes.
 */

async function get(path) {
  const res = await fetch(path, {
    headers: { Accept: 'application/json' },
  })
  const body = await res.json()
  if (body.error) {
    throw new Error(`${body.error.code}: ${body.error.message}`)
  }
  return body.data
}

export const api = {
  health:        ()           => fetch('/health').then(r => r.json()),
  getSessions:   (params = {}) => get('/api/v1/sessions?'  + new URLSearchParams(params)),
  getSession:    (id)          => get(`/api/v1/sessions/${id}`),
  getActions:    (id)          => get(`/api/v1/sessions/${id}/actions`),
  getCapsules:   (params = {}) => get('/api/v1/capsules?'  + new URLSearchParams(params)),
  getCapsule:    (id)          => get(`/api/v1/capsules/${id}`),
  deleteCapsule: async (id) => {
    const res = await fetch(`/api/v1/capsules/${id}`, { method: 'DELETE' })
    if (!res.ok && res.status !== 204) {
      const body = await res.json().catch(() => ({}))
      throw new Error(body.error?.message ?? `HTTP ${res.status}`)
    }
  },
}

/** Open an SSE connection to /api/v1/events. Returns the EventSource instance. */
export function openEventStream() {
  return new EventSource('/api/v1/events')
}
