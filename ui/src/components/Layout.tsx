import { useQueryClient } from '@tanstack/react-query'
import { BookOpen, ChevronDown, ChevronLeft, ChevronsLeft, ChevronsRight, FolderKanban, HelpCircle, LogIn, LogOut, Settings, User } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { request } from '@/lib/api'
import { languages, locale, setLanguage, t } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { cn } from '@/lib/utils'
import { NavItem } from './ui'

export const REPO_URL = 'https://github.com/darkn3rd/open-vagrant-registry'

export function Logo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={className} aria-hidden>
      <rect width="32" height="32" rx="7" fill="#1563ff" />
      <path d="M16 6l9 5v10l-9 5-9-5V11z M7 11l9 5 9-5M16 16v10" fill="none" stroke="#fff" strokeWidth="2.2" strokeLinejoin="round" />
    </svg>
  )
}

function useOutsideClose(open: boolean, close: () => void) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const h = (e: MouseEvent) => ref.current && !ref.current.contains(e.target as Node) && close()
    document.addEventListener('mousedown', h)
    return () => document.removeEventListener('mousedown', h)
  }, [open, close])
  return ref
}

function Menu({ button, children, align = 'right' }: { button: ReactNode; children: (close: () => void) => ReactNode; align?: 'left' | 'right' }) {
  const [open, setOpen] = useState(false)
  const close = () => setOpen(false)
  const ref = useOutsideClose(open, close)
  return (
    <div className="relative" ref={ref}>
      <button
        onClick={() => setOpen((o) => !o)}
        className="flex h-9 items-center gap-1.5 rounded-md border border-zinc-700 px-2.5 text-sm text-zinc-100 hover:bg-zinc-800"
        aria-expanded={open}
      >
        {button}
        <ChevronDown className="size-3.5 text-zinc-400" />
      </button>
      {open && (
        <div className={cn('absolute z-40 mt-1 min-w-56 rounded-md border border-zinc-200 bg-white py-1 text-sm text-zinc-800 shadow-lg', align === 'right' ? 'right-0' : 'left-0')}>
          {children(close)}
        </div>
      )}
    </div>
  )
}

function MenuItem({ to, href, onClick, children }: { to?: string; href?: string; onClick?: () => void; children: ReactNode }) {
  const cls = 'flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-zinc-100'
  if (to) return <Link to={to} className={cls} onClick={onClick}>{children}</Link>
  if (href) return <a href={href} className={cls} target="_blank" rel="noreferrer" onClick={onClick}>{children}</a>
  return <button className={cls} onClick={onClick}>{children}</button>
}

function ContextPicker() {
  const s = useSession()
  const nav = useNavigate()
  if (!s.org) return null
  return (
    <Menu
      align="left"
      button={
        <span className="flex items-center gap-2">
          <FolderKanban className="size-4 text-zinc-400" />
          <span className="text-zinc-400">{s.org.name} /</span> {s.project?.name ?? '—'}
        </span>
      }
    >
      {(close) => (
        <>
          {s.orgs.map((o) => (
            <div key={o.id}>
              <div className="px-3 pt-2 pb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">{o.name}</div>
              {o.id === s.org?.id ? (
                s.projects.map((p) => (
                  <MenuItem
                    key={p.id}
                    onClick={() => {
                      s.setProjectId(p.id)
                      close()
                      nav('/registries')
                    }}
                  >
                    <span className={cn('pl-2', p.id === s.project?.id && 'font-semibold text-brand-600')}>{p.name}</span>
                  </MenuItem>
                ))
              ) : (
                <MenuItem
                  onClick={() => {
                    s.setOrgId(o.id)
                    close()
                    nav('/registries')
                  }}
                >
                  <span className="pl-2 text-zinc-600">{t('nav.switchOrg')}</span>
                </MenuItem>
              )}
            </div>
          ))}
          <div className="my-1 border-t border-zinc-200" />
          <MenuItem to="/settings/projects" onClick={close}>{t('nav.manageProjects')}</MenuItem>
          <MenuItem to="/organizations/new" onClick={close}>{t('nav.newOrg')}</MenuItem>
        </>
      )}
    </Menu>
  )
}

