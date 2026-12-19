package io.github.selfhostery.framepage.ui.shell

import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.VideoLibrary
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.material.icons.outlined.VideoLibrary
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationDrawerItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavDestination.Companion.hasRoute
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.adminview.AdminViewButton
import io.github.selfhostery.framepage.ui.bell.BellButton
import io.github.selfhostery.framepage.ui.common.Logo
import io.github.selfhostery.framepage.ui.home.HomeScreen
import io.github.selfhostery.framepage.ui.home.HomeViewModel
import io.github.selfhostery.framepage.ui.book.BookScreen
import io.github.selfhostery.framepage.ui.book.BookViewModel
import io.github.selfhostery.framepage.ui.manga.MangaScreen
import io.github.selfhostery.framepage.ui.manga.MangaViewModel
import io.github.selfhostery.framepage.ui.library.LibraryScreen
import io.github.selfhostery.framepage.ui.library.icon
import io.github.selfhostery.framepage.ui.library.label
import io.github.selfhostery.framepage.ui.library.type
import io.github.selfhostery.framepage.ui.library.shownSection
import androidx.lifecycle.compose.LifecycleResumeEffect
import io.github.selfhostery.framepage.ui.movie.MovieScreen
import io.github.selfhostery.framepage.ui.movie.MovieViewModel
import io.github.selfhostery.framepage.ui.search.SearchScreen
import io.github.selfhostery.framepage.ui.series.SeasonScreen
import io.github.selfhostery.framepage.ui.series.EpisodeScreen
import io.github.selfhostery.framepage.ui.series.EpisodeViewModel
import io.github.selfhostery.framepage.ui.series.SeasonViewModel
import io.github.selfhostery.framepage.ui.series.SeriesScreen
import io.github.selfhostery.framepage.ui.series.SeriesViewModel
import io.github.selfhostery.framepage.ui.common.Message
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarData
import androidx.compose.material3.SnackbarDefaults
import androidx.compose.material3.TextButton
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.selfhostery.framepage.ui.search.SearchViewModel
import io.github.selfhostery.framepage.ui.settings.SettingsScreen
import io.github.selfhostery.framepage.ui.sync.SyncScreen
import io.github.selfhostery.framepage.ui.sync.SyncViewModel
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.DisplaySettings
import androidx.compose.material.icons.outlined.GridView
import androidx.compose.material.icons.outlined.Groups
import androidx.compose.material.icons.outlined.ManageAccounts
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import io.github.selfhostery.framepage.ui.admin.UsersScreen
import io.github.selfhostery.framepage.ui.admin.ServerSettingsScreen
import io.github.selfhostery.framepage.ui.admin.ServerSettingsViewModel
import io.github.selfhostery.framepage.ui.admin.CatalogScreen
import io.github.selfhostery.framepage.ui.admin.CatalogSection
import io.github.selfhostery.framepage.ui.admin.CatalogViewModel
import io.github.selfhostery.framepage.ui.admin.UsersViewModel
import io.github.selfhostery.framepage.ui.people.CreditsScreen
import io.github.selfhostery.framepage.ui.people.CreditsViewModel
import io.github.selfhostery.framepage.ui.people.PersonScreen
import io.github.selfhostery.framepage.ui.people.PersonViewModel
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@Serializable object HomeRoute

@Serializable object LibraryRoute

@Serializable object SearchRoute

@Serializable object SettingsRoute

/** The administrator's Users; like Settings, it is opened from the menu. */
@Serializable object UsersRoute

/** The administration's screens: with the administrator's view off they lead to Home, as on the website. */
private val adminRoutes = listOf(
    UsersRoute::class, ServerRoute::class, CatalogMoviesRoute::class, CatalogPeopleRoute::class, CatalogSeriesRoute::class, CatalogBooksRoute::class, CatalogMangaRoute::class,
)

// The administrator's catalog, one route per section (as the website's /catalog, /catalog/people, /catalog/series,
// /catalog/books, /catalog/manga), so that each keeps its own list and search.
@Serializable object ServerRoute

@Serializable object CatalogMoviesRoute

@Serializable object CatalogPeopleRoute

@Serializable object CatalogSeriesRoute

@Serializable object CatalogBooksRoute

@Serializable object CatalogMangaRoute

