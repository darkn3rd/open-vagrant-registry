import { useQuery } from '@tanstack/react-query'
import { Filter, Search, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { DiscoverSidebar, Shell } from '@/components/Layout'
import { Badge, Button, EmptyState, ErrorState, Input, Spinner, Table, Td, Th, TimeAgo } from '@/components/ui'
import { hcp } from '@/lib/api'
import { cn, formatNumber } from '@/lib/utils'

export const PROVIDERS = ['virtualbox', 'libvirt', 'vmware_desktop', 'hyperv', 'parallels', 'qemu', 'utm', 'docker', 'lxc']
export const ARCHITECTURES = ['amd64', 'arm64', 'i386', 'unknown']
const SORTS: Record<string, string> = {
  'downloads desc': 'Most downloaded',
  'updated_at desc': 'Recently updated',
  'created_at desc': 'Newest',
  'name asc': 'Name',
}

/** A colored monogram standing in for an organization avatar. */
export function Avatar({ name, className }: { name: string; className?: string }) {
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) % 360
  return (
    <span
      className={cn('flex size-10 shrink-0 items-center justify-center rounded-md text-sm font-bold text-white uppercase', className)}
      style={{ background: `hsl(${h} 55% 42%)` }}
      aria-hidden
    >
      {name.slice(0, 2)}
    </span>
  )
}

