# Points ovr at the backends in compose.yaml. Dot-source it: . deploy/dev/env.ps1
$env:OVR_DATABASE_URL       = 'postgres://ovr:ovr@localhost:5432/ovr?sslmode=disable'
$env:OVR_STORAGE_URL        = 's3://boxes?endpoint=http://localhost:9000&use_path_style=true&region=us-east-1'
$env:AWS_ACCESS_KEY_ID      = 'ovr'
$env:AWS_SECRET_ACCESS_KEY  = 'ovr-secret'
$env:OVR_OIDC_ISSUER        = 'http://localhost:5556/dex'
$env:OVR_OIDC_CLIENT_ID     = 'open-vagrant-registry'
$env:OVR_OIDC_CLIENT_SECRET = 'dev-client-secret'
# Server traces and UI monitoring go to OpenObserve.
$env:OTEL_EXPORTER_OTLP_ENDPOINT = 'http://localhost:5080/api/default'
$env:OTEL_EXPORTER_OTLP_HEADERS  = 'Authorization=Basic%20cm9vdEBleGFtcGxlLmNvbTpPdnItZGV2LXBhc3Mx'
$env:OVR_RUM_PROVIDER            = 'openobserve'
$env:OVR_RUM_URL                 = 'http://localhost:5080'
$env:OVR_RUM_ENV                 = 'development'
$env:OVR_RUM_REPLAY_SAMPLE_RATE  = '100'
try {
  $env:OVR_RUM_CLIENT_TOKEN = (Invoke-RestMethod -Uri 'http://localhost:5080/api/default/rumtoken' -Headers @{ Authorization = 'Basic cm9vdEBleGFtcGxlLmNvbTpPdnItZGV2LXBhc3Mx' }).data.rum_token
} catch {
  Remove-Item Env:OVR_RUM_PROVIDER, Env:OVR_RUM_CLIENT_TOKEN -ErrorAction SilentlyContinue
  Write-Warning 'OpenObserve is not up: UI monitoring is off. Start the stack and dot-source this again.'
}
