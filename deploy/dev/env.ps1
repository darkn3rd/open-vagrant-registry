# Points ovr at the backends in compose.yaml. Dot-source it: . deploy/dev/env.ps1
$env:OVR_DATABASE_URL       = 'postgres://ovr:ovr@localhost:5432/ovr?sslmode=disable'
$env:OVR_STORAGE_URL        = 's3://boxes?endpoint=http://localhost:9000&use_path_style=true&region=us-east-1'
$env:AWS_ACCESS_KEY_ID      = 'ovr'
$env:AWS_SECRET_ACCESS_KEY  = 'ovr-secret'
$env:OVR_OIDC_ISSUER        = 'http://localhost:5556/dex'
$env:OVR_OIDC_CLIENT_ID     = 'open-vagrant-registry'
$env:OVR_OIDC_CLIENT_SECRET = 'dev-client-secret'
$env:OTEL_EXPORTER_OTLP_ENDPOINT = 'http://localhost:4318'
