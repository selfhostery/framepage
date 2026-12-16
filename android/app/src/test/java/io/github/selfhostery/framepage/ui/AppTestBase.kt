package io.github.selfhostery.framepage.ui

import android.os.Looper
import org.robolectric.Shadows.shadowOf
import androidx.compose.ui.test.ComposeTimeoutException
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.printToString
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.TestApp
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Rule
import androidx.compose.runtime.CompositionLocalProvider
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.LifecycleRegistry
import androidx.lifecycle.compose.LocalLifecycleOwner

/** A lifecycle a test drives: the app goes to the background ([background]) and comes back ([foreground]). */
class TestLifecycle : LifecycleOwner {
    private val registry = LifecycleRegistry.createUnsafe(this).apply { currentState = Lifecycle.State.RESUMED }
    override val lifecycle: Lifecycle get() = registry

    fun background() {
        registry.currentState = Lifecycle.State.CREATED
    }

    fun foreground() {
        registry.currentState = Lifecycle.State.RESUMED
    }
}

/**
 * The app on Robolectric against [FakeFramepage]: each test gets a fresh
 * server, a fresh storage folder and the whole app ([FramepageApp]).
 */
abstract class AppTestBase {
    @get:Rule
    val compose = createComposeRule()

    lateinit var fake: FakeFramepage
    lateinit var app: TestApp

    @Before
    fun startServer() {
        fake = FakeFramepage().start()
        app = TestApp()
    }

    @After
    fun stopServer() {
        fake.stop()
        app.close()
    }

    /**
     * The app's lifecycle when a test moves it to the background and back
     * ([launchSignedIn] with `lifecycle = true`); otherwise the activity's.
     */
    val lifecycle = TestLifecycle()

    fun launch(ownLifecycle: Boolean = false) {
        compose.setContent {
            if (ownLifecycle) {
                CompositionLocalProvider(LocalLifecycleOwner provides lifecycle) { FramepageApp(app.container) }
            } else {
                FramepageApp(app.container)
            }
        }
        compose.waitForIdle()
    }

    /** Starts the app already signed in as [account] on the fake server. */
    fun launchSignedIn(account: FakeFramepage.Account, lifecycle: Boolean = false) {
        runBlocking {
            val session = app.container.session
            session.load()
            session.setServer(fake.url)
            val me = io.github.selfhostery.framepage.data.api.Account(
                account.id, account.email, account.name, account.role, account.libraryTypes, account.libraryTypesChosen,
                io.github.selfhostery.framepage.data.api.AccountPreferences(account.role == "admin" && account.adminView),
            )
            session.signedIn(fake.url, fake.sessionFor(account), me, account.email)
        }
        launch(lifecycle)
    }

    /** Starts signed in, then opens Library (the app starts on Home). */
    fun launchInLibrary(account: FakeFramepage.Account) {
        launchSignedIn(account)
        tab("Library").performClick()
    }

    /** Waits for [condition]; on a timeout the error shows what the screen had, to see why. */
    fun waitFor(what: String, timeoutMs: Long, condition: () -> Boolean) {
        try {
            compose.waitUntil(timeoutMs) { shadowOf(Looper.getMainLooper()).idleFor(java.time.Duration.ofMillis(10)); condition() }
        } catch (e: ComposeTimeoutException) {
            val requests = fake.requests.mapIndexed { i, it -> "${fake.statuses.getOrNull(i)} ${it.method} ${it.url.encodedPath}?${it.url.encodedQuery.orEmpty()} ${it.headers["Authorization"].orEmpty()}" }.joinToString("\n")
            // The whole tree: printToString of a collection prints only the roots by default.
            throw AssertionError("$what not shown; the session: ${app.container.session.state.value}; the requests:\n$requests\nthe screen:\n" + compose.onAllNodes(isRoot()).printToString(maxDepth = Int.MAX_VALUE), e)
        }
    }

    fun waitForText(text: String, substring: Boolean = false, timeoutMs: Long = 5_000): SemanticsNodeInteraction {
        waitFor("text \"$text\"", timeoutMs) { compose.onAllNodesWithText(text, substring = substring).fetchSemanticsNodes().isNotEmpty() }
        return compose.onAllNodesWithText(text, substring = substring)[0]
    }

    /** The search field's hint is just "Search"; the bottom bar's Search tab has the same text, so the field makes two. */
    fun waitForSearchHint() {
        waitFor("the search field's hint", 5_000) { compose.onAllNodesWithText("Search", useUnmergedTree = true).fetchSemanticsNodes().size >= 2 }
    }

    fun waitForDescription(text: String, substring: Boolean = false, timeoutMs: Long = 5_000) {
        waitFor("description \"$text\"", timeoutMs) {
            compose.onAllNodesWithContentDescription(text, substring = substring).fetchSemanticsNodes().isNotEmpty()
        }
    }

    fun waitUntilGone(text: String, timeoutMs: Long = 5_000) {
        compose.waitUntil(timeoutMs) { compose.onAllNodesWithText(text).fetchSemanticsNodes().isEmpty() }
    }

    fun exists(text: String, substring: Boolean = false): Boolean =
        compose.onAllNodesWithText(text, substring = substring).fetchSemanticsNodes().isNotEmpty()

    fun node(text: String) = compose.onNodeWithText(text)

    /** An item of the bottom bar (the closed menu has some of the same words). */
    fun tab(label: String) = compose.onNode(hasText(label) and SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Tab))

    /** A button with [label] (the closed menu and the bottom bar have some of the same words). */
    fun button(label: String) = compose.onNode(hasText(label) and SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Button))

    /** A choice in a sheet, chosen by its click action (the sheet may still be sliding in). */
    fun choose(label: String) {
        waitFor("choice \"$label\"", 5_000) { compose.onAllNodes(option(label)).fetchSemanticsNodes().isNotEmpty() }
        compose.onNode(option(label)).performSemanticsAction(SemanticsActions.OnClick)
    }

    private fun option(label: String) = hasText(label) and SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.RadioButton)
}
