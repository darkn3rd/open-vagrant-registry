import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Building2, KeyRound, Plus, Users } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ProjectSidebar, Shell } from '@/components/Layout'
import { Alert, Badge, Button, CodeBlock, ConfirmButton, Dialog, EmptyState, ErrorState, Field, Input, PageHeader, Select, Spinner, Table, Td, Textarea, Th, TimeAgo } from '@/components/ui'
import { mgmt, type Role, type SPKey, type ServicePrincipal } from '@/lib/api'
import { t, Text } from '@/lib/i18n'
import { roleAtLeast, useSession } from '@/lib/session'
import { ProjectBreadcrumbs } from './Registries'

const ROLES: Role[] = ['owner', 'admin', 'contributor', 'viewer']
const roleOption = (r: Role) => <option key={r} value={r}>{t(`roles.${r}`)}</option>

function Frame({ title, icon, actions, children, intro }: { title: string; icon: React.ReactNode; actions?: React.ReactNode; intro?: React.ReactNode; children: React.ReactNode }) {
  return (
    <Shell sidebar={<ProjectSidebar />}>
      <ProjectBreadcrumbs extra={[{ label: title }]} />
      <PageHeader title={title} icon={icon} actions={actions}>
        {intro}
      </PageHeader>
      {children}
    </Shell>
  )
}