function UserMenu() {
  const s = useSession()
  const qc = useQueryClient()
  if (!s.me?.user) {
    if (!s.me?.login_enabled) return null
    return (
      <a href={s.loginURL()} className="flex h-9 items-center gap-1.5 rounded-md bg-brand-500 px-3 text-sm font-medium text-white hover:bg-brand-600">
        <LogIn className="size-4" /> {t('nav.signIn')}
      </a>
    )
  }
  return (
    <Menu button={<User className="size-4" />}>
      {(close) => (
        <>
          <div className="border-b border-zinc-200 px-3 py-2">
            <div className="font-semibold">{s.me?.user?.name || s.me?.user?.email}</div>
            <div className="text-xs text-zinc-500">{s.me?.user?.email}</div>
          </div>
          <MenuItem to="/settings/members" onClick={close}>
            <Settings className="size-4" /> {t('nav.orgSettings')}
          </MenuItem>
          <MenuItem
            onClick={async () => {
              close()
              await request('POST', '/auth/logout').catch(() => undefined)
              localStorage.removeItem('ovr.org')
              localStorage.removeItem('ovr.project')
              await qc.invalidateQueries()
              window.location.assign('/vagrant/discover')
            }}
          >
            <LogOut className="size-4" /> {t('nav.signOut')}
          </MenuItem>
        </>
      )}
    </Menu>
  )
}

function TopBar() {
  return (
    <header className="sticky top-0 z-30 flex h-16 items-center gap-4 bg-ink px-5 text-white">
      <Link to="/" className="flex items-center gap-2.5" aria-label={t('nav.home')}>
        <Logo className="size-8" />
        <span className="hidden text-[15px] font-semibold sm:inline">{t('app.name')}</span>
      </Link>
      <ContextPicker />
      <div className="ml-auto flex items-center gap-2">
        <Menu button={<HelpCircle className="size-4" />}>
          {(close) => (
            <>
              <MenuItem href={`${REPO_URL}#readme`} onClick={close}>
                <BookOpen className="size-4" /> {t('nav.docs')}
              </MenuItem>
              <MenuItem href={`${REPO_URL}/blob/main/docs/api.md`} onClick={close}>{t('nav.apiReference')}</MenuItem>
              <MenuItem href={`${REPO_URL}/issues`} onClick={close}>{t('nav.reportIssue')}</MenuItem>
            </>
          )}
        </Menu>
        <UserMenu />
      </div>
    </header>
  )
}

function Footer() {
  return (
    <footer className="border-t border-zinc-200 py-6 text-center text-sm text-zinc-500">
      <a className="underline-offset-4 hover:underline" href={REPO_URL} target="_blank" rel="noreferrer">
        {t('app.name')}
      </a>{' '}
      · {t('app.footer')}
      {languages.length > 1 && (
        <select
          value={locale}
          onChange={(e) => setLanguage(e.target.value)}
          aria-label={t('app.language')}
          className="ml-4 rounded border border-zinc-300 bg-white px-1.5 py-0.5 text-sm text-zinc-600"
        >
          {languages.map(([code, name]) => (
            <option key={code} value={code}>
              {name}
            </option>
          ))}
        </select>
      )}
    </footer>
  )
}

