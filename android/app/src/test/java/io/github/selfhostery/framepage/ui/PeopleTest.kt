package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performScrollTo
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeCredit
import io.github.selfhostery.framepage.testing.FakeFramepage.FakePersonPage
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * People: Cast & crew on the movie page (Main, Cast and Crew with its
 * departments), the full list of a movie and of a series, a person's page
 * (the facts, the biography, the filmography with the user's statuses, a
 * movie opened from it), the import of a person on the first open, its
 * errors.
 */
/**
 * Clicks by the node's click action: the block's tabs, chips and cards sit in
 * rows inside the scrolled page, where a touch can land on something else.
 */
private fun SemanticsNodeInteraction.tap() = performSemanticsAction(SemanticsActions.OnClick)

@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class PeopleTest : AppTestBase() {
    private fun json(text: String) = ApiClient.json.parseToJsonElement(text).jsonObject

    private fun person(id: String, name: String) = """{ "id": "$id", "name": "$name", "profilePath": null }"""

    /** Arrival with two actors and the director on its page, three actors and four crew in its full lists. */
    private fun arrivalCredits() {
        fake.details["m1"] = json(
            """
            {
              "cast": [
                { "person": ${person("a1", "Example Lead")}, "character": "Louise Banks" },
                { "person": ${person("a2", "Example Partner")}, "character": "Ian Donnelly" }
              ],
              "makers": [
                { "person": ${person("d1", "Example Director")}, "jobs": ["Director"] },
                { "person": ${person("w1", "Example Writer")}, "jobs": ["Screenplay"] }
              ],
              "castCount": 3,
              "crewCount": 4
            }
            """,
        )
        fake.credits["m1"] = json(
            """
            {
              "cast": [
                { "person": ${person("a1", "Example Lead")}, "character": "Louise Banks" },
                { "person": ${person("a2", "Example Partner")}, "character": "Ian Donnelly" },
                { "person": ${person("a3", "Example Colonel")}, "character": "Colonel Weber" }
              ],
              "departments": [
                { "department": "Directing", "people": [{ "person": ${person("d1", "Example Director")}, "jobs": ["Director"] }] },
                { "department": "Writing", "people": [
                  { "person": ${person("w1", "Example Writer")}, "jobs": ["Screenplay"] },
                  { "person": ${person("w2", "Example Novelist")}, "jobs": ["Novel"] }
                ] },
                { "department": "Sound", "people": [{ "person": ${person("c1", "Example Composer")}, "jobs": ["Original Music Composer"] }] }
              ]
            }
            """,
        )
    }

    /** Arrival, in the library as Watched, opened from Library. */
    private fun openArrival() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed", addedOrder = 1)
        launchInLibrary(anna)
        waitForDescription("Arrival, 2016", substring = true)
        compose.onNodeWithContentDescription("Arrival, 2016", substring = true).performClick()
        waitForText("Mine")
    }

    private fun director() = FakePersonPage(
        "d1", "Example Director",
        knownFor = "Directing",
        originalName = "Example Director Original",
        birthday = "1970-07-30",
        placeOfBirth = "Example City",
        biography = "A long example biography. ".repeat(40) + "The end of it.",
        imdbId = "nm0000001",
        credits = listOf(
            FakeCredit("m1", "Arrival", 2016, "Director"),
            FakeCredit("m9", "Example Future", 2027, "Director", jobs = listOf("Director", "Screenplay")),
            FakeCredit("m10", "Example Short", null, "Actor", character = "Himself"),
        ),
    )

    @Test
    fun theMoviePageHasCastAndCrewWithTabs() {
        arrivalCredits()
        openArrival()
        waitForText("Cast & crew").performScrollTo()
        waitForText("7 credits")
        // Main: the director first, then the actors, and the way to all of them.
        waitForText("Example Director")
        waitForText("Director")
        waitForText("Louise Banks")
        waitForText("All 7 →")
        assertFalse(exists("Example Writer"))
        // The full lists are asked for only when a tab needs them.
        assertNull(fake.lastRequest("/api/movies/m1/credits"))

        tab("Cast 3").performScrollTo().tap()
        waitForText("Colonel Weber")
        waitForText("All 3 actors →")
        assertEquals("en", fake.lastRequest("/api/movies/m1/credits")?.url?.queryParameter("lang"))

        tab("Crew 4").performScrollTo().tap()
        // Key: the key crew that came with the movie.
        waitForText("Example Writer")
        waitForText("Screenplay")
        waitForText("All crew: 4 →")
        node("Writing 2").performScrollTo().tap()
        waitForText("Example Novelist")
        waitForText("Novel")
        node("Sound and music 1").performScrollTo().tap()
        waitForText("Composer")
        assertEquals(1, fake.requests.count { it.url.encodedPath == "/api/movies/m1/credits" })
    }

    @Test
    fun theFullListOfAMovieOpensAPerson() {
        arrivalCredits()
        fake.personPages["w2"] = FakePersonPage("w2", "Example Novelist", knownFor = "Writing", credits = listOf(FakeCredit("m1", "Arrival", 2016, "Novel")))
        openArrival()
        waitForText("Full cast and crew →").performScrollTo().performClick()
        waitForText("Cast and crew")
        waitForText("Arrival (2016)")
        waitForText("Colonel Weber")
        tab("Crew 4").performClick()
        waitForText("WRITING")
        waitForText("SOUND AND MUSIC")
        waitForText("Composer")
        waitForText("Example Novelist").performClick()
        waitForText("Novel 1")
        waitForText("Writing")
        // Back to the list, then to the movie.
        compose.onNodeWithContentDescription("Back").performClick()
        waitForText("Cast and crew")
    }

    @Test
    fun aPersonsPage() {
        arrivalCredits()
        fake.personPages["d1"] = director()
        fake.tmdb += Title("m9", "Example Future", 2027)
        openArrival()
        waitForText("Example Director").performScrollTo().tap()
        waitForText("Example Director Original · Directing")
        waitForText(longDate("1970-07-30", java.util.Locale.getDefault()) + " (", substring = true)
        waitForText("Example City")
        // Arrival is in the library as Watched.
        waitForText("1 movie or series · 1 watched")
        // A long biography is cut, with the rest on a tap.
        node("Show all").performScrollTo().performClick()
        waitForText("Show less")
        node("TMDB ↗").performScrollTo().performClick()
        assertEquals("https://www.themoviedb.org/person/525", app.browser.opened.last())
        node("IMDb ↗").performClick()
        assertEquals("https://www.imdb.com/name/nm0000001/", app.browser.opened.last())

        // The filmography by job: the user's status on what is in the library.
        // The page is a lazy list: rows below the screen are made when scrolled to.
        val page = compose.onNode(hasScrollToIndexAction())
        page.performScrollToNode(hasText("Director 2"))
        page.performScrollToNode(hasText("Director, screenplay"))
        page.performScrollToNode(hasText("Watched"))
        page.performScrollToNode(hasText("Himself"))
        waitForText("Actor 1")
        waitForText("—")

        // A movie the catalog doesn't have yet opens in the app and is imported there.
        page.performScrollToNode(hasText("Example Future"))
        waitForText("Example Future").tap()
        waitForText("This movie isn’t in your library.")
        assertTrue(fake.catalog.any { it.id == "m9" })
    }

    @Test
    fun aPersonNotInTheCatalogIsImportedOnTheFirstOpen() {
        arrivalCredits()
        fake.tmdbPersonPages["a3"] = FakePersonPage("a3", "Example Colonel", placeOfBirth = "Example Town", credits = listOf(FakeCredit("m1", "Arrival", 2016, character = "Colonel Weber")))
        fake.tmdbDown = true
        openArrival()
        waitForText("Full cast and crew →").performScrollTo().performClick()
        waitForText("Example Colonel").performClick()
        waitForText("The person can’t be loaded right now. Try again in a minute; if that doesn’t help, tell the server’s administrator.")

        fake.tmdbDown = false
        fake.importMillis = 1_500
        button("Try again").performClick()
        waitForText("Loading the person…")
        waitForText("Example Town", timeoutMs = 10_000)
        waitForText("Colonel Weber")
        assertTrue(fake.personPages.containsKey("a3"))
    }

    @Test
    fun noSuchPerson() {
        arrivalCredits()
        openArrival()
        waitForText("Louise Banks").performScrollTo().tap()
        waitForText("There is no such person.")
        assertFalse(exists("Try again"))
    }

    @Test
    fun theFullListFailsWithTryAgain() {
        arrivalCredits()
        fake.creditsFailWith = 500
        openArrival()
        waitForText("Full cast and crew →").performScrollTo().performClick()
        waitForText("Something went wrong", substring = true)
        fake.creditsFailWith = null
        button("Try again").performClick()
        waitForText("Colonel Weber")
    }

    @Test
    fun aSeriesHasCastAndCrewAndItsFullList() {
        FakeFramepage.addSampleSeries(fake)
        fake.details["s1"] = json(
            """
            {
              "cast": [{ "person": ${person("a7", "Example Teen")}, "character": "Jonas Kahnwald", "episodes": 26 }],
              "makers": [{ "person": ${person("c7", "Example Creator")}, "jobs": ["Creator"] }],
              "castCount": 1,
              "crewCount": 1
            }
            """,
        )
        fake.credits["s1"] = json(
            """
            {
              "cast": [{ "person": ${person("a7", "Example Teen")}, "character": "Jonas Kahnwald", "episodes": 26 }],
              "departments": [{ "department": "Writing", "people": [{ "person": ${person("c7", "Example Creator")}, "jobs": ["Creator", "Writer"] }] }]
            }
            """,
        )
        fake.personPages["a7"] = FakePersonPage("a7", "Example Teen", placeOfBirth = "Example Village")
        val anna = fake.addAccount("anna@example.com")
        launchInLibrary(anna)
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("TV Series")
        waitForDescription("Dark, Watching", substring = true)
        compose.onNodeWithContentDescription("Dark, Watching", substring = true).performClick()
        waitForText("Mine")
        // Cast & crew as on the movie page: the creator leads Main.
        waitForText("Cast & crew").performScrollTo()
        waitForText("2 credits")
        waitForText("Example Creator")
        waitForText("Creator")
        waitForText("Jonas Kahnwald · 26 episodes")
        assertNull(fake.lastRequest("/api/series/s1/credits"))
        tab("Crew 1").performScrollTo().tap()
        waitForText("Writing 1").performScrollTo().tap()
        waitForText("Creator, writer")

        waitForText("Full cast and crew →").performScrollTo().performClick()
        waitForText("Dark (2017)")
        waitForText("Jonas Kahnwald · 26 episodes")
        tab("Crew 1").performClick()
        waitForText("WRITING")
        tab("Cast 1").performClick()
        waitForText("Example Teen").performClick()
        waitForText("Example Village")
        waitForText("No movies or series listed for this person.")
        // The block's lists and the full list's screen each asked once.
        assertEquals(2, fake.requests.count { it.url.encodedPath == "/api/series/s1/credits" })
    }

    /** Dark (a series of the library) opened on its season [season], with the people of season 1 and its episode 1 in place. */
    private fun openDarkSeason(season: String = "Season 1,") {
        FakeFramepage.addSampleSeries(fake)
        fake.seasonDetails["s1/1"] = json(
            """
            {
              "cast": [{ "person": ${person("a7", "Example Teen")}, "character": "Jonas Kahnwald", "episodes": 3 }],
              "makers": [{ "person": ${person("c8", "Example Composer")}, "jobs": ["Original Music Composer"] }],
              "castCount": 1,
              "crewCount": 2
            }
            """,
        )
        fake.seasonCredits["s1/1"] = json(
            """
            {
              "cast": [{ "person": ${person("a7", "Example Teen")}, "character": "Jonas Kahnwald", "episodes": 3 }],
              "departments": [{ "department": "Directing", "people": [{ "person": ${person("d2", "Example Season Director")}, "jobs": ["Director"] }] }]
            }
            """,
        )
        fake.episodeCredits["s1/1/1"] = json(
            """
            {
              "cast": [{ "person": ${person("a7", "Example Teen")}, "character": "Jonas Kahnwald", "episodes": 3 }],
              "guestStars": [{ "person": ${person("g1", "Example Guest")}, "character": "Detective Ricken" }],
              "makers": [
                { "person": ${person("d2", "Example Episode Director")}, "jobs": ["Director"] },
                { "person": ${person("w3", "Example Episode Writer")}, "jobs": ["Writer", "Teleplay"] },
                { "person": ${person("w4", "Example Second Writer")}, "jobs": ["Screenplay"] },
                { "person": ${person("p3", "Example Camera Person")}, "jobs": ["Director of Photography"] }
              ],
              "departments": [{ "department": "Directing", "people": [{ "person": ${person("d2", "Example Episode Director")}, "jobs": ["Director"] }] }]
            }
            """,
        )
        fake.personPages["g1"] = FakePersonPage("g1", "Example Guest", placeOfBirth = "Guest Town")
        fake.personPages["a7"] = FakePersonPage("a7", "Example Teen")
        val anna = fake.addAccount("anna@example.com")
        launchInLibrary(anna)
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("TV Series")
        waitForDescription("Dark, Watching", substring = true)
        compose.onNodeWithContentDescription("Dark, Watching", substring = true).performClick()
        waitForText("Mine")
        compose.onNodeWithContentDescription(season, substring = true).performScrollTo().performClick()
        waitForText("Episode name", substring = true)
    }

    private fun scrollSeasonTo(text: String) {
        // The season's list, not the row of cards inside it.
        compose.onNode(hasScrollToIndexAction() and SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange)).performScrollToNode(hasText(text))
    }

    @Test
    fun aSeasonHasCastAndCrewAndItsFullList() {
        openDarkSeason()
        scrollSeasonTo("Cast & crew")
        waitForText("3 credits")
        waitForText("Jonas Kahnwald · 3 episodes")
        waitForText("Example Composer")
        scrollSeasonTo("Full cast and crew →")
        waitForText("Full cast and crew →").performClick()
        waitForText("Cast and crew")
        waitForText("Dark · Season 1")
        waitForText("Jonas Kahnwald · 3 episodes")
        assertEquals("en", fake.lastRequest("/api/series/s1/seasons/1/credits")?.url?.queryParameter("lang"))
        tab("Crew 1").performClick()
        waitForText("DIRECTING")
        waitForText("Example Season Director")
        // The series' own list is a different request.
        assertNull(fake.lastRequest("/api/series/s1/credits"))
        tab("Cast 1").performClick()
        waitForText("Example Teen").performClick()
        waitForText("No movies or series listed for this person.", timeoutMs = 10_000)
    }

    @Test
    fun specialsWithoutPeopleHaveNoCastAndCrew() {
        openDarkSeason()
        scrollSeasonTo("Cast & crew")
        node("Specials").performClick()
        waitForText("1. Episode name 0-1")
        assertFalse(exists("Cast & crew"))
    }

    @Test
    fun aSeasonWithoutItsListSaysSo() {
        // Counted people, but the full list has none yet: only the link to it shows, and the list says so.
        fake.seasonDetails["s1/2"] = json("""{ "castCount": 1, "crewCount": 0 }""")
        openDarkSeason("Season 2,")
        scrollSeasonTo("All cast and crew →")
        waitForText("All cast and crew →").performClick()
        waitForText("There is no cast or crew list for this season yet.")
    }

    @Test
    fun anEpisodeShowsItsMakersAndItsGuestStarsInCastAndCrew() {
        openDarkSeason()
        waitForText("1. Episode name 1-1").performClick()
        waitForText("Directed by")
        waitForText("Example Episode Writer")
        waitForText("Example Second Writer")
        // Not the other crew, and no empty "Story by".
        assertFalse(exists("Example Camera Person"))
        assertFalse(exists("Story by"))
        assertEquals("en", fake.lastRequest("/api/series/s1/seasons/1/episodes/1/credits")?.url?.queryParameter("lang"))
        // Cast & crew: the director first, then the guest star, then the season's cast.
        waitForText("3 credits")
        waitForText("Detective Ricken · Guest star")
        waitForText("Jonas Kahnwald · 3 episodes")
        waitForText("Example Guest").tap()
        waitForText("Guest Town")
    }

    @Test
    fun anEpisodesFullListHasItsGuestStarsAndItsCast() {
        openDarkSeason()
        waitForText("1. Episode name 1-1").performClick()
        waitForText("Full cast and crew →").performScrollTo().performClick()
        waitForText("Dark · S1 E1")
        waitForText("Detective Ricken · Guest star")
        waitForText("Jonas Kahnwald · 3 episodes")
        tab("Crew 1").performClick()
        waitForText("DIRECTING")
    }

    @Test
    fun anEpisodeWithoutItsPeopleStillShowsItsDetails() {
        openDarkSeason()
        fake.creditsFailWith = 500
        waitForText("1. Episode name 1-1").performClick()
        waitForText("What happens in episode 1.")
        waitFor("the request", 5_000) { fake.lastRequest("/api/series/s1/seasons/1/episodes/1/credits") != null }
        assertFalse(exists("Directed by"))
        assertFalse(exists("Cast & crew"))
    }

    @Test
    fun aPersonsSeriesOpenTheSeriesPageAndMoviesTheMovieScreen() {
        FakeFramepage.addSampleSeries(fake)
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed", addedOrder = 1)
        fake.details["s1"] = json(
            """
            {
              "cast": [{ "person": ${person("a7", "Example Teen")}, "character": "Jonas Kahnwald", "episodes": 26 }],
              "makers": [],
              "castCount": 1,
              "crewCount": 0
            }
            """,
        )
        fake.personPages["a7"] = FakePersonPage(
            "a7", "Example Teen",
            credits = listOf(
                FakeCredit("s1", "Dark", 2017, character = "Jonas Kahnwald", type = "series", episodes = 19, seasons = 2),
                FakeCredit("s9", "Example Sitcom", 2009, character = "Andy", type = "series", episodes = 46),
                FakeCredit("m1", "Arrival", 2016, character = "Himself"),
            ),
        )
        val anna = fake.addAccount("anna@example.com")
        launchInLibrary(anna)
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("TV Series")
        waitForDescription("Dark, Watching", substring = true)
        compose.onNodeWithContentDescription("Dark, Watching", substring = true).performClick()
        waitForText("Mine")
        waitForText("Example Teen").performScrollTo().tap()
        // Dark (watching) and Arrival (watched) are in the library.
        waitForText("2 movies and series · 1 watched")
        val page = compose.onNode(hasScrollToIndexAction())
        page.performScrollToNode(hasText("19 episodes · 2 seasons"))
        // Seasons are known only for a series of the catalog.
        page.performScrollToNode(hasText("46 episodes"))
        assertTrue(exists("Series"))

        // A movie opens the movie screen ...
        page.performScrollToNode(hasText("Arrival"))
        waitForText("Arrival").tap()
        waitForText("Mine")
        compose.onNodeWithContentDescription("Back").performClick()
        // ... a series the series page, with its seasons.
        page.performScrollToNode(hasText("Dark"))
        waitForText("Dark").tap()
        waitForText("Seasons")
    }
}