export function Members() {
  const s = useSession()
  const qc = useQueryClient()
  const orgId = s.org!.id
  const q = useQuery({ queryKey: ['members', orgId], queryFn: () => mgmt.listMembers(orgId) })
  const isAdmin = roleAtLeast(s.org?.role, 'admin')
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('contributor')
  const add = useMutation({
    mutationFn: () => mgmt.setMember(orgId, email, role),
    onSuccess: () => {
      setEmail('')
      return qc.invalidateQueries({ queryKey: ['members', orgId] })
    },
  })
  const change = useMutation({
    mutationFn: (v: { email: string; role: Role }) => mgmt.setMember(orgId, v.email, v.role),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['members', orgId] }),
  })
  return (
    <Frame title={t('members.title')} icon={<Users className="size-5" />} intro={<Text k="members.intro" values={{ org: s.org?.name }} />}>
      {isAdmin && (
        <form
          className="mb-6 flex max-w-3xl flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            add.mutate()
          }}
        >
          <div className="min-w-64 flex-1">
            <Field label={t('members.addLabel')} hint={t('members.addHint')}>
              <Input type="email" placeholder={t('members.emailPlaceholder')} value={email} onChange={(e) => setEmail(e.target.value)} />
            </Field>
          </div>
          <Select value={role} onChange={(e) => setRole(e.target.value as Role)}>
            {ROLES.filter((r) => r !== 'owner' || s.org?.role === 'owner').map(roleOption)}
          </Select>
          <Button type="submit" disabled={!email} loading={add.isPending}>{t('common.add')}</Button>
          {add.error && <div className="w-full"><ErrorState error={add.error} /></div>}
        </form>
      )}
      {q.isLoading ? (
        <Spinner />
      ) : q.error ? (
        <ErrorState error={q.error} />
      ) : (
        <Table>
          <thead>
            <tr>
              <Th>{t('members.email')}</Th>
              <Th>{t('common.name')}</Th>
              <Th>{t('members.role')}</Th>
              <Th />
            </tr>
          </thead>
          <tbody>
            {q.data!.members.map((m) => (
              <tr key={m.user_id}>
                <Td>{m.email} {m.user_id === s.me?.user?.id && <Badge tone="blue" className="ml-1">{t('common.you')}</Badge>}</Td>
                <Td>{m.name}</Td>
                <Td>
                  {isAdmin && m.user_id !== s.me?.user?.id ? (
                    <Select value={m.role} onChange={(e) => change.mutate({ email: m.email, role: e.target.value as Role })}>
                      {ROLES.map(roleOption)}
                    </Select>
                  ) : (
                    <Badge>{t(`roles.${m.role}`, { defaultValue: m.role })}</Badge>
                  )}
                </Td>
                <Td className="text-right">
                  {isAdmin && m.user_id !== s.me?.user?.id && (
                    <ConfirmButton
                      label={t('common.remove')}
                      title={t('members.removeConfirm', { email: m.email })}
                      message={t('members.removeBody')}
                      confirmLabel={t('common.remove')}
                      onConfirm={async () => {
                        await mgmt.removeMember(orgId, m.user_id)
                        await qc.invalidateQueries({ queryKey: ['members', orgId] })
                      }}
                    />
                  )}
                </Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
      {change.error && <div className="mt-3"><ErrorState error={change.error} /></div>}
    </Frame>
  )
}

export function Projects() {
  const s = useSession()
  const qc = useQueryClient()
  const orgId = s.org!.id
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  const create = useMutation({
    mutationFn: () => mgmt.createProject(orgId, name, desc),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ['projects', orgId] })
      s.setProjectId(r.project.id)
      setOpen(false)
      setName('')
      setDesc('')
    },
  })
  return (
    <Frame
      title={t('projects.title')}
      icon={<Building2 className="size-5" />}
      intro={t('projects.intro')}
      actions={roleAtLeast(s.org?.role, 'admin') && <Button onClick={() => setOpen(true)}><Plus className="size-4" /> {t('projects.new')}</Button>}
    >
      <Table>
        <thead>
          <tr>
            <Th>{t('common.name')}</Th>
            <Th>{t('common.description')}</Th>
            <Th>{t('projects.id')}</Th>
            <Th>{t('common.created')}</Th>
            <Th />
          </tr>
        </thead>
        <tbody>
          {s.projects.map((p) => (
            <tr key={p.id}>
              <Td>
                <button className="font-medium underline underline-offset-2" onClick={() => s.setProjectId(p.id)}>{p.name}</button>
                {p.id === s.project?.id && <Badge tone="blue" className="ml-2">{t('common.current')}</Badge>}
              </Td>
              <Td className="text-zinc-600">{p.description}</Td>
              <Td className="font-mono text-xs text-zinc-500">{p.id}</Td>
              <Td><TimeAgo iso={p.created_at} /></Td>
              <Td className="text-right">
                {s.org?.role === 'owner' && s.projects.length > 1 && (
                  <ConfirmButton
                    label={t('common.delete')}
                    title={t('projects.deleteConfirm', { name: p.name })}
                    message={t('projects.deleteBody')}
                    onConfirm={async () => {
                      await mgmt.deleteProject(orgId, p.id)
                      await qc.invalidateQueries({ queryKey: ['projects', orgId] })
                    }}
                  />
                )}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={t('projects.new')}
        footer={
          <>
            <Button variant="secondary" onClick={() => setOpen(false)}>{t('common.cancel')}</Button>
            <Button disabled={!name} loading={create.isPending} onClick={() => create.mutate()}>{t('common.create')}</Button>
          </>
        }
      >
        <Field label={t('common.name')} hint={t('common.nameHint')}>
          <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        </Field>
        <Field label={t('common.description')} optional>
          <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} />
        </Field>
        {create.error && <ErrorState error={create.error} />}
      </Dialog>
    </Frame>
  )
}

/** Shows freshly created credentials once, with ready-to-use env vars. */
function Credentials({ k, onClose }: { k?: SPKey; onClose: () => void }) {
  const s = useSession()
  const origin = window.location.origin
  return (
    <Dialog open={!!k} onClose={onClose} title={t('servicePrincipals.credentials.title')} footer={<Button onClick={onClose}>{t('servicePrincipals.credentials.done')}</Button>}>
      <Alert tone="warning" title={t('servicePrincipals.credentials.warnTitle')}>{t('servicePrincipals.credentials.warnBody')}</Alert>
      {k && (
        <CodeBlock
          secret
          code={`export VAGRANT_SERVER_URL=${origin}\nexport HCP_AUTH_URL=${origin}\nexport HCP_CLIENT_ID=${k.client_id}\nexport HCP_CLIENT_SECRET=${k.client_secret}\n# ${t('servicePrincipals.credentials.comment', { org: s.org?.id, project: s.project?.id })}`}
        />
      )}
    </Dialog>
  )
}

export function ServicePrincipals() {
  const s = useSession()
  const qc = useQueryClient()
  const orgId = s.org!.id
  const q = useQuery({ queryKey: ['sps', orgId], queryFn: () => mgmt.listSPs(orgId), enabled: roleAtLeast(s.org?.role, 'admin') })
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [role, setRole] = useState<Role>('contributor')
  const [scope, setScope] = useState('')
  const [shown, setShown] = useState<SPKey>()
  const create = useMutation({
    mutationFn: () => mgmt.createSP(orgId, name, role, scope),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ['sps', orgId] })
      setOpen(false)
      setName('')
      setShown(r.key)
    },
  })
  if (!roleAtLeast(s.org?.role, 'admin')) {
    return (
      <Frame title={t('servicePrincipals.title')} icon={<KeyRound className="size-5" />}>
        <EmptyState title={t('servicePrincipals.adminsOnly')}>{t('servicePrincipals.adminsOnlyBody')}</EmptyState>
      </Frame>
    )
  }
  const projectName = (id: string) => s.projects.find((p) => p.id === id)?.name ?? id
  return (
    <Frame
      title={t('servicePrincipals.title')}
      icon={<KeyRound className="size-5" />}
      intro={<Text k="servicePrincipals.intro" />}
      actions={<Button onClick={() => setOpen(true)}><Plus className="size-4" /> {t('servicePrincipals.new')}</Button>}
    >
      {q.isLoading ? (
        <Spinner />
      ) : q.error ? (
        <ErrorState error={q.error} />
      ) : q.data!.service_principals.length === 0 ? (
        <EmptyState title={t('servicePrincipals.none')} />
      ) : (
        <div className="space-y-4">
          {q.data!.service_principals.map((sp) => (
            <SPCard key={sp.id} sp={sp} scope={sp.project_id ? t('servicePrincipals.scopeProject', { name: projectName(sp.project_id) }) : t('servicePrincipals.scopeOrg')} onKey={setShown} />
          ))}
        </div>
      )}
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={t('servicePrincipals.new')}
        footer={
          <>
            <Button variant="secondary" onClick={() => setOpen(false)}>{t('common.cancel')}</Button>
            <Button disabled={!name} loading={create.isPending} onClick={() => create.mutate()}>{t('common.create')}</Button>
          </>
        }
      >
        <Field label={t('common.name')} hint={t('servicePrincipals.nameHint')}>
          <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        </Field>
        <div className="grid grid-cols-2 gap-4">
          <Field label={t('servicePrincipals.role')}>
            <Select value={role} onChange={(e) => setRole(e.target.value as Role)} className="w-full">
              {(['admin', 'contributor', 'viewer'] as Role[]).filter((r) => roleAtLeast(s.org?.role, r)).map(roleOption)}
            </Select>
          </Field>
          <Field label={t('servicePrincipals.scope')}>
            <Select value={scope} onChange={(e) => setScope(e.target.value)} className="w-full">
              <option value="">{t('servicePrincipals.wholeOrg')}</option>
              {s.projects.map((p) => <option key={p.id} value={p.id}>{t('servicePrincipals.projectOption', { name: p.name })}</option>)}
            </Select>
          </Field>
        </div>
        {create.error && <ErrorState error={create.error} />}
      </Dialog>
      <Credentials k={shown} onClose={() => setShown(undefined)} />
    </Frame>
  )
}