function FilterMenu({ providers, archs, toggle }: { providers: string[]; archs: string[]; toggle: (kind: 'p' | 'a', v: string) => void }) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const h = (e: MouseEvent) => ref.current && !ref.current.contains(e.target as Node) && setOpen(false)
    document.addEventListener('mousedown', h)
    return () => document.removeEventListener('mousedown', h)
  }, [open])
  const n = providers.length + archs.length
  return (
    <div className="relative" ref={ref}>
      <Button variant="secondary" onClick={() => setOpen((o) => !o)}>
        <Filter className="size-4" /> Filters {n > 0 && <Badge tone="blue" className="px-1.5 py-0 text-xs">{n}</Badge>}
      </Button>
      {open && (
        <div className="absolute left-0 z-20 mt-1 grid w-[420px] grid-cols-2 gap-4 rounded-md border border-zinc-200 bg-white p-4 shadow-lg">
          {(
            [
              ['Providers', 'p', PROVIDERS, providers],
              ['Architectures', 'a', ARCHITECTURES, archs],
            ] as const
          ).map(([title, kind, all, sel]) => (
            <div key={kind}>
              <div className="mb-2 text-sm font-semibold">{title}</div>
              {all.map((v) => (
                <label key={v} className="flex items-center gap-2 py-1 text-sm">
                  <input type="checkbox" checked={sel.includes(v)} onChange={() => toggle(kind, v)} className="accent-brand-500" />
                  {v}
                </label>
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

export default function Discover() {
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const sort = params.get('sort') ?? 'downloads desc'
  const providers = params.getAll('provider')
  const archs = params.getAll('arch')
  const [tokens, setTokens] = useState<string[]>([])
  const page = tokens[tokens.length - 1]
  const [text, setText] = useState(q)

  // Debounce typing into the URL.
  useEffect(() => {
    const t = setTimeout(() => {
      if (text === q) return
      const next = new URLSearchParams(params)
      if (text) next.set('q', text)
      else next.delete('q')
      setParams(next, { replace: true })
    }, 300)
    return () => clearTimeout(t)
  }, [text, q, params, setParams])

  useEffect(() => setTokens([]), [q, sort, providers.join(), archs.join()])

  const res = useQuery({
    queryKey: ['search', q, sort, providers, archs, page],
    queryFn: () => hcp.search({ q, providers, architectures: archs, orderBy: sort, pageToken: page }),
    placeholderData: (prev) => prev,
  })

  const update = (fn: (p: URLSearchParams) => void) => {
    const next = new URLSearchParams(params)
    fn(next)
    setParams(next)
  }
  const toggle = (kind: 'p' | 'a', v: string) =>
    update((p) => {
      const key = kind === 'p' ? 'provider' : 'arch'
      const cur = p.getAll(key)
      p.delete(key)
      ;(cur.includes(v) ? cur.filter((x) => x !== v) : [...cur, v]).forEach((x) => p.append(key, x))
    })
  const hasFilters = !!q || providers.length > 0 || archs.length > 0 || sort !== 'downloads desc'

  return (
    <Shell sidebar={<DiscoverSidebar />}>
      <h1 className="mb-8 text-4xl font-bold tracking-tight">Discover Vagrant Boxes</h1>

      <div className="mb-6 rounded-lg border border-zinc-200 bg-zinc-50/60 p-3">
        <div className="flex flex-wrap items-center gap-2">
          <FilterMenu providers={providers} archs={archs} toggle={toggle} />
          <div className="relative w-full max-w-md">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-zinc-400" />
            <Input value={text} onChange={(e) => setText(e.target.value)} placeholder="Search..." className="pl-9" aria-label="Search boxes" />
          </div>
          <select
            value={sort}
            onChange={(e) => update((p) => p.set('sort', e.target.value))}
            className="h-9 rounded-md border border-zinc-300 bg-white px-2 text-sm shadow-sm"
            aria-label="Sort"
          >
            {Object.entries(SORTS).map(([k, v]) => (
              <option key={k} value={k}>
                Sort: {v}
              </option>
            ))}
          </select>
        </div>
        {hasFilters && (
          <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-zinc-200 pt-3">
            <Chip onRemove={() => update((p) => p.delete('sort'))}>Sort: {SORTS[sort] ?? sort}</Chip>
            {providers.map((p) => (
              <Chip key={p} onRemove={() => toggle('p', p)}>Provider: {p}</Chip>
            ))}
            {archs.map((a) => (
              <Chip key={a} onRemove={() => toggle('a', a)}>Architecture: {a}</Chip>
            ))}
            <button
              className="ml-2 flex items-center gap-1 text-sm text-brand-600 hover:underline"
              onClick={() => {
                setText('')
                setParams(new URLSearchParams())
              }}
            >
              <X className="size-3.5" /> Clear all filters
            </button>
          </div>
        )}
      </div>

      {res.isLoading ? (
        <Spinner />
      ) : res.error ? (
        <ErrorState error={res.error} />
      ) : res.data!.boxes.length === 0 ? (
        <EmptyState title="No boxes found">
          {hasFilters ? 'Try a different search or clear the filters.' : 'No public boxes have been released yet.'}
        </EmptyState>
      ) : (
        <>
          <Table className={cn(res.isFetching && 'opacity-70')}>
            <thead>
              <tr>
                <Th className="w-1/4">Box name</Th>
                <Th>Latest Version</Th>
                <Th>Downloads</Th>
                <Th>Latest Release</Th>
                <Th>Providers</Th>
                <Th>Architectures</Th>
              </tr>
            </thead>
            <tbody>
              {res.data!.boxes.map((b) => {
                const tag = `${b.registry_name}/${b.box_name}`
                return (
                  <tr key={tag} className="hover:bg-zinc-50/70">
                    <Td>
                      <div className="flex items-center gap-3">
                        <Avatar name={b.registry_name} />
                        <div className="min-w-0">
                          <Link to={`/vagrant/discover/${tag}`} className="font-medium text-zinc-900 underline underline-offset-2 hover:text-brand-600">
                            {tag}
                          </Link>
                          {b.short_description && <div className="truncate text-[13px] text-zinc-500">{b.short_description}</div>}
                        </div>
                      </div>
                    </Td>
                    <Td className="font-mono text-[13px]">{b.current_version_name}</Td>
                    <Td>{formatNumber(b.downloads)}</Td>
                    <Td>
                      <TimeAgo iso={b.version_updated_at} />
                    </Td>
                    <Td>
                      <div className="flex flex-wrap gap-1.5">
                        {b.provider_names.map((p) => (
                          <Badge key={p}>{p}</Badge>
                        ))}
                      </div>
                    </Td>
                    <Td>
                      <div className="flex flex-wrap gap-1.5">
                        {b.architecture_types.map((a) => (
                          <Badge key={a}>{a}</Badge>
                        ))}
                      </div>
                    </Td>
                  </tr>
                )
              })}
            </tbody>
          </Table>
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" size="sm" disabled={tokens.length === 0} onClick={() => setTokens((t) => t.slice(0, -1))}>
              Previous
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={!res.data!.pagination.next_page_token}
              onClick={() => setTokens((t) => [...t, res.data!.pagination.next_page_token!])}
            >
              Next
            </Button>
          </div>
        </>
      )}
    </Shell>
  )
}

function Chip({ children, onRemove }: { children: React.ReactNode; onRemove: () => void }) {
  return (
    <span className="inline-flex items-center gap-2 rounded-full border border-zinc-300 bg-white py-1 pr-3 pl-2 text-sm">
      <button onClick={onRemove} aria-label="Remove filter" className="text-zinc-500 hover:text-zinc-900">
        <X className="size-3.5" />
      </button>
      {children}
    </span>
  )
}
