import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Box as BoxIcon, ExternalLink, Globe, Lock, Plus, Upload } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ProjectSidebar, Shell } from '@/components/Layout'
import {
  Alert,
  Badge,
  Button,
  Card,
  ConfirmButton,
  Dialog,
  EmptyState,
  ErrorState,
  Field,
  Input,
  PageHeader,
  SectionTitle,
  Select,
  Spinner,
  Table,
  Td,
  Textarea,
  Th,
  TimeAgo,
  VersionStateBadge,
} from '@/components/ui'
import { ApiError, hcp, uploadFile, type Architecture, type Box, type ChecksumType, type Registry } from '@/lib/api'
import { formatBytes, formatNumber } from '@/lib/utils'
import { ARCHITECTURES, PROVIDERS } from './Discover'
import { ProjectBreadcrumbs } from './Registries'

function NotFoundOr({ error }: { error: unknown }) {
  if (error instanceof ApiError && error.status === 404) return <EmptyState title="Not found">It does not exist or you do not have access to it.</EmptyState>
  return <ErrorState error={error} />
}

function SaveRow({ busy, error, saved, disabled }: { busy: boolean; error: unknown; saved: boolean; disabled?: boolean }) {
  return (
    <div className="flex items-center gap-3">
      <Button type="submit" loading={busy} disabled={disabled}>
        Save
      </Button>
      {saved && <span className="text-sm text-emerald-700">Saved</span>}
      {error != null && <span className="text-sm text-red-700">{error instanceof Error ? error.message : String(error)}</span>}
    </div>
  )
}

// ---------------- registry ----------------