private fun catalogRoute(section: CatalogSection): Any = when (section) {
    CatalogSection.MOVIES -> CatalogMoviesRoute
    CatalogSection.PEOPLE -> CatalogPeopleRoute
    CatalogSection.SERIES -> CatalogSeriesRoute
    CatalogSection.BOOKS -> CatalogBooksRoute
    CatalogSection.MANGA -> CatalogMangaRoute
}

/** A movie's page; [importing]: opened from TMDB's results, so the first open may wait for its import. */
@Serializable data class MovieRoute(val id: String, val title: String? = null, val importing: Boolean = false)

/** A series' page; [importing] as for a movie. */
@Serializable data class SeriesRoute(val id: String, val title: String? = null, val importing: Boolean = false)

/** A book's page; [importing]: opened from Open Library's results, so the first open may wait for its import. */
@Serializable data class BookRoute(val id: String, val title: String? = null, val importing: Boolean = false)

/** A manga's page; [importing]: opened from AniList's results, so the first open may wait for its import. */
@Serializable data class MangaRoute(val id: String, val title: String? = null, val importing: Boolean = false)

/** A season of a series with its episodes; the other seasons are its tabs. */
@Serializable data class SeasonRoute(val seriesId: String, val number: Int)

/** One episode of a series, with its people and marks; Back returns to where it was opened from. */
@Serializable data class EpisodeRoute(val seriesId: String, val season: Int, val episode: Int)

/** The sync screen: Plex's suggestions, opened from the bell. */
@Serializable object SyncRoute

/** A person's page; [name], known from where they were tapped, shows while it loads (the first open may wait for the import). */
@Serializable data class PersonRoute(val id: String, val name: String? = null)

/** The whole cast and crew of a movie or a [series]; [label] names the title ("Arrival (2016)"). */
@Serializable data class CreditsRoute(val id: String, val series: Boolean, val label: String, val season: Int? = null, val episode: Int? = null)

/** What the screens inside the shell may ask of it. */
class ShellActions(
    val openMenu: () -> Unit,
    val chooseSection: (LibrarySection) -> Unit,
    private val openRoute: (Any) -> Unit,
    val openSearch: () -> Unit,
) {
    fun openMovie(id: String, title: String? = null, importing: Boolean = false) = openRoute(MovieRoute(id, title, importing))

    fun openSeries(id: String, title: String? = null, importing: Boolean = false) = openRoute(SeriesRoute(id, title, importing))

    fun openBook(id: String, title: String? = null, importing: Boolean = false) = openRoute(BookRoute(id, title, importing))

    fun openManga(id: String, title: String? = null, importing: Boolean = false) = openRoute(MangaRoute(id, title, importing))

    /** A title's page by its type (`movie`, `series`, `book`, `manga`). */
    fun openTitle(type: String, id: String, title: String? = null, importing: Boolean = false) = when (type) {
        "series" -> openSeries(id, title, importing)
        "book" -> openBook(id, title, importing)
        "manga" -> openManga(id, title, importing)
        else -> openMovie(id, title, importing)
    }

    fun openSeason(seriesId: String, number: Int) = openRoute(SeasonRoute(seriesId, number))

    fun openEpisode(seriesId: String, season: Int, episode: Int) = openRoute(EpisodeRoute(seriesId, season, episode))

    fun openSync() = openRoute(SyncRoute)

    fun openPerson(id: String, name: String? = null) = openRoute(PersonRoute(id, name))

    fun openCredits(id: String, series: Boolean, label: String, season: Int? = null, episode: Int? = null) =
        openRoute(CreditsRoute(id, series, label, season, episode))
}

val LocalShell = staticCompositionLocalOf<ShellActions> { error("no shell") }

/**
 * The signed-in app: the bottom bar (Home · Library · Search · Menu), the
 * menu as a drawer from the left, and the screens between them.
 */
