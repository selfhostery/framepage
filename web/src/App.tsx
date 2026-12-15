import { Navigate, Route, Routes, useLocation } from 'react-router'
import { hasLibraryType, useAdminView, useMe, useSetupStatus } from './api/auth'
import { AppShell } from './components/AppShell'
import { safeNext } from './lib/redirect'
import { BookPage } from './pages/BookPage'
import { MyReadingPage } from './pages/MyReadingPage'
import { MangaPage } from './pages/MangaPage'
import { CreditsPage } from './pages/CreditsPage'
import { EpisodePage } from './pages/EpisodePage'
import { VideosPage } from './pages/VideosPage'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { MoviePage } from './pages/MoviePage'
import { MyMoviesPage } from './pages/MyMoviesPage'
import { FranchisePage } from './pages/FranchisePage'
import { PersonPage } from './pages/PersonPage'
import { RegisterPage } from './pages/RegisterPage'
import { ResetPasswordPage } from './pages/ResetPasswordPage'
import { CatalogPage } from './pages/CatalogPage'
import { ServerSettingsPage } from './pages/ServerSettingsPage'
import { SeasonPage } from './pages/SeasonPage'
import { SeriesListPage } from './pages/SeriesListPage'
import { SeriesPage } from './pages/SeriesPage'
import { ApiSettings, MediaSettings, PreferencesSection, ProfileSection, SecuritySettings, SettingsPage, LibrarySection } from './pages/SettingsPage'
import { LibraryStepPage } from './pages/LibraryStepPage'
import { TypeOffPage } from './pages/TypeOffPage'
import { SetupPage } from './pages/SetupPage'
import { UsersPage } from './pages/UsersPage'
import { UnmatchedMediaPage } from './pages/UnmatchedMediaPage'
import { SyncPage } from './pages/SyncPage'
import { Splash } from './pages/Splash'

/**
 * Decides what the visitor sees:
 * - server without accounts → first-run setup (whatever the URL);
 * - signed out → /login (remembering where they wanted to go); /register is open to visitors;
 * - /reset-password (a link from the administrator) is open to everyone;
 * - signed in, but "What will your library hold?" not answered yet → that question first (whatever the URL);
 * - signed in → the app: Home at /, My movies at /movies, My books at /books, My manga at /manga, /settings and its sections for everyone, /server, /catalog and /users only for administrators (with the administrator's view on).
 */
export function App() {
  const setup = useSetupStatus()
  const me = useMe()
  const location = useLocation()
  // The administration's addresses exist only while the administrator's view is on: otherwise they act as for a user.
  const admin = useAdminView(me.data)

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
  // Only when there is no account to show: a failed refetch (after a refused save) keeps the app on screen.
  if (me.isError && !me.data) return <Splash error onRetry={retry} />
  if (me.isPending) return <Splash />

  const account = me.data
  const next = new URLSearchParams(location.search).get('next')
  const loginTarget = `/login?next=${encodeURIComponent(location.pathname + location.search)}`
  // Asked once, before anything else; then the app opens at the same address.
  if (account && !account.libraryTypesChosen && location.pathname !== '/reset-password') return <LibraryStepPage account={account} />

  return (
    <Routes>
      <Route path="/login" element={account ? <Navigate to={safeNext(next)} replace /> : <LoginPage />} />
      <Route path="/register" element={account ? <Navigate to="/" replace /> : <RegisterPage />} />
      <Route path="/reset-password" element={<ResetPasswordPage />} />
      <Route element={account ? <AppShell account={account} /> : <Navigate to={loginTarget} replace />}>
        <Route index element={<HomePage />} />
        <Route path="movies" element={account && !hasLibraryType(account, 'movie') ? <TypeOffPage type="movie" /> : <MyMoviesPage />} />
        <Route path="movies/:id" element={<MoviePage />} />
        <Route path="movies/:id/credits" element={<CreditsPage kind="movie" />} />
        <Route path="movies/:id/videos" element={<VideosPage />} />
        <Route path="people/:id" element={<PersonPage />} />
        <Route path="franchises/:id" element={<FranchisePage />} />
        <Route path="series" element={account && !hasLibraryType(account, 'series') ? <TypeOffPage type="series" /> : <SeriesListPage />} />
        <Route path="series/:id" element={<SeriesPage />} />
        <Route path="series/:id/seasons/:number" element={<SeasonPage />} />
        <Route path="series/:id/seasons/:number/credits" element={<CreditsPage kind="series" />} />
        <Route path="series/:id/seasons/:number/episodes/:episode" element={<EpisodePage />} />
        <Route path="series/:id/seasons/:number/episodes/:episode/credits" element={<CreditsPage kind="series" />} />
        <Route path="series/:id/credits" element={<CreditsPage kind="series" />} />
        <Route path="books" element={account && !hasLibraryType(account, 'book') ? <TypeOffPage type="book" /> : <MyReadingPage type="book" />} />
        <Route path="books/:id" element={<BookPage />} />
        <Route path="manga" element={account && !hasLibraryType(account, 'manga') ? <TypeOffPage type="manga" /> : <MyReadingPage type="manga" />} />
        <Route path="manga/:id" element={<MangaPage />} />
        {account && (
          <Route path="settings" element={<SettingsPage />}>
            {/* The layout itself decides: Profile on a wide screen, the list of sections on a phone. */}
            <Route index element={null} />
            <Route path="profile" element={<ProfileSection account={account} />} />
            <Route path="preferences" element={<PreferencesSection account={account} />} />
            <Route path="library" element={<LibrarySection account={account} />} />
            <Route path="security" element={<SecuritySettings account={account} />} />
            <Route path="media" element={<MediaSettings />} />
            <Route path="media/unmatched" element={<UnmatchedMediaPage />} />
            <Route path="api" element={<ApiSettings />} />
            <Route path="*" element={<Navigate to="/settings" replace />} />
          </Route>
        )}
        {account && <Route path="media/sync" element={<SyncPage />} />}
        {admin && <Route path="server" element={<ServerSettingsPage />} />}
        {admin && <Route path="catalog" element={<CatalogPage tab="movies" />} />}
        {admin && <Route path="catalog/people" element={<CatalogPage tab="people" />} />}
        {admin && <Route path="catalog/series" element={<CatalogPage tab="series" />} />}
        {admin && <Route path="catalog/books" element={<CatalogPage tab="books" />} />}
        {admin && <Route path="catalog/manga" element={<CatalogPage tab="manga" />} />}
        {admin && account && <Route path="users" element={<UsersPage me={account} />} />}
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