function SPCard({ sp, scope, onKey }: { sp: ServicePrincipal; scope: string; onKey: (k: SPKey) => void }) {
  const s = useSession()
  const qc = useQueryClient()
  const orgId = s.org!.id
  const keys = useQuery({ queryKey: ['sp-keys', sp.id], queryFn: () => mgmt.listKeys(orgId, sp.id) })
  const newKey = useMutation({
    mutationFn: () => mgmt.createKey(orgId, sp.id),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ['sp-keys', sp.id] })
      onKey(r.key)
    },
  })
  return (
    <div className="rounded-lg border border-zinc-200">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-200 px-4 py-3">
        <div className="flex items-center gap-2">
          <span className="font-semibold">{sp.name}</span>
          <Badge>{t(`roles.${sp.role}`, { defaultValue: sp.role })}</Badge>
          <span className="text-sm text-zinc-500">{scope}</span>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" size="sm" loading={newKey.isPending} onClick={() => newKey.mutate()}>
            <Plus className="size-4" /> {t('servicePrincipals.newKey')}
          </Button>
          <ConfirmButton
            label={t('common.delete')}
            title={t('servicePrincipals.deleteConfirm', { name: sp.name })}
            message={t('servicePrincipals.deleteBody')}
            onConfirm={async () => {
              await mgmt.deleteSP(orgId, sp.id)
              await qc.invalidateQueries({ queryKey: ['sps', orgId] })
            }}
          />
        </div>
      </div>
      {(keys.data?.keys ?? []).map((k) => (
        <div key={k.id} className="flex items-center justify-between border-b border-zinc-100 px-4 py-2 text-sm last:border-b-0">
          <span>
            <Text k="servicePrincipals.keyLine" values={{ id: k.client_id }} components={{ code: <code className="rounded bg-zinc-100 px-1 font-mono" />, time: <TimeAgo iso={k.created_at} /> }} />
          </span>
          <ConfirmButton
            label={t('common.revoke')}
            title={t('servicePrincipals.revokeConfirm')}
            message={t('servicePrincipals.revokeBody')}
            confirmLabel={t('common.revoke')}
            onConfirm={async () => {
              await mgmt.deleteKey(orgId, sp.id, k.id)
              await qc.invalidateQueries({ queryKey: ['sp-keys', sp.id] })
            }}
          />
        </div>
      ))}
    </div>
  )
}

export function NewOrganization() {
  const s = useSession()
  const qc = useQueryClient()
  const nav = useNavigate()
  const [name, setName] = useState('')
  const m = useMutation({
    mutationFn: () => mgmt.createOrg(name),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ['orgs'] })
      s.setOrgId(r.organization.id)
      nav('/registries')
    },
  })
  return (
    <Shell>
      <PageHeader title={t('newOrg.title')} icon={<Building2 className="size-5" />}>
        <Text k="newOrg.intro" />
      </PageHeader>
      <form
        className="max-w-lg space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          m.mutate()
        }}
      >
        <Field label={t('common.name')} hint={t('common.nameHint')}>
          <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        </Field>
        {m.error && <ErrorState error={m.error} />}
        <Button type="submit" disabled={!name} loading={m.isPending}>{t('newOrg.create')}</Button>
      </form>
    </Shell>
  )
}
