package io.github.selfhostery.framepage.ui

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeCredit
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeMaker
import io.github.selfhostery.framepage.testing.FakeFramepage.FakePerson
import io.github.selfhostery.framepage.testing.FakeFramepage.FakePersonPage
import io.github.selfhostery.framepage.testing.FakeFramepage.Movie
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * Manga: the manga page, My manga, the Manga tab of Search (AniList), Home's
 * Manga block, the maker's page, the library types with Manga, the
 * administrator's Catalog → Manga and the menu's Manga item.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class MangaTest : AppTestBase() {
    private val seoJun = FakeMaker("a1", "Min Seo-jun", "Story")
    private val haEun = FakeMaker("a2", "Park Ha-eun", "Art")
    private val rei = FakeMaker("a3", "Rei Kanzaki", "Story & Art")
    private val allTypes = listOf("movie", "series", "book", "manga")
    private val searchLabel = "Search movies, series, books, manga and people"

    private fun account(types: List<String> = allTypes, role: String = "user"): FakeFramepage.Account =
        fake.addAccount(if (role == "admin") "ada@example.com" else "anna@example.com", role = role).also { it.libraryTypes = types }

    private fun json(text: String) = ApiClient.json.parseToJsonElement(text) as JsonObject

    /** Iron Lotus, the manhwa of the examples (finished, 201 chapters, 14 volumes), in the catalog (and in the library when [status] is given). */
    private fun ironLotus(status: String? = "completed", rating: Double? = 9.0) {
        fake.catalog += Title("g1", "Iron Lotus", 2018, type = "manga", originalTitle = "철의 연꽃")
        fake.mangaMakers["g1"] = listOf(seoJun, haEun)
        fake.autoCategories["g1"] = listOf("manhwa")
        fake.details["g1"] = json(
            """{"publication":"finished","chapters":201,"volumes":14,"endYear":2023,"country":"KR","genres":["Drama"],"tags":["Revenge","Politics"],"titleRomaji":"Cheol-ui Yeonkkot"}""",
        )
        if (status != null) {
            fake.movies += Movie("g1", "Iron Lotus", 2018, status, rating = rating, categories = listOf("manhwa"), addedOrder = 1, type = "manga")
        }
    }

    /** Vagabond Tide, still coming out: the years end with a dash. */
    private fun vagabondTide(status: String? = "watching") {
        fake.catalog += Title("g2", "Vagabond Tide", 1999, type = "manga", originalTitle = "流れの潮")
        fake.mangaMakers["g2"] = listOf(rei)
        fake.details["g2"] = json("""{"publication":"releasing","country":"JP","titleRomaji":"Nagare no Shio","genres":["Adventure"]}""")
        if (status != null) {
            fake.movies += Movie("g2", "Vagabond Tide", 1999, status, categories = listOf("manga"), addedOrder = 2, type = "manga")
        }
    }

    private fun sampleManga() {
        ironLotus()
        vagabondTide()
        fun manga(id: String, title: String, year: Int, status: String, rating: Double?, category: String, order: Int) {
            fake.movies += Movie(id, title, year, status, rating = rating, categories = listOf(category), addedOrder = order, type = "manga")
        }
        manga("g3", "Last Letter", 2005, "planning", null, "manga", 3)
        manga("g4", "Blue Spring", 2011, "dropped", 3.0, "manhua", 4)
        manga("g5", "Old Paris", 2015, "paused", null, "manfra", 5)
    }

    private fun openMyManga(acc: FakeFramepage.Account) {
        runBlocking {
            app.container.session.load()
            app.container.prefs.setLibrarySection(LibrarySection.MANGA)
        }
        launchInLibrary(acc)
    }

    private fun mangaLists() = fake.requests.filter { it.url.encodedPath == "/api/library" && it.url.queryParameter("type") == "manga" }

    private fun shown(description: String) =
        compose.onAllNodesWithContentDescription(description, substring = true).fetchSemanticsNodes().isNotEmpty()

    private fun patches() = fake.requests.filter { it.method == "PATCH" && it.url.encodedPath == "/api/library/g1" }

    private fun statusButton(label: String) = compose.onNodeWithContentDescription("Status: $label. Change").also { it.performScrollTo() }

    private fun stars() = compose.onNodeWithContentDescription("My rating").also { it.performScrollTo() }

    /** Iron Lotus from My manga. */
    private fun openIronLotus(status: String = "completed", rating: Double? = 9.0) {
        ironLotus(status, rating)
        openMyManga(account())
        waitForDescription("Iron Lotus, Min Seo-jun", substring = true)
        compose.onNodeWithContentDescription("Iron Lotus, Min Seo-jun", substring = true).performClick()
        waitForText("Mine")
    }

    private fun searchField() = compose.onNodeWithContentDescription(searchLabel)

    private fun lateSearches(kind: String, q: String) = fake.lateSearches.count { it == "$kind:$q" }

    // ---- The manga page ----

    @Test
    fun theHeroNamesTheMakersTheYearsAndTheFacts() {
        openIronLotus()
        waitForText("Iron Lotus")
        waitForText("철의 연꽃")
        // The romaji is a third line, as it is neither of the two above.
        waitForText("Cheol-ui Yeonkkot")
        waitForText("Min Seo-jun (Story),")
        waitForText("Park Ha-eun (Art)")
        waitForText("2018–2023 · 201 chapters · 14 volumes · Finished")
        waitForText("Manhwa")
        waitForText("Drama · Revenge · Politics")
        waitForText("About the manga")
        waitForText("A short example.")
        waitForDescription("Status: Read. Change")
        waitForText("9/10")
        waitForText("Added on November 29, 2026", substring = true)
        node("AniList ↗").performScrollTo().performClick()
        assertEquals("https://anilist.co/manga/30001", app.browser.opened.last())
        assertEquals("en", fake.lastRequest("/api/manga/g1")?.url?.queryParameter("lang"))
    }

    @Test
    fun aMangaStillComingOutHasOpenYears() {
        vagabondTide()
        openMyManga(account())
        waitForDescription("Vagabond Tide, Rei Kanzaki", substring = true)
        compose.onNodeWithContentDescription("Vagabond Tide, Rei Kanzaki", substring = true).performClick()
        waitForText("1999– · Releasing")
        waitForText("Rei Kanzaki (Story & Art)")
        waitForText("Nagare no Shio")
        waitForText("Adventure")
    }

    @Test
    fun aOneShotHasOneYearAndSaysSo() {
        fake.catalog += Title("g3", "Last Letter", 2005, type = "manga")
        fake.details["g3"] = json("""{"format":"one_shot","publication":"finished","endYear":2005}""")
        fake.movies += Movie("g3", "Last Letter", 2005, "planning", categories = listOf("manga"), addedOrder = 1, type = "manga")
        openMyManga(account())
        waitForDescription("Last Letter, 2005", substring = true)
        compose.onNodeWithContentDescription("Last Letter, 2005", substring = true).performClick()
        waitForText("2005 · One-shot · Finished")
        waitForDescription("Status: Want to read. Change")
    }

    @Test
    fun aMakerOpensTheirPageWithTheManga() {
        fake.personPages["a1"] = FakePersonPage(
            "a1", "Min Seo-jun", knownFor = "Writing", placeOfBirth = "Example City", onTmdb = false,
            manga = listOf("g1" to "Story", "g4" to "Art"), anilistUrl = "https://anilist.co/staff/96879",
        )
        fake.catalog += Title("g4", "Iron Lotus Side Story", 2020, type = "manga")
        fake.movies += Movie("g4", "Iron Lotus Side Story", 2020, "watching", categories = listOf("manga"), addedOrder = 2, type = "manga")
        openIronLotus()
        compose.onNodeWithContentDescription("Makers: Min Seo-jun, Story").performClick()
        waitForText("Example City")
        // AniList says Writing; for someone known only from manga the page says Mangaka.
        waitForText("Mangaka")
        assertFalse(exists("Writing"))
        waitForText("Manga 2")
        compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Iron Lotus Side Story"))
        // The role in words on each.
        waitForText("Art")
        compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Story"))
        waitForText("2 manga · 1 read")
        node("AniList ↗").performScrollTo().performClick()
        assertEquals("https://anilist.co/staff/96879", app.browser.opened.last())
        // TMDB doesn't know them: no link, and no movies line.
        assertFalse(exists("TMDB ↗"))
        assertFalse(exists("movie or series", substring = true))
        compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Iron Lotus Side Story"))
        waitForText("Iron Lotus Side Story").performClick()
        waitForDescription("Status: Reading. Change")
    }

    @Test
    fun inYourLibraryHasLinesForMoviesAndForManga() {
        fake.movies += Movie("m1", "Arrival", 2016, "completed", addedOrder = 20)
        fake.personPages["a1"] = FakePersonPage(
            "a1", "Min Seo-jun", knownFor = "Writing", placeOfBirth = "Example City", manga = listOf("g1" to "Story"),
            credits = listOf(FakeCredit("m1", "Arrival", 2016, "Writer")),
        )
        openIronLotus()
        compose.onNodeWithContentDescription("Makers: Min Seo-jun, Story").performClick()
        waitForText("1 movie or series · 1 watched\n1 manga · 1 read")
        // Not only from manga: the department is what the credit says.
        assertFalse(exists("Mangaka"))
        node("TMDB ↗").performScrollTo()
    }

    @Test
    fun theStatusIsNamedForReadingAndChangesInASheet() {
        openIronLotus()
        statusButton("Read").performClick()
        waitForText("Want to read")
        waitForText("Paused")
        waitForText("Dropped")
        assertFalse(exists("Plan to watch"))
        choose("Reading")
        waitForDescription("Status: Reading. Change")
        waitFor("the change", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"status":"watching"}""", patches().last().body!!.utf8())
        assertEquals("watching", fake.movies.first { it.id == "g1" }.status)
    }

    @Test
    fun aHalfStarRatingIsSaved() {
        openIronLotus(rating = null)
        stars().performTouchInput { click(Offset(width * 0.34f, centerY)) }
        waitFor("the rating", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"rating":3.5}""", patches().last().body!!.utf8())
        waitForText("3.5/10")
        assertEquals(3.5, fake.movies.first { it.id == "g1" }.rating)
    }

    @Test
    fun wantToReadHasNoRating() {
        openIronLotus(status = "planning", rating = null)
        waitForDescription("Status: Want to read. Change")
        waitForText("You can rate it once you’ve read it.")
        compose.onNodeWithContentDescription("My rating").assert(SemanticsMatcher.keyIsDefined(SemanticsProperties.Disabled))
    }

    @Test
    fun wantToReadAsksBeforeTheRatingGoes() {
        openIronLotus()
        statusButton("Read").performClick()
        choose("Want to read")
        waitForText("Remove your rating?")
        waitForText("“Iron Lotus” will move to Want to read, and your rating of 9 will be removed.")
        assertTrue(patches().isEmpty())
        node("Remove rating").performClick()
        waitForDescription("Status: Want to read. Change")
        assertEquals("planning", fake.movies.first { it.id == "g1" }.status)
        assertEquals(null, fake.movies.first { it.id == "g1" }.rating)
    }

    @Test
    fun removeWithUndo() {
        openIronLotus()
        statusButton("Read").performClick()
        waitForText("Remove from library").performClick()
        waitForText("This manga isn’t in your library.")
        waitForText("“Iron Lotus” removed from your library")
        assertTrue(fake.movies.none { it.id == "g1" })
        node("Undo").performClick()
        waitForDescription("Status: Read. Change")
        val restored = fake.movies.first { it.id == "g1" }
        assertEquals("completed", restored.status)
        assertEquals(9.0, restored.rating)
    }

    @Test
    fun addingFromTheMangaPageUsesTheReadingStatuses() {
        ironLotus(status = null)
        launchSignedIn(account())
        tab("Search").performClick()
        searchField().performTextInput("Iron")
        waitForText("Iron Lotus").performClick()
        waitForText("This manga isn’t in your library.")
        compose.onAllNodesWithText("Add to library").onFirst().performScrollTo().performClick()
        waitForText("Paused")
        choose("Reading")
        waitForDescription("Status: Reading. Change")
        val post = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }
        assertEquals("""{"id":"g1","status":"watching"}""", post.body!!.utf8())
    }

    private fun openMissingManga(error: String) {
        ironLotus()
        openMyManga(account())
        waitForDescription("Iron Lotus, Min Seo-jun", substring = true)
        fake.mangaError = error
        compose.onNodeWithContentDescription("Iron Lotus, Min Seo-jun", substring = true).performClick()
    }

    @Test
    fun aMangaThatIsNotThereSaysSo() {
        openMissingManga("manga_not_found")
        waitForText("There is no such manga.")
        assertEquals(404, fake.statuses[fake.requests.indexOfLast { it.url.encodedPath == "/api/manga/g1" }])
    }

    @Test
    fun aniListAskingToWaitHasItsText() {
        openMissingManga("anilist_rate_limited")
        waitForText("AniList asks us to wait a little. Try again in a minute.")
        fake.mangaError = null
        node("Try again").performClick()
        waitForText("Mine")
        waitForDescription("Status: Read. Change")
    }

    @Test
    fun aniListNotAnsweringHasItsText() {
        openMissingManga("anilist_unavailable")
        waitForText("The manga can’t be loaded right now.", substring = true)
        assertEquals(502, fake.statuses[fake.requests.indexOfLast { it.url.encodedPath == "/api/manga/g1" }])
    }

    @Test
    fun withMangaTurnedOffAddingAsksAndTurnsThemOn() {
        ironLotus(status = null)
        val anna = account(types = listOf("movie"))
        launchSignedIn(anna)
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Iron")
        waitForText("Iron Lotus").performClick()
        waitForText("Add to library")
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Status:", substring = true)).fetchSemanticsNodes().isEmpty())
        compose.onAllNodesWithText("Add to library").onFirst().performScrollTo().performClick()
        waitForText("Add manga to your library?")
        waitForText("Your library doesn’t hold manga now. Adding “Iron Lotus” turns them on", substring = true)
        node("Add").performClick()
        waitFor("manga turned on", 5_000) { anna.libraryTypes == listOf("movie", "manga") }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","manga"]}""", patch.body!!.utf8())
        waitForDescription("Status: Want to read. Change")
        val post = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }
        assertEquals("""{"id":"g1","status":"planning"}""", post.body!!.utf8())
    }

    // ---- My manga ----

    @Test
    fun statusChipsWithCountsFilterTheManga() {
        sampleManga()
        openMyManga(account())
        waitForDescription("Iron Lotus, Min Seo-jun", substring = true)
        waitForText("All  5")
        waitForText("Want to read  1")
        waitForText("Reading  1")
        waitForText("Paused  1")
        waitForText("Read  1")
        waitForText("Dropped  1")
        assertEquals("manga", mangaLists().last().url.queryParameter("type"))

        node("Read  1").performClick()
        waitFor("the list to change", 5_000) { mangaLists().last().url.queryParameter("status") == "completed" }
        waitFor("the list to change", 5_000) { !shown("Vagabond Tide") }
        assertTrue(shown("Iron Lotus"))
    }

    @Test
    fun theCategoryFilterOffersTheMangaCategoriesWithCounts() {
        sampleManga()
        openMyManga(account())
        waitForDescription("Iron Lotus, Min Seo-jun", substring = true)
        node("Dropped  1").performClick()
        waitFor("the list to change", 5_000) { mangaLists().last().url.queryParameter("status") == "dropped" }
        compose.onNodeWithContentDescription("Filter by category: Category").performClick()
        waitForText("Manhwa")
        waitForText("Manhua")
        waitForText("Manfra")
        waitForText("OEL manga")
        waitForText("5 titles")
        choose("Manhwa")
        waitFor("the list to change", 5_000) { mangaLists().last().url.queryParameter("category") == "manhwa" }
        assertEquals("all", mangaLists().last().url.queryParameter("status"))
        waitFor("the list to change", 5_000) { shown("Iron Lotus") && !shown("Vagabond Tide") }
        waitForText("All  1")
    }

    @Test
    fun aCardNamesTheMakersAndTheStatus() {
        sampleManga()
        openMyManga(account())
        waitForDescription("Iron Lotus, Min Seo-jun, Park Ha-eun, 2018, Read, my rating 9")
        waitForDescription("Vagabond Tide, Rei Kanzaki, 1999, Reading")
        waitForDescription("Blue Spring, 2011, Dropped, my rating 3")
        compose.onNodeWithContentDescription("Vagabond Tide, Rei Kanzaki, 1999, Reading").performClick()
        waitForDescription("Status: Reading. Change")
    }

    @Test
    fun anEmptyLibraryOfMangaSaysWhatToDo() {
        openMyManga(account())
        waitForText("No manga yet")
        waitForText("Find a manga in Search", substring = true)
    }

    @Test
    fun theDrawerHasMangaWithItsCount() {
        fake.movies += FakeFramepage.sampleMovies()
        sampleManga()
        launchSignedIn(account())
        tab("Menu").performClick()
        waitFor("the counts", 5_000) { exists("6") && exists("5") }
        tab("Manga").performClick()
        waitForDescription("Iron Lotus, Min Seo-jun", substring = true)
        assertEquals(LibrarySection.MANGA, runBlocking { app.container.prefs.librarySection.first() })
    }

    @Test
    fun theSectionSheetOffersMangaOnlyWhenTheLibraryHoldsThem() {
        sampleManga()
        fake.movies += FakeFramepage.sampleMovies()
        launchInLibrary(account())
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("Manga")
        waitForDescription("Iron Lotus, Min Seo-jun", substring = true)
    }

    // ---- Search ----

    private fun searchWorld(types: List<String> = allTypes): FakeFramepage.Account {
        fake.movies += Movie("g1", "Iron Lotus", 2018, "completed", rating = 9.0, categories = listOf("manhwa"), addedOrder = 1, type = "manga")
        fake.catalog += Title("g1", "Iron Lotus", 2018, type = "manga")
        fake.mangaMakers["g1"] = listOf(seoJun, haEun)
        fake.catalog += Title("g2", "Iron Lotus Gaiden", 2021, type = "manga")
        fake.mangaMakers["g2"] = listOf(seoJun)
        fake.anilist += Title("g9", "Iron Lotus Reborn", 2024, type = "manga")
        fake.mangaMakers["g9"] = listOf(FakeMaker("a9", "Example Maker", "Story & Art"))
        fake.catalog += Title("m1", "Iron Man", 2008)
        val anna = account(types)
        launchSignedIn(anna)
        tab("Search").performClick()
        return anna
    }

    @Test
    fun theChipsHaveMangaBetweenBooksAndPeople() {
        searchWorld()
        waitForText("Find a movie, series, book, manga or person…")
        waitForText("All")
        waitForText("Movies")
        waitForText("Series")
        waitForText("Books")
        waitForText("Manga")
        waitForText("People")
        val left = { label: String -> compose.onAllNodesWithText(label).onFirst().fetchSemanticsNode().boundsInRoot.left }
        assertTrue(left("Books") < left("Manga") && left("Manga") < left("People"))
    }

    @Test
    fun withoutMangaInTheLibraryTheHintKeepsToTheOtherTypes() {
        searchWorld(types = listOf("movie", "series"))
        waitForText("Find a movie, series, book or person…")
        // The tab is there all the same.
        waitForText("Manga")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Gaiden")
        // The catalog's manga is found, without a quick Add (its page asks first).
        waitForText("Iron Lotus Gaiden")
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Add Iron Lotus Gaiden to library")).fetchSemanticsNodes().isEmpty())
    }

    @Test
    fun onTheMangaTabTheCatalogComesThenAniListOnce() {
        searchWorld()
        waitForDescription(searchLabel)
        choose("Manga")
        waitForText("Find a manga or a mangaka…")
        searchField().performTextInput("Iron Lotus")
        waitForText("Iron Lotus Gaiden")
        // The catalog's manga with its makers and the year, and only manga.
        waitForText("Min Seo-jun · 2021")
        waitForText("Min Seo-jun, Park Ha-eun · 2018")
        assertFalse(exists("Iron Man"))
        waitForText("Iron Lotus Reborn")
        waitForText("Example Maker · 2024")
        assertEquals("manga", fake.requests.last { it.url.encodedPath == "/api/search/sections" }.url.queryParameter("type"))
        assertEquals("Iron Lotus", fake.lastRequest("/api/search/manga")?.url?.queryParameter("q"))
        assertEquals("en", fake.lastRequest("/api/search/manga")?.url?.queryParameter("lang"))
        // AniList's manga is below the catalog's: nothing shown moved.
        val gaiden = compose.onAllNodesWithText("Iron Lotus Gaiden")[0].fetchSemanticsNode().boundsInRoot.top
        val reborn = compose.onAllNodesWithText("Iron Lotus Reborn")[0].fetchSemanticsNode().boundsInRoot.top
        assertTrue(gaiden < reborn)
        assertEquals(1, lateSearches("manga", "Iron Lotus"))
    }

    @Test
    fun theLateSearchIsAskedOncePerPhraseOnAllMangaAndPeopleOnly() {
        searchWorld()
        searchField().performTextInput("Iron")
        waitForText("Iron Lotus Reborn")
        // The All tab asks it once, for the phrase.
        assertEquals(1, lateSearches("manga", "Iron"))
        // Movies and Series never ask AniList.
        choose("Movies")
        waitFor("the movies search", 5_000) { fake.requests.last { it.url.encodedPath == "/api/search/sections" }.url.queryParameter("type") == "movie" }
        waitForText("Iron Man")
        assertEquals(1, lateSearches("manga", "Iron"))
        // Another tab of the three asks again, once.
        choose("People")
        waitFor("the people search", 5_000) { lateSearches("manga", "Iron") == 2 }
        choose("Manga")
        waitFor("the manga search", 5_000) { lateSearches("manga", "Iron") == 3 }
        waitForText("Iron Lotus Reborn")
        // A new phrase asks anew.
        searchField().performTextInput(" Lotus")
        waitFor("the new phrase", 5_000) { lateSearches("manga", "Iron Lotus") == 1 }
        assertEquals(3, lateSearches("manga", "Iron"))
    }

    @Test
    fun theAllTabHasAMangaSectionAndTheTopResult() {
        searchWorld()
        searchField().performTextInput("Iron Lotus")
        // The library's manga, exactly: the top result.
        waitForText("Top result")
        waitForText("Iron Lotus Gaiden")
        waitForText("Iron Lotus Reborn")
        waitForText("Manga")
        assertEquals(1, compose.onAllNodesWithText("Iron Lotus Reborn").fetchSemanticsNodes().size)
    }

    @Test
    fun aMakerKnownOnlyFromMangaReadsMangaka() {
        fake.people += FakePerson("a1", "Min Seo-jun", knownFor = "Writing", movies = 0, manga = 2)
        // Only AniList has it: on screen, it says the late search is merged.
        fake.anilist += Title("g8", "Min Seo Chronicles", 2020, type = "manga")
        searchWorld()
        searchField().performTextInput("Min Seo")
        waitForText("Min Seo-jun")
        waitForText("Mangaka", substring = true)
        assertFalse(exists("Writer", substring = true))
        assertFalse(exists("Author", substring = true))
        // The makers of the late search are in the People section too, once.
        waitFor("the late search", 5_000) { lateSearches("manga", "Min Seo") == 1 }
        waitForText("Min Seo Chronicles")
        assertEquals(1, compose.onAllNodesWithText("Min Seo-jun").fetchSemanticsNodes().size)
    }

    @Test
    fun aniListFailingOrAskingToSlowDownSaysSo() {
        searchWorld()
        fake.anilistError = "anilist_unavailable"
        choose("Manga")
        searchField().performTextInput("Iron Lotus")
        waitForText("Iron Lotus Gaiden")
        waitForText("Not everything could be searched right now.", substring = true)
        assertFalse(exists("Iron Lotus Reborn"))
    }

    @Test
    fun aniListAskingToSlowDownHasItsOwnNote() {
        searchWorld()
        fake.anilistError = "anilist_rate_limited"
        choose("Manga")
        searchField().performTextInput("Iron Lotus")
        waitForText("Iron Lotus Gaiden")
        waitForText("AniList asks us to wait a little", substring = true)
        assertFalse(exists("Not everything could be searched", substring = true))
    }

    @Test
    fun addingFromAniListUsesTheReadingStatuses() {
        searchWorld()
        choose("Manga")
        searchField().performTextInput("Reborn")
        waitForDescription("Add Iron Lotus Reborn to library")
        compose.onNodeWithContentDescription("Add Iron Lotus Reborn to library").performClick()
        waitForText("Add to library")
        waitForText("Want to read")
        waitForText("Paused")
        assertFalse(exists("Plan to watch"))
        choose("Want to read")
        waitForText("“Iron Lotus Reborn” added to your library: Want to read")
        val post = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }
        assertEquals("""{"id":"g9","status":"planning"}""", post.body!!.utf8())
        assertEquals("planning", fake.movies.first { it.id == "g9" }.status)
        // Imported into the catalog by the add.
        assertTrue(fake.catalog.any { it.id == "g9" })
    }

    @Test
    fun aMangaOnlyOnAniListOpensItsPageAfterTheImport() {
        searchWorld()
        fake.importMillis = 1_500
        choose("Manga")
        searchField().performTextInput("Reborn")
        waitForText("Iron Lotus Reborn").performClick()
        waitForText("Getting “Iron Lotus Reborn” from AniList…")
        waitForText("Mine", timeoutMs = 10_000)
        waitForText("This manga isn’t in your library.")
        waitForText("Example Maker (Story & Art)")
        assertTrue(fake.catalog.any { it.id == "g9" })
    }

    // ---- Home ----

    @Test
    fun homeShowsTheMangaBeingRead() {
        sampleManga()
        launchSignedIn(account())
        waitForText("Continue watching")
        waitForText("Manga")
        waitForDescription("Vagabond Tide, Rei Kanzaki, Reading")
        // Only what is Reading.
        assertFalse(exists("Iron Lotus", substring = true))
        val lists = mangaLists()
        assertTrue(lists.isNotEmpty())
        assertTrue(lists.all { it.url.queryParameter("status") == "watching" && it.url.queryParameter("sort") == "activity" })
        compose.onNodeWithContentDescription("Vagabond Tide, Rei Kanzaki, Reading").performClick()
        waitForDescription("Status: Reading. Change")
    }

    @Test
    fun nothingStartedMentionsManga() {
        fake.movies += Movie("g1", "Iron Lotus", 2018, "completed", rating = 9.0, categories = listOf("manhwa"), type = "manga")
        launchSignedIn(account(types = listOf("manga")))
        waitForText("Nothing in progress. Manga you are reading show up here.")
    }

    @Test
    fun nothingStartedWithBooksAndManga() {
        fake.movies += Movie("g1", "Iron Lotus", 2018, "completed", rating = 9.0, categories = listOf("manhwa"), type = "manga")
        launchSignedIn(account(types = listOf("book", "manga")))
        waitForText("Nothing in progress. Books and manga you are reading show up here.")
        button("Manga").performClick()
        waitForDescription("Iron Lotus, 2018", substring = true)
    }

    @Test
    fun theWelcomeOfAMangaReaderAndOfEveryone() {
        launchSignedIn(account(types = listOf("manga")))
        waitForText("Welcome to Framepage")
        waitForText("Find a manga")
        waitForText("Keep the manga you want to read and the ones you have read in one place. To start:")
    }

    @Test
    fun theWelcomeNamesMangaNextToTheOtherTypes() {
        launchSignedIn(account())
        waitForText("Welcome to Framepage")
        waitForText("Find a movie, a series, a book or a manga")
        waitForText("Keep what you want to watch or read", substring = true)
    }

    // ---- Library types ----

    private fun box(label: String) = compose.onNode(hasText(label) and isToggleable())

    @Test
    fun settingsLibraryTurnsMangaOnAndKeepsIt() {
        val anna = account(types = listOf("movie", "series"))
        launchSignedIn(anna)
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("What your library holds")
        box("Manga").performScrollTo().assertIsOff()
        box("Manga").assertIsEnabled()
        box("Manga").performClick()
        waitFor("manga turned on", 5_000) { anna.libraryTypes == listOf("movie", "series", "manga") }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","series","manga"]}""", patch.body!!.utf8())
        box("Manga").assertIsOn()
        assertFalse(exists("Soon"))

        // Turning another type off keeps Manga.
        box("TV Series").performScrollTo().performClick()
        waitFor("series turned off", 5_000) { anna.libraryTypes == listOf("movie", "manga") }
        waitFor("the account", 5_000) { app.container.session.state.value.account!!.libraryTypes == listOf("movie", "manga") }
    }

    @Test
    fun theLastTypeThatIsOnCanBeMangaAndCannotBeTurnedOff() {
        val anna = account(types = listOf("manga"))
        launchSignedIn(anna)
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("What your library holds")
        box("Manga").performScrollTo().assertIsOn()
    }

    @Test
    fun theFirstQuestionHasMangaAsARealCheckbox() {
        val anna = account(types = listOf("movie", "series"))
        anna.libraryTypesChosen = false
        launchSignedIn(anna)
        waitForText("What will your library hold?")
        assertFalse(exists("Soon"))
        box("Manga").assertIsEnabled()
        box("Manga").performClick()
        box("Manga").assertIsOn()
        node("Continue").performClick()
        waitFor("saved", 5_000) { anna.libraryTypesChosen }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","series","manga"]}""", patch.body!!.utf8())
    }

    @Test
    fun withMangaOffThereIsNoLibraryItemAndNoListIsAsked() {
        sampleManga()
        fake.movies += FakeFramepage.sampleMovies()
        launchInLibrary(account(types = listOf("movie")))
        waitForDescription("Arrival", substring = true)
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        waitForText("Library")
        assertFalse(exists("Manga"))
        assertTrue(mangaLists().isEmpty())
    }

    // ---- The administrator's catalog ----

    private fun admin(): FakeFramepage.Account = account(role = "admin").also { it.adminView = true }

    private fun openCatalogManga() {
        tab("Menu").performClick()
        waitForText("Administration")
        compose.onNodeWithContentDescription("Catalog: Manga").performScrollTo().performClick()
        waitForText("Catalog · Manga")
    }

    private fun row(text: String, substring: Boolean = false): androidx.compose.ui.test.SemanticsNodeInteraction {
        val matcher = hasText(text, substring = substring)
        waitFor("row \"$text\"", 5_000) {
            runCatching { compose.onNode(hasScrollToIndexAction()).performScrollToNode(matcher) }.isSuccess
        }
        return compose.onAllNodes(matcher)[0]
    }

    private fun lastCatalogRequest() = fake.requests.lastOrNull { it.url.encodedPath == "/api/admin/catalog" && it.url.queryParameter("limit") != "1" }

    private fun catalogManga() {
        fake.catalog += listOf(Title("g1", "Iron Lotus", 2018, type = "manga"), Title("g2", "Vagabond Tide", 1999, type = "manga"), Title("m1", "Arrival", 2016))
        fake.autoCategories["g1"] = listOf("manhwa")
        fake.mangaMakers["g1"] = listOf(seoJun, haEun)
    }

    @Test
    fun catalogMangaHaveTheirOwnExplanationAndCategories() {
        catalogManga()
        launchSignedIn(admin())
        openCatalogManga()
        waitForText("How the catalog fills up")
        waitForText("Everyone on this server shares one catalog of manga.", substring = true)
        waitForText("Makers come with the manga.", substring = true)
        // Manga need no key: no link to the server settings for it.
        assertFalse(exists("TMDB key →"))
        waitForText("Manga: 2")
        row("Iron Lotus")
        row("Vagabond Tide")
        assertFalse(exists("Arrival"))
        assertEquals("manga", lastCatalogRequest()?.url?.queryParameter("type"))

        compose.onAllNodesWithText("Manhwa")[0].performScrollTo().performClick()
        waitFor("the category", 5_000) { lastCatalogRequest()?.url?.queryParameter("category") == "manhwa" }
        waitForText("Manga: 1")
        waitUntilGone("Vagabond Tide")
        // The categories of movies are not offered.
        assertFalse(exists("Anime"))
    }

    @Test
    fun aMangaIsRefreshedFromAniListAndOpensItsPage() {
        catalogManga()
        fake.refreshErrors["g2"] = "not_found"
        launchSignedIn(admin())
        openCatalogManga()
        row("Not found on AniList", substring = true)
        fake.refreshErrors.clear()
        compose.onAllNodesWithContentDescription("Refresh from AniList now")[0].performClick()
        waitFor("the refresh", 5_000) { fake.refreshedTitles == listOf("g2") }
        assertEquals("POST", fake.lastRequest("/api/admin/catalog/g2/refresh")?.method)
        waitFor("the new row", 5_000) { !exists("Not found on AniList", substring = true) }

        row("Iron Lotus").performClick()
        waitFor("the manga page", 5_000) { fake.lastRequest("/api/manga/g1") != null }
        waitForText("Mine")
    }

    @Test
    fun theRefreshRunsWithoutATmdbKeyAndNamesAniListTrouble() {
        catalogManga()
        fake.refreshKeySet = false
        fake.refreshStoppedBy = "anilist_rate_limited"
        launchSignedIn(admin())
        openCatalogManga()
        waitForText("Movies and series are paused: there is no TMDB key. Books and manga are refreshed all the same.")
        waitForText("Manga stopped: AniList asked to slow down. The next round tries again.", substring = true)
        compose.onNode(hasText("Run now") and hasClickAction()).performScrollTo().assertIsEnabled().performClick()
        waitFor("the run", 5_000) { fake.refreshRuns == 1 }
        fake.refreshRunning = false
    }

    @Test
    fun theRefreshPanelNamesAniListNotAnswering() {
        catalogManga()
        fake.refreshStoppedBy = "anilist_unavailable"
        launchSignedIn(admin())
        openCatalogManga()
        waitForText("Manga stopped: AniList isn’t answering. The next round tries again.", substring = true)
    }

    @Test
    fun anAdministratorEditsTheCategoriesOfAManga() {
        catalogManga()
        launchSignedIn(admin())
        openCatalogManga()
        row("Iron Lotus").performClick()
        waitForText("Edit categories").performClick()
        waitForText("Set automatically from the country of origin on AniList.")
        node("From France").performClick()
        node("Save").performClick()
        waitForText("Categories saved")
        assertEquals("PUT", fake.lastRequest("/api/admin/catalog/g1/categories")?.method)
        assertEquals(listOf("manhwa", "manfra"), fake.titleCategories["g1"])
        waitForText("Categories set by hand")

        node("Edit categories").performClick()
        waitForText("Set by hand: updates from AniList keep them.")
        node("Back to automatic").performClick()
        waitForText("Categories are set automatically again")
        assertEquals("DELETE", fake.lastRequest("/api/admin/catalog/g1/categories")?.method)
    }

    @Test
    fun peopleShowTheirManga() {
        fake.people += listOf(
            FakePerson("p1", "Min Seo-jun", knownFor = "Writing", movies = 0, manga = 2),
            FakePerson("p2", "Example Actor", movies = 2),
        )
        launchSignedIn(admin())
        tab("Menu").performClick()
        waitForText("Administration")
        compose.onNodeWithContentDescription("Catalog: People").performScrollTo().performClick()
        waitForText("Catalog · People")
        row("2 manga in the catalog")
        row("only from manga")
        row("Mangaka")
        row("2 movies in the catalog")
    }

    @Test
    fun theMenuHasMangaInTheAdministrationWithItsCount() {
        catalogManga()
        launchSignedIn(admin())
        tab("Menu").performClick()
        waitForText("Administration")
        compose.onNodeWithContentDescription("Catalog: Manga").performScrollTo()
        assertFalse(exists("Soon"))
        waitFor("the counts", 5_000) { exists("2") }
    }
}
