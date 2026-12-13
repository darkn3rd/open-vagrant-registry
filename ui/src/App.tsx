import { Navigate, Route, Routes, useParams } from 'react-router-dom'
import { Shell } from '@/components/Layout'
import { EmptyState, Spinner } from '@/components/ui'
import { t } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { BoxOverview, BoxVersions, VersionDetail } from '@/pages/Box'
import Discover from '@/pages/Discover'
import { ManageBox, ManageVersion, RegistryDetail } from '@/pages/Manage'
import { CreateRegistry, Registries, RequireAuth } from '@/pages/Registries'
import { Members, NewOrganization, Projects, ServicePrincipals } from '@/pages/Settings'

function Home() {
  const s = useSession()
  if (s.loading) return <Shell><Spinner /></Shell>
  return <Navigate to={s.me?.user ? '/registries' : '/vagrant/discover'} replace />
}

/** vagrantcloud.com-style /{registry}/{box} links open the box page. */
function ShortBoxLink() {
  const { registry, box } = useParams()
  return <Navigate to={`/vagrant/discover/${registry}/${box}`} replace />
}

const authed = (el: React.ReactNode) => <RequireAuth>{el}</RequireAuth>

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<Home />} />
      <Route path="/vagrant/discover" element={<Discover />} />
      <Route path="/vagrant/discover/:registry/:box" element={<BoxOverview />} />
      <Route path="/vagrant/discover/:registry/:box/versions" element={<BoxVersions />} />
      <Route path="/vagrant/discover/:registry/:box/versions/:version" element={<VersionDetail />} />

      <Route path="/registries" element={authed(<Registries />)} />
      <Route path="/registries/new" element={authed(<CreateRegistry />)} />
      <Route path="/registries/:registry" element={authed(<RegistryDetail />)} />
      <Route path="/registries/:registry/boxes/:box" element={authed(<ManageBox />)} />
      <Route path="/registries/:registry/boxes/:box/versions/:version" element={authed(<ManageVersion />)} />

      <Route path="/settings/members" element={authed(<Members />)} />
      <Route path="/settings/projects" element={authed(<Projects />)} />
      <Route path="/settings/service-principals" element={authed(<ServicePrincipals />)} />
      <Route path="/organizations/new" element={<NewOrganization />} />

      <Route path="/:registry/:box" element={<ShortBoxLink />} />
      <Route
        path="*"
        element={
          <Shell>
            <EmptyState title={t('app.pageNotFound')} />
          </Shell>
        }
      />
    </Routes>
  )
}