@Composable
fun MainShell() {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    // One per account, so the menu never shows the counts of the account signed in before.
    val vm = viewModel(key = "shell-${session.server}-${session.account?.id}") {
        ShellViewModel(container.api, container.network, container.prefs, container.session)
    }
    // The account may have changed on the website (the library types): asked again whenever the app comes back.
    LifecycleResumeEffect(vm) {
        vm.refreshAccount()
        // The bell's count too: suggestions may have come while the app was away.
        container.bell.refresh()
        onPauseOrDispose {}
    }
    val account = session.account
    val counts by vm.counts.collectAsStateWithLifecycle()
    val catalogCounts by vm.catalog.collectAsStateWithLifecycle()
    val section by vm.section.collectAsStateWithLifecycle()
    val nav = rememberNavController()
    val drawer = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    val snackbar = remember { SnackbarHostState() }
    val resources = LocalResources.current
    val backStack by nav.currentBackStackEntryAsState()
    val destination = backStack?.destination

    LaunchedEffect(drawer.currentValue) { if (drawer.currentValue == DrawerValue.Open) vm.refreshCounts() }

    val adminView = account?.adminView == true
    val onAdminScreen = adminRoutes.any { destination?.hasRoute(it) == true }
    // The administrator's view switched off (here or on the website) on an administration screen: Home, as for a user.
    LaunchedEffect(adminView, onAdminScreen) {
        if (!adminView && onAdminScreen) {
            nav.navigate(HomeRoute) {
                popUpTo(nav.graph.findStartDestination().id)
                launchSingleTop = true
            }
        }
    }

    // The app's messages (added, removed with Undo, why a change failed): the newest replaces the one shown.
    // The message shown, for its second action (the snackbar itself knows one).
    var shown by remember { mutableStateOf<Message?>(null) }
    LaunchedEffect(Unit) {
        container.messages.messages.collectLatest { m ->
            snackbar.currentSnackbarData?.dismiss()
            shown = m
            val result = snackbar.showSnackbar(
                message = m.text(resources),
                actionLabel = m.actionLabel?.let(resources::getString),
                withDismissAction = m.onAction != null,
                duration = if (m.onAction != null) SnackbarDuration.Long else SnackbarDuration.Short,
            )
            if (result == SnackbarResult.ActionPerformed) m.onAction?.invoke()
        }
    }

    // A tab always opens its own main screen: what was open over the tabs is left, and nothing is restored.
    fun goTo(route: Any) {
        if (nav.currentDestination?.hasRoute(route::class) == true) return
        nav.navigate(route) {
            popUpTo(nav.graph.findStartDestination().id)
            launchSingleTop = true
        }
    }

    val actions = remember(nav) {
        ShellActions(
            openMenu = { scope.launch { drawer.open() } },
            chooseSection = { s ->
                vm.chooseSection(s)
                goTo(LibraryRoute)
            },
            openRoute = { route -> nav.navigate(route) },
            openSearch = { goTo(SearchRoute) },
        )
    }

    CompositionLocalProvider(LocalShell provides actions) {
        ModalNavigationDrawer(
            drawerState = drawer,
            drawerContent = {
                MenuDrawer(
                    server = session.server?.let(ServerAddress::display).orEmpty(),
                    counts = counts,
                    section = shownSection(section, account),
                    holds = { account?.holds(it) != false },
                    settingsOpen = destination?.hasRoute<SettingsRoute>() == true,
                    libraryOpen = destination?.hasRoute<LibraryRoute>() == true,
                    onSection = { s ->
                        scope.launch { drawer.close() }
                        actions.chooseSection(s)
                    },
                    onSettings = {
                        scope.launch { drawer.close() }
                        goTo(SettingsRoute)
                    },
                    admin = if (adminView) {
                        AdminMenu(
                            counts = catalogCounts,
                            usersOpen = destination?.hasRoute<UsersRoute>() == true,
                            catalogOpen = when {
                                destination?.hasRoute<CatalogMoviesRoute>() == true -> CatalogSection.MOVIES
                                destination?.hasRoute<CatalogPeopleRoute>() == true -> CatalogSection.PEOPLE
                                destination?.hasRoute<CatalogSeriesRoute>() == true -> CatalogSection.SERIES
                                destination?.hasRoute<CatalogBooksRoute>() == true -> CatalogSection.BOOKS
                                destination?.hasRoute<CatalogMangaRoute>() == true -> CatalogSection.MANGA
                                else -> null
                            },
                            onUsers = {
                                scope.launch { drawer.close() }
                                goTo(UsersRoute)
                            },
                            onCatalog = { section ->
                                scope.launch { drawer.close() }
                                goTo(catalogRoute(section))
                            },
                            serverOpen = destination?.hasRoute<ServerRoute>() == true,
                            onServer = {
                                scope.launch { drawer.close() }
                                goTo(ServerRoute)
                            },
                        )
                    } else {
                        null
                    },
                )
            },
        ) {
            Scaffold(
                snackbarHost = {
                    SnackbarHost(snackbar) { data ->
                        val m = shown
                        val second = m?.secondLabel
                        if (m != null && second != null && m.onSecond != null && data.visuals.message == m.text(resources)) {
                            TwoActionSnackbar(data, stringResource(second)) {
                                data.dismiss()
                                m.onSecond.invoke()
                            }
                        } else {
                            Snackbar(data)
                        }
                    }
                },
                contentWindowInsets = WindowInsets(0),
                bottomBar = {
                    NavigationBar {
                        BarItem(destination?.hasRoute<HomeRoute>() == true, Icons.Filled.Home, Icons.Outlined.Home, R.string.nav_home) { goTo(HomeRoute) }
                        BarItem(destination?.hasRoute<LibraryRoute>() == true, Icons.Filled.VideoLibrary, Icons.Outlined.VideoLibrary, R.string.nav_library) { goTo(LibraryRoute) }
                        BarItem(destination?.hasRoute<SearchRoute>() == true, Icons.Filled.Search, Icons.Filled.Search, R.string.nav_search) { goTo(SearchRoute) }
                        // Settings live in the menu, so the menu's item is the current one there.
                        BarItem(destination?.hasRoute<SettingsRoute>() == true || onAdminScreen, Icons.Filled.Menu, Icons.Filled.Menu, R.string.nav_menu) { actions.openMenu() }
                    }
                },
            ) { padding ->
                ShellNavHost(nav, Modifier.padding(padding))
            }
        }
    }
}

