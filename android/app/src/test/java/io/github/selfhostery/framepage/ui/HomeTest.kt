package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.getBoundsInRoot
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.Movie
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * Home: Continue watching in the order of the last action, the tick of the
 * next episode with Undo and the offer of Watched, Plex's progress of a
 * movie, the welcome of a new user, nothing in progress, the server down.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class HomeTest : AppTestBase() {
    private val progress = buildJsonObject {
        put("percent", JsonPrimitive(42))
        put("position", JsonPrimitive(4260))
        put("duration", JsonPrimitive(10140))
        put("server", JsonPrimitive("Example Home"))
        put("at", JsonPrimitive("2026-12-05T22:10:00Z"))
        put("rewatch", JsonPrimitive(false))
    }

    private fun signedIn() = launchSignedIn(fake.addAccount("anna@example.com"))

    private fun top(description: String) = compose.onNodeWithContentDescription(description, substring = true).getBoundsInRoot().top

    @Test
    fun continueWatchingByTheLastActionWithPlexProgress() {
        fake.movies += FakeFramepage.sampleMovies().map { if (it.id == "m4") it.copy(serverProgress = progress, activity = 9) else it }
        fake.movies += Movie("m7", "Dune", 2021, "watching", addedOrder = 7, activity = 5)
        FakeFramepage.addSampleSeries(fake)
        fake.watchedEpisodes += listOf("s2/1/1", "s2/1/2")
        signedIn()

        waitForText("Continue watching")
        waitForDescription("Oppenheimer, 2023, In Plex: 42%")
        waitForDescription("Dune, 2021")
        // Oppenheimer was acted on last: it comes first, though Dune was added later.
        assertTrue(top("Oppenheimer") < top("Dune, 2021"))
        // Only what is Watching: Arrival (Watched) and Fargo (Paused) are not here.
        assertFalse(exists("Arrival", substring = true))
        waitForDescription("S1 E1: Episode name 1-1")
        waitForText("0 of 6 episodes · 6 left")
        // Severance's last episode hasn't aired: nothing to tick.
        waitForText("2 of 2 episodes")
        assertFalse(exists("Fargo", substring = true))

        val lists = fake.requests.filter { it.url.encodedPath == "/api/library" }
        assertEquals(setOf("movie", "series"), lists.map { it.url.queryParameter("type") ?: "movie" }.toSet())
        assertTrue(lists.all { it.url.queryParameter("status") == "watching" && it.url.queryParameter("sort") == "activity" })

        compose.onNodeWithContentDescription("Dune, 2021").performClick()
        waitForText("Mine")
    }

    @Test
    fun theNextEpisodeIsTickedWithUndo() {
        FakeFramepage.addSampleSeries(fake)
        // Severance is one episode further, so Dark has the only "Mark S1 E1 watched".
        fake.watchedEpisodes += "s2/1/1"
        signedIn()
        waitForDescription("S1 E1: Episode name 1-1")
        waitForText("0 of 6 episodes · 6 left")
        compose.onNodeWithContentDescription("Mark S1 E1 watched").performClick()
        waitForText("S1 E1 watched")
        waitForDescription("S1 E2: Episode name 1-2")
        waitForText("1 of 6 episodes · 5 left")
        assertTrue("s1/1/1" in fake.watchedEpisodes)

        node("Undo").performClick()
        waitFor("the mark taken back", 5_000) { "s1/1/1" !in fake.watchedEpisodes }
        waitForDescription("S1 E1: Episode name 1-1")
        waitForText("0 of 6 episodes · 6 left")
    }

    @Test
    fun theNextEpisodeOpensItsPage() {
        FakeFramepage.addSampleSeries(fake)
        fake.watchedEpisodes += "s2/1/1"
        signedIn()
        waitForDescription("S1 E1: Episode name 1-1")
        compose.onNodeWithContentDescription("S1 E1: Episode name 1-1").performClick()
        waitForText("What happens in episode", substring = true)
    }

    @Test
    fun theLastEpisodeOffersWatchedAndTheCardLeaves() {
        FakeFramepage.addSampleSeries(fake)
        fake.watchedEpisodes += listOf("s1/1/1", "s1/1/2", "s1/1/3", "s1/2/1", "s1/2/2")
        signedIn()
        waitForDescription("S2 E3: Episode name 2-3")
        waitForText("5 of 6 episodes · 1 left")
        compose.onNodeWithContentDescription("Mark S2 E3 watched").performClick()
        waitForText("All episodes watched. Mark Dark as Watched?")
        // The status doesn't change by itself.
        assertEquals("watching", fake.movies.first { it.id == "s1" }.status)
        waitForText("6 of 6 episodes")

        node("Mark watched").performClick()
        waitFor("Dark marked Watched", 5_000) { fake.movies.first { it.id == "s1" }.status == "completed" }
        waitUntilGone("Dark")
        waitForText("Severance")
    }

    @Test
    fun aNewUserIsWelcomedWithTheFirstSteps() {
        signedIn()
        waitForText("Welcome to Framepage")
        waitForText("Find a movie or a series")
        waitForText("Connect Plex")
        node("Open in browser").performClick()
        assertTrue(app.browser.opened.last(), app.browser.opened.last().endsWith("/settings/media"))

        button("Search").performClick()
        waitForText("The best match first, then a section per type", substring = true)
    }

    @Test
    fun theStepOfPlexIsLeftOutWhenPlexIsConnected() {
        fake.plexLinked = true
        signedIn()
        waitForText("Welcome to Framepage")
        waitFor("the media server accounts asked", 5_000) { fake.lastRequest("/api/me/media") != null }
        compose.waitForIdle()
        assertFalse(exists("Connect Plex"))
    }

    @Test
    fun nothingInProgressLeadsToTheLibrary() {
        fake.movies += FakeFramepage.sampleMovies().filter { it.status != "watching" }
        FakeFramepage.addSampleSeries(fake)
        fake.movies.replaceAll { if (it.status == "watching") it.copy(status = "paused") else it }
        signedIn()
        waitForText("Nothing in progress.", substring = true)
        button("TV Series").performClick()
        waitForDescription("Dark, Paused", substring = true)
    }

    @Test
    fun aServerThatDoesNotAnswerShowsTheErrorWithRetry() {
        fake.movies += FakeFramepage.sampleMovies()
        app.serverDown = true
        signedIn()
        waitForText("Can’t reach your server")
        app.serverDown = false
        node("Try again").performClick()
        waitForDescription("Oppenheimer", substring = true)
    }
}
