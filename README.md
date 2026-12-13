# Open Vagrant Registry

A self-hosted Vagrant box registry. It implements the HCP Vagrant Box
Registry API (2022-09-30) and the older Vagrant Cloud API, so the stock
`vagrant` CLI and Packer publish to it and pull from it unchanged. One Go
binary holds the server, the API and the web UI.

* **Database:** SQLite (default, zero setup) or PostgreSQL.
* **Box storage:** a local directory, S3 or anything S3-compatible (RustFS,
  SeaweedFS, Garage, Cloudflare R2, Backblaze B2), Azure Blob Storage, or
  Google Cloud Storage.
* **Sign-in:** any OpenID Connect provider (Keycloak, Dex, Entra ID, Okta,
  Google...). Automation uses service principal keys.
* **Model:** organizations → projects → registries → boxes → versions →
  providers → architectures, with owner / admin / contributor / viewer roles.

## Quick start

```sh
mise install           # Go and Node, pinned in mise.toml
mise run all           # or, with your own Go 1.26+ and Node 22+: make ui build
export OVR_OIDC_ISSUER=https://idp.example.com/realms/main
export OVR_OIDC_CLIENT_ID=open-vagrant-registry
export OVR_OIDC_CLIENT_SECRET=...
./bin/ovr serve        # http://localhost:8080
```

The first person to sign in becomes owner of `default-org`, which starts with
a `default-project`. Without OIDC settings the server still runs, but the UI
is read-only and only service principals can write.

To try it with no identity provider at all, create a service principal from
the command line:

```sh
./bin/ovr admin create-service-principal -name ci -role admin
```

## Using it with Vagrant

Point Vagrant at the server and give it service principal credentials (create
them in the UI under **Service principals**, or with the command above):

```sh
export VAGRANT_SERVER_URL=https://boxes.example.com
export HCP_AUTH_URL=https://boxes.example.com
export HCP_CLIENT_ID=...
export HCP_CLIENT_SECRET=...

vagrant cloud publish acme/debian-12 12.8.0 libvirt debian.box \
  --architecture amd64 --default-architecture --release
vagrant box add acme/debian-12
```

`acme` is a registry, created in the UI or through the HCP API. Public boxes
need no credentials to download. Pulls of private boxes use the same
`HCP_*` variables.

## Configuration

Settings come from these places; each one overrides the ones before it:

1. built-in defaults;
2. a config file in YAML, JSON or TOML, given with `--config FILE` or
   `OVR_CONFIG` (the extension picks the format);
3. a document in Consul KV or etcd, if the file names one;
4. `OVR_*` environment variables.

```sh
ovr --config /etc/ovr/ovr.yaml serve
ovr --config /etc/ovr/ovr.yaml config   # print the merged settings, secrets hidden
```

[deploy/ovr.example.yaml](deploy/ovr.example.yaml) lists every setting at
its default. A key the server does not know is an error, so a typo is not
silently ignored.