export function RegistryDetail() {
  const { registry = '' } = useParams()
  const qc = useQueryClient()
  const nav = useNavigate()
  const reg = useQuery({ queryKey: ['registry', registry], queryFn: () => hcp.readRegistry(registry) })
  const boxes = useQuery({ queryKey: ['boxes', registry], queryFn: () => hcp.listBoxes(registry) })
  const [creating, setCreating] = useState(false)

  if (reg.isLoading) return <Shell sidebar={<ProjectSidebar />}><Spinner /></Shell>
  if (reg.error) return <Shell sidebar={<ProjectSidebar />}><NotFoundOr error={reg.error} /></Shell>
  const r = reg.data!.registry
  const list = boxes.data?.boxes ?? []
  return (
    <Shell sidebar={<ProjectSidebar />}>
      <ProjectBreadcrumbs extra={[{ label: 'Registries', to: '/registries' }, { label: r.name }]} />
      <PageHeader
        title={r.name}
        icon={<Globe className="size-5" />}
        actions={
          <Button onClick={() => setCreating(true)}>
            <Plus className="size-4" /> New box
          </Button>
        }
      >
        {r.description}
      </PageHeader>
      {!r.activated && (
        <Alert tone="warning" title="This registry is deactivated" className="mb-6">
          Its boxes are hidden from everyone outside the project until it is activated again.
        </Alert>
      )}

      <SectionTitle>Boxes</SectionTitle>
      {boxes.isLoading ? (
        <Spinner />
      ) : list.length === 0 ? (
        <EmptyState title="No boxes yet" action={<Button onClick={() => setCreating(true)}>Create a box</Button>}>
          Create a box here, or publish one with <code className="rounded bg-zinc-100 px-1">vagrant cloud publish {r.name}/NAME ...</code>
        </EmptyState>
      ) : (
        <Table className="mb-10">
          <thead>
            <tr>
              <Th>Box</Th>
              <Th>Visibility</Th>
              <Th>Versions</Th>
              <Th>Downloads</Th>
              <Th>Status</Th>
              <Th>Updated</Th>
            </tr>
          </thead>
          <tbody>
            {list.map((b) => (
              <tr key={b.name} className="hover:bg-zinc-50/70">
                <Td>
                  <Link to={`/registries/${r.name}/boxes/${b.name}`} className="font-medium underline underline-offset-2">
                    {r.name}/{b.name}
                  </Link>
                  {b.short_description && <div className="text-[13px] text-zinc-500">{b.short_description}</div>}
                </Td>
                <Td>{b.is_private ? <Badge><Lock className="size-3" /> private</Badge> : <Badge>public</Badge>}</Td>
                <Td>{b.summary?.versions_count ?? 0}</Td>
                <Td>{formatNumber(b.downloads)}</Td>
                <Td><BoxStateBadge box={b} /></Td>
                <Td><TimeAgo iso={b.updated_at} /></Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}

      <RegistrySettings r={r} onDeleted={() => nav('/registries')} />
      <NewBoxDialog
        open={creating}
        onClose={() => setCreating(false)}
        registry={r.name}
        onCreated={async (name) => {
          await qc.invalidateQueries({ queryKey: ['boxes', r.name] })
          nav(`/registries/${r.name}/boxes/${name}`)
        }}
      />
    </Shell>
  )
}

function BoxStateBadge({ box }: { box: Box }) {
  const map: Record<string, [string, 'green' | 'amber' | 'neutral']> = {
    AVAILABLE: ['Available', 'green'],
    NO_VERSIONS: ['No versions', 'neutral'],
    NO_RELEASED_VERSIONS: ['Nothing released', 'amber'],
    NO_PROVIDERS: ['No providers', 'amber'],
    INACTIVE_OR_UNSPECIFIED: ['Inactive', 'neutral'],
  }
  const [label, tone] = map[box.state] ?? [box.state, 'neutral']
  return <Badge tone={tone}>{label}</Badge>
}

function RegistrySettings({ r, onDeleted }: { r: Registry; onDeleted: () => void }) {
  const qc = useQueryClient()
  const [desc, setDesc] = useState(r.description ?? '')
  const save = useMutation({
    mutationFn: () => hcp.updateRegistry(r.name, desc),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['registry', r.name] }),
  })
  const toggle = useMutation({
    mutationFn: () => hcp.activateRegistry(r.name, !r.activated),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['registry', r.name] }),
  })
  return (
    <>
      <SectionTitle>Settings</SectionTitle>
      <form
        className="mb-8 max-w-3xl space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        <Field label="Description" optional hint="Markdown is supported.">
          <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} />
        </Field>
        <SaveRow busy={save.isPending} error={save.error} saved={save.isSuccess} />
      </form>
      <Card className="max-w-3xl divide-y divide-zinc-200">
        <div className="flex items-center justify-between gap-4 p-4">
          <div>
            <div className="font-semibold">{r.activated ? 'Deactivate registry' : 'Activate registry'}</div>
            <div className="text-sm text-zinc-600">A deactivated registry and its boxes are hidden from people outside this project.</div>
          </div>
          <Button variant="secondary" size="sm" loading={toggle.isPending} onClick={() => toggle.mutate()}>
            {r.activated ? 'Deactivate' : 'Activate'}
          </Button>
        </div>
        <div className="flex items-center justify-between gap-4 p-4">
          <div>
            <div className="font-semibold text-red-700">Delete registry</div>
            <div className="text-sm text-zinc-600">Deletes every box, version and uploaded file in it. This cannot be undone.</div>
          </div>
          <ConfirmButton
            label="Delete"
            title={`Delete ${r.name}?`}
            message={<>All boxes in <b>{r.name}</b> and their files will be deleted permanently.</>}
            onConfirm={async () => {
              await hcp.deleteRegistry(r.name)
              await qc.invalidateQueries({ queryKey: ['registries'] })
              onDeleted()
            }}
          />
        </div>
      </Card>
    </>
  )
}

function NewBoxDialog({ open, onClose, registry, onCreated }: { open: boolean; onClose: () => void; registry: string; onCreated: (name: string) => void }) {
  const [name, setName] = useState('')
  const [short, setShort] = useState('')
  const [priv, setPriv] = useState(false)
  const m = useMutation({
    mutationFn: () => hcp.createBox(registry, { name, short_description: short, is_private: priv }),
    onSuccess: () => onCreated(name),
  })
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="New box"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button loading={m.isPending} disabled={!name} onClick={() => m.mutate()}>Create box</Button>
        </>
      }
    >
      <Field label="Name" hint={`Referenced as ${registry}/${name || 'NAME'}`}>
        <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
      </Field>
      <Field label="Short description" optional>
        <Input value={short} onChange={(e) => setShort(e.target.value)} />
      </Field>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={priv} onChange={(e) => setPriv(e.target.checked)} className="accent-brand-500" />
        Private: only members of this project can see and download it
      </label>
      {m.error && <ErrorState error={m.error} />}
    </Dialog>
  )
}

// ---------------- box ----------------

