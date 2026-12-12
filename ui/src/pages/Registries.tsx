import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Globe, Plus } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ProjectSidebar, Shell } from '@/components/Layout'
import { Badge, Breadcrumbs, Button, EmptyState, ErrorState, Field, Input, PageHeader, Spinner, Table, Td, Textarea, Th, TimeAgo } from '@/components/ui'
import { hcp } from '@/lib/api'
import { roleAtLeast, useSession } from '@/lib/session'

/** Wraps signed-in pages; shows a sign-in prompt otherwise. */
export function RequireAuth({ children }: { children: ReactNode }) {
  const s = useSession()
  if (s.loading) return <Shell><Spinner /></Shell>
  if (!s.me?.user) {
    return (
      <Shell>
        <EmptyState
          title="Sign in to manage registries"
          action={s.me?.login_enabled ? <a className="inline-flex h-9 items-center rounded-md bg-brand-500 px-4 text-sm font-medium text-white hover:bg-brand-600" href={s.loginURL()}>Sign in</a> : undefined}
        >
          {s.me?.login_enabled ? 'Registries, boxes and settings are available after signing in.' : 'Sign-in is not configured on this server. Set OVR_OIDC_ISSUER and OVR_OIDC_CLIENT_ID to enable it.'}
        </EmptyState>
      </Shell>
    )
  }
  if (!s.org) {
    return (
      <Shell>
        <EmptyState title="You are not a member of any organization" action={<Link to="/organizations/new" className="text-brand-600 underline">Create an organization</Link>}>
          Ask an organization admin to add you, or create your own.
        </EmptyState>
      </Shell>
    )
  }
  return <>{children}</>
}

export function ProjectBreadcrumbs({ extra }: { extra: { label: string; to?: string }[] }) {
  const s = useSession()
  return <Breadcrumbs items={[{ label: s.org?.name ?? '' }, { label: s.project?.name ?? '', to: '/registries' }, ...extra]} />
}

export function Registries() {
  const s = useSession()
  const q = useQuery({
    queryKey: ['registries', s.org?.id, s.project?.id],
    queryFn: () => hcp.listRegistries(s.org!.id, s.project!.id),
    enabled: !!s.org && !!s.project,
  })
  const canCreate = roleAtLeast(s.org?.role, 'admin')
  const regs = q.data?.registries ?? []
  return (
    <Shell sidebar={<ProjectSidebar />}>
      <ProjectBreadcrumbs extra={[{ label: 'Vagrant' }]} />
      <PageHeader
        title="Vagrant Box Registries"
        icon={<Globe className="size-5" />}
        actions={
          canCreate && (
            <Link to="/registries/new" className="inline-flex h-9 items-center gap-1.5 rounded-md bg-brand-500 px-4 text-sm font-medium text-white shadow-sm hover:bg-brand-600">
              <Plus className="size-4" /> Create a Box Registry
            </Link>
          )
        }
      />
      {q.isLoading ? (
        <Spinner />
      ) : q.error ? (
        <ErrorState error={q.error} />
      ) : regs.length === 0 ? (
        <EmptyState title="Welcome to Vagrant">
          You can now create Vagrant boxes and easily start sharing them with your organization. To begin, create a box registry to hold your boxes.
        </EmptyState>
      ) : (
        <Table>
          <thead>
            <tr>
              <Th>Name</Th>
              <Th>Description</Th>
              <Th>Status</Th>
              <Th>Created</Th>
            </tr>
          </thead>
          <tbody>
            {regs.map((r) => (
              <tr key={r.name} className="hover:bg-zinc-50/70">
                <Td>
                  <Link to={`/registries/${r.name}`} className="font-medium underline underline-offset-2">
                    {r.name}
                  </Link>
                </Td>
                <Td className="text-zinc-600">{r.description}</Td>
                <Td>{r.activated ? <Badge tone="green">Active</Badge> : <Badge tone="amber">Deactivated</Badge>}</Td>
                <Td>
                  <TimeAgo iso={r.created_at} />
                </Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </Shell>
  )
}

export function CreateRegistry() {
  const s = useSession()
  const nav = useNavigate()
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  const valid = /^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$/.test(name)
  const m = useMutation({
    mutationFn: () => hcp.createRegistry(s.org!.id, s.project!.id, name, desc),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['registries'] })
      nav(`/registries/${name}`)
    },
  })
  return (
    <Shell sidebar={<ProjectSidebar />}>
      <ProjectBreadcrumbs extra={[{ label: 'Create a registry' }]} />
      <PageHeader title="Create a box registry" icon={<Globe className="size-5" />}>
        A box registry stores Vagrant boxes. It acts as a namespace when referencing boxes on the CLI and in Vagrantfiles.
      </PageHeader>
      <form
        className="max-w-3xl space-y-6"
        onSubmit={(e) => {
          e.preventDefault()
          m.mutate()
        }}
      >
        <div className="max-w-lg">
          <Field label="Box Registry Name" hint="Must be a unique set of 3-40 characters. May include numbers, hyphens, and lowercase letters.">
            <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus aria-invalid={!!name && !valid} />
          </Field>
        </div>
        <Field label="Description" optional hint="The short description is used to describe the registry.">
          <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} />
        </Field>
        {m.error && <ErrorState error={m.error} />}
        <Button type="submit" disabled={!valid} loading={m.isPending}>
          Create
        </Button>
      </form>
    </Shell>
  )
}
