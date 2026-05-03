/**
 * Minimal hash-based router.
 * Routes are matched in registration order; the first match wins.
 * Parameterised segments are prefixed with ":" e.g. /sessions/:id
 */
const routes = []
let currentCleanup = null

/**
 * Register a route.
 * @param {string} pattern  e.g. "/sessions/:id"
 * @param {function} handler  called with matched params object
 */
export function route(pattern, handler) {
  routes.push({ pattern, handler })
}

/** Navigate to a hash path (prepends # automatically). */
export function navigate(path) {
  window.location.hash = path.startsWith('#') ? path : '#' + path
}

function matchRoute(pattern, path) {
  const pp = pattern.split('/')
  const hp = path.split('/')
  if (pp.length !== hp.length) return null
  const params = {}
  for (let i = 0; i < pp.length; i++) {
    if (pp[i].startsWith(':')) {
      params[pp[i].slice(1)] = decodeURIComponent(hp[i])
    } else if (pp[i] !== hp[i]) {
      return null
    }
  }
  return params
}

function resolve() {
  // Run previous view's cleanup
  if (currentCleanup) {
    currentCleanup()
    currentCleanup = null
  }

  const hash = window.location.hash.slice(1) || '/sessions'

  for (const { pattern, handler } of routes) {
    const params = matchRoute(pattern, hash)
    if (params !== null) {
      const cleanup = handler(params)
      currentCleanup = typeof cleanup === 'function' ? cleanup : null
      return
    }
  }
}

window.addEventListener('hashchange', resolve)
window.addEventListener('DOMContentLoaded', resolve)
