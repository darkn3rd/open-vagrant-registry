import { getWebInstrumentations, initializeFaro } from '@grafana/faro-web-sdk'
import { TracingInstrumentation } from '@grafana/faro-web-tracing'
import type { Rum, RumOptions } from '.'

export function start(o: RumOptions): Rum {
  const faro = initializeFaro({
    url: o.url,
    apiKey: o.clientToken,
    // The app name becomes service.name on browser spans.
    app: { name: o.service, version: o.version, environment: o.env },
    sessionTracking: { samplingRate: o.sessionSampleRate / 100 },
    instrumentations: [
      ...getWebInstrumentations(),
      // Requests to this server join the browser trace; Faro adds the header
      // to same-origin requests only. An unsampled session sends none, so the
      // server still samples those requests itself.
      new TracingInstrumentation({ omitTraceContextForUnsampledSessions: true }),
    ],
  })
  return {
    setUser(user) {
      if (user) faro.api.setUser({ id: user.id, username: user.name })
      else faro.api.resetUser()
    },
  }
}
