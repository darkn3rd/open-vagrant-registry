import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Globe, Plus } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ProjectSidebar, Shell } from '@/components/Layout'
import { Badge, Breadcrumbs, Button, EmptyState, ErrorState, Field, Input, PageHeader, Spinner, Table, Td, Textarea, Th, TimeAgo } from '@/components/ui'
import { hcp } from '@/lib/api'
import { t } from '@/lib/i18n'
import { roleAtLeast, useSession } from '@/lib/session'

/** Wraps signed-in pages; shows a sign-in prompt otherwise. */
export function RequireAuth({ children }: { children: ReactNode }) {
  const s = useSession()
  if (s.loading) return <Shell><Spinner /></Shell>
  if (!s.me?.user) {
    return (
      <Shell>
        <EmptyState
          title={t('auth.signInTitle')}
          action={s.me?.login_enabled ? <a className="inline-flex h-9 items-center rounded-md bg-brand-500 px-4 text-sm font-medium text-white hover:bg-brand-600" href={s.loginURL()}>{t('nav.signIn')}</a> : undefined}
        >
          {s.me?.login_enabled ? t('auth.signInBody') : t('auth.notConfigured')}
        </EmptyState>
      </Shell>
    )
  }
  if (!s.org) {
    return (
      <Shell>
        <EmptyState title={t('auth.noOrgTitle')} action={<Link to="/organizations/new" className="text-brand-600 underline">{t('auth.createOrg')}</Link>}>
          {t('auth.noOrgBody')}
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
      <ProjectBreadcrumbs extra={[{ label: t('registries.vagrant') }]} />
      <PageHeader
        title={t('registries.title')}
        icon={<Globe className="size-5" />}
        actions={
          canCreate && (
            <Link to="/registries/new" className="inline-flex h-9 items-center gap-1.5 rounded-md bg-brand-500 px-4 text-sm font-medium text-white shadow-sm hover:bg-brand-600">
              <Plus className="size-4" /> {t('registries.create')}
            </Link>
          )
        }
      />
      {q.isLoading ? (
        <Spinner />
      ) : q.error ? (
        <ErrorState error={q.error} />
      ) : regs.length === 0 ? (
        <EmptyState title={t('registries.welcomeTitle')}>
          {t('registries.welcomeBody')}
        </EmptyState>
      ) : (
        <Table>
          <thead>
            <tr>
              <Th>{t('common.name')}</Th>
              <Th>{t('common.description')}</Th>
              <Th>{t('common.status')}</Th>
              <Th>{t('common.created')}</Th>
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
                <Td>{r.activated ? <Badge tone="green">{t('state.registry.active')}</Badge> : <Badge tone="amber">{t('state.registry.deactivated')}</Badge>}</Td>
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
      <ProjectBreadcrumbs extra={[{ label: t('registries.new.breadcrumb') }]} />
      <PageHeader title={t('registries.new.title')} icon={<Globe className="size-5" />}>
        {t('registries.new.intro')}
      </PageHeader>
      <form
        className="max-w-3xl space-y-6"
        onSubmit={(e) => {
          e.preventDefault()
          m.mutate()
        }}
      >
        <div className="max-w-lg">
          <Field label={t('registries.new.nameLabel')} hint={t('registries.new.nameHint')}>
            <Input value={name} onChange={(e) => setName(e.target.value)} autoFocus aria-invalid={!!name && !valid} />
          </Field>
        </div>
        <Field label={t('common.description')} optional hint={t('registries.new.descHint')}>
          <Textarea value={desc} onChange={(e) => setDesc(e.target.value)} />
        </Field>
        {m.error && <ErrorState error={m.error} />}
        <Button type="submit" disabled={!valid} loading={m.isPending}>
          {t('common.create')}
        </Button>
      </form>
    </Shell>
  )
}
