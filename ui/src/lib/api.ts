// Typed client for the HCP 2022-09-30 API (/vagrant/2022-09-30) and this
// server's management API (/ovr/v1).

import { t } from './i18n'

export const HCP = '/vagrant/2022-09-30'
export const MGMT = '/ovr/v1'

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: {
      Accept: 'application/json',
      // Required by the server for cookie-authenticated writes (CSRF guard).
      'X-OVR-Request': '1',
      ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  const text = await res.text()
  let data: unknown = undefined
  try {
    data = text ? JSON.parse(text) : undefined
  } catch {
    // non-JSON error body
  }
  if (!res.ok) {
    const msg = (data as { message?: string })?.message ?? (text || res.statusText)
    throw new ApiError(res.status, msg)
  }
  return data as T
}

const enc = encodeURIComponent

// ---- HCP types ----

export type ChecksumType = 'NONE' | 'MD5' | 'SHA1' | 'SHA256' | 'SHA384' | 'SHA512'

export interface Registry {
  name: string
  location?: { organization_id: string; project_id: string }
  activated?: boolean
  created_at: string
  updated_at: string
  description?: string
  description_html?: string
  boxes?: Box[]
}

export type BoxState = 'INACTIVE_OR_UNSPECIFIED' | 'NO_VERSIONS' | 'NO_RELEASED_VERSIONS' | 'NO_PROVIDERS' | 'AVAILABLE'

export interface Box {
  name: string
  description?: string
  short_description?: string
  is_private?: boolean
  created_at: string
  updated_at: string
  summary?: { versions_count: string; provider_names: string[]; latest_released_at?: string }
  downloads: string
  state: BoxState
  description_html?: string
  versions?: Version[]
}

export type VersionState = 'UNRELEASED' | 'ACTIVE' | 'REVOKED'

export interface Version {
  name: string
  state: VersionState
  created_at: string
  updated_at: string
  description?: string
  description_html?: string
  summary?: { providers_count: string; provider_names: string[] }
  providers?: Provider[]
}

export interface Provider {
  name: string
  architectures?: Architecture[]
  created_at: string
  updated_at: string
  summary?: { architectures_count: string; architecture_types: string[] }
}

export interface BoxData {
  download_url?: string
  checksum?: string
  checksum_type?: ChecksumType
  size?: string
}

export interface Architecture {
  architecture_type: string
  default?: boolean
  box_data?: BoxData
  created_at: string
  updated_at: string
}

export interface IndexEntry {
  box_name: string
  registry_name: string
  short_description?: string
  description?: string
  downloads: string
  current_version_name?: string
  version_updated_at?: string
  provider_names: string[]
  architecture_types: string[]
}

export interface Pagination {
  next_page_token?: string
  previous_page_token?: string
}

// ---- HCP calls ----

const reg = (r: string) => `${HCP}/registry/${enc(r)}`
const box = (r: string, b: string) => `${reg(r)}/box/${enc(b)}`
const ver = (r: string, b: string, v: string) => `${box(r, b)}/version/${enc(v)}`
const prov = (r: string, b: string, v: string, p: string) => `${ver(r, b, v)}/provider/${enc(p)}`
const arch = (r: string, b: string, v: string, p: string, a: string) => `${prov(r, b, v, p)}/architecture/${enc(a)}`

export interface SearchParams {
  q?: string
  providers?: string[]
  architectures?: string[]
  orderBy?: string
  pageToken?: string
  pageSize?: number
}

export const hcp = {
  search(p: SearchParams) {
    const qs = new URLSearchParams()
    if (p.q) qs.set('q', p.q)
    p.providers?.forEach((x) => qs.append('providers', x))
    p.architectures?.forEach((x) => qs.append('architectures', x))
    if (p.orderBy) qs.append('sort.order_by', p.orderBy)
    if (p.pageToken) qs.set('pagination.next_page_token', p.pageToken)
    qs.set('pagination.page_size', String(p.pageSize ?? 25))
    return request<{ boxes: IndexEntry[]; pagination: Pagination }>('GET', `${HCP}/search?${qs}`)
  },

  listRegistries(orgId: string, projectId: string) {
    const qs = new URLSearchParams({ 'location.organization_id': orgId, 'location.project_id': projectId })
    return request<{ registries: Registry[] }>('GET', `${HCP}/registries?${qs}`)
  },
  createRegistry(orgId: string, projectId: string, name: string, description: string) {
    return request<{ registry: Registry }>('POST', `${HCP}/registries`, {
      name,
      description,
      location: { organization_id: orgId, project_id: projectId },
    })
  },
  readRegistry: (r: string) => request<{ registry: Registry }>('GET', reg(r)),
  updateRegistry: (r: string, description: string) => request<{ registry: Registry }>('PUT', reg(r), { description }),
  deleteRegistry: (r: string) => request('DELETE', reg(r)),
  activateRegistry: (r: string, on: boolean) => request('PUT', `${reg(r)}/${on ? 'activate' : 'deactivate'}`),

  listBoxes: (r: string) => request<{ boxes: Box[] }>('GET', `${reg(r)}/boxes`),
  createBox: (r: string, b: Partial<Box> & { name: string }) => request<{ box: Box }>('POST', `${reg(r)}/boxes`, b),
  readBox: (r: string, b: string) => request<{ box: Box }>('GET', `${box(r, b)}?expanded=true`),
  updateBox: (r: string, b: string, body: Partial<Box>) => request<{ box: Box }>('PUT', box(r, b), body),
  deleteBox: (r: string, b: string) => request('DELETE', box(r, b)),

  createVersion: (r: string, b: string, name: string, description: string) =>
    request<{ version: Version }>('POST', `${box(r, b)}/versions`, { name, description }),
  readVersion: (r: string, b: string, v: string) => request<{ version: Version }>('GET', `${ver(r, b, v)}?expanded=true`),
  updateVersion: (r: string, b: string, v: string, body: { name?: string; description?: string }) =>
    request<{ version: Version }>('PUT', ver(r, b, v), body),
  deleteVersion: (r: string, b: string, v: string) => request('DELETE', ver(r, b, v)),
  releaseVersion: (r: string, b: string, v: string) => request('PUT', `${ver(r, b, v)}/release`),
  revokeVersion: (r: string, b: string, v: string) => request('PUT', `${ver(r, b, v)}/revoke`),

  createProvider: (r: string, b: string, v: string, name: string) =>
    request<{ provider: Provider }>('POST', `${ver(r, b, v)}/providers`, { name }),
  deleteProvider: (r: string, b: string, v: string, p: string) => request('DELETE', prov(r, b, v, p)),

  createArch: (r: string, b: string, v: string, p: string, a: Partial<Architecture>) =>
    request<{ architecture: Architecture }>('POST', `${prov(r, b, v, p)}/architectures`, a),
  updateArch: (r: string, b: string, v: string, p: string, a: string, body: Partial<Architecture>) =>
    request<{ architecture: Architecture }>('PUT', arch(r, b, v, p, a), body),
  deleteArch: (r: string, b: string, v: string, p: string, a: string) => request('DELETE', arch(r, b, v, p, a)),
  uploadURL: (r: string, b: string, v: string, p: string, a: string) =>
    request<{ url: string }>('GET', `${arch(r, b, v, p, a)}/upload`),
  downloadURL: (r: string, b: string, v: string, p: string, a: string) =>
    request<{ url: string; checksum: string; checksum_type: string }>('GET', `${arch(r, b, v, p, a)}/download`),
}