export function ManageBox() {
  const { registry = '', box = '' } = useParams()
  const qc = useQueryClient()
  const nav = useNavigate()
  const q = useQuery({ queryKey: ['box', registry, box], queryFn: () => hcp.readBox(registry, box) })
  const [creating, setCreating] = useState(false)
  if (q.isLoading) return <Shell sidebar={<ProjectSidebar />}><Spinner /></Shell>
  if (q.error) return <Shell sidebar={<ProjectSidebar />}><NotFoundOr error={q.error} /></Shell>
  const b = q.data!.box
  const tag = `${registry}/${box}`
  return (
    <Shell sidebar={<ProjectSidebar />}>
      <ProjectBreadcrumbs extra={[{ label: 'Registries', to: '/registries' }, { label: registry, to: `/registries/${registry}` }, { label: box }]} />
      <PageHeader
        title={tag}
        icon={<BoxIcon className="size-5" />}
        actions={
          <>
            <Link to={`/vagrant/discover/${tag}`} className="inline-flex h-9 items-center gap-1.5 rounded-md border border-zinc-300 px-3 text-sm shadow-sm hover:bg-zinc-50">
              <ExternalLink className="size-4" /> Public page
            </Link>
            <Button onClick={() => setCreating(true)}>
              <Plus className="size-4" /> New version
            </Button>
          </>
        }
      >
        {b.short_description}
      </PageHeader>

      <SectionTitle>Versions</SectionTitle>
      {(b.versions ?? []).length === 0 ? (
        <EmptyState title="No versions yet" action={<Button onClick={() => setCreating(true)}>Create a version</Button>}>
          Add a version, then a provider with a box file, then release it.
        </EmptyState>
      ) : (
        <Table className="mb-10">
          <thead>
            <tr>
              <Th>Version</Th>
              <Th>Status</Th>
              <Th>Providers</Th>
              <Th>Created</Th>
            </tr>
          </thead>
          <tbody>
            {b.versions!.map((v) => (
              <tr key={v.name} className="hover:bg-zinc-50/70">
                <Td>
                  <Link to={`/registries/${registry}/boxes/${box}/versions/${v.name}`} className="font-medium underline underline-offset-2">
                    {v.name}
                  </Link>
                </Td>
                <Td><VersionStateBadge state={v.state} /></Td>
                <Td>
                  <div className="flex flex-wrap gap-1.5">
                    {(v.providers ?? []).flatMap((p) => (p.architectures ?? []).map((a) => <Badge key={p.name + a.architecture_type}>{p.name} · {a.architecture_type}</Badge>))}
                  </div>
                </Td>
                <Td><TimeAgo iso={v.created_at} /></Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}

      <BoxSettings b={b} registry={registry} onDeleted={() => nav(`/registries/${registry}`)} />
      <NewVersionDialog
        open={creating}
        onClose={() => setCreating(false)}
        registry={registry}
        box={box}
        onCreated={async (v) => {
          await qc.invalidateQueries({ queryKey: ['box', registry, box] })
          nav(`/registries/${registry}/boxes/${box}/versions/${v}`)
        }}
      />
    </Shell>
  )
}

function BoxSettings({ b, registry, onDeleted }: { b: Box; registry: string; onDeleted: () => void }) {
  const qc = useQueryClient()
  const [short, setShort] = useState(b.short_description ?? '')
  const [desc, setDesc] = useState(b.description ?? '')
  const [priv, setPriv] = useState(!!b.is_private)
  const save = useMutation({
    mutationFn: () => hcp.updateBox(registry, b.name, { short_description: short, description: desc, is_private: priv }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['box', registry, b.name] }),
  })
  return (
    <>
      <SectionTitle>Settings</SectionTitle>
      <form
        className="mb-8 max-w-3xl space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        <Field label="Short description" optional>
          <Input value={short} onChange={(e) => setShort(e.target.value)} />
        </Field>
        <Field label="Description" optional hint="Markdown is supported. Shown on the public box page.">
          <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} className="min-h-36" />
        </Field>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={priv} onChange={(e) => setPriv(e.target.checked)} className="accent-brand-500" />
          Private: only members of this project can see and download it
        </label>
        <SaveRow busy={save.isPending} error={save.error} saved={save.isSuccess} />
      </form>
      <Card className="flex max-w-3xl items-center justify-between gap-4 p-4">
        <div>
          <div className="font-semibold text-red-700">Delete box</div>
          <div className="text-sm text-zinc-600">Deletes all versions and uploaded files. This cannot be undone.</div>
        </div>
        <ConfirmButton
          label="Delete"
          title={`Delete ${registry}/${b.name}?`}
          message="All versions of this box and their files will be deleted permanently. Vagrantfiles referencing it will stop working."
          onConfirm={async () => {
            await hcp.deleteBox(registry, b.name)
            await qc.invalidateQueries({ queryKey: ['boxes', registry] })
            onDeleted()
          }}
        />
      </Card>
    </>
  )
}

function NewVersionDialog({ open, onClose, registry, box, onCreated }: { open: boolean; onClose: () => void; registry: string; box: string; onCreated: (v: string) => void }) {
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  const m = useMutation({ mutationFn: () => hcp.createVersion(registry, box, name, desc), onSuccess: () => onCreated(name) })
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="New version"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button loading={m.isPending} disabled={!name} onClick={() => m.mutate()}>Create version</Button>
        </>
      }
    >
      <Field label="Version" hint="Numbers separated by dots, e.g. 1.2.0 or 2026.12.11">
        <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
      </Field>
      <Field label="Description" optional hint="Markdown is supported.">
        <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} />
      </Field>
      {m.error && <ErrorState error={m.error} />}
    </Dialog>
  )
}

