import { useQuery } from '@tanstack/react-query'
import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { mgmt, type Me, type Organization, type Project } from './api'
import { setRumUser } from './rum'

interface Session {
  me?: Me
  loading: boolean
  orgs: Organization[]
  org?: Organization
  projects: Project[]
  project?: Project
  setOrgId: (id: string) => void
  setProjectId: (id: string) => void
  loginURL: (redirect?: string) => string
}

const Ctx = createContext<Session | null>(null)

const store = {
  get: (k: string) => localStorage.getItem(`ovr.${k}`) ?? '',
  set: (k: string, v: string) => localStorage.setItem(`ovr.${k}`, v),
}

/** Holds the signed-in user and the selected organization and project. */
export function SessionProvider({ children }: { children: ReactNode }) {
  const me = useQuery({ queryKey: ['me'], queryFn: mgmt.me, staleTime: 60_000 })
  const authed = !!me.data?.user
  const orgs = useQuery({ queryKey: ['orgs'], queryFn: mgmt.listOrgs, enabled: authed })
  const [orgId, setOrgIdState] = useState(store.get('org'))
  const [projectId, setProjectIdState] = useState(store.get('project'))

  const orgList = orgs.data?.organizations ?? []
  const org = orgList.find((o) => o.id === orgId) ?? orgList[0]
  const projects = useQuery({ queryKey: ['projects', org?.id], queryFn: () => mgmt.listProjects(org!.id), enabled: !!org })
  const projectList = projects.data?.projects ?? []
  const project = projectList.find((p) => p.id === projectId) ?? projectList[0]

  useEffect(() => {
    if (org && org.id !== orgId) setOrgIdState(org.id)
  }, [org, orgId])

  const userId = me.data?.user?.id
  const userName = me.data?.user?.name
  useEffect(() => {
    if (!me.isLoading) setRumUser(userId ? { id: userId, name: userName } : undefined)
  }, [me.isLoading, userId, userName])

  const value = useMemo<Session>(
    () => ({
      me: me.data,
      loading: me.isLoading || (authed && (orgs.isLoading || projects.isLoading)),
      orgs: orgList,
      org,
      projects: projectList,
      project,
      setOrgId: (id) => {
        store.set('org', id)
        store.set('project', '')
        setOrgIdState(id)
        setProjectIdState('')
      },
      setProjectId: (id) => {
        store.set('project', id)
        setProjectIdState(id)
      },
      loginURL: (redirect) => `/auth/login?redirect=${encodeURIComponent(redirect ?? window.location.pathname + window.location.search)}`,
    }),
    [me.data, me.isLoading, authed, orgs.isLoading, projects.isLoading, orgList, org, projectList, project],
  )
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export function useSession() {
  const s = useContext(Ctx)
  if (!s) throw new Error('useSession outside SessionProvider')
  return s
}

/** True when the role is at least `want`. */
export function roleAtLeast(have: string | undefined, want: 'viewer' | 'contributor' | 'admin' | 'owner') {
  const rank: Record<string, number> = { viewer: 1, contributor: 2, admin: 3, owner: 4 }
  return (rank[have ?? ''] ?? 0) >= rank[want]
}