private const val SLIDE_MS = 300
private const val TAB_FADE_MS = 700
/** The page underneath moves a fifth of its width (`it / 5`) while the top one slides. */
private const val PARALLAX = 5

private val tabRoutes = listOf(HomeRoute::class, LibraryRoute::class, SearchRoute::class, SettingsRoute::class) + adminRoutes

private fun NavBackStackEntry.isTab() = tabRoutes.any { destination.hasRoute(it) }

/** Between two tabs the pages don't slide; a page opened over a tab, and back, does. */
private fun AnimatedContentTransitionScope<NavBackStackEntry>.isTabSwitch() = initialState.isTab() && targetState.isTab()

@Composable
private fun ShellNavHost(nav: NavHostController, modifier: Modifier) {
    NavHost(
        nav, startDestination = HomeRoute, modifier = modifier,
        enterTransition = { if (isTabSwitch()) fadeIn(tween(TAB_FADE_MS)) else slideInHorizontally(tween(SLIDE_MS)) { it } },
        exitTransition = { if (isTabSwitch()) fadeOut(tween(TAB_FADE_MS)) else slideOutHorizontally(tween(SLIDE_MS)) { -it / PARALLAX } },
        popEnterTransition = { if (isTabSwitch()) fadeIn(tween(TAB_FADE_MS)) else slideInHorizontally(tween(SLIDE_MS)) { -it / PARALLAX } },
        popExitTransition = { if (isTabSwitch()) fadeOut(tween(TAB_FADE_MS)) else slideOutHorizontally(tween(SLIDE_MS)) { it } },
        // The back gesture moves the pages like a plain back does (tabs fade): no shrinking.
        predictivePopEnterTransition = { if (isTabSwitch()) fadeIn(tween(TAB_FADE_MS)) else slideInHorizontally(tween(SLIDE_MS)) { -it / PARALLAX } },
        predictivePopExitTransition = { if (isTabSwitch()) fadeOut(tween(TAB_FADE_MS)) else slideOutHorizontally(tween(SLIDE_MS)) { it } },
    ) {
        page<HomeRoute> {
            val container = LocalAppContainer.current
            val vm = viewModel {
                HomeViewModel(container.api, container.session, container.network, container.language, container.libraryChanges, container.episodeMarks, container.messages)
            }
            HomeScreen(vm)
        }
        page<LibraryRoute> { LibraryScreen() }
        page<SearchRoute> {
            val container = LocalAppContainer.current
            val vm = viewModel {
                SearchViewModel(container.api, container.session, container.network, container.language, container.messages, container.libraryChanges)
            }
            SearchScreen(vm)
        }
        page<SettingsRoute> { SettingsScreen() }
        catalogPage<CatalogMoviesRoute>(nav, CatalogSection.MOVIES)
        catalogPage<CatalogPeopleRoute>(nav, CatalogSection.PEOPLE)
        catalogPage<CatalogSeriesRoute>(nav, CatalogSection.SERIES)
        catalogPage<CatalogBooksRoute>(nav, CatalogSection.BOOKS)
        catalogPage<CatalogMangaRoute>(nav, CatalogSection.MANGA)
        page<ServerRoute> {
            val container = LocalAppContainer.current
            val vm = viewModel { ServerSettingsViewModel(container.api, container.network, container.messages) }
            ServerSettingsScreen(vm, onCatalog = { nav.navigate(CatalogMoviesRoute) { launchSingleTop = true } })
        }
        page<UsersRoute> {
            val container = LocalAppContainer.current
            val vm = viewModel { UsersViewModel(container.api, container.network, container.messages) }
            UsersScreen(vm)
        }
        page<MovieRoute> { entry ->
            val route = entry.toRoute<MovieRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel {
                MovieViewModel(
                    route.id, container.api, container.session, container.network, container.language,
                    container.messages, container.libraryChanges, container.appScope,
                )
            }
            MovieScreen(vm, route.title, route.importing, onBack = { nav.popBackStack() })
        }
        page<SeriesRoute> { entry ->
            val route = entry.toRoute<SeriesRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel {
                SeriesViewModel(
                    route.id, container.api, container.session, container.network, container.language,
                    container.messages, container.libraryChanges, container.appScope, container.episodeMarks,
                )
            }
            SeriesScreen(vm, route.title, route.importing, onBack = { nav.popBackStack() })
        }
        page<BookRoute> { entry ->
            val route = entry.toRoute<BookRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel {
                BookViewModel(
                    route.id, container.api, container.session, container.network, container.language,
                    container.messages, container.libraryChanges, container.appScope,
                )
            }
            BookScreen(vm, route.title, route.importing, onBack = { nav.popBackStack() })
        }
        page<MangaRoute> { entry ->
            val route = entry.toRoute<MangaRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel {
                MangaViewModel(
                    route.id, container.api, container.session, container.network, container.language,
                    container.messages, container.libraryChanges, container.appScope,
                )
            }
            MangaScreen(vm, route.title, route.importing, onBack = { nav.popBackStack() })
        }
        page<SeasonRoute> { entry ->
            val route = entry.toRoute<SeasonRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel {
                SeasonViewModel(
                    route.seriesId, route.number, container.api, container.session, container.network, container.language,
                    container.libraryChanges, container.episodeMarks,
                )
            }
            SeasonScreen(vm, onBack = { nav.popBackStack() })
        }
        page<EpisodeRoute> { entry ->
            val route = entry.toRoute<EpisodeRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel {
                EpisodeViewModel(
                    route.seriesId, route.season, route.episode, container.api, container.session, container.network, container.language,
                    container.libraryChanges, container.episodeMarks,
                )
            }
            EpisodeScreen(vm, onBack = { nav.popBackStack() })
        }
        page<PersonRoute> { entry ->
            val route = entry.toRoute<PersonRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel { PersonViewModel(route.id, container.api, container.session, container.network, container.language, container.libraryChanges) }
            PersonScreen(vm, route.name, onBack = { nav.popBackStack() })
        }
        page<CreditsRoute> { entry ->
            val route = entry.toRoute<CreditsRoute>()
            val container = LocalAppContainer.current
            val vm = viewModel {
                CreditsViewModel(route.id, route.series, route.season, route.episode, container.api, container.session, container.network, container.language, loadNow = true)
            }
            CreditsScreen(vm, route.label, route.series, onBack = { nav.popBackStack() }, season = route.season != null, episode = route.episode != null)
        }
        page<SyncRoute> {
            val container = LocalAppContainer.current
            val vm = viewModel {
                SyncViewModel(container.api, container.session, container.network, container.language, container.messages, container.libraryChanges, container.bell)
            }
            SyncScreen(vm, onBack = { nav.popBackStack() })
        }
    }
}