// ---------------- version ----------------

export function ManageVersion() {
  const { registry = '', box = '', version = '' } = useParams()
  const qc = useQueryClient()
  const nav = useNavigate()
  const key = ['version', registry, box, version]
  const q = useQuery({ queryKey: key, queryFn: () => hcp.readVersion(registry, box, version) })
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: key }), qc.invalidateQueries({ queryKey: ['box', registry, box] })])
  const [adding, setAdding] = useState(false)
  const release = useMutation({ mutationFn: () => hcp.releaseVersion(registry, box, version), onSuccess: refresh })
  const [desc, setDesc] = useState<string>()
  const save = useMutation({ mutationFn: () => hcp.updateVersion(registry, box, version, { description: desc }), onSuccess: refresh })
  useEffect(() => {
    if (q.data && desc === undefined) setDesc(q.data.version.description ?? '')
  }, [q.data, desc])

  if (q.isLoading) return <Shell sidebar={<ProjectSidebar />}><Spinner /></Shell>
  if (q.error) return <Shell sidebar={<ProjectSidebar />}><NotFoundOr error={q.error} /></Shell>
  const v = q.data!.version
  const base = `/registries/${registry}/boxes/${box}`
  return (
    <Shell sidebar={<ProjectSidebar />}>
      <ProjectBreadcrumbs
        extra={[
          { label: 'Registries', to: '/registries' },
          { label: registry, to: `/registries/${registry}` },
          { label: box, to: base },
          { label: v.name },
        ]}
      />
      <PageHeader
        title={
          <span className="flex items-center gap-3">
            {v.name} <VersionStateBadge state={v.state} />
          </span>
        }
        actions={
          <>
            {v.state !== 'ACTIVE' && (
              <Button loading={release.isPending} onClick={() => release.mutate()}>
                Release
              </Button>
            )}
            {v.state === 'ACTIVE' && (
              <ConfirmButton
                label="Revoke"
                title={`Revoke ${v.name}?`}
                message="Revoked versions are no longer offered to Vagrant. Machines already using it keep working."
                confirmLabel="Revoke"
                onConfirm={async () => {
                  await hcp.revokeVersion(registry, box, version)
                  await refresh()
                }}
              />
            )}
            <ConfirmButton
              label="Delete"
              title={`Delete version ${v.name}?`}
              message="The version, its providers and uploaded files will be deleted permanently."
              onConfirm={async () => {
                await hcp.deleteVersion(registry, box, version)
                await qc.invalidateQueries({ queryKey: ['box', registry, box] })
                nav(base)
              }}
            />
          </>
        }
      >
        Created <TimeAgo iso={v.created_at} />
      </PageHeader>
      {release.error && <ErrorState error={release.error} />}
      {v.state === 'UNRELEASED' && (
        <Alert tone="info" title="Not released yet" className="mb-6">
          Only members of this project can see this version. Add at least one provider with a box file, then release it.
        </Alert>
      )}

      <SectionTitle
        actions={
          <Button size="sm" onClick={() => setAdding(true)}>
            <Plus className="size-4" /> Add provider
          </Button>
        }
      >
        Providers
      </SectionTitle>
      {(v.providers ?? []).length === 0 ? (
        <EmptyState title="No providers yet" action={<Button onClick={() => setAdding(true)}>Add a provider</Button>}>
          A provider is a box file for one hypervisor (virtualbox, libvirt, ...) and architecture.
        </EmptyState>
      ) : (
        <div className="mb-10 space-y-4">
          {v.providers!.map((p) => (
            <Card key={p.name}>
              <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                <div className="font-semibold">{p.name}</div>
                <ConfirmButton
                  label="Remove provider"
                  title={`Remove ${p.name}?`}
                  message="All architectures of this provider and their files will be deleted."
                  onConfirm={async () => {
                    await hcp.deleteProvider(registry, box, version, p.name)
                    await refresh()
                  }}
                />
              </div>
              {(p.architectures ?? []).map((a) => (
                <ArchRow key={a.architecture_type} registry={registry} box={box} version={version} provider={p.name} a={a} onChange={refresh} />
              ))}
            </Card>
          ))}
        </div>
      )}

      <SectionTitle>Description</SectionTitle>
      <form
        className="max-w-3xl space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        <Textarea value={desc ?? ''} onChange={(e) => setDesc(e.target.value)} aria-label="Version description" />
        <SaveRow busy={save.isPending} error={save.error} saved={save.isSuccess} />
      </form>

      <AddProviderDialog
        open={adding}
        onClose={() => setAdding(false)}
        registry={registry}
        box={box}
        version={version}
        existing={(v.providers ?? []).map((p) => p.name)}
        onDone={async () => {
          setAdding(false)
          await refresh()
        }}
      />
    </Shell>
  )
}