/** Page frame: top bar, collapsible left sidebar, content, footer. */
export function Shell({ sidebar, children }: { sidebar?: ReactNode; children: ReactNode }) {
  const [collapsed, setCollapsed] = useState(false)
  return (
    <div className="flex min-h-screen flex-col">
      <TopBar />
      <div className="flex flex-1">
        {sidebar && (
          <aside className={cn('relative shrink-0 border-r border-zinc-200 bg-surface transition-[width]', collapsed ? 'w-0' : 'w-72')}>
            <div className={cn('sticky top-16 space-y-1 overflow-hidden p-5', collapsed && 'invisible')}>{sidebar}</div>
            <button
              onClick={() => setCollapsed((c) => !c)}
              className="absolute top-5 -right-4 z-10 rounded-md border border-zinc-200 bg-white p-1 text-zinc-500 shadow-sm hover:text-zinc-900"
              aria-label={collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')}
            >
              {collapsed ? <ChevronsRight className="size-4" /> : <ChevronsLeft className="size-4" />}
            </button>
          </aside>
        )}
        <div className="flex min-w-0 flex-1 flex-col">
          <main className="mx-auto w-full max-w-7xl flex-1 px-8 py-8">{children}</main>
          <Footer />
        </div>
      </div>
    </div>
  )
}

export function SidebarHeading({ children }: { children: ReactNode }) {
  return <div className="px-3 pt-4 pb-1 text-sm text-zinc-500 first:pt-0">{children}</div>
}

export function BackLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="mb-4 flex items-center gap-1.5 px-3 py-1 text-[15px] text-zinc-800 hover:underline">
      <ChevronLeft className="size-4" /> {children}
    </Link>
  )
}

function SignUpCard() {
  const s = useSession()
  if (s.me?.user || !s.me?.login_enabled) return null
  return (
    <a
      href={s.loginURL('/registries')}
      className="mt-6 block rounded-lg bg-gradient-to-br from-zinc-900 via-zinc-800 to-brand-700 p-5 text-white shadow"
    >
      <div className="text-lg leading-snug font-semibold">{t('nav.signUpTitle')}</div>
      <div className="mt-3 font-medium">{t('nav.signUpAction')}</div>
    </a>
  )
}

export function DiscoverSidebar() {
  const loc = useLocation()
  const s = useSession()
  return (
    <>
      {s.me?.user && <BackLink to="/registries">{t('nav.backToRegistries')}</BackLink>}
      <SidebarHeading>{t('nav.publicRegistry')}</SidebarHeading>
      <NavItem to="/vagrant/discover" active={loc.pathname === '/vagrant/discover'}>
        {t('nav.discoverPublic')}
      </NavItem>
      <SignUpCard />
    </>
  )
}

export function BoxSidebar({ registry, box }: { registry: string; box: string }) {
  const loc = useLocation()
  const base = `/vagrant/discover/${registry}/${box}`
  return (
    <>
      <BackLink to="/vagrant/discover">{t('nav.backToDiscover')}</BackLink>
      <SidebarHeading>
        {registry}/{box}
      </SidebarHeading>
      <NavItem to={base} active={loc.pathname === base}>
        {t('nav.overview')}
      </NavItem>
      <NavItem to={`${base}/versions`} active={loc.pathname.startsWith(`${base}/versions`)}>
        {t('common.versions')}
      </NavItem>
      <SignUpCard />
    </>
  )
}

export function ProjectSidebar() {
  const loc = useLocation()
  const s = useSession()
  const p = loc.pathname
  return (
    <>
      <SidebarHeading>{s.project?.name ?? t('nav.project')}</SidebarHeading>
      <NavItem to="/registries" active={p === '/registries' || (p.startsWith('/registries/') && !p.startsWith('/registries/new'))}>
        {t('nav.registries')}
      </NavItem>
      <SidebarHeading>{t('nav.organization')}</SidebarHeading>
      <NavItem to="/settings/members" active={p === '/settings/members'}>
        {t('nav.members')}
      </NavItem>
      <NavItem to="/settings/projects" active={p === '/settings/projects'}>
        {t('nav.projects')}
      </NavItem>
      <NavItem to="/settings/service-principals" active={p === '/settings/service-principals'}>
        {t('nav.servicePrincipals')}
      </NavItem>
      <SidebarHeading>{t('nav.public')}</SidebarHeading>
      <NavItem to="/vagrant/discover" active={p.startsWith('/vagrant/discover')}>
        {t('nav.discoverPublic')}
      </NavItem>
    </>
  )
}
