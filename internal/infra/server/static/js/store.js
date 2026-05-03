/**
 * Minimal reactive key/value store.
 * Subscribers are called synchronously when a key changes.
 */
class Store {
  #state = {}
  #listeners = new Map()

  get(key) {
    return this.#state[key]
  }

  set(key, value) {
    this.#state[key] = value
    this.#listeners.get(key)?.forEach(fn => fn(value))
  }

  /** Subscribe to changes on key. Returns an unsubscribe function. */
  on(key, fn) {
    if (!this.#listeners.has(key)) {
      this.#listeners.set(key, new Set())
    }
    this.#listeners.get(key).add(fn)
    return () => this.#listeners.get(key)?.delete(fn)
  }
}

export const store = new Store()