function ArchRow({ registry, box, version, provider, a, onChange }: { registry: string; box: string; version: string; provider: string; a: Architecture; onChange: () => Promise<unknown> }) {
  const [progress, setProgress] = useState<number>()
  const [err, setErr] = useState<unknown>()
  const fileRef = useRef<HTMLInputElement>(null)
  const ext = a.box_data?.download_url
  const size = Number(a.box_data?.size ?? 0)
  const upload = async (f: File) => {
    setErr(undefined)
    setProgress(0)
    try {
      const { url } = await hcp.uploadURL(registry, box, version, provider, a.architecture_type)
      await uploadFile(url, f, setProgress)
      await onChange()
    } catch (e) {
      setErr(e)
    } finally {
      setProgress(undefined)
    }
  }
  return (
    <div className="border-b border-zinc-100 px-4 py-3 last:border-b-0">
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex w-40 items-center gap-2">
          {a.architecture_type} {a.default && <Badge className="py-0 text-xs">default</Badge>}
        </div>
        <div className="min-w-0 flex-1 text-sm break-all text-zinc-700">
          {ext ? `External URL: ${ext}` : size > 0 ? `Uploaded (${formatBytes(size)})` : <span className="text-amber-700">No box file yet</span>}
          {a.box_data?.checksum && (
            <div className="font-mono text-xs text-zinc-500">
              {a.box_data.checksum_type?.toLowerCase()}: {a.box_data.checksum}
            </div>
          )}
        </div>
        <div className="flex gap-2">
          <input ref={fileRef} type="file" accept=".box" className="hidden" onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])} />
          <Button variant="secondary" size="sm" loading={progress !== undefined} onClick={() => fileRef.current?.click()}>
            <Upload className="size-4" /> {size > 0 || ext ? 'Replace file' : 'Upload'}
          </Button>
          {!a.default && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => hcp.updateArch(registry, box, version, provider, a.architecture_type, { default: true }).then(onChange, setErr)}
            >
              Make default
            </Button>
          )}
          <ConfirmButton
            label="Remove"
            title={`Remove ${provider} ${a.architecture_type}?`}
            message="The architecture and its uploaded file will be deleted."
            onConfirm={async () => {
              await hcp.deleteArch(registry, box, version, provider, a.architecture_type)
              await onChange()
            }}
          />
        </div>
      </div>
      {progress !== undefined && (
        <div className="mt-2 h-1.5 overflow-hidden rounded bg-zinc-100">
          <div className="h-full bg-brand-500 transition-[width]" style={{ width: `${Math.round(progress * 100)}%` }} />
        </div>
      )}
      {err != null && <div className="mt-2"><ErrorState error={err} /></div>}
    </div>
  )
}

