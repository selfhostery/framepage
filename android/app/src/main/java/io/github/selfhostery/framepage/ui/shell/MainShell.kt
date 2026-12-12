package io.github.selfhostery.framepage.ui.shell

import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.core.tween
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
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
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.VideoLibrary
import androidx.compose.material.icons.outlined.AutoStories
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
import io.github.selfhostery.framepage.BuildConfig
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.bell.BellButton
import io.github.selfhostery.framepage.ui.common.Logo
import io.github.selfhostery.framepage.ui.home.HomeScreen
import io.github.selfhostery.framepage.ui.home.HomeViewModel
import io.github.selfhostery.framepage.ui.library.LibraryScreen
import io.github.selfhostery.framepage.ui.library.shownSection
import androidx.lifecycle.compose.LifecycleResumeEffect
import io.github.selfhostery.framepage.ui.movie.MovieScreen
import io.github.selfhostery.framepage.ui.movie.MovieViewModel
import io.github.selfhostery.framepage.ui.search.SearchScreen
import io.github.selfhostery.framepage.ui.series.SeasonScreen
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
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@Serializable object HomeRoute

@Serializable object LibraryRoute

@Serializable object SearchRoute

@Serializable object SettingsRoute

/** A movie's page; [importing]: opened from TMDB's results, so the first open may wait for its import. */
@Serializable data class MovieRoute(val id: String, val title: String? = null, val importing: Boolean = false)

/** A series' page; [importing] as for a movie. */
@Serializable data class SeriesRoute(val id: String, val title: String? = null, val importing: Boolean = false)

/** A season of a series with its episodes; the other seasons are its tabs. */
@Serializable data class SeasonRoute(val seriesId: String, val number: Int)

/** The sync screen: Plex's suggestions, opened from the bell. */
@Serializable object SyncRoute

