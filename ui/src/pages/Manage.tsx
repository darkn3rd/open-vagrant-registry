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
import { t, Text } from '@/lib/i18n'
import { formatBytes, formatNumber } from '@/lib/utils'
import { ARCHITECTURES, PROVIDERS } from './Discover'
import { ProjectBreadcrumbs } from './Registries'

function NotFoundOr({ error }: { error: unknown }) {
  if (error instanceof ApiError && error.status === 404) return <EmptyState title={t('common.notFound')}>{t('common.noAccess')}</EmptyState>
  return <ErrorState error={error} />
}

function SaveRow({ busy, error, saved, disabled }: { busy: boolean; error: unknown; saved: boolean; disabled?: boolean }) {
  return (
    <div className="flex items-center gap-3">
      <Button type="submit" loading={busy} disabled={disabled}>
        {t('common.save')}
      </Button>
      {saved && <span className="text-sm text-emerald-700">{t('common.saved')}</span>}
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
      <ProjectBreadcrumbs extra={[{ label: t('nav.registries'), to: '/registries' }, { label: r.name }]} />
      <PageHeader
        title={r.name}
        icon={<Globe className="size-5" />}
        actions={
          <Button onClick={() => setCreating(true)}>
            <Plus className="size-4" /> {t('registry.newBox')}
          </Button>
        }
      >
        {r.description}
      </PageHeader>
      {!r.activated && (
        <Alert tone="warning" title={t('registry.deactivatedTitle')} className="mb-6">
          {t('registry.deactivatedBody')}
        </Alert>
      )}

      <SectionTitle>{t('registry.boxes')}</SectionTitle>
      {boxes.isLoading ? (
        <Spinner />
      ) : list.length === 0 ? (
        <EmptyState title={t('registry.noBoxes')} action={<Button onClick={() => setCreating(true)}>{t('registry.createBox')}</Button>}>
          <Text k="registry.noBoxesBody" values={{ registry: r.name }} />
        </EmptyState>
      ) : (
        <Table className="mb-10">
          <thead>
            <tr>
              <Th>{t('registry.box')}</Th>
              <Th>{t('registry.visibility')}</Th>
              <Th>{t('common.versions')}</Th>
              <Th>{t('common.downloads')}</Th>
              <Th>{t('common.status')}</Th>
              <Th>{t('registry.updated')}</Th>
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
                <Td>{b.is_private ? <Badge><Lock className="size-3" /> {t('common.private')}</Badge> : <Badge>{t('common.public')}</Badge>}</Td>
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
  const tones: Record<string, 'green' | 'amber' | 'neutral'> = {
    AVAILABLE: 'green',
    NO_VERSIONS: 'neutral',
    NO_RELEASED_VERSIONS: 'amber',
    NO_PROVIDERS: 'amber',
    INACTIVE_OR_UNSPECIFIED: 'neutral',
  }
  return <Badge tone={tones[box.state] ?? 'neutral'}>{t(`state.box.${box.state}`, { defaultValue: box.state })}</Badge>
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
      <SectionTitle>{t('registry.settings')}</SectionTitle>
      <form
        className="mb-8 max-w-3xl space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        <Field label={t('common.description')} optional hint={t('common.markdown')}>
          <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} />
        </Field>
        <SaveRow busy={save.isPending} error={save.error} saved={save.isSuccess} />
      </form>
      <Card className="max-w-3xl divide-y divide-zinc-200">
        <div className="flex items-center justify-between gap-4 p-4">
          <div>
            <div className="font-semibold">{r.activated ? t('registry.deactivateTitle') : t('registry.activateTitle')}</div>
            <div className="text-sm text-zinc-600">{t('registry.activationHint')}</div>
          </div>
          <Button variant="secondary" size="sm" loading={toggle.isPending} onClick={() => toggle.mutate()}>
            {r.activated ? t('registry.deactivate') : t('registry.activate')}
          </Button>
        </div>
        <div className="flex items-center justify-between gap-4 p-4">
          <div>
            <div className="font-semibold text-red-700">{t('registry.deleteTitle')}</div>
            <div className="text-sm text-zinc-600">{t('registry.deleteHint')}</div>
          </div>
          <ConfirmButton
            label={t('common.delete')}
            title={t('registry.deleteConfirm', { name: r.name })}
            message={<Text k="registry.deleteBody" values={{ name: r.name }} />}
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
      title={t('registry.newBoxDialog.title')}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>{t('common.cancel')}</Button>
          <Button loading={m.isPending} disabled={!name} onClick={() => m.mutate()}>{t('registry.newBoxDialog.create')}</Button>
        </>
      }
    >
      <Field label={t('common.name')} hint={t('registry.newBoxDialog.referencedAs', { registry, name: name || 'NAME' })}>
        <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
      </Field>
      <Field label={t('common.shortDescription')} optional>
        <Input value={short} onChange={(e) => setShort(e.target.value)} />
      </Field>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={priv} onChange={(e) => setPriv(e.target.checked)} className="accent-brand-500" />
        {t('common.privateCheckbox')}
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
      <ProjectBreadcrumbs extra={[{ label: t('nav.registries'), to: '/registries' }, { label: registry, to: `/registries/${registry}` }, { label: box }]} />
      <PageHeader
        title={tag}
        icon={<BoxIcon className="size-5" />}
        actions={
          <>
            <Link to={`/vagrant/discover/${tag}`} className="inline-flex h-9 items-center gap-1.5 rounded-md border border-zinc-300 px-3 text-sm shadow-sm hover:bg-zinc-50">
              <ExternalLink className="size-4" /> {t('manageBox.publicPage')}
            </Link>
            <Button onClick={() => setCreating(true)}>
              <Plus className="size-4" /> {t('manageBox.newVersion')}
            </Button>
          </>
        }
      >
        {b.short_description}
      </PageHeader>

      <SectionTitle>{t('common.versions')}</SectionTitle>
      {(b.versions ?? []).length === 0 ? (
        <EmptyState title={t('manageBox.noVersions')} action={<Button onClick={() => setCreating(true)}>{t('manageBox.createVersion')}</Button>}>
          {t('manageBox.noVersionsBody')}
        </EmptyState>
      ) : (
        <Table className="mb-10">
          <thead>
            <tr>
              <Th>{t('common.version')}</Th>
              <Th>{t('common.status')}</Th>
              <Th>{t('common.providers')}</Th>
              <Th>{t('common.created')}</Th>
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
      <SectionTitle>{t('registry.settings')}</SectionTitle>
      <form
        className="mb-8 max-w-3xl space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        <Field label={t('common.shortDescription')} optional>
          <Input value={short} onChange={(e) => setShort(e.target.value)} />
        </Field>
        <Field label={t('common.description')} optional hint={t('manageBox.descHint')}>
          <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} className="min-h-36" />
        </Field>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={priv} onChange={(e) => setPriv(e.target.checked)} className="accent-brand-500" />
          {t('common.privateCheckbox')}
        </label>
        <SaveRow busy={save.isPending} error={save.error} saved={save.isSuccess} />
      </form>
      <Card className="flex max-w-3xl items-center justify-between gap-4 p-4">
        <div>
          <div className="font-semibold text-red-700">{t('manageBox.deleteTitle')}</div>
          <div className="text-sm text-zinc-600">{t('manageBox.deleteHint')}</div>
        </div>
        <ConfirmButton
          label={t('common.delete')}
          title={t('manageBox.deleteConfirm', { name: `${registry}/${b.name}` })}
          message={t('manageBox.deleteBody')}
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
      title={t('manageBox.newVersionDialog.title')}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>{t('common.cancel')}</Button>
          <Button loading={m.isPending} disabled={!name} onClick={() => m.mutate()}>{t('manageBox.newVersionDialog.create')}</Button>
        </>
      }
    >
      <Field label={t('common.version')} hint={t('manageBox.newVersionDialog.hint')}>
        <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
      </Field>
      <Field label={t('common.description')} optional hint={t('common.markdown')}>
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
          { label: t('nav.registries'), to: '/registries' },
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
                {t('manageVersion.release')}
              </Button>
            )}
            {v.state === 'ACTIVE' && (
              <ConfirmButton
                label={t('common.revoke')}
                title={t('manageVersion.revokeConfirm', { name: v.name })}
                message={t('manageVersion.revokeBody')}
                confirmLabel={t('common.revoke')}
                onConfirm={async () => {
                  await hcp.revokeVersion(registry, box, version)
                  await refresh()
                }}
              />
            )}
            <ConfirmButton
              label={t('common.delete')}
              title={t('manageVersion.deleteConfirm', { name: v.name })}
              message={t('manageVersion.deleteBody')}
              onConfirm={async () => {
                await hcp.deleteVersion(registry, box, version)
                await qc.invalidateQueries({ queryKey: ['box', registry, box] })
                nav(base)
              }}
            />
          </>
        }
      >
        <Text k="manageVersion.created" components={{ time: <TimeAgo iso={v.created_at} /> }} />
      </PageHeader>
      {release.error && <ErrorState error={release.error} />}
      {v.state === 'UNRELEASED' && (
        <Alert tone="info" title={t('manageVersion.notReleasedTitle')} className="mb-6">
          {t('manageVersion.notReleasedBody')}
        </Alert>
      )}

      <SectionTitle
        actions={
          <Button size="sm" onClick={() => setAdding(true)}>
            <Plus className="size-4" /> {t('manageVersion.addProvider')}
          </Button>
        }
      >
        {t('common.providers')}
      </SectionTitle>
      {(v.providers ?? []).length === 0 ? (
        <EmptyState title={t('manageVersion.noProviders')} action={<Button onClick={() => setAdding(true)}>{t('manageVersion.addAProvider')}</Button>}>
          {t('manageVersion.noProvidersBody')}
        </EmptyState>
      ) : (
        <div className="mb-10 space-y-4">
          {v.providers!.map((p) => (
            <Card key={p.name}>
              <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                <div className="font-semibold">{p.name}</div>
                <ConfirmButton
                  label={t('manageVersion.removeProvider')}
                  title={t('manageVersion.removeProviderConfirm', { name: p.name })}
                  message={t('manageVersion.removeProviderBody')}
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

      <SectionTitle>{t('common.description')}</SectionTitle>
      <form
        className="max-w-3xl space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        <Textarea value={desc ?? ''} onChange={(e) => setDesc(e.target.value)} aria-label={t('manageVersion.descriptionLabel')} />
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
          {a.architecture_type} {a.default && <Badge className="py-0 text-xs">{t('common.default')}</Badge>}
        </div>
        <div className="min-w-0 flex-1 text-sm break-all text-zinc-700">
          {ext ? t('manageVersion.arch.external', { url: ext }) : size > 0 ? t('manageVersion.arch.uploaded', { size: formatBytes(size) }) : <span className="text-amber-700">{t('manageVersion.arch.noFile')}</span>}
          {a.box_data?.checksum && (
            <div className="font-mono text-xs text-zinc-500">
              {a.box_data.checksum_type?.toLowerCase()}: {a.box_data.checksum}
            </div>
          )}
        </div>
        <div className="flex gap-2">
          <input ref={fileRef} type="file" accept=".box" className="hidden" onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])} />
          <Button variant="secondary" size="sm" loading={progress !== undefined} onClick={() => fileRef.current?.click()}>
            <Upload className="size-4" /> {size > 0 || ext ? t('manageVersion.arch.replace') : t('manageVersion.arch.upload')}
          </Button>
          {!a.default && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => hcp.updateArch(registry, box, version, provider, a.architecture_type, { default: true }).then(onChange, setErr)}
            >
              {t('manageVersion.arch.makeDefault')}
            </Button>
          )}
          <ConfirmButton
            label={t('common.remove')}
            title={t('manageVersion.arch.removeConfirm', { provider, arch: a.architecture_type })}
            message={t('manageVersion.arch.removeBody')}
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
      title={t('manageVersion.addDialog.title')}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>{t('common.cancel')}</Button>
          <Button loading={m.isPending} disabled={!ready} onClick={() => m.mutate()}>{t('common.add')}</Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-4">
        <Field label={t('manageVersion.addDialog.provider')}>
          <Input list="ovr-providers" value={provider} onChange={(e) => setProvider(e.target.value)} />
          <datalist id="ovr-providers">{PROVIDERS.map((p) => <option key={p} value={p} />)}</datalist>
        </Field>
        <Field label={t('manageVersion.addDialog.architecture')}>
          <Input list="ovr-archs" value={arch} onChange={(e) => setArch(e.target.value)} />
          <datalist id="ovr-archs">{ARCHITECTURES.map((a) => <option key={a} value={a} />)}</datalist>
        </Field>
      </div>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={isDefault} onChange={(e) => setDefault(e.target.checked)} className="accent-brand-500" />
        {t('manageVersion.addDialog.defaultArch')}
      </label>
      <div className="flex gap-4 text-sm">
        <label className="flex items-center gap-2">
          <input type="radio" checked={source === 'upload'} onChange={() => setSource('upload')} className="accent-brand-500" /> {t('manageVersion.addDialog.uploadFile')}
        </label>
        <label className="flex items-center gap-2">
          <input type="radio" checked={source === 'url'} onChange={() => setSource('url')} className="accent-brand-500" /> {t('manageVersion.addDialog.externalURL')}
        </label>
      </div>
      {source === 'upload' ? (
        <input type="file" accept=".box" onChange={(e) => setFile(e.target.files?.[0])} className="block w-full text-sm file:mr-3 file:rounded-md file:border-0 file:bg-zinc-100 file:px-3 file:py-2 file:text-sm" />
      ) : (
        <Input placeholder={t('manageVersion.addDialog.urlPlaceholder')} value={url} onChange={(e) => setURL(e.target.value)} />
      )}
      <div className="grid grid-cols-[140px_1fr] gap-3">
        <Field label={t('manageVersion.addDialog.checksum')}>
          <Select value={ctype} onChange={(e) => setCtype(e.target.value as ChecksumType)} className="w-full">
            {CHECKSUMS.map((c) => <option key={c} value={c}>{c === 'NONE' ? t('manageVersion.addDialog.checksumNone') : c.toLowerCase()}</option>)}
          </Select>
        </Field>
        <Field label={t('manageVersion.addDialog.checksumValue')} optional={ctype === 'NONE'}>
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
