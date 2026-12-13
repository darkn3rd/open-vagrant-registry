# API reference

One server, three API surfaces over the same data.

| Surface | Prefix | Used by |
|---|---|---|
| HCP Vagrant Box Registry API, version 2022-09-30 | `/vagrant/2022-09-30` | HCP tooling, scripts, the UI |
| Vagrant Cloud API v1 / v2 and box metadata | `/api/v1`, `/api/v2`, `/{registry}/{box}` | the `vagrant` CLI, Packer |
| Management API | `/ovr/v1` | the UI |

Authentication is `Authorization: Bearer <token>` everywhere. Get a token by
exchanging a service principal key at `POST /oauth2/token`
(`grant_type=client_credentials`, client ID and secret as HTTP basic auth or
form fields). An ID token from the configured OIDC provider is also accepted.
Public boxes are readable without a token.

## HCP 2022-09-30

Follows `hcp.swagger.json`. Registry names are global; the organization and
project are given as `location` when creating and listing registries.

```
GET    /registries?location.organization_id=&location.project_id=
POST   /registries                      {name, description, location:{organization_id, project_id}}
GET    /registry/{r}[?expanded=true]
PUT    /registry/{r}                    {description}
DELETE /registry/{r}
PUT    /registry/{r}/activate | /deactivate
GET    /registry/{r}/boxes              POST {name, short_description, description, is_private}
GET    /registry/{r}/box/{b}[?expanded=true]   PUT   DELETE
GET    /registry/{r}/box/{b}/versions   POST {name, description}
GET    .../version/{v}                  PUT {name, description}   DELETE
PUT    .../version/{v}/release | /revoke
GET    .../version/{v}/providers        POST {name}
GET    .../provider/{p}                 PUT {name}   DELETE
GET    .../provider/{p}/architectures   POST {architecture_type, default, box_data:{download_url, checksum, checksum_type}}
GET    .../architecture/{a}             PUT   DELETE
GET    .../architecture/{a}/upload               -> {url}   PUT the file to url
GET    .../architecture/{a}/direct/upload        -> {url, callback, object}
PUT    .../architecture/{a}/direct/complete/{object}
GET    .../architecture/{a}/download             -> {url, checksum, checksum_type}
GET    /search?q=&providers=&architectures=&sort.order_by=downloads desc
```

Errors are `google.rpc.Status` objects: `{"code": 5, "message": "...", "details": []}`.

Differences from HCP:

* Long-running `operation` fields are never returned; every call completes
  synchronously.
* `search` lists public boxes of activated registries that have a released
  version.

## Vagrant Cloud v1 / v2

What the `vagrant_cloud` gem (Vagrant 2.4.x) calls. "username" is the
registry name. In v2, provider paths carry the architecture
(`.../provider/{p}/{arch}`); in v1 they address the provider's default
architecture, and new providers get architecture `unknown`.

Box metadata for `vagrant box add` is served at `/api/v2/vagrant/{r}/{b}`
and at `/{r}/{b}` (with `Accept: application/json`). It lists released
versions only. Its box URLs point at
`/{r}/boxes/{b}/versions/{v}/providers/{p}/{arch}/vagrant.box`, which counts the
download and redirects to the file.

## Management (`/ovr/v1`)

```
GET    /me
GET    /organizations                   POST {name}
GET    /organizations/{org}
GET    /organizations/{org}/projects    POST {name, description}   DELETE /projects/{id}
GET    /organizations/{org}/members     PUT {email, role}          DELETE /members/{user_id}
GET    /organizations/{org}/service-principals      POST {name, role, project_id}
DELETE /organizations/{org}/service-principals/{id}
GET    /organizations/{org}/service-principals/{id}/keys   POST   DELETE /keys/{key_id}
```

Roles: `owner` > `admin` > `contributor` > `viewer`. Viewers read private
boxes; contributors publish; admins manage registries, projects, members and
service principals; only owners grant ownership.

## Operations

No token needed. See [Monitoring](../README.md#monitoring) in the README.

```
GET    /healthz     200 "ok" while the process serves HTTP
GET    /readyz      200 or 503 {status, checks: {database, storage}}
GET    /metrics     Prometheus text format; moves to OVR_METRICS_LISTEN when set
```

Every response carries `X-Request-Id`, the caller's own when it sends one.

Requests may carry a W3C `traceparent` header; the server continues that
trace when tracing is on, and logs its trace ID either way.