// ---- management API ----

export type Role = 'owner' | 'admin' | 'contributor' | 'viewer'

export interface Me {
  authenticated: boolean
  login_enabled: boolean
  user?: { id: string; email: string; name: string }
}

export interface Organization {
  id: string
  name: string
  role: Role
  created_at: string
}

export interface Project {
  id: string
  organization_id: string
  name: string
  description: string
  created_at: string
}

export interface Member {
  user_id: string
  email: string
  name: string
  role: Role
}

export interface ServicePrincipal {
  id: string
  organization_id: string
  project_id: string
  name: string
  role: Role
  created_at: string
}

export interface SPKey {
  id: string
  client_id: string
  client_secret?: string
  created_at: string
}

const org = (id: string) => `${MGMT}/organizations/${enc(id)}`

export const mgmt = {
  me: () => request<Me>('GET', `${MGMT}/me`),
  listOrgs: () => request<{ organizations: Organization[] }>('GET', `${MGMT}/organizations`),
  createOrg: (name: string) => request<{ organization: Organization }>('POST', `${MGMT}/organizations`, { name }),
  listProjects: (o: string) => request<{ projects: Project[] }>('GET', `${org(o)}/projects`),
  createProject: (o: string, name: string, description: string) =>
    request<{ project: Project }>('POST', `${org(o)}/projects`, { name, description }),
  deleteProject: (o: string, p: string) => request('DELETE', `${org(o)}/projects/${enc(p)}`),
  listMembers: (o: string) => request<{ members: Member[] }>('GET', `${org(o)}/members`),
  setMember: (o: string, email: string, role: Role) => request<Member>('PUT', `${org(o)}/members`, { email, role }),
  removeMember: (o: string, userId: string) => request('DELETE', `${org(o)}/members/${enc(userId)}`),
  listSPs: (o: string) => request<{ service_principals: ServicePrincipal[] }>('GET', `${org(o)}/service-principals`),
  createSP: (o: string, name: string, role: Role, projectId: string) =>
    request<{ service_principal: ServicePrincipal; key: SPKey }>('POST', `${org(o)}/service-principals`, {
      name,
      role,
      project_id: projectId,
    }),
  deleteSP: (o: string, sp: string) => request('DELETE', `${org(o)}/service-principals/${enc(sp)}`),
  listKeys: (o: string, sp: string) => request<{ keys: SPKey[] }>('GET', `${org(o)}/service-principals/${enc(sp)}/keys`),
  createKey: (o: string, sp: string) => request<{ key: SPKey }>('POST', `${org(o)}/service-principals/${enc(sp)}/keys`),
  deleteKey: (o: string, sp: string, k: string) =>
    request('DELETE', `${org(o)}/service-principals/${enc(sp)}/keys/${enc(k)}`),
}

/**
 * PUTs a file to an upload URL from the API, reporting progress. Upload URLs
 * served by this server are made relative so they also work through the dev
 * proxy.
 */
export function uploadFile(url: string, file: File, onProgress: (fraction: number) => void): Promise<void> {
  let target = url
  try {
    const u = new URL(url, window.location.href)
    if (u.pathname.startsWith('/_storage/')) target = u.pathname + u.search
  } catch {
    // leave as is
  }
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', target)
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total)
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new ApiError(xhr.status, xhr.responseText || t('errors.uploadFailed'))))
    xhr.onerror = () => reject(new ApiError(0, t('errors.uploadNetwork')))
    xhr.send(file)
  })
}