/** A section of the administrator's catalog: a title or a person opens its page in the app. */
private inline fun <reified T : Any> NavGraphBuilder.catalogPage(nav: NavHostController, section: CatalogSection) {
    page<T> {
        val container = LocalAppContainer.current
        val vm = viewModel {
            CatalogViewModel(section, container.api, container.session, container.network, container.language, container.messages)
        }
        CatalogScreen(
            vm,
            onOpenTitle = { m ->
                nav.navigate(
                    when (section) {
                        CatalogSection.SERIES -> SeriesRoute(m.id, m.title)
                        CatalogSection.BOOKS -> BookRoute(m.id, m.title)
                        CatalogSection.MANGA -> MangaRoute(m.id, m.title)
                        else -> MovieRoute(m.id, m.title)
                    },
                )
            },
            onOpenPerson = { p -> nav.navigate(PersonRoute(p.id, p.name)) },
            onServer = { nav.navigate(ServerRoute) { launchSingleTop = true } },
        )
    }
}

/** A destination on an opaque, full-size surface, so that two pages sliding past each other don't show through. */
private inline fun <reified T : Any> NavGraphBuilder.page(noinline content: @Composable (NavBackStackEntry) -> Unit) {
    composable<T> { entry -> Surface(Modifier.fillMaxSize()) { content(entry) } }
}

