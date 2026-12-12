import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Building2, KeyRound, Plus, Users } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ProjectSidebar, Shell } from '@/components/Layout'
import { Alert, Badge, Button, CodeBlock, ConfirmButton, Dialog, EmptyState, ErrorState, Field, Input, PageHeader, Select, Spinner, Table, Td, Textarea, Th, TimeAgo } from '@/components/ui'
import { mgmt, type Role, type SPKey, type ServicePrincipal } from '@/lib/api'
import { roleAtLeast, useSession } from '@/lib/session'
import { ProjectBreadcrumbs } from './Registries'

const ROLES: Role[] = ['owner', 'admin', 'contributor', 'viewer']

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
    <Frame title="Members" icon={<Users className="size-5" />} intro={<>People in <b>{s.org?.name}</b> and their roles. Contributors can publish boxes; admins also manage registries, projects and service principals.</>}>
      {isAdmin && (
        <form
          className="mb-6 flex max-w-3xl flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            add.mutate()
          }}
        >
          <div className="min-w-64 flex-1">
            <Field label="Add a member" hint="They must have signed in once.">
              <Input type="email" placeholder="name@example.com" value={email} onChange={(e) => setEmail(e.target.value)} />
            </Field>
          </div>
          <Select value={role} onChange={(e) => setRole(e.target.value as Role)}>
            {ROLES.filter((r) => r !== 'owner' || s.org?.role === 'owner').map((r) => <option key={r}>{r}</option>)}
          </Select>
          <Button type="submit" disabled={!email} loading={add.isPending}>Add</Button>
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
              <Th>Email</Th>
              <Th>Name</Th>
              <Th>Role</Th>
              <Th />
            </tr>
          </thead>
          <tbody>
            {q.data!.members.map((m) => (
              <tr key={m.user_id}>
                <Td>{m.email} {m.user_id === s.me?.user?.id && <Badge tone="blue" className="ml-1">you</Badge>}</Td>
                <Td>{m.name}</Td>
                <Td>
                  {isAdmin && m.user_id !== s.me?.user?.id ? (
                    <Select value={m.role} onChange={(e) => change.mutate({ email: m.email, role: e.target.value as Role })}>
                      {ROLES.map((r) => <option key={r}>{r}</option>)}
                    </Select>
                  ) : (
                    <Badge>{m.role}</Badge>
                  )}
                </Td>
                <Td className="text-right">
                  {isAdmin && m.user_id !== s.me?.user?.id && (
                    <ConfirmButton
                      label="Remove"
                      title={`Remove ${m.email}?`}
                      message="They lose access to this organization's registries and private boxes."
                      confirmLabel="Remove"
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
      title="Projects"
      icon={<Building2 className="size-5" />}
      intro="Projects group registries inside an organization."
      actions={roleAtLeast(s.org?.role, 'admin') && <Button onClick={() => setOpen(true)}><Plus className="size-4" /> New project</Button>}
    >
      <Table>
        <thead>
          <tr>
            <Th>Name</Th>
            <Th>Description</Th>
            <Th>ID</Th>
            <Th>Created</Th>
            <Th />
          </tr>
        </thead>
        <tbody>
          {s.projects.map((p) => (
            <tr key={p.id}>
              <Td>
                <button className="font-medium underline underline-offset-2" onClick={() => s.setProjectId(p.id)}>{p.name}</button>
                {p.id === s.project?.id && <Badge tone="blue" className="ml-2">current</Badge>}
              </Td>
              <Td className="text-zinc-600">{p.description}</Td>
              <Td className="font-mono text-xs text-zinc-500">{p.id}</Td>
              <Td><TimeAgo iso={p.created_at} /></Td>
              <Td className="text-right">
                {s.org?.role === 'owner' && s.projects.length > 1 && (
                  <ConfirmButton
                    label="Delete"
                    title={`Delete ${p.name}?`}
                    message="The project must have no registries."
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
        title="New project"
        footer={
          <>
            <Button variant="secondary" onClick={() => setOpen(false)}>Cancel</Button>
            <Button disabled={!name} loading={create.isPending} onClick={() => create.mutate()}>Create</Button>
          </>
        }
      >
        <Field label="Name" hint="3-40 lowercase letters, digits and hyphens.">
          <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        </Field>
        <Field label="Description" optional>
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
    <Dialog open={!!k} onClose={onClose} title="Save these credentials" footer={<Button onClick={onClose}>Done</Button>}>
      <Alert tone="warning" title="The client secret is shown only once">Store it in your CI secret store now.</Alert>
      {k && (
        <CodeBlock
          code={`export VAGRANT_SERVER_URL=${origin}\nexport HCP_AUTH_URL=${origin}\nexport HCP_CLIENT_ID=${k.client_id}\nexport HCP_CLIENT_SECRET=${k.client_secret}\n# for the HCP API: organization ${s.org?.id}, project ${s.project?.id}`}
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
      <Frame title="Service principals" icon={<KeyRound className="size-5" />}>
        <EmptyState title="Admins only">Ask an organization admin to create credentials for automation.</EmptyState>
      </Frame>
    )
  }
  const projectName = (id: string) => s.projects.find((p) => p.id === id)?.name ?? id
  return (
    <Frame
      title="Service principals"
      icon={<KeyRound className="size-5" />}
      intro={<>Credentials for CI and the <code className="rounded bg-zinc-100 px-1">vagrant</code> CLI. Vagrant exchanges them for a token at <code className="rounded bg-zinc-100 px-1">/oauth2/token</code>.</>}
      actions={<Button onClick={() => setOpen(true)}><Plus className="size-4" /> New service principal</Button>}
    >
      {q.isLoading ? (
        <Spinner />
      ) : q.error ? (
        <ErrorState error={q.error} />
      ) : q.data!.service_principals.length === 0 ? (
        <EmptyState title="No service principals" />
      ) : (
        <div className="space-y-4">
          {q.data!.service_principals.map((sp) => (
            <SPCard key={sp.id} sp={sp} scope={sp.project_id ? `project ${projectName(sp.project_id)}` : 'whole organization'} onKey={setShown} />
          ))}
        </div>
      )}
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title="New service principal"
        footer={
          <>
            <Button variant="secondary" onClick={() => setOpen(false)}>Cancel</Button>
            <Button disabled={!name} loading={create.isPending} onClick={() => create.mutate()}>Create</Button>
          </>
        }
      >
        <Field label="Name" hint="3-40 lowercase letters, digits and hyphens, e.g. packer-ci">
          <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        </Field>
        <div className="grid grid-cols-2 gap-4">
          <Field label="Role">
            <Select value={role} onChange={(e) => setRole(e.target.value as Role)} className="w-full">
              {(['admin', 'contributor', 'viewer'] as Role[]).filter((r) => roleAtLeast(s.org?.role, r)).map((r) => <option key={r}>{r}</option>)}
            </Select>
          </Field>
          <Field label="Scope">
            <Select value={scope} onChange={(e) => setScope(e.target.value)} className="w-full">
              <option value="">Whole organization</option>
              {s.projects.map((p) => <option key={p.id} value={p.id}>Project {p.name}</option>)}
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
          <Badge>{sp.role}</Badge>
          <span className="text-sm text-zinc-500">{scope}</span>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" size="sm" loading={newKey.isPending} onClick={() => newKey.mutate()}>
            <Plus className="size-4" /> New key
          </Button>
          <ConfirmButton
            label="Delete"
            title={`Delete ${sp.name}?`}
            message="All of its keys stop working immediately."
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
            Client ID <code className="rounded bg-zinc-100 px-1 font-mono">{k.client_id}</code> · created <TimeAgo iso={k.created_at} />
          </span>
          <ConfirmButton
            label="Revoke"
            title="Revoke this key?"
            message="Anything using it stops working immediately."
            confirmLabel="Revoke"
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
      <PageHeader title="New organization" icon={<Building2 className="size-5" />}>
        You become its owner. A <code className="rounded bg-zinc-100 px-1">default-project</code> is created with it.
      </PageHeader>
      <form
        className="max-w-lg space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          m.mutate()
        }}
      >
        <Field label="Name" hint="3-40 lowercase letters, digits and hyphens.">
          <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        </Field>
        {m.error && <ErrorState error={m.error} />}
        <Button type="submit" disabled={!name} loading={m.isPending}>Create organization</Button>
      </form>
    </Shell>
  )
}
