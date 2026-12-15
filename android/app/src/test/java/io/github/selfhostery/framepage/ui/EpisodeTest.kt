package io.github.selfhostery.framepage.ui

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.data.api.AccountPreferences
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.ui.series.EpisodeScreen
import io.github.selfhostery.framepage.ui.series.EpisodeViewModel
import io.github.selfhostery.framepage.ui.shell.ShellActions
import io.github.selfhostery.framepage.ui.shell.LocalShell
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * An episode's own screen: opened from the season, its details, the tick and
 * "Watched up to here", the episodes before and after it (across seasons, not
 * into Specials), an episode the series doesn't have, a series turned off.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class EpisodeTest : AppTestBase() {
    /** Dark opened on [season] ("Season 1,"), then its episode row [row]. */
    private fun openEpisode(row: String, season: String = "Season 1,", series: String = "Dark, Watching") {
        FakeFramepage.addSampleSeries(fake)
        val anna = fake.addAccount("anna@example.com")
        launchInLibrary(anna)
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("TV Series")
        waitForDescription(series, substring = true)
        compose.onNodeWithContentDescription(series, substring = true).performClick()
        waitForText("Mine")
        compose.onNodeWithContentDescription(season, substring = true).performScrollTo().performClick()
        waitForText("Episode name", substring = true)
        node(row).performClick()
        waitForText("What happens in episode", substring = true)
    }

    private fun gone(description: String) = compose.waitUntil(5_000) {
        compose.onAllNodesWithContentDescription(description, substring = true).fetchSemanticsNodes().isEmpty()
    }

    @Test
    fun anEpisodeOpensFromItsSeasonWithItsDetails() {
        openEpisode("2. Episode name 1-2")
        waitForText("Episode name 1-2")
        waitForText("S1 · E2", substring = true)
        waitForText("What happens in episode 2.")
        waitForText("January 11, 2020", substring = true)
        // The breadcrumb is the season; Back returns to where the screen was opened from.
        waitForText("Season 1")
        compose.onAllNodesWithContentDescription("Back").onLast().performClick()
        waitForText("3. Episode name 1-3")
        assertTrue(exists("Mark season watched"))
    }

    @Test
    fun theSeasonNameOpensTheSeason() {
        openEpisode("2. Episode name 1-2")
        node("Season 1").performClick()
        waitForText("3. Episode name 1-3")
        waitForText("Mark season watched")
    }

    @Test
    fun anEpisodeIsMarkedAndUnmarkedOnItsScreen() {
        openEpisode("2. Episode name 1-2")
        node("Mark watched").performScrollTo().performClick()
        waitFor("the mark", 5_000) { "s1/1/2" in fake.watchedEpisodes }
        waitForText("Unmark")
        waitForText("Watched on", substring = true)
        node("Unmark").performClick()
        waitFor("the mark taken back", 5_000) { "s1/1/2" !in fake.watchedEpisodes }
        waitForText("Mark watched")
    }

    @Test
    fun anEpisodeNotAiredYetSaysWhenOnceAndHasNothingToMark() {
        openEpisode("3. Episode name 1-3", series = "Severance, Watching")
        waitForText("Airs January 1, 2099", substring = true)
        assertEquals(1, compose.onAllNodesWithText("Airs", substring = true).fetchSemanticsNodes().size)
        assertFalse(exists("Mark watched"))
        assertFalse(exists("Watched up to here"))
    }

    @Test
    fun anEpisodeCanMarkEverythingUpToIt() {
        openEpisode("2. Episode name 2-2", "Season 2,")
        node("Watched up to here").performScrollTo().performClick()
        waitFor("up to here", 5_000) { "s1/2/1" in fake.watchedEpisodes && "s1/2/2" in fake.watchedEpisodes }
        assertTrue("s1/2/3" !in fake.watchedEpisodes)
        waitForText("Unmark")
    }

    @Test
    fun theEpisodesAroundItLeadOnAcrossSeasons() {
        openEpisode("2. Episode name 1-2")
        // Within the season.
        waitForDescription("Previous episode: S1 E1")
        compose.onNodeWithContentDescription("Next episode: S1 E3").performScrollTo().performClick()
        waitForText("S1 · E3", substring = true)
        waitForText("What happens in episode 3.")
        // The season's last episode goes on into the next season's first, and back.
        waitForDescription("Next episode: S2 E1")
        compose.onNodeWithContentDescription("Next episode: S2 E1").performScrollTo().performClick()
        waitForText("S2 · E1", substring = true)
        waitForDescription("Previous episode: S1 E3")
        waitForDescription("Next episode: S2 E2")
        compose.onNodeWithContentDescription("Previous episode: S1 E3").performScrollTo().performClick()
        waitForText("S1 · E3", substring = true)
        waitForText("Season 1")
        // The next season's first episode comes once that season is read.
        waitForDescription("Next episode: S2 E1")
        compose.waitForIdle()
        // On to the last episode of the last season: it has no next; Back leaves for where the screen was opened from.
        compose.onNodeWithContentDescription("Next episode: S2 E1").performScrollTo().performClick()
        waitForText("S2 · E1", substring = true)
        compose.onNodeWithContentDescription("Next episode: S2 E2").performScrollTo().performClick()
        waitForText("S2 · E2", substring = true)
        compose.onNodeWithContentDescription("Next episode: S2 E3").performScrollTo().performClick()
        waitForText("S2 · E3", substring = true)
        waitForDescription("Previous episode: S2 E2")
        gone("Next episode")
        compose.onAllNodesWithContentDescription("Back").onLast().performClick()
        waitForText("2. Episode name 1-2")
    }

    @Test
    fun theFirstEpisodeHasNoPreviousAndSpecialsStayAmongThemselves() {
        openEpisode("1. Episode name 1-1")
        waitForDescription("Next episode: S1 E2")
        assertTrue(compose.onAllNodes(hasContentDescription("Previous episode", substring = true)).fetchSemanticsNodes().isEmpty())
        compose.onAllNodesWithContentDescription("Back").onLast().performClick()
        waitForText("Season 1")
        node("Specials").performClick()
        waitForText("1. Episode name 0-1")
        node("1. Episode name 0-1").performClick()
        waitForText("Specials · E1", substring = true)
        // Season 1's end is not before it, nor its start after it; and Specials have no "up to here".
        waitForText("What happens in episode 1.")
        waitFor("the people", 5_000) { fake.lastRequest("/api/series/s1/seasons/0/episodes/1/credits") != null }
        compose.waitForIdle()
        gone("Previous episode")
        gone("Next episode")
        assertFalse(exists("Watched up to here"))
    }

    @Test
    fun anEpisodeTheSeriesDoesntHaveSaysSo() {
        FakeFramepage.addSampleSeries(fake)
        val anna = fake.addAccount("anna@example.com")
        runBlocking {
            val session = app.container.session
            session.load()
            session.setServer(fake.url)
            val me = Account(
                anna.id, anna.email, anna.name, anna.role, anna.libraryTypes, anna.libraryTypesChosen,
                AccountPreferences(false),
            )
            session.signedIn(fake.url, fake.sessionFor(anna), me, anna.email)
        }
        val c = app.container
        val vm = EpisodeViewModel("s1", 1, 9, c.api, c.session, c.network, c.language, c.libraryChanges, c.episodeMarks)
        compose.setContent {
            CompositionLocalProvider(
                LocalAppContainer provides c,
                LocalShell provides ShellActions({}, {}, {}, {}),
            ) {
                EpisodeScreen(vm, onBack = {})
            }
        }
        waitForText("This series has no such episode.")
        assertFalse(exists("Mark watched"))
    }

    @Test
    fun withSeriesTurnedOffAnEpisodeHasNoTick() {
        val anna = fake.addAccount("anna@example.com")
        anna.libraryTypes = listOf("movie")
        anna.libraryTypesChosen = true
        fake.movies += FakeFramepage.sampleMovies()
        FakeFramepage.addSampleSeries(fake)
        launchSignedIn(anna)
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Far")
        waitForText("Fargo").performClick()
        waitForText("Series are turned off in your library.")
        compose.onNodeWithContentDescription("Season 1,", substring = true).performScrollTo().performClick()
        waitForText("Episode name", substring = true)
        node("1. Episode name 1-1").performClick()
        waitForText("What happens in episode 1.")
        waitForText("Series are turned off in your library.")
        assertFalse(exists("Mark watched"))
        assertEquals(emptySet<String>(), fake.watchedEpisodes)
    }
}
