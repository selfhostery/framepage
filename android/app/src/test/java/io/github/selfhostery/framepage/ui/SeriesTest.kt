package io.github.selfhostery.framepage.ui

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.isOn
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import io.github.selfhostery.framepage.testing.FakeFramepage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * Series: My series (the tick of the next episode with Undo, the filters),
 * the series page (the status, the rating, Up next), the season (one
 * episode, the whole season, up to here, the ones not aired yet), the offers
 * of Watched and Watching, and the ways there.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class SeriesTest : AppTestBase() {
    private fun status(id: String) = fake.movies.first { it.id == id }.status

    private fun signedIn() {
        val anna = fake.addAccount("anna@example.com")
        if (fake.movies.none { it.id == "s1" }) FakeFramepage.addSampleSeries(fake)
        launchInLibrary(anna)
    }

    private fun openMySeries(shown: String = "Dark, Watching") {
        signedIn()
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("TV Series")
        waitForDescription(shown, substring = true)
    }

    private fun openSeries(row: String) {
        openMySeries(row)
        compose.onNodeWithContentDescription(row, substring = true).performClick()
        waitForText("Mine")
    }

    private fun openSeason(series: String, season: String) {
        openSeries(series)
        compose.onNodeWithContentDescription(season, substring = true).performScrollTo().performClick()
        waitForText("Episode name", substring = true)
    }

    /** A row of the list is one node described by its title and more; its texts aren't separate nodes. */
    private fun gone(description: String) = compose.waitUntil(5_000) {
        compose.onAllNodesWithContentDescription(description, substring = true).fetchSemanticsNodes().isEmpty()
    }

    private fun tick(code: String) = compose.onNodeWithContentDescription("Watched: $code").also { it.performScrollTo() }

    @Test
    fun mySeriesNextEpisodeOpensItsPage() {
        // Severance is one episode further, so Dark has the only link to S1 E1.
        fake.watchedEpisodes += "s2/1/1"
        openMySeries()
        // Fargo (Paused) has an S1 E1 of its own.
        node("Watching  2").performClick()
        gone("Fargo,")
        waitForDescription("S1 E1: Episode name 1-1")
        compose.onNodeWithContentDescription("S1 E1: Episode name 1-1").performClick()
        waitForText("What happens in episode", substring = true)
    }

    @Test
    fun mySeriesTicksTheNextEpisodeWithUndo() {
        // Severance is one episode further, so Dark has the only "Mark S1 E1 watched" of Watching.
        fake.watchedEpisodes += "s2/1/1"
        openMySeries()
        node("Watching  2").performClick()
        gone("Fargo,")
        waitForDescription("Dark, Watching, 0 of 6 episodes")
        waitForDescription("S1 E1: Episode name 1-1")
        compose.onNodeWithContentDescription("Mark S1 E1 watched").performClick()
        waitForText("S1 E1 watched")
        waitForDescription("Dark, Watching, 1 of 6 episodes")
        waitForDescription("S1 E2: Episode name 1-2")
        assertTrue("s1/1/1" in fake.watchedEpisodes)

        node("Undo").performClick()
        waitFor("the mark taken back", 5_000) { "s1/1/1" !in fake.watchedEpisodes }
        waitForDescription("Dark, Watching, 0 of 6 episodes")
        waitForDescription("S1 E1: Episode name 1-1")
        assertEquals("watching", status("s1"))
    }

    @Test
    fun mySeriesFiltersByStatusAndSays() {
        openMySeries()
        waitForText("All  4")
        node("Paused  1").performClick()
        gone("Dark,")
        waitForDescription("Fargo, Paused, my rating 8", substring = true)
        assertEquals("paused", fake.lastRequest("/api/library")!!.url.queryParameter("status"))
        node("Dropped  0").performClick()
        waitForText("No series match these filters.")
        node("Show all").performClick()
        waitForDescription("Dark, Watching", substring = true)
        // A series up to date (its next episode not aired yet) has no tick.
        fake.watchedEpisodes += listOf("s2/1/1", "s2/1/2")
        node("Watching  2").performClick()
        waitForDescription("Severance, Watching, 2 of 2 episodes")
        waitForText("You’re up to date.")
    }

    @Test
    fun upNextOnTheSeriesPageOpensTheEpisode() {
        openSeries("Dark, Watching")
        compose.onNodeWithContentDescription("S1 E1: Episode name 1-1").performScrollTo().performClick()
        waitForText("What happens in episode", substring = true)
    }

    @Test
    fun theSeriesPageChangesTheStatusAndTheRatingAndMarksUpNext() {
        openSeries("Fargo, Paused")
        waitForText("2014– · TV-MA · 1 season · Example Network")
        compose.onNodeWithContentDescription("Status: Paused. Change").performScrollTo().performClick()
        choose("Watching")
        waitForDescription("Status: Watching. Change")
        waitFor("the status", 5_000) { status("s3") == "watching" }

        compose.onNodeWithContentDescription("My rating").performScrollTo().performTouchInput { click(Offset(width * 0.34f, centerY)) }
        waitFor("the rating", 5_000) { fake.movies.first { it.id == "s3" }.rating == 3.5 }
        waitForText("3.5/10")

        waitForDescription("S1 E1: Episode name 1-1")
        node("Mark S1 E1 watched").performScrollTo().performClick()
        waitForText("S1 E1 watched")
        waitForText("Mark S1 E2 watched")
        waitForDescription("1 of 2 episodes")
    }

    @Test
    fun aSeasonMarksAnEpisodeTheSeasonAndUpToHere() {
        openSeason("Dark, Watching", "Season 1,")
        tick("S1 E1").assertIsOff().performClick()
        tick("S1 E1").assertIsOn()
        waitFor("the mark", 5_000) { "s1/1/1" in fake.watchedEpisodes }
        waitForText("1 of 3 watched")

        node("Mark season watched").performClick()
        waitForText("Unmark season")
        waitFor("the season", 5_000) { (1..3).all { "s1/1/$it" in fake.watchedEpisodes } }

        node("Season 2").performClick()
        waitForText("0 of 3 watched")
        compose.onNodeWithContentDescription("More for S2 E2").performClick()
        waitForText("Watched up to here").performClick()
        waitFor("up to here", 5_000) { "s1/2/1" in fake.watchedEpisodes && "s1/2/2" in fake.watchedEpisodes }
        // The server has the marks before the app has its answer: the ticks are waited for.
        waitFor("the tick of S2 E2", 5_000) { compose.onAllNodes(hasContentDescription("Watched: S2 E2") and isOn()).fetchSemanticsNodes().isNotEmpty() }
        tick("S2 E2").assertIsOn()
        tick("S2 E3").assertIsOff()

        // An episode opens its own screen with its overview and its own tick.
        node("3. Episode name 2-3").performClick()
        waitForText("What happens in episode 3.")
        waitForText("Mark watched")
    }

    @Test
    fun anEpisodeNotAiredYetCantBeTicked() {
        openSeason("Severance, Watching", "Season 1,")
        waitForText("Airs January 1, 2099", substring = true)
        tick("S1 E3").assertIsNotEnabled()
        compose.onNodeWithContentDescription("More for S1 E3").assertIsNotEnabled()
        node("Mark season watched").performClick()
        waitFor("the season", 5_000) { "s2/1/2" in fake.watchedEpisodes }
        assertTrue("s2/1/3" !in fake.watchedEpisodes)
    }

    @Test
    fun theLastEpisodeOffersWatchedAndChangesNothingByItself() {
        for (s in 1..2) for (e in 1..3) if (s != 2 || e != 3) fake.watchedEpisodes += "s1/$s/$e"
        openSeason("Dark, Watching", "Season 2,")
        tick("S2 E3").performClick()
        waitForText("All episodes watched. Mark Dark as Watched?")
        assertEquals("watching", status("s1"))
        node("Mark watched").performClick()
        waitFor("Watched", 5_000) { status("s1") == "completed" }
    }

    @Test
    fun unmarkingAWatchedSeriesOffersWatching() {
        FakeFramepage.addSampleSeries(fake)
        fake.movies.replaceAll { if (it.id == "s1") it.copy(status = "completed") else it }
        for (s in 1..2) for (e in 1..3) fake.watchedEpisodes += "s1/$s/$e"
        openSeason("Dark, Watched", "Season 2,")
        tick("S2 E3").assertIsOn().performClick()
        waitForText("Not all episodes are watched now. Mark Dark as Watching?")
        assertEquals("completed", status("s1"))
        node("Mark watching").performClick()
        waitFor("Watching", 5_000) { status("s1") == "watching" }
    }

    @Test
    fun theNextEpisodeOfTheListOffersWatchedWithUndoBeside() {
        for (s in 1..2) for (e in 1..3) if (s != 2 || e != 3) fake.watchedEpisodes += "s1/$s/$e"
        openMySeries()
        compose.onNodeWithContentDescription("Mark S2 E3 watched").performClick()
        waitForText("All episodes watched. Mark Dark as Watched?")
        node("Undo").performClick()
        waitFor("the mark taken back", 5_000) { "s1/2/3" !in fake.watchedEpisodes }
        assertEquals("watching", status("s1"))
    }

    @Test
    fun searchOpensTheSeriesPageAndBackComesToTheResults() {
        signedIn()
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dar")
        waitForText("Dark").performClick()
        waitForText("Mine")
        waitForText("Seasons")
        waitForDescription("Specials, 2020 · 1 episode · 0 of 1 watched")
        compose.onNodeWithContentDescription("Back").performClick()
        waitForText("Dark")
    }

    @Test
    fun withoutTheServerThePageSaysSoAndTriesAgain() {
        openMySeries()
        app.serverDown = true
        compose.onNodeWithContentDescription("Lost, Plan to watch", substring = true).performClick()
        waitForText("Can’t reach your server")
        app.serverDown = false
        node("Try again").performClick()
        waitForText("Mine")
        waitForDescription("Status: Plan to watch. Change")
    }
}