const CHECKSUMS: ChecksumType[] = ['NONE', 'SHA256', 'SHA512', 'SHA384', 'SHA1', 'MD5']

function AddProviderDialog({
  open,
  onClose,
  registry,
  box,
  version,
  existing,
  onDone,
}: {
  open: boolean
  onClose: () => void
  registry: string
  box: string
  version: string
  existing: string[]
  onDone: () => void
}) {
  const [provider, setProvider] = useState('virtualbox')
  const [arch, setArch] = useState('amd64')
  const [isDefault, setDefault] = useState(true)
  const [source, setSource] = useState<'upload' | 'url'>('upload')
  const [url, setURL] = useState('')
  const [file, setFile] = useState<File>()
  const [ctype, setCtype] = useState<ChecksumType>('NONE')
  const [checksum, setChecksum] = useState('')
  const [progress, setProgress] = useState<number>()
  const m = useMutation({
    mutationFn: async () => {
      if (!existing.includes(provider)) await hcp.createProvider(registry, box, version, provider)
      await hcp.createArch(registry, box, version, provider, {
        architecture_type: arch,
        default: isDefault,
        box_data: {
          download_url: source === 'url' ? url : undefined,
          checksum: ctype === 'NONE' ? undefined : checksum,
          checksum_type: ctype,
        },
      })
      if (source === 'upload' && file) {
        const { url: up } = await hcp.uploadURL(registry, box, version, provider, arch)
        setProgress(0)
        await uploadFile(up, file, setProgress)
      }
    },
    onSuccess: onDone,
    onSettled: () => setProgress(undefined),
  })
  const ready = provider && arch && (source === 'url' ? /^https?:\/\//.test(url) : !!file) && (ctype === 'NONE' || checksum)
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Add provider"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button loading={m.isPending} disabled={!ready} onClick={() => m.mutate()}>Add</Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-4">
        <Field label="Provider">
          <Input list="ovr-providers" value={provider} onChange={(e) => setProvider(e.target.value)} />
          <datalist id="ovr-providers">{PROVIDERS.map((p) => <option key={p} value={p} />)}</datalist>
        </Field>
        <Field label="Architecture">
          <Input list="ovr-archs" value={arch} onChange={(e) => setArch(e.target.value)} />
          <datalist id="ovr-archs">{ARCHITECTURES.map((a) => <option key={a} value={a} />)}</datalist>
        </Field>
      </div>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={isDefault} onChange={(e) => setDefault(e.target.checked)} className="accent-brand-500" />
        Default architecture for this provider
      </label>
      <div className="flex gap-4 text-sm">
        <label className="flex items-center gap-2">
          <input type="radio" checked={source === 'upload'} onChange={() => setSource('upload')} className="accent-brand-500" /> Upload a .box file
        </label>
        <label className="flex items-center gap-2">
          <input type="radio" checked={source === 'url'} onChange={() => setSource('url')} className="accent-brand-500" /> External URL
        </label>
      </div>
      {source === 'upload' ? (
        <input type="file" accept=".box" onChange={(e) => setFile(e.target.files?.[0])} className="block w-full text-sm file:mr-3 file:rounded-md file:border-0 file:bg-zinc-100 file:px-3 file:py-2 file:text-sm" />
      ) : (
        <Input placeholder="https://example.com/my.box" value={url} onChange={(e) => setURL(e.target.value)} />
      )}
      <div className="grid grid-cols-[140px_1fr] gap-3">
        <Field label="Checksum">
          <Select value={ctype} onChange={(e) => setCtype(e.target.value as ChecksumType)} className="w-full">
            {CHECKSUMS.map((c) => <option key={c} value={c}>{c === 'NONE' ? 'none' : c.toLowerCase()}</option>)}
          </Select>
        </Field>
        <Field label="Value" optional={ctype === 'NONE'}>
          <Input value={checksum} disabled={ctype === 'NONE'} onChange={(e) => setChecksum(e.target.value.trim())} className="font-mono" />
        </Field>
      </div>
      {progress !== undefined && (
        <div className="h-1.5 overflow-hidden rounded bg-zinc-100">
          <div className="h-full bg-brand-500" style={{ width: `${Math.round(progress * 100)}%` }} />
        </div>
      )}
      {m.error && <ErrorState error={m.error} />}
    </Dialog>
  )
}
