# Points ovr at the backends in compose.yaml. Source it: . deploy/dev/env.sh
export OVR_DATABASE_URL='postgres://ovr:ovr@localhost:5432/ovr?sslmode=disable'
export OVR_STORAGE_URL='s3://boxes?endpoint=http://localhost:9000&use_path_style=true&region=us-east-1'
export AWS_ACCESS_KEY_ID='ovr'
export AWS_SECRET_ACCESS_KEY='ovr-secret'
export OVR_OIDC_ISSUER='http://localhost:5556/dex'
export OVR_OIDC_CLIENT_ID='open-vagrant-registry'
export OVR_OIDC_CLIENT_SECRET='dev-client-secret'
export OTEL_EXPORTER_OTLP_ENDPOINT='http://localhost:4318'
