import { useQuery } from '@tanstack/react-query'
import { Download } from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { BoxSidebar, Shell } from '@/components/Layout'
import { Badge, Breadcrumbs, Card, CodeBlock, EmptyState, ErrorState, SectionTitle, Spinner, Table, Td, Th, TimeAgo, VersionStateBadge } from '@/components/ui'
import { ApiError, hcp, type Box, type Provider, type Version } from '@/lib/api'
import { t, Text } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { formatBytes, formatNumber, fullDate } from '@/lib/utils'

/** The redirecting .box URL that the server serves (and Vagrant uses). */
export function boxFileURL(reg: string, box: string, version: string, provider: string, arch: string) {
  const e = encodeURIComponent
  return `/${e(reg)}/boxes/${e(box)}/versions/${e(version)}/providers/${e(provider)}/${e(arch)}/vagrant.box`
}

export function ProviderList({ reg, box, version }: { reg: string; box: string; version: Version }) {
  const providers: Provider[] = version.providers ?? []
  if (providers.length === 0) return <p className="text-sm text-zinc-500">{t('box.noProviders')}</p>
  return (
    <div className="divide-y divide-zinc-200 border-b border-zinc-200">
      {providers.map((p) => (
        <div key={p.name} className="py-3">
          <div className="mb-1 font-semibold">{p.name}</div>
          {(p.architectures ?? []).map((a) => {
            const external = a.box_data?.download_url
            return (
              <div key={a.architecture_type} className="flex items-center gap-4 border-t border-zinc-100 py-2.5 pl-4 first:border-t-0">
                <div className="flex w-36 shrink-0 items-center gap-2">
                  <span>{a.architecture_type}</span>
                  {a.default && <Badge className="py-0 text-xs">{t('common.default')}</Badge>}
                </div>
                <div className="min-w-0 flex-1 text-sm break-all text-zinc-700">
                  {external ? t('box.external', { url: external }) : Number(a.box_data?.size) > 0 ? t('box.hosted', { size: formatBytes(a.box_data?.size) }) : <span className="text-zinc-400">{t('box.noFile')}</span>}
                </div>
                {(external || Number(a.box_data?.size) > 0) && (
                  <a
                    href={boxFileURL(reg, box, version.name, p.name, a.architecture_type)}
                    className="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-md border border-zinc-300 px-3 text-sm shadow-sm hover:bg-zinc-50"
                  >
                    {t('box.download')} <Download className="size-4" />
                  </a>
                )}
              </div>
            )
          })}
        </div>
      ))}
    </div>
  )
}

export function HowToUse({ tag, version }: { tag: string; version?: string }) {
  const server = window.location.origin
  const pin = version ? ` --box-version ${version}` : ''
  return (
    <Card className="p-6">
      <h2 className="mb-4 text-xl font-semibold">{t('box.howTo.title')}</h2>
      <h3 className="mb-2 font-semibold">{t('box.howTo.step', { n: 1 })}</h3>
      <p className="mb-2 text-[15px] text-zinc-700">{t('box.howTo.point')}</p>
      <CodeBlock code={`export VAGRANT_SERVER_URL=${server}`} />
      <h3 className="mt-5 mb-2 font-semibold">{t('box.howTo.step', { n: 2 })}</h3>
      <p className="mb-2 text-[15px] text-zinc-700">{t('box.howTo.init')}</p>
      <CodeBlock code={`vagrant init ${tag}${pin}`} />
      <p className="mt-4 mb-2 text-[15px] text-zinc-700">{t('box.howTo.vagrantfile')}</p>
      <CodeBlock code={`Vagrant.configure("2") do |config|\n  config.vm.box = "${tag}"${version ? `\n  config.vm.box_version = "${version}"` : ''}\nend`} />
      <h3 className="mt-5 mb-2 font-semibold">{t('box.howTo.step', { n: 3 })}</h3>
      <p className="mb-2 text-[15px] text-zinc-700">{t('box.howTo.up')}</p>
      <CodeBlock code="vagrant up" />
    </Card>
  )
}

function useBox() {
  const { registry = '', box = '' } = useParams()
  const q = useQuery({ queryKey: ['box', registry, box], queryFn: () => hcp.readBox(registry, box), retry: false })
  return { registry, box, tag: `${registry}/${box}`, q }
}

function BoxFrame({ registry, box, error, children }: { registry: string; box: string; error?: unknown; children: React.ReactNode }) {
  const s = useSession()
  let body = children
  if (error instanceof ApiError && (error.status === 404 || error.status === 401)) {
    body = (
      <EmptyState title={t('box.notFound')}>
        {error.status === 401 && s.me?.login_enabled ? (
          <Text k="box.maybePrivate" components={{ link: <a className="text-brand-600 underline" href={s.loginURL()} /> }} />
        ) : (
          t('common.noAccess')
        )}
      </EmptyState>
    )
  } else if (error) {
    body = <ErrorState error={error} />
  }
  return <Shell sidebar={<BoxSidebar registry={registry} box={box} />}>{body}</Shell>
}

function latestReleased(b: Box): Version | undefined {
  return b.versions?.find((v) => v.state === 'ACTIVE')
}

