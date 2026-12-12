package io.github.selfhostery.framepage.ui

import android.app.Activity
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalView
import androidx.core.view.WindowCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.AppContainer
import io.github.selfhostery.framepage.data.ThemeMode
import io.github.selfhostery.framepage.ui.connect.ConnectScreen
import io.github.selfhostery.framepage.ui.shell.MainShell
import io.github.selfhostery.framepage.ui.signin.SessionExpiredDialog
import io.github.selfhostery.framepage.ui.signin.SignInScreen
import io.github.selfhostery.framepage.ui.theme.FramepageTheme
import io.github.selfhostery.framepage.ui.theme.isDark
import io.github.selfhostery.framepage.ui.librarytypes.LibraryStepScreen

val LocalAppContainer = staticCompositionLocalOf<AppContainer> { error("no AppContainer") }

/**
 * The root: which server, signed in or not. No server yet → Connect; a server
 * but no session → Sign in; signed in → the app. When the server refuses the
 * session's key, a dialog leads to signing in again over the screen that was
 * open, which comes back as it was.
 */
@Composable
fun FramepageApp(container: AppContainer) {
    val session by container.session.state.collectAsStateWithLifecycle()
    val theme by container.prefs.theme.collectAsStateWithLifecycle(initialValue = ThemeMode.SYSTEM)
    LaunchedEffect(Unit) { container.session.load() }

    val dark = isDark(theme)
    val view = LocalView.current
    if (!view.isInEditMode) {
        SideEffect {
            (view.context as? Activity)?.window?.let { window ->
                WindowCompat.getInsetsController(window, view).isAppearanceLightStatusBars = !dark
                WindowCompat.getInsetsController(window, view).isAppearanceLightNavigationBars = !dark
            }
        }
    }

    CompositionLocalProvider(LocalAppContainer provides container) {
        FramepageTheme(dark = dark) {
            Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
                // "Change" on the sign-in screen goes back to Connect without forgetting the server yet.
                var changingServer by rememberSaveable { mutableStateOf(false) }
                var reloginOpen by rememberSaveable { mutableStateOf(false) }
                val server = session.server
                when {
                    !session.loaded -> Unit
                    server == null || changingServer -> ConnectScreen(
                        initial = if (changingServer) server?.toString().orEmpty() else "",
                        onBack = if (changingServer) ({ changingServer = false }) else null,
                        onConnected = { changingServer = false },
                    )
                    session.token == null -> SignInScreen(
                        server = server,
                        relogin = false,
                        onChangeServer = { changingServer = true },
                        onBack = null,
                    )
                    else -> {
                        // A new account answers "What will your library hold?" first, as on the website.
                        // The shell stays underneath, so after signing in again it is where it was.
                        if (session.account?.libraryTypesChosen == false) LibraryStepScreen() else MainShell()
                        if (session.expired && !reloginOpen) {
                            SessionExpiredDialog(server = server, onSignIn = { reloginOpen = true })
                        }
                        if (session.expired && reloginOpen) {
                            SignInScreen(
                                server = server,
                                relogin = true,
                                onChangeServer = null,
                                onBack = { reloginOpen = false },
                            )
                        }
                    }
                }
                // Signing in ends the session's "expired" state; the overlay closes with it.
                LaunchedEffect(session.expired) { if (!session.expired) reloginOpen = false }
            }
        }
    }
}
