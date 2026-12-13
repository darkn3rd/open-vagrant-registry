/**
 * Real user monitoring. The server writes its settings into index.html; with
 * none there, nothing loads. Each provider's SDK is its own chunk, fetched
 * only when chosen.
 */

export interface RumOptions {
  provider: 'openobserve' | 'faro' | 'otel'
  url: string
  clientToken?: string
  applicationId: string
  service: string
  env: string
  version: string
  sessionSampleRate: number
  organizationIdentifier?: string
  sessionReplaySampleRate?: number
  defaultPrivacyLevel?: 'allow' | 'mask-user-input' | 'mask'
}

export interface RumUser {
  id: string
  name?: string
}

export interface Rum {
  setUser(user?: RumUser): void
}

/** Requests to this server carry the browser trace, so they join it. */
export function sameOrigin(url: string): boolean {
  try {
    return new URL(url, window.location.href).origin === window.location.origin
  } catch {
    return false
  }
}

function readOptions(): RumOptions | undefined {
  const el = document.getElementById('ovr-options')
  if (!el?.textContent) return undefined
  try {
    return (JSON.parse(el.textContent) as { rum?: RumOptions }).rum
  } catch {
    return undefined
  }
}

let started: Promise<Rum | undefined> = Promise.resolve(undefined)

/**
 * Starts the configured SDK. The promise settles once it runs, so requests
 * made after it carry the trace; a slow or failed load gives up after
 * maxWait rather than hold up the page.
 */
export function startRum(maxWait = 1500): Promise<void> {
  const o = readOptions()
  if (!o) return Promise.resolve()
  const load = {
    openobserve: () => import('./openobserve'),
    faro: () => import('./faro'),
    otel: () => import('./otel'),
  }[o.provider]
  if (!load) return Promise.resolve()
  started = load()
    .then((m) => m.start(o))
    .catch((err) => {
      console.warn('RUM did not start', err)
      return undefined
    })
  return Promise.race([started.then(() => undefined), new Promise<void>((r) => setTimeout(r, maxWait))])
}

/** Names the signed-in user in RUM data, or clears it after sign-out. */
export function setRumUser(user?: RumUser) {
  void started.then((r) => r?.setUser(user))
}
