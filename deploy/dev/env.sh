# Points ovr at the backends in compose.yaml. Source it: . deploy/dev/env.sh
export OVR_DATABASE_URL='postgres://ovr:ovr@localhost:5432/ovr?sslmode=disable'
export OVR_STORAGE_URL='s3://boxes?endpoint=http://localhost:9000&use_path_style=true&region=us-east-1'
export AWS_ACCESS_KEY_ID='ovr'
export AWS_SECRET_ACCESS_KEY='ovr-secret'
export OVR_OIDC_ISSUER='http://localhost:5556/dex'
export OVR_OIDC_CLIENT_ID='open-vagrant-registry'
export OVR_OIDC_CLIENT_SECRET='dev-client-secret'
# Server traces and UI monitoring go to OpenObserve.
export OTEL_EXPORTER_OTLP_ENDPOINT='http://localhost:5080/api/default'
export OTEL_EXPORTER_OTLP_HEADERS='Authorization=Basic%20cm9vdEBleGFtcGxlLmNvbTpPdnItZGV2LXBhc3Mx'
export OVR_RUM_PROVIDER='openobserve'
export OVR_RUM_URL='http://localhost:5080'
export OVR_RUM_ENV='development'
export OVR_RUM_REPLAY_SAMPLE_RATE='100'
OVR_RUM_CLIENT_TOKEN=$(curl -fsS -u 'root@example.com:Ovr-dev-pass1' http://localhost:5080/api/default/rumtoken 2>/dev/null |
  sed -n 's/.*"rum_token":"\([^"]*\)".*/\1/p')
export OVR_RUM_CLIENT_TOKEN
if [ -z "$OVR_RUM_CLIENT_TOKEN" ]; then
  unset OVR_RUM_PROVIDER
  echo "OpenObserve is not up: UI monitoring is off. Start the stack and source this again." >&2
fi
