import { Navigate, Route, Routes, useLocation } from 'react-router'
import { useMe, useSetupStatus } from './api/auth'
import { AppShell } from './components/AppShell'
import { safeNext } from './lib/redirect'
import { CreditsPage } from './pages/CreditsPage'
import { VideosPage } from './pages/VideosPage'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { MoviePage } from './pages/MoviePage'
import { FranchisePage } from './pages/FranchisePage'
import { PersonPage } from './pages/PersonPage'
import { RegisterPage } from './pages/RegisterPage'
import { ResetPasswordPage } from './pages/ResetPasswordPage'
import { CatalogPage } from './pages/CatalogPage'
import { ServerSettingsPage } from './pages/ServerSettingsPage'
import { SeasonPage } from './pages/SeasonPage'
import { SeriesListPage } from './pages/SeriesListPage'
import { SeriesPage } from './pages/SeriesPage'
import { ApiSettings, MediaSettings, PreferencesSection, ProfileSection, SecuritySettings, SettingsPage } from './pages/SettingsPage'
import { SetupPage } from './pages/SetupPage'
import { UsersPage } from './pages/UsersPage'
import { AdminMediaPage } from './pages/AdminMediaPage'
import { UnmatchedMediaPage } from './pages/UnmatchedMediaPage'
import { SyncPage } from './pages/SyncPage'
import { Splash } from './pages/Splash'

/**
 * Decides what the visitor sees:
 * - server without accounts → first-run setup (whatever the URL);
 * - signed out → /login (remembering where they wanted to go); /register is open to visitors;
 * - /reset-password (a link from the administrator) is open to everyone;
 * - signed in → the app (/settings and its sections for everyone, /server, /catalog, /users and /media-servers only for administrators).
 */
export function App() {
  const setup = useSetupStatus()
  const me = useMe()
  const location = useLocation()

  const retry = () => {
    void setup.refetch()
    void me.refetch()
  }
  // Setup first: on a fresh server the setup form shows even if /me fails,
  // and a failing /me never replaces a form that is being filled in.
  // Once known, the status stays on screen even if asking again fails (it is
  // asked again when another account signs in, for the footer's version).
  if (!setup.data) return setup.isError ? <Splash error onRetry={retry} /> : <Splash />
  if (setup.data.needsSetup) return <SetupPage />
  if (me.isError) return <Splash error onRetry={retry} />
  if (me.isPending) return <Splash />

  const user = me.data
  const next = new URLSearchParams(location.search).get('next')
  const loginTarget = `/login?next=${encodeURIComponent(location.pathname + location.search)}`

  return (
    <Routes>
      <Route path="/login" element={user ? <Navigate to={safeNext(next)} replace /> : <LoginPage />} />
      <Route path="/register" element={user ? <Navigate to="/" replace /> : <RegisterPage />} />
      <Route path="/reset-password" element={<ResetPasswordPage />} />
      <Route element={user ? <AppShell user={user} /> : <Navigate to={loginTarget} replace />}>
        <Route index element={<HomePage />} />
        <Route path="movies/:id" element={<MoviePage />} />
        <Route path="movies/:id/credits" element={<CreditsPage />} />
        <Route path="movies/:id/videos" element={<VideosPage />} />
        <Route path="people/:id" element={<PersonPage />} />
        <Route path="franchises/:id" element={<FranchisePage />} />
        <Route path="series" element={<SeriesListPage />} />
        <Route path="series/:id" element={<SeriesPage />} />
        <Route path="series/:id/seasons/:number" element={<SeasonPage />} />
        {user && (
          <Route path="settings" element={<SettingsPage />}>
            {/* The layout itself decides: Profile on a wide screen, the list of sections on a phone. */}
            <Route index element={null} />
            <Route path="profile" element={<ProfileSection user={user} />} />
            <Route path="preferences" element={<PreferencesSection user={user} />} />
            <Route path="security" element={<SecuritySettings user={user} />} />
            <Route path="media" element={<MediaSettings />} />
            <Route path="media/unmatched" element={<UnmatchedMediaPage />} />
            <Route path="api" element={<ApiSettings />} />
            <Route path="*" element={<Navigate to="/settings" replace />} />
          </Route>
        )}
        {user && <Route path="media/sync" element={<SyncPage />} />}
        {user?.role === 'admin' && <Route path="server" element={<ServerSettingsPage />} />}
        {user?.role === 'admin' && <Route path="catalog" element={<CatalogPage tab="movies" />} />}
        {user?.role === 'admin' && <Route path="catalog/people" element={<CatalogPage tab="people" />} />}
        {user?.role === 'admin' && <Route path="catalog/series" element={<CatalogPage tab="series" />} />}
        {user?.role === 'admin' && <Route path="users" element={<UsersPage me={user} />} />}
        {user?.role === 'admin' && <Route path="media-servers" element={<AdminMediaPage />} />}
        {user?.role === 'admin' && <Route path="media-servers/unmatched" element={<UnmatchedMediaPage admin />} />}
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
