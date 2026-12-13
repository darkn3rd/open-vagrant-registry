import { openobserveRum } from '@openobserve/browser-rum'
import { sameOrigin, type Rum, type RumOptions } from '.'

export async function start(o: RumOptions): Promise<Rum> {
  const u = new URL(o.url)
  openobserveRum.init({
    applicationId: o.applicationId,
    clientToken: o.clientToken!,
    site: u.host + u.pathname.replace(/\/+$/, ''),
    insecureHTTP: u.protocol === 'http:',
    organizationIdentifier: o.organizationIdentifier,
    apiVersion: 'v1',
    service: o.service,
    env: o.env,
    version: o.version,
    sessionSampleRate: o.sessionSampleRate,
    sessionReplaySampleRate: o.sessionReplaySampleRate ?? 0,
    defaultPrivacyLevel: o.defaultPrivacyLevel,
    trackResources: true,
    trackLongTasks: true,
    trackUserInteractions: true,
    allowedTracingUrls: [{ match: sameOrigin, propagatorTypes: ['tracecontext'] }],
    // The SDK reports on itself to the same place; nothing here needs it.
    telemetrySampleRate: 0,
  })
  if ((o.sessionReplaySampleRate ?? 0) > 0) openobserveRum.startSessionReplayRecording()
  // The session starts asynchronously; requests before that carry no trace.
  // An unsampled session never starts, hence the limit.
  for (let deadline = Date.now() + 1500; !openobserveRum.getInternalContext() && Date.now() < deadline; ) {
    await new Promise((r) => setTimeout(r, 10))
  }
  return {
    setUser(user) {
      if (user) openobserveRum.setUser({ id: user.id, name: user.name })
      else openobserveRum.clearUser()
    },
  }
}