/** A snackbar with two actions: the message's own (its result is the snackbar's) and a second one beside it. */
@Composable
private fun TwoActionSnackbar(data: SnackbarData, secondLabel: String, onSecond: () -> Unit) {
    Snackbar(
        modifier = Modifier.padding(12.dp),
        dismissAction = {
            IconButton(onClick = { data.dismiss() }) {
                Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.close))
            }
        },
    ) {
        Column {
            Text(data.visuals.message)
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                TextButton(onClick = onSecond, colors = ButtonDefaults.textButtonColors(contentColor = SnackbarDefaults.actionColor)) {
                    Text(secondLabel)
                }
                data.visuals.actionLabel?.let { label ->
                    TextButton(onClick = { data.performAction() }, colors = ButtonDefaults.textButtonColors(contentColor = SnackbarDefaults.actionColor)) {
                        Text(label)
                    }
                }
            }
        }
    }
}

@Composable
fun ScreenTitle(title: String, modifier: Modifier = Modifier) {
    Text(
        title,
        style = MaterialTheme.typography.headlineSmall,
        modifier = modifier.padding(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 10.dp),
    )
}

/** The top of a main screen: its title (or another control), then the administrator's view switch (administrators only) and the bell at the right. */
@Composable
fun TopRow(modifier: Modifier = Modifier, content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit) {
    Row(modifier.fillMaxWidth().padding(end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        content()
        AdminViewButton()
        BellButton()
    }
}

@Composable
private fun androidx.compose.foundation.layout.RowScope.BarItem(
    selected: Boolean,
    selectedIcon: ImageVector,
    icon: ImageVector,
    label: Int,
    onClick: () -> Unit,
) {
    NavigationBarItem(
        selected = selected,
        onClick = onClick,
        icon = { Icon(if (selected) selectedIcon else icon, contentDescription = null) },
        label = { Text(stringResource(label)) },
    )
}

@Composable
private fun MenuDrawer(
    server: String,
    counts: LibraryCounts,
    section: LibrarySection,
    /** Whether the library holds movies and series: a type turned off has no item. */
    holds: (String) -> Boolean,
    settingsOpen: Boolean,
    libraryOpen: Boolean,
    onSection: (LibrarySection) -> Unit,
    onSettings: () -> Unit,
    /** The Administration group; null without the administrator's view (a user never has it). */
    admin: AdminMenu?,
) {
    ModalDrawerSheet {
        Column(Modifier.verticalScroll(rememberScrollState()).padding(horizontal = 12.dp)) {
            Row(
                Modifier.padding(start = 12.dp, top = 20.dp, bottom = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Logo(40)
                Column {
                    Text(stringResource(R.string.app_name), style = MaterialTheme.typography.titleMedium)
                    Text(server, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            Text(
                stringResource(R.string.nav_library),
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 16.dp, top = 4.dp, bottom = 8.dp),
            )
            for (s in LibrarySection.entries.filter { holds(it.type) }) {
                DrawerItem(s.icon, stringResource(s.label), counts.of(s)?.toString(), libraryOpen && section == s) {
                    onSection(s)
                }
            }
            if (admin != null) AdminGroup(admin)
            HorizontalDivider(Modifier.padding(vertical = 12.dp, horizontal = 16.dp))
            DrawerItem(Icons.Outlined.Settings, stringResource(R.string.nav_settings), null, settingsOpen, onClick = onSettings)
            Spacer(Modifier.height(16.dp))
        }
    }
}

/** What the menu's Administration group needs from the shell. */
class AdminMenu(
    val counts: CatalogCounts,
    val usersOpen: Boolean,
    /** The catalog's section open now, if any. */
    val catalogOpen: CatalogSection?,
    val onUsers: () -> Unit,
    val onCatalog: (CatalogSection) -> Unit,
    val serverOpen: Boolean,
    val onServer: () -> Unit,
)

/**
 * The Administration group, as the website's menu (DESIGN.md, Navigation):
 * Catalog with Movies, People, TV Series, Books and Manga and their counts, then
 * Users and Server settings.
 */
@Composable
private fun AdminGroup(admin: AdminMenu) {
    GroupTitle(stringResource(R.string.nav_administration), Modifier.padding(top = 20.dp))
    // The Catalog's own row is a heading over its items, not a link.
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(Icons.Outlined.GridView, contentDescription = null, tint = MaterialTheme.colorScheme.onSurface)
        Text(stringResource(R.string.nav_catalog), style = MaterialTheme.typography.labelLarge, modifier = Modifier.semantics { heading() })
    }
    val catalog = stringResource(R.string.nav_catalog)
    DrawerItem(Icons.Outlined.Movie, stringResource(R.string.nav_movies), admin.counts.movies?.toString(), admin.catalogOpen == CatalogSection.MOVIES, indent = true, description = catalog) {
        admin.onCatalog(CatalogSection.MOVIES)
    }
    DrawerItem(Icons.Outlined.Groups, stringResource(R.string.nav_people), admin.counts.people?.toString(), admin.catalogOpen == CatalogSection.PEOPLE, indent = true, description = catalog) {
        admin.onCatalog(CatalogSection.PEOPLE)
    }
    DrawerItem(Icons.Outlined.Tv, stringResource(R.string.nav_series), admin.counts.series?.toString(), admin.catalogOpen == CatalogSection.SERIES, indent = true, description = catalog) {
        admin.onCatalog(CatalogSection.SERIES)
    }
    DrawerItem(Icons.Outlined.Book, stringResource(R.string.nav_books), admin.counts.books?.toString(), admin.catalogOpen == CatalogSection.BOOKS, indent = true, description = catalog) {
        admin.onCatalog(CatalogSection.BOOKS)
    }
    DrawerItem(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.nav_manga), admin.counts.manga?.toString(), admin.catalogOpen == CatalogSection.MANGA, indent = true, description = catalog) {
        admin.onCatalog(CatalogSection.MANGA)
    }
    DrawerItem(Icons.Outlined.ManageAccounts, stringResource(R.string.nav_users), null, admin.usersOpen, onClick = admin.onUsers)
    DrawerItem(Icons.Outlined.DisplaySettings, stringResource(R.string.nav_server), null, admin.serverOpen, onClick = admin.onServer)
}

@Composable
private fun GroupTitle(text: String, modifier: Modifier = Modifier) {
    Text(
        text,
        style = MaterialTheme.typography.labelLarge,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = modifier.padding(start = 16.dp, top = 4.dp, bottom = 8.dp).semantics { heading() },
    )
}

@Composable
private fun DrawerItem(
    icon: ImageVector,
    label: String,
    badge: String?,
    selected: Boolean,
    indent: Boolean = false,
    /** Said before the label by assistive technology ("Catalog: Movies"), as on the website's rail. */
    description: String? = null,
    onClick: () -> Unit,
) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val named = description?.let { "$it: $label" }
    NavigationDrawerItem(
        icon = { Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.onSurface) },
        label = { Text(label, color = MaterialTheme.colorScheme.onSurface) },
        badge = badge?.let {
            { Text(it, style = MaterialTheme.typography.labelLarge, color = muted) }
        },
        selected = selected,
        onClick = onClick,
        modifier = Modifier.padding(start = if (indent) 24.dp else 0.dp).then(
            if (named != null) Modifier.semantics { contentDescription = named } else Modifier,
        ),
    )
}