export function BoxOverview() {
  const { registry, box, tag, q } = useBox()
  if (q.isLoading) return <BoxFrame registry={registry} box={box}><Spinner /></BoxFrame>
  const b = q.data?.box
  const latest = b && latestReleased(b)
  return (
    <BoxFrame registry={registry} box={box} error={q.error}>
      {b && (
        <>
          <Breadcrumbs items={[{ label: t('box.discoverBoxes'), to: '/vagrant/discover' }, { label: registry }, { label: box }]} />
          <h1 className="mb-8 flex items-center gap-3 text-4xl font-bold tracking-tight break-all">
            {tag} {b.is_private && <Badge>{t('common.private')}</Badge>}
          </h1>
          <div className="grid gap-8 xl:grid-cols-[1fr_440px]">
            <div className="min-w-0">
              <SectionTitle>{t('nav.overview')}</SectionTitle>
              <div className="mb-5 grid grid-cols-3 gap-4">
                <Stat label={t('common.downloads')}>{formatNumber(b.downloads)}</Stat>
                <Stat label={t('common.versions')}>{formatNumber(b.versions?.length ?? 0)}</Stat>
                <Stat label={t('box.lastReleased')}>{b.summary?.latest_released_at ? <TimeAgo iso={b.summary.latest_released_at} /> : '—'}</Stat>
              </div>
              {b.short_description && <p className="text-zinc-800">{b.short_description}</p>}
              {b.description_html && <div className="prose-ovr text-zinc-800" dangerouslySetInnerHTML={{ __html: b.description_html }} />}

              <div className="mt-10">
                <SectionTitle>{t('box.latestVersion')}</SectionTitle>
                {latest ? (
                  <>
                    <div className="mb-3 flex items-center gap-2">
                      <Link to={`/vagrant/discover/${tag}/versions/${latest.name}`} className="text-xl font-semibold underline underline-offset-4">
                        {latest.name}
                      </Link>
                      <VersionStateBadge state={latest.state} />
                    </div>
                    <p className="mb-3 text-zinc-700">
                      <Text k="box.createdOn" components={{ time: <span title={fullDate(latest.created_at)} className="underline decoration-dotted underline-offset-4">{fullDate(latest.created_at)}</span> }} />
                    </p>
                    {latest.description_html && <div className="prose-ovr mb-3" dangerouslySetInnerHTML={{ __html: latest.description_html }} />}
                    <ProviderList reg={registry} box={box} version={latest} />
                  </>
                ) : (
                  <p className="text-zinc-500">{t('box.noRelease')}</p>
                )}
              </div>
            </div>
            <div>
              <HowToUse tag={tag} version={latest?.name} />
            </div>
          </div>
        </>
      )}
    </BoxFrame>
  )
}

function Stat({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <div className="font-semibold">{label}</div>
      <div className="text-zinc-700">{children}</div>
    </div>
  )
}

export function BoxVersions() {
  const { registry, box, tag, q } = useBox()
  if (q.isLoading) return <BoxFrame registry={registry} box={box}><Spinner /></BoxFrame>
  const versions = q.data?.box.versions ?? []
  return (
    <BoxFrame registry={registry} box={box} error={q.error}>
      <Breadcrumbs items={[{ label: t('box.discoverBoxes'), to: '/vagrant/discover' }, { label: registry }, { label: box, to: `/vagrant/discover/${tag}` }, { label: t('common.versions') }]} />
      <h1 className="mb-8 text-4xl font-bold tracking-tight break-all">{tag}</h1>
      {versions.length === 0 ? (
        <EmptyState title={t('box.noVersions')} />
      ) : (
        <Table>
          <thead>
            <tr>
              <Th>{t('common.version')}</Th>
              <Th>{t('common.status')}</Th>
              <Th>{t('common.created')}</Th>
              <Th>{t('common.providers')}</Th>
            </tr>
          </thead>
          <tbody>
            {versions.map((v) => (
              <tr key={v.name}>
                <Td>
                  <Link to={`/vagrant/discover/${tag}/versions/${v.name}`} className="font-medium underline underline-offset-2">
                    {v.name}
                  </Link>
                </Td>
                <Td>
                  <VersionStateBadge state={v.state} />
                </Td>
                <Td>
                  <TimeAgo iso={v.created_at} />
                </Td>
                <Td>
                  <div className="flex flex-wrap gap-1.5">
                    {(v.summary?.provider_names ?? []).map((p) => (
                      <Badge key={p}>{p}</Badge>
                    ))}
                  </div>
                </Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </BoxFrame>
  )
}

export function VersionDetail() {
  const { registry, box, tag, q } = useBox()
  const { version = '' } = useParams()
  if (q.isLoading) return <BoxFrame registry={registry} box={box}><Spinner /></BoxFrame>
  const v = q.data?.box.versions?.find((x) => x.name === version)
  return (
    <BoxFrame registry={registry} box={box} error={q.error ?? (q.data && !v ? new ApiError(404, 'not found') : undefined)}>
      {v && (
        <>
          <Breadcrumbs
            items={[
              { label: t('box.discoverBoxes'), to: '/vagrant/discover' },
              { label: registry },
              { label: box, to: `/vagrant/discover/${tag}` },
              { label: t('common.versions'), to: `/vagrant/discover/${tag}/versions` },
              { label: v.name },
            ]}
          />
          <div className="mb-1 flex items-center gap-3">
            <h1 className="text-4xl font-bold tracking-tight">{v.name}</h1>
            <VersionStateBadge state={v.state} />
          </div>
          <p className="mb-4 text-sm text-zinc-600">
            <Text k="box.versionCreated" components={{ time: <TimeAgo iso={v.created_at} /> }} />
          </p>
          {v.description_html && <div className="prose-ovr mb-6" dangerouslySetInnerHTML={{ __html: v.description_html }} />}
          <div className="grid gap-8 xl:grid-cols-[1fr_440px]">
            <div className="min-w-0">
              <SectionTitle>{t('common.providers')}</SectionTitle>
              <ProviderList reg={registry} box={box} version={v} />
            </div>
            <div>
              <HowToUse tag={tag} version={v.name} />
            </div>
          </div>
        </>
      )}
    </BoxFrame>
  )
}