/** What the screens inside the shell may ask of it. */
class ShellActions(
    val openMenu: () -> Unit,
    val chooseSection: (LibrarySection) -> Unit,
    private val openRoute: (Any) -> Unit,
    val openSearch: () -> Unit,
    /** "Manga" or "Books": not there yet. */
    val comingLater: (String) -> Unit,
) {
    fun openMovie(id: String, title: String? = null, importing: Boolean = false) = openRoute(MovieRoute(id, title, importing))

    fun openSeries(id: String, title: String? = null, importing: Boolean = false) = openRoute(SeriesRoute(id, title, importing))

    fun openSeason(seriesId: String, number: Int) = openRoute(SeasonRoute(seriesId, number))

    fun openSync() = openRoute(SyncRoute)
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
    val section by vm.section.collectAsStateWithLifecycle()
    val nav = rememberNavController()
    val drawer = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    val snackbar = remember { SnackbarHostState() }
    val resources = LocalResources.current
    val backStack by nav.currentBackStackEntryAsState()
    val destination = backStack?.destination

    LaunchedEffect(drawer.currentValue) { if (drawer.currentValue == DrawerValue.Open) vm.refreshCounts() }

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

    fun goTo(route: Any) {
        nav.navigate(route) {
            popUpTo(nav.graph.findStartDestination().id) { saveState = true }
            launchSingleTop = true
            restoreState = true
        }
    }

    val comingLater: (String) -> Unit = { what ->
        scope.launch {
            snackbar.currentSnackbarData?.dismiss()
            snackbar.showSnackbar(resources.getString(R.string.soon_message, what))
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
            comingLater = comingLater,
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
                    movies = account?.holds("movie") != false,
                    series = account?.holds("series") != false,
                    settingsOpen = destination?.hasRoute<SettingsRoute>() == true,
                    libraryOpen = destination?.hasRoute<LibraryRoute>() == true,
                    onSection = { s ->
                        scope.launch { drawer.close() }
                        actions.chooseSection(s)
                    },
                    onSoon = { what ->
                        scope.launch { drawer.close() }
                        comingLater(what)
                    },
                    onSettings = {
                        scope.launch { drawer.close() }
                        goTo(SettingsRoute)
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
                        BarItem(destination?.hasRoute<SettingsRoute>() == true, Icons.Filled.Menu, Icons.Filled.Menu, R.string.nav_menu) { actions.openMenu() }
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

private val tabRoutes = listOf(HomeRoute::class, LibraryRoute::class, SearchRoute::class, SettingsRoute::class)

private fun NavBackStackEntry.isTab() = tabRoutes.any { destination.hasRoute(it) }

/** Between two tabs the pages don't slide; a page opened over a tab, and back, does. */
private fun AnimatedContentTransitionScope<NavBackStackEntry>.isTabSwitch() = initialState.isTab() && targetState.isTab()

@Composable
private fun ShellNavHost(nav: NavHostController, modifier: Modifier) {
    NavHost(
        nav, startDestination = HomeRoute, modifier = modifier,
        enterTransition = { if (isTabSwitch()) fadeIn(tween(TAB_FADE_MS)) else slideInHorizontally(tween(SLIDE_MS)) { it } },
        exitTransition = { if (isTabSwitch()) fadeOut(tween(TAB_FADE_MS)) else slideOutHorizontally(tween(SLIDE_MS)) { -it / PARALLAX } },
        popEnterTransition = { if (!BuildConfig.PREDICTIVE_BACK) EnterTransition.None else if (isTabSwitch()) fadeIn(tween(TAB_FADE_MS)) else slideInHorizontally(tween(SLIDE_MS)) { -it / PARALLAX } },
        popExitTransition = { if (!BuildConfig.PREDICTIVE_BACK) ExitTransition.None else if (isTabSwitch()) fadeOut(tween(TAB_FADE_MS)) else slideOutHorizontally(tween(SLIDE_MS)) { it } },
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
        page<SyncRoute> {
            val container = LocalAppContainer.current
            val vm = viewModel {
                SyncViewModel(container.api, container.session, container.network, container.language, container.messages, container.libraryChanges, container.bell)
            }
            SyncScreen(vm, onBack = { nav.popBackStack() })
        }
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

/** The top of a main screen: its title (or another control) and the bell at the right. */
@Composable
fun TopRow(modifier: Modifier = Modifier, content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit) {
    Row(modifier.fillMaxWidth().padding(end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        content()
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
    movies: Boolean,
    series: Boolean,
    settingsOpen: Boolean,
    libraryOpen: Boolean,
    onSection: (LibrarySection) -> Unit,
    onSoon: (String) -> Unit,
    onSettings: () -> Unit,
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
            if (movies) {
                DrawerItem(Icons.Outlined.Movie, stringResource(R.string.nav_movies), counts.movies?.toString(), libraryOpen && section == LibrarySection.MOVIES) {
                    onSection(LibrarySection.MOVIES)
                }
            }
            if (series) {
                DrawerItem(Icons.Outlined.Tv, stringResource(R.string.nav_series), counts.series?.toString(), libraryOpen && section == LibrarySection.SERIES) {
                    onSection(LibrarySection.SERIES)
                }
            }
            val manga = stringResource(R.string.nav_manga)
            val books = stringResource(R.string.nav_books)
            DrawerItem(Icons.AutoMirrored.Outlined.MenuBook, manga, stringResource(R.string.nav_soon), false, soon = true) { onSoon(manga) }
            DrawerItem(Icons.Outlined.AutoStories, books, stringResource(R.string.nav_soon), false, soon = true) { onSoon(books) }
            HorizontalDivider(Modifier.padding(vertical = 12.dp, horizontal = 16.dp))
            DrawerItem(Icons.Outlined.Settings, stringResource(R.string.nav_settings), null, settingsOpen, onClick = onSettings)
            Spacer(Modifier.height(16.dp))
        }
    }
}

@Composable
private fun DrawerItem(
    icon: ImageVector,
    label: String,
    badge: String?,
    selected: Boolean,
    soon: Boolean = false,
    onClick: () -> Unit,
) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    NavigationDrawerItem(
        icon = { Icon(icon, contentDescription = null, tint = if (soon) muted else MaterialTheme.colorScheme.onSurface) },
        label = { Text(label, color = if (soon) muted else MaterialTheme.colorScheme.onSurface) },
        badge = badge?.let {
            { Text(it, style = if (soon) MaterialTheme.typography.labelSmall else MaterialTheme.typography.labelLarge, color = muted) }
        },
        selected = selected,
        onClick = onClick,
    )
}
