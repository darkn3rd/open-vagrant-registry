import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http'
import { registerInstrumentations } from '@opentelemetry/instrumentation'
import { DocumentLoadInstrumentation } from '@opentelemetry/instrumentation-document-load'
import { FetchInstrumentation } from '@opentelemetry/instrumentation-fetch'
import { UserInteractionInstrumentation } from '@opentelemetry/instrumentation-user-interaction'
import { XMLHttpRequestInstrumentation } from '@opentelemetry/instrumentation-xml-http-request'
import { resourceFromAttributes } from '@opentelemetry/resources'
import { BatchSpanProcessor, WebTracerProvider } from '@opentelemetry/sdk-trace-web'
import { ATTR_SERVICE_NAME, ATTR_SERVICE_VERSION } from '@opentelemetry/semantic-conventions'
import type { Rum, RumOptions } from '.'

const noop: Rum = { setUser() {} }

export function start(o: RumOptions): Rum {
  // Sample whole page loads: a page left out sends no trace headers, so the
  // server still samples its requests itself.
  if (Math.random() * 100 >= o.sessionSampleRate) return noop
  const provider = new WebTracerProvider({
    resource: resourceFromAttributes({
      [ATTR_SERVICE_NAME]: o.service,
      [ATTR_SERVICE_VERSION]: o.version,
      'deployment.environment.name': o.env,
    }),
    spanProcessors: [new BatchSpanProcessor(new OTLPTraceExporter({ url: o.url }))],
  })
  // W3C traceparent, the format the server reads.
  provider.register()
  const ignore = [o.url]
  registerInstrumentations({
    instrumentations: [
      new DocumentLoadInstrumentation(),
      new UserInteractionInstrumentation(),
      // Both add the trace header to same-origin requests only.
      new FetchInstrumentation({ ignoreUrls: ignore }),
      new XMLHttpRequestInstrumentation({ ignoreUrls: ignore }),
    ],
  })
  return noop
}