| Variable | File key | Default | |
|---|---|---|---|
| `OVR_LISTEN` | `listen` | `:8080` | listen address |
| `OVR_PUBLIC_URL` | `public_url` | `http://localhost:8080` | external URL; used in upload, download and callback URLs |
| `OVR_DATABASE_URL` | `database.url` | `sqlite://ovr.db` | or `postgres://user:pass@host/db?sslmode=...` |
| `OVR_STORAGE_URL` | `storage.url` | `./data/boxes` | a directory, or `s3://bucket?region=...`, `s3://bucket?endpoint=http://localhost:9000&use_path_style=true`, `azblob://container`, `gs://bucket` |
| `OVR_STORAGE_PROXY` | `storage.proxy` | `false` | send all transfers through this server instead of signed storage URLs |
| `OVR_SIGNED_URL_TTL` | `storage.signed_url_ttl` | `1h` | lifetime of upload and download URLs |
| `OVR_SECRET_KEY` | `secret_key` | generated | signs proxied storage URLs and the sign-in state cookie; when unset, generated once and kept in the database |
| `OVR_SECRETS_KEEPER` | `secrets.keeper_url` | | encrypts the generated key in the database; see [The signing key](#the-signing-key) |
| `OVR_OIDC_ISSUER`, `OVR_OIDC_CLIENT_ID`, `OVR_OIDC_CLIENT_SECRET` | `oidc.issuer`, `oidc.client_id`, `oidc.client_secret` | | OIDC sign-in; redirect URI is the public URL + `/auth/callback` |
| `OVR_OIDC_SCOPES` | `oidc.scopes` | `openid profile email` | a list in a file; space or comma separated in a variable |
| `OVR_OIDC_REDIRECT_URL` | `oidc.redirect_url` | | when the callback is not under the public URL |
| `OVR_BOOTSTRAP_ORG`, `OVR_BOOTSTRAP_PROJECT` | `bootstrap.org`, `bootstrap.project` | `default-org`, `default-project` | created on first start |
| `OVR_ACCESS_TOKEN_TTL`, `OVR_SESSION_TTL` | `auth.access_token_ttl`, `auth.session_ttl` | `1h`, `12h` | |
| `OVR_LOG_FORMAT` | `log.format` | `text` | `text` or `json` |
| `OVR_LOG_LEVEL` | `log.level` | `info` | `debug`, `info`, `warn` or `error` |
| `OVR_METRICS` | `metrics.enabled` | `true` | serve Prometheus metrics on `/metrics` |
| `OVR_METRICS_LISTEN` | `metrics.listen` | | serve `/metrics` on this address instead of the listen address, e.g. `127.0.0.1:9090` |

The RUM settings (`rum.*`, `OVR_RUM_*`) are under [Monitoring](#monitoring).

### The signing key

Without `OVR_SECRET_KEY`, the server generates a signing key on first start
and keeps it in the database, where anyone who can read the database could
forge storage URLs and sign-in state. `OVR_SECRETS_KEEPER` encrypts it with a
key kept elsewhere, through [gocloud.dev/secrets](https://gocloud.dev/howto/secrets/):

| Keeper | Example | Credentials |
|---|---|---|
| Vault Transit | `hashivault://ovr` | `VAULT_ADDR` and `VAULT_TOKEN`; the token needs `transit/encrypt/ovr` and `transit/decrypt/ovr` |
| AWS KMS | `awskms://alias/ovr?region=us-east-1` | the usual AWS SDK credentials |
| Google Cloud KMS | `gcpkms://projects/P/locations/L/keyRings/R/cryptoKeys/K` | application default credentials |
| Azure Key Vault | `azurekeyvault://NAME.vault.azure.net/keys/ovr` | the usual Azure credentials |
| Local key | `base64key://` and 32 bytes in URL-safe base64 | none; the key is in the URL, so keep it out of the database and its backups |

* Turning the keeper on encrypts the key already in the database and
  removes the plain copy. The key itself stays the same, so signed URLs and
  sign-ins in progress keep working.
* Once encrypted, the server does not start without the keeper; the error
  names the keeper it needs.
* If the keeper key is lost, delete the `secret_key_encrypted` row from the
  `settings` table. The server then makes a new signing key: signed URLs
  and sign-ins in progress stop working, and nothing else is lost.
* Service principal secrets and tokens are not affected: the database keeps
  only their hashes.

### Settings in Consul or etcd

The `remote` section of the config file points at one key in Consul KV or
etcd. Its value is a YAML, JSON or TOML document with the same keys as the
file, such as the database URL and other secrets kept out of the file. The
server reads it once at startup, and a missing key or unreachable server
stops it from starting.

```yaml
remote:
  provider: consul                    # or etcd
  key: open-vagrant-registry/config.yaml   # the extension picks the format; default yaml
  address: https://consul.example.com:8501 # Consul; default CONSUL_HTTP_ADDR
  token: ""                           # Consul ACL token; default CONSUL_HTTP_TOKEN
  # endpoints: [https://etcd.example.com:2379]   # etcd
  # username: ovr                     # etcd
  # password: ""                      # etcd
  # tls: {ca_file: ca.pem, cert_file: client.pem, key_file: client-key.pem}
  # timeout: 10s
```

Each remote setting also has a variable (`OVR_REMOTE_PROVIDER`,
`OVR_REMOTE_KEY`, `OVR_REMOTE_TOKEN`, `OVR_REMOTE_PASSWORD`, ...), so tokens
can stay out of the file. The document itself cannot have a `remote`
section.

### Tracing settings in the file

The `otel` section sets the standard OpenTelemetry variables:
`exporter_otlp_endpoint` stands for `OTEL_EXPORTER_OTLP_ENDPOINT`, and so on.
A variable set in the environment wins.

Cloud storage credentials come from the usual environment variables of
each provider (`AWS_ACCESS_KEY_ID`, `AZURE_STORAGE_ACCOUNT`,
`GOOGLE_APPLICATION_CREDENTIALS`, ...).

With a local directory, or with `OVR_STORAGE_PROXY=true`, box files stream
through the server. Otherwise clients upload and download straight from the
bucket with short-lived signed URLs.

## Monitoring

* **Logs** go to stderr, one line per request plus errors and warnings. Set
  `OVR_LOG_FORMAT=json` for log collectors. Request lines carry the method,
  path, status, bytes, `duration_ms`, client address and request ID. They
  leave out the query string, where signed storage URLs keep their signature.
  Requests to `/healthz`, `/readyz` and `/metrics` are logged only at `debug`
  level.
* **Request IDs:** every response has an `X-Request-Id` header. A caller can
  send its own (up to 128 printable characters); otherwise the server makes
  one. Log lines and panic reports for the request include it.
* **`/healthz`** answers `ok` while the process serves HTTP. Use it for
  liveness checks.
* **`/readyz`** checks that the database and the storage bucket answer, and
  returns 503 when either does not. Use it for readiness checks and load
  balancers. The reason is logged, not returned.
* **`/metrics`** serves Prometheus metrics:
  * `ovr_http_requests_total` and `ovr_http_request_duration_seconds`, by
    method, route pattern and status code. Routes are patterns such as
    `/api/v2/box/{registry}/{box}`; pages only the UI serves are `ui`.
  * `ovr_http_request_bytes_total` and `ovr_http_response_bytes_total`, by
    route. The `/_storage/*` route counts box uploads and downloads that go
    through the server. Transfers that use signed bucket URLs never reach it.
  * Go runtime (`go_*`), process (`process_*`) and database pool
    (`go_sql_*`) metrics.

  `/metrics` needs no sign-in. On an internet-facing server, set
  `OVR_METRICS_LISTEN` to a private address so it isn't on the public port.
* **Traces** use OpenTelemetry and the standard `OTEL_*` variables. They are
  off until an exporter is set:

  ```sh
  export OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318   # OTLP over HTTP
  export OTEL_EXPORTER_OTLP_PROTOCOL=grpc                    # optional; port 4317
  export OTEL_TRACES_EXPORTER=console                        # or: print spans to stderr
  ```

  * Each request gets a span named after its route, such as
    `GET /api/v2/box/{registry}/{box}`. It continues the caller's trace when
    the request carries a W3C `traceparent` header.
  * Inside it are spans for database queries, storage calls (uploads,
    downloads, signed URLs, deletes) and the requests sent to the OIDC
    provider.
  * Log lines for a traced request carry `trace_id` and `span_id`. A caller's
    `traceparent` is honored even with tracing off, so its trace ID still
    appears in the logs.
  * `/healthz`, `/readyz` and `/metrics` make no spans.
  * Other settings follow the OpenTelemetry specification:
    `OTEL_SERVICE_NAME` (default `open-vagrant-registry`),
    `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_EXPORTER_OTLP_HEADERS`,
    `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` (default: every
    trace, unless the caller's `traceparent` says not to sample), and
    `OTEL_SDK_DISABLED=true` to turn everything off.
* **Real user monitoring (RUM)** measures the web UI in the browser:
  page loads, web vitals, errors, clicks and API calls. It is off until
  `OVR_RUM_PROVIDER` picks one of three open-source SDKs, all of which you
  can run yourself:

  | `OVR_RUM_PROVIDER` | Sends to (`OVR_RUM_URL`) | What you get |
  |---|---|---|
  | `openobserve` | OpenObserve, `https://o2.example.com` | Sessions, web vitals, errors, actions, resources and session replay |
  | `faro` | A Grafana Faro collector such as Alloy, `https://alloy.example.com/collect` | Web vitals, errors, console logs, events and traces |
  | `otel` | Any OTLP/HTTP collector, `https://collector.example.com/v1/traces` | Page load, click and request spans |

  | Variable | Default | |
  |---|---|---|
  | `OVR_RUM_CLIENT_TOKEN` | | OpenObserve: the RUM token (Data sources > Real User Monitoring), required. Faro: the collector API key, if it has one. Never the OpenObserve ingestion passcode. |
  | `OVR_RUM_ENV` | `production` | Environment name on every event |
  | `OVR_RUM_SESSION_SAMPLE_RATE` | `100` | Percent of browser sessions tracked |
  | `OVR_RUM_APPLICATION_ID` | `open-vagrant-registry` | OpenObserve application ID |
  | `OVR_RUM_ORG` | `default` | OpenObserve organization |
  | `OVR_RUM_REPLAY_SAMPLE_RATE` | `0` | OpenObserve: percent of tracked sessions recorded for replay |
  | `OVR_RUM_PRIVACY` | `mask-user-input` | OpenObserve replays: `allow`, `mask-user-input` or `mask` |

  * The server writes these settings into the UI page, so every visitor can
    read them, the token included. A RUM token can only send RUM data.
  * The browser loads only the chosen SDK, and loads nothing when RUM is off.
  * Requests from the UI to this server carry a browser `traceparent`,
    so with server tracing on, each API call in a RUM session leads to its
    server and database spans. Send both to the same place to follow them.
  * Signed-in users are named by user ID and name, not email. Service
    principal secrets are left out of session replays.
  * The receiver must accept requests from `OVR_PUBLIC_URL` (CORS): in
    OpenObserve, set `ZO_CORS_ALLOWED_ORIGINS`; in Alloy, the
    `cors_allowed_origins` of `faro.receiver`; in an OpenTelemetry Collector,
    the `cors` block of the OTLP HTTP receiver.

## Development

```sh
docker compose -f deploy/dev/compose.yaml up -d   # PostgreSQL, RustFS, Dex, OpenObserve
. deploy/dev/env.sh                               # or deploy/dev/env.ps1
go run ./cmd/ovr serve                            # API on :8080
cd ui && npm run dev                              # UI with hot reload on :5173
```

Dex signs in `admin@example.com` / `password`. The env scripts send server
traces and UI monitoring, with session replay, to OpenObserve: open
http://localhost:5080 and sign in as `root@example.com` / `Ovr-dev-pass1`.
Source the env script after the stack is up, since it fetches the RUM token
from OpenObserve.

To try settings from Consul or etcd, start them too with
`docker compose -f deploy/dev/compose.yaml --profile remote-config up -d`
(Consul on :8500, etcd on :2379). The remote tests run when
`OVR_TEST_CONSUL_ADDR=localhost:8500` or
`OVR_TEST_ETCD_ENDPOINTS=localhost:2379` is set.

`--profile vault` starts Vault in dev mode on :8200 (token `dev-root-token`)
for trying `OVR_SECRETS_KEEPER=hashivault://...`. Dev mode keeps its keys in
memory, so use it with a throwaway database: after a Vault restart the
encrypted signing key cannot be read. The Vault test runs when
`OVR_TEST_VAULT_KEEPER=hashivault://ovr-test`, `VAULT_ADDR` and
`VAULT_TOKEN` are set and the Transit key exists.

`mise tasks ls` lists the tasks in `mise.toml`: `deps`, `doctor`, `ui`,
`build`, `all`, `test`, `lint`, `run` and `dev`. They do the same as the
Makefile targets and also work on Windows without `make`.

### Checking your setup

```sh
mise run doctor                 # or: scripts/doctor, make doctor
mise run doctor -o doctor.md    # also write the report as Markdown
```

`scripts/doctor` only reads; it changes nothing. It checks:

* **Tools:** Go (the version in `go.mod`), Node 22.12 or later, npm and git.
  mise and make are optional.
* **Project:** Go modules in the module cache, UI packages installed and
  current, and whether the built UI and `bin/ovr` are older than their sources.
* **Server settings:** the `OVR_*` and `OTEL_*` variables in the current
  shell, as `ovr serve` would read them. It checks durations, booleans,
  names, and the log, metrics, tracing and RUM settings, and whether the listen
  ports are free. It also connects to PostgreSQL, the S3 endpoint, the OIDC
  provider and the trace collector, checks that the OIDC issuer matches, and
  that the RUM receiver accepts requests from the UI origin.
* **Dev stack** and **Vagrant client** (warnings only): Docker and the
  `deploy/dev` containers, the Vagrant version, and `VAGRANT_SERVER_URL`,
  `HCP_AUTH_URL` and the service principal variables.

The report ends with the commands that fix what it found, for this platform:
Homebrew, apt, pacman, dnf, zypper, or winget, Chocolatey and Scoop on
Windows (where it runs in Git Bash). The exit status is 1 when a check fails;
warnings alone don't fail it. Run it in the shell you start the server from
(for the dev stack, after `. deploy/dev/env.sh`).

### UI text and languages

All text in the UI is in `ui/src/locales`, one YAML file per language:
`en.yaml` (US English, the source), `en-GB.yaml`, `cs.yaml`, `de.yaml`,
`fr.yaml` and `ja.yaml`. The UI loads them with
[i18next](https://www.i18next.com/). It picks the language from the browser,
and a picker in the footer overrides it.

To add a language, copy `en.yaml` to `<code>.yaml` (for example `es.yaml`
or `pt-BR.yaml`) and translate the values; nothing else needs to change.
Keys left out fall back to `en.yaml`, so `en-GB.yaml` holds only the words
spelled differently. `npm run lint` (or `mise run lint`) also checks the
files: every key the code uses must be in `en.yaml`, no key may be unused,
and each translation must keep the `{{placeholders}}` and tags of the
English text.

Error messages that come from the API are not translated.

`go test ./...` runs end-to-end API tests on SQLite and a temp directory. Set
`OVR_TEST_DATABASE_URL` and `OVR_TEST_STORAGE_URL` to run them against
PostgreSQL and S3 as well:

```sh
OVR_TEST_DATABASE_URL='postgres://ovr:ovr@localhost:5432/ovr?sslmode=disable' \
OVR_TEST_STORAGE_URL='s3://boxes?endpoint=http://localhost:9000&use_path_style=true&region=us-east-1' \
AWS_ACCESS_KEY_ID=ovr AWS_SECRET_ACCESS_KEY=ovr-secret go test ./...
```

These tests pass on RustFS, SeaweedFS and Garage. The `region` in
`OVR_STORAGE_URL` must match the region the store is configured with; Garage
uses `garage` unless `s3_region` is set.

Layout:

```
cmd/ovr               entry point and admin commands
internal/api/hcp      HCP 2022-09-30 API
internal/api/vagrantcloud  Vagrant Cloud v1/v2 API and box metadata
internal/api/mgmt     organizations, projects, members, service principals
internal/registry     registry rules shared by all APIs
internal/store        SQL for SQLite and PostgreSQL; migrations in internal/db
internal/storage      gocloud.dev/blob storage and signed URLs
internal/auth         OIDC sign-in, sessions, tokens, /oauth2/token
internal/obs          logging, request IDs, panic recovery, metrics, tracing
ui/                   React + Vite + Tailwind UI, built into internal/web/dist
```

See [docs/api.md](docs/api.md) for the API surfaces.

## License

MIT
