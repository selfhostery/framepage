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
import androidx.compose.ui.test.hasScrollToIndexAction
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeAuthor
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeCredit
import io.github.selfhostery.framepage.testing.FakeFramepage.FakePerson
import io.github.selfhostery.framepage.testing.FakeFramepage.FakePersonPage
import io.github.selfhostery.framepage.testing.FakeFramepage.Movie
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonArray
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
 * Books: the book page, My books, the Books tab of Search (Open Library),
 * Home's Books block, the author's page, the library types with Books, the
 * administrator's Catalog → Books and the menu's Books item.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class BooksTest : AppTestBase() {
    private val herbert = FakeAuthor("a1", "Frank Herbert")
    private val allTypes = listOf("movie", "series", "book")

    private fun account(types: List<String> = allTypes, role: String = "user"): FakeFramepage.Account =
        fake.addAccount(if (role == "admin") "ada@example.com" else "anna@example.com", role = role).also { it.libraryTypes = types }

    /** Dune, the book of the examples, in the catalog (and in the library when [status] is given). */
    private fun dune(status: String? = "completed", rating: Double? = 9.0) {
        fake.catalog += Title("b1", "Dune", 1965, type = "book")
        fake.bookAuthors["b1"] = listOf(herbert)
        fake.details["b1"] = buildJsonObject {
            put("subjects", JsonArray(listOf(JsonPrimitive("Science fiction"), JsonPrimitive("Deserts"))))
        }
        if (status != null) {
            fake.movies += Movie("b1", "Dune", 1965, status, rating = rating, categories = listOf("fiction"), addedOrder = 1, type = "book")
        }
    }

    private fun sampleBooks() {
        fun book(id: String, title: String, year: Int, status: String, rating: Double?, category: String, author: String, order: Int) {
            fake.movies += Movie(id, title, year, status, rating = rating, categories = listOf(category), addedOrder = order, type = "book")
            fake.bookAuthors[id] = listOf(FakeAuthor("au$order", author))
        }
        book("b1", "Dune", 1965, "completed", 9.0, "fiction", "Frank Herbert", 1)
        book("b2", "Sapiens", 2011, "watching", null, "non_fiction", "Yuval Harari", 2)
        book("b3", "Hyouka", 2001, "planning", null, "light_novel", "Honobu Yonezawa", 3)
        book("b4", "Ulysses", 1922, "dropped", 2.5, "fiction", "James Joyce", 4)
        book("b5", "Emma", 1815, "paused", null, "fiction", "Jane Austen", 5)
    }

    /** Opens Library on the Books section (kept on the phone). */
    private fun openMyBooks(acc: FakeFramepage.Account) {
        runBlocking {
            app.container.session.load()
            app.container.prefs.setLibrarySection(LibrarySection.BOOKS)
        }
        launchInLibrary(acc)
    }

    private fun bookLists() = fake.requests.filter { it.url.encodedPath == "/api/library" && it.url.queryParameter("type") == "book" }

    private fun shown(description: String) =
        compose.onAllNodesWithContentDescription(description, substring = true).fetchSemanticsNodes().isNotEmpty()

    private fun patches() = fake.requests.filter { it.method == "PATCH" && it.url.encodedPath == "/api/library/b1" }

    private fun statusButton(label: String) = compose.onNodeWithContentDescription("Status: $label. Change").also { it.performScrollTo() }

    private fun stars() = compose.onNodeWithContentDescription("My rating").also { it.performScrollTo() }

    /** Dune from My books. */
    private fun openDune(status: String = "completed", rating: Double? = 9.0) {
        dune(status, rating)
        openMyBooks(account())
        waitForDescription("Dune, Frank Herbert", substring = true)
        compose.onNodeWithContentDescription("Dune, Frank Herbert", substring = true).performClick()
        waitForText("Mine")
    }

    // ---- The book page ----

    @Test
    fun theHeroAndTheBlocksBelowIt() {
        openDune()
        waitForText("Dune")
        waitForText("Frank Herbert")
        waitForText("1965")
        waitForText("Fiction")
        waitForText("Science fiction · Deserts")
        waitForText("About the book")
        waitForText("A short example.")
        waitForDescription("Status: Read. Change")
        waitForText("9/10")
        waitForText("Added on November 29, 2026", substring = true)
        node("Open on Open Library").performScrollTo().performClick()
        assertEquals("https://openlibrary.org/works/OLb1W", app.browser.opened.last())
        assertEquals("en", fake.lastRequest("/api/books/b1")?.url?.queryParameter("lang"))
    }

    @Test
    fun anAuthorOpensTheirPage() {
        fake.personPages["a1"] = FakePersonPage("a1", "Frank Herbert", knownFor = "Writing", bookIds = listOf("b1"))
        openDune()
        compose.onNodeWithContentDescription("Authors: Frank Herbert").performClick()
        waitFor("the person's page", 5_000) { fake.lastRequest("/api/people/a1") != null }
        waitForText("Books 1")
    }

    @Test
    fun theStatusIsNamedForReadingAndChangesInASheet() {
        openDune()
        statusButton("Read").performClick()
        waitForText("Want to read")
        waitForText("Paused")
        waitForText("Dropped")
        assertFalse(exists("Plan to watch"))
        choose("Reading")
        waitForDescription("Status: Reading. Change")
        waitFor("the change", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"status":"watching"}""", patches().last().body!!.utf8())
        assertEquals("watching", fake.movies.first { it.id == "b1" }.status)
    }

    @Test
    fun aHalfStarRatingIsSaved() {
        openDune(rating = null)
        stars().performTouchInput { click(Offset(width * 0.34f, centerY)) }
        waitFor("the rating", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"rating":3.5}""", patches().last().body!!.utf8())
        waitForText("3.5/10")
        assertEquals(3.5, fake.movies.first { it.id == "b1" }.rating)
    }

    @Test
    fun wantToReadHasNoRating() {
        openDune(status = "planning", rating = null)
        waitForDescription("Status: Want to read. Change")
        waitForText("You can rate it once you’ve read it.")
        compose.onNodeWithContentDescription("My rating").assert(SemanticsMatcher.keyIsDefined(SemanticsProperties.Disabled))
        assertFalse(exists("Clear"))
    }

    @Test
    fun wantToReadAsksBeforeTheRatingGoes() {
        openDune()
        statusButton("Read").performClick()
        choose("Want to read")
        waitForText("Remove your rating?")
        waitForText("“Dune” will move to Want to read, and your rating of 9 will be removed.")
        assertTrue(patches().isEmpty())
        node("Remove rating").performClick()
        waitForDescription("Status: Want to read. Change")
        waitForText("You can rate it once you’ve read it.")
        // The page changes at once; the server's answer can come a moment later.
        waitFor("the status and rating saved", 5_000) {
            fake.movies.first { it.id == "b1" }.let { it.status == "planning" && it.rating == null }
        }
    }

    @Test
    fun removeWithUndo() {
        openDune()
        statusButton("Read").performClick()
        waitForText("Remove from library").performClick()
        waitForText("This book isn’t in your library.")
        waitForText("“Dune” removed from your library")
        assertTrue(fake.movies.none { it.id == "b1" })
        node("Undo").performClick()
        waitForDescription("Status: Read. Change")
        val restored = fake.movies.first { it.id == "b1" }
        assertEquals("completed", restored.status)
        assertEquals(9.0, restored.rating)
        assertEquals("""{"status":"completed","rating":9.0,"addedAt":"2026-11-29T14:20:07Z"}""", fake.lastRequest("/api/library/b1/restore")!!.body!!.utf8())
    }

    @Test
    fun addingFromTheBookPageUsesTheBookStatuses() {
        dune(status = null)
        val anna = account()
        launchSignedIn(anna)
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dun")
        waitForText("Dune").performClick()
        waitForText("This book isn’t in your library.")
        compose.onAllNodesWithText("Add to library").onFirst().performScrollTo().performClick()
        waitForText("Paused")
        choose("Reading")
        waitForDescription("Status: Reading. Change")
        val post = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }
        assertEquals("""{"id":"b1","status":"watching"}""", post.body!!.utf8())
    }

    private fun openMissingBook(error: String) {
        dune()
        openMyBooks(account())
        waitForDescription("Dune, Frank Herbert", substring = true)
        fake.bookError = error
        compose.onNodeWithContentDescription("Dune, Frank Herbert", substring = true).performClick()
    }

    @Test
    fun aBookThatIsNotThereSaysSo() {
        openMissingBook("book_not_found")
        waitForText("There is no such book.")
        assertEquals(404, fake.statuses[fake.requests.indexOfLast { it.url.encodedPath == "/api/books/b1" }])
    }

    @Test
    fun openLibraryAskingToWaitHasItsText() {
        openMissingBook("openlibrary_rate_limited")
        waitForText("Open Library asks us to wait a little. Try again in a minute.")
        fake.bookError = null
        node("Try again").performClick()
        waitForText("Mine")
        waitForDescription("Status: Read. Change")
    }

    @Test
    fun openLibraryNotAnsweringHasItsText() {
        openMissingBook("openlibrary_unavailable")
        waitForText("The book can’t be loaded right now.", substring = true)
        assertEquals(502, fake.statuses[fake.requests.indexOfLast { it.url.encodedPath == "/api/books/b1" }])
    }

    @Test
    fun withBooksTurnedOffAddingAsksAndTurnsThemOn() {
        dune(status = null)
        val anna = account(types = listOf("movie"))
        launchSignedIn(anna)
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dun")
        waitForText("Dune").performClick()
        waitForText("Add to library")
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Status:", substring = true)).fetchSemanticsNodes().isEmpty())
        compose.onAllNodesWithText("Add to library").onFirst().performScrollTo().performClick()
        waitForText("Add books to your library?")
        waitForText("Your library doesn’t hold books now. Adding “Dune” turns them on", substring = true)
        node("Add").performClick()
        waitFor("books turned on", 5_000) { anna.libraryTypes == listOf("movie", "book") }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","book"]}""", patch.body!!.utf8())
        waitForDescription("Status: Want to read. Change")
        val post = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }
        assertEquals("""{"id":"b1","status":"planning"}""", post.body!!.utf8())
        waitForText("“Dune” added to your library", substring = true)
    }

    // ---- My books ----

    @Test
    fun statusChipsWithCountsFilterTheBooks() {
        sampleBooks()
        openMyBooks(account())
        waitForDescription("Dune, Frank Herbert", substring = true)
        waitForText("All  5")
        waitForText("Want to read  1")
        waitForText("Reading  1")
        waitForText("Paused  1")
        waitForText("Read  1")
        waitForText("Dropped  1")
        assertEquals("book", bookLists().last().url.queryParameter("type"))

        node("Read  1").performClick()
        waitFor("the list to change", 5_000) { bookLists().last().url.queryParameter("status") == "completed" }
        waitFor("the list to change", 5_000) { !shown("Sapiens") }
        assertTrue(shown("Dune"))
    }

    @Test
    fun theCategoryFilterOffersTheBookCategoriesWithCounts() {
        sampleBooks()
        openMyBooks(account())
        waitForDescription("Dune, Frank Herbert", substring = true)
        node("Dropped  1").performClick()
        waitFor("the list to change", 5_000) { bookLists().last().url.queryParameter("status") == "dropped" }
        compose.onNodeWithContentDescription("Filter by category: Category").performClick()
        waitForText("Fiction")
        waitForText("Non-fiction")
        waitForText("Light novel")
        waitForText("3 titles")
        choose("Non-fiction")
        waitFor("the list to change", 5_000) { bookLists().last().url.queryParameter("category") == "non_fiction" }
        assertEquals("all", bookLists().last().url.queryParameter("status"))
        waitFor("the list to change", 5_000) { shown("Sapiens") && !shown("Dune") }
        waitForText("All  1")
    }

    @Test
    fun aCardNamesTheAuthorsAndTheStatus() {
        sampleBooks()
        openMyBooks(account())
        waitForDescription("Dune, Frank Herbert, 1965, Read, my rating 9")
        waitForDescription("Sapiens, Yuval Harari, 2011, Reading")
        waitForDescription("Ulysses, James Joyce, 1922, Dropped, my rating 2.5")
        compose.onNodeWithContentDescription("Sapiens, Yuval Harari, 2011, Reading").performClick()
        waitForDescription("Status: Reading. Change")
    }

    @Test
    fun theDrawerHasBooksWithTheirCount() {
        fake.movies += FakeFramepage.sampleMovies()
        sampleBooks()
        launchSignedIn(account())
        tab("Menu").performClick()
        waitFor("the counts", 5_000) { exists("6") && exists("5") }
        tab("Books").performClick()
        waitForDescription("Dune, Frank Herbert", substring = true)
        assertEquals(LibrarySection.BOOKS, runBlocking { app.container.prefs.librarySection.first() })
        assertTrue(fake.requests.any { it.url.encodedPath == "/api/library" && it.url.queryParameter("type") == "book" && it.url.queryParameter("status") == null })
    }

    @Test
    fun theSectionSheetOffersBooksOnlyWhenTheLibraryHoldsThem() {
        sampleBooks()
        fake.movies += FakeFramepage.sampleMovies()
        launchInLibrary(account())
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("Books")
        waitForDescription("Dune, Frank Herbert", substring = true)
    }

    // ---- Search ----

    private fun searchWorld(types: List<String> = allTypes): FakeFramepage.Account {
        fake.movies += Movie("b1", "Dune", 1965, "completed", rating = 9.0, categories = listOf("fiction"), addedOrder = 1, type = "book")
        fake.bookAuthors["b1"] = listOf(herbert)
        fake.catalog += Title("b2", "Dune Messiah", 1969, type = "book")
        fake.bookAuthors["b2"] = listOf(herbert)
        fake.openLibrary += Title("b9", "Dune Prophecy", 2024, type = "book")
        fake.bookAuthors["b9"] = listOf(FakeAuthor("a9", "Example Writer"))
        fake.catalog += Title("m1", "Dune: Part Two", 2024)
        fake.tmdb += Title("t1", "Dune Documentary", 2000)
        val anna = account(types)
        launchSignedIn(anna)
        tab("Search").performClick()
        return anna
    }

    private fun searches(path: String) = fake.requests.filter { it.url.encodedPath == path }

    @Test
    fun theBooksTabIsThereEvenWhenTheLibraryHoldsNoBooks() {
        searchWorld(types = listOf("movie", "series"))
        waitForSearchHint()
        waitForText("Books")
        waitForText("People")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Messiah")
        // The catalog's book is found, without a quick Add (its page asks first).
        waitForText("Dune Messiah")
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Add Dune Messiah to library")).fetchSemanticsNodes().isEmpty())
    }

    @Test
    fun onTheBooksTabTheCatalogComesThenOpenLibrary() {
        searchWorld()
        waitForDescription("Search movies, series, books and people")
        choose("Books")
        waitForSearchHint()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dune")
        waitForText("Dune Messiah")
        // The catalog's book with its authors, and only books.
        waitForText("Frank Herbert · 1965")
        assertFalse(exists("Dune: Part Two"))
        waitForText("Dune Prophecy")
        waitForText("Example Writer · 2024")
        assertEquals("book", searches("/api/search/sections").last().url.queryParameter("type"))
        assertEquals("Dune", searches("/api/search/books").last().url.queryParameter("q"))
        assertEquals("en", searches("/api/search/books").last().url.queryParameter("lang"))
        // Open Library's book is below the catalog's: nothing shown moved.
        val messiah = compose.onAllNodesWithText("Dune Messiah")[0].fetchSemanticsNode().boundsInRoot.top
        val prophecy = compose.onAllNodesWithText("Dune Prophecy")[0].fetchSemanticsNode().boundsInRoot.top
        assertTrue(messiah < prophecy)
    }

    @Test
    fun theAllTabShowsTheTopResultAndASectionPerType() {
        searchWorld()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dune")
        // "Dune" is the library's book, exactly: the top result.
        waitForText("Top result")
        waitForText("Dune Documentary")
        waitForText("Dune Messiah")
        // One search of the books for the phrase.
        waitFor("the books search", 5_000) { searches("/api/search/books").size == 1 }
        assertEquals(1, compose.onAllNodesWithText("Dune Messiah").fetchSemanticsNodes().size)
    }

    @Test
    fun openLibraryCanBeNotAnswering() {
        searchWorld()
        fake.openLibraryError = "openlibrary_unavailable"
        choose("Books")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dune")
        waitForText("Dune Messiah")
        // The screen says the search was partial once Open Library's failure came.
        waitForText("Not everything could be searched right now.", substring = true)
        assertTrue(searches("/api/search/books").isNotEmpty())
        assertFalse(exists("Dune Prophecy"))
    }

    @Test
    fun openLibraryAskingToSlowDownSaysSo() {
        searchWorld()
        fake.openLibraryError = "openlibrary_rate_limited"
        choose("Books")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dune")
        waitForText("Dune Messiah")
        waitForText("Open Library asks us to wait a little", substring = true)
        assertFalse(exists("Not everything could be searched", substring = true))
    }

    @Test
    fun addingFromOpenLibraryUsesTheBookStatuses() {
        searchWorld()
        choose("Books")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Prophecy")
        waitForDescription("Add Dune Prophecy to library")
        compose.onNodeWithContentDescription("Add Dune Prophecy to library").performClick()
        waitForText("Add to library")
        waitForText("Want to read")
        waitForText("Paused")
        assertFalse(exists("Plan to watch"))
        choose("Want to read")
        waitForText("“Dune Prophecy” added to your library: Want to read")
        val post = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }
        assertEquals("""{"id":"b9","status":"planning"}""", post.body!!.utf8())
        assertEquals("planning", fake.movies.first { it.id == "b9" }.status)
        // Imported into the catalog by the add.
        assertTrue(fake.catalog.any { it.id == "b9" })
    }

    @Test
    fun aBookOnlyOnOpenLibraryOpensItsPageAfterTheImport() {
        searchWorld()
        fake.importMillis = 1_500
        choose("Books")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Prophecy")
        waitForText("Dune Prophecy").performClick()
        waitForText("Getting “Dune Prophecy” from Open Library…")
        waitForText("Mine", timeoutMs = 10_000)
        waitForText("This book isn’t in your library.")
        assertTrue(fake.catalog.any { it.id == "b9" })
    }

    // ---- Home ----

    @Test
    fun homeShowsTheBookBeingRead() {
        sampleBooks()
        launchSignedIn(account())
        waitForText("Continue watching")
        waitForDescription("Sapiens, Yuval Harari, Reading")
        // Only what is Reading.
        assertFalse(exists("Dune", substring = true))
        val lists = bookLists()
        assertTrue(lists.isNotEmpty())
        assertTrue(lists.all { it.url.queryParameter("status") == "watching" && it.url.queryParameter("sort") == "activity" })
        compose.onNodeWithContentDescription("Sapiens, Yuval Harari, Reading").performClick()
        waitForDescription("Status: Reading. Change")
    }

    @Test
    fun nothingStartedMentionsBooks() {
        fake.movies += Movie("b1", "Dune", 1965, "completed", rating = 9.0, categories = listOf("fiction"), type = "book")
        fake.bookAuthors["b1"] = listOf(herbert)
        launchSignedIn(account(types = listOf("book")))
        waitForText("Nothing in progress. Books you are reading show up here.")
    }

    @Test
    fun nothingStartedWithBooksAndOtherTypes() {
        fake.movies += Movie("b1", "Dune", 1965, "completed", rating = 9.0, categories = listOf("fiction"), type = "book")
        launchSignedIn(account())
        waitForText("Nothing in progress. What you are watching or reading shows up here", substring = true)
        button("Books").performClick()
        waitForDescription("Dune, 1965", substring = true)
    }

    @Test
    fun theWelcomeOfAReaderAndOfEveryone() {
        launchSignedIn(account(types = listOf("book")))
        waitForText("Welcome to Framepage")
        waitForText("Find a book")
        waitForText("Keep the books you want to read and the ones you have read in one place. To start:")
    }

    @Test
    fun theWelcomeNamesBooksNextToTheOtherTypes() {
        launchSignedIn(account())
        waitForText("Welcome to Framepage")
        waitForText("Find a movie, a series or a book")
        waitForText("Keep what you want to watch or read", substring = true)
    }

    // ---- The author's page ----

    private fun openAuthor(page: FakePersonPage) {
        fake.personPages[page.id] = page
        sampleBooks()
        fake.bookAuthors["b1"] = listOf(herbert)
        fake.catalog += Title("b1", "Dune", 1965, type = "book")
        launchSignedIn(account())
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dun")
        waitForText("Dune").performClick()
        waitForDescription("Status: Read. Change")
        compose.onNodeWithContentDescription("Authors: Frank Herbert").performClick()
        waitForText("Example City")
    }

    @Test
    fun anAuthorKnownOnlyFromBooks() {
        openAuthor(
            FakePersonPage(
                "a1", "Frank Herbert", knownFor = "Writing", placeOfBirth = "Example City",
                bookIds = listOf("b1", "b3"), openLibraryUrl = "https://openlibrary.org/authors/OL1A", onTmdb = false,
            ),
        )
        // Open Library says Writing; for someone known only from books the page says Author.
        waitForText("Author")
        assertFalse(exists("Writing"))
        waitForText("Books 2")
        // The newest first: Hyouka (2001) after Dune (1965)? No: newest first.
        compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Hyouka"))
        compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Dune"))
        waitForText("2 books · 1 read")
        node("Open Library ↗").performScrollTo().performClick()
        assertEquals("https://openlibrary.org/authors/OL1A", app.browser.opened.last())
        // TMDB doesn't know them: no link.
        assertFalse(exists("TMDB ↗"))
        assertFalse(exists("1 movie or series", substring = true))
    }

    @Test
    fun anAuthorsBookWithItsStatusOpensItsPage() {
        openAuthor(FakePersonPage("a1", "Frank Herbert", knownFor = "Writing", placeOfBirth = "Example City", bookIds = listOf("b1"), onTmdb = false))
        compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Read"))
        waitForText("Dune").performClick()
        waitForDescription("Status: Read. Change")
    }

    @Test
    fun inYourLibraryHasTwoLinesForMoviesAndBooks() {
        fake.movies += Movie("m1", "Arrival", 2016, "completed", addedOrder = 20)
        openAuthor(
            FakePersonPage(
                "a1", "Frank Herbert", knownFor = "Writing", placeOfBirth = "Example City",
                bookIds = listOf("b1", "b3"),
                credits = listOf(FakeCredit("m1", "Arrival", 2016, "Writer")),
            ),
        )
        waitForText("1 movie or series · 1 watched\n2 books · 1 read")
        // Not only from books: the department is what the credit says.
        assertFalse(exists("Author"))
        node("TMDB ↗").performScrollTo()
    }

    // ---- Library types ----

    private fun box(label: String) = compose.onNode(hasText(label) and isToggleable())

    @Test
    fun settingsLibraryTurnsBooksOnAndKeepsThem() {
        val anna = account(types = listOf("movie", "series"))
        launchSignedIn(anna)
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("What your library holds")
        box("Books").performScrollTo().assertIsOff()
        box("Books").assertIsEnabled()
        box("Books").performClick()
        waitFor("books turned on", 5_000) { anna.libraryTypes == allTypes }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","series","book"]}""", patch.body!!.utf8())
        box("Books").assertIsOn()

        // Turning another type off keeps Books.
        box("TV Series").performScrollTo().performClick()
        waitFor("series turned off", 5_000) { anna.libraryTypes == listOf("movie", "book") }
        val second = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","book"]}""", second.body!!.utf8())
        waitFor("the account", 5_000) { app.container.session.state.value.account!!.libraryTypes == listOf("movie", "book") }
    }

    @Test
    fun theFirstQuestionHasBooksAsARealCheckbox() {
        val anna = account(types = listOf("movie", "series"))
        anna.libraryTypesChosen = false
        launchSignedIn(anna)
        waitForText("What will your library hold?")
        // Manga is a real checkbox too, and nothing is "Soon".
        assertFalse(exists("Soon"))
        box("Manga").assertIsEnabled()
        box("Manga").assertIsOff()
        box("Books").assertIsEnabled()
        box("Books").performClick()
        box("Books").assertIsOn()
        node("Continue").performClick()
        waitFor("saved", 5_000) { anna.libraryTypesChosen }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","series","book"]}""", patch.body!!.utf8())
        assertEquals(allTypes, anna.libraryTypes)
    }

    // ---- The administrator's catalog ----

    private fun admin(): FakeFramepage.Account = account(role = "admin").also { it.adminView = true }

    private fun openCatalogBooks() {
        tab("Menu").performClick()
        waitForText("Administration")
        compose.onNodeWithContentDescription("Catalog: Books").performScrollTo().performClick()
        waitForText("Catalog · Books")
    }

    private fun row(text: String, substring: Boolean = false): androidx.compose.ui.test.SemanticsNodeInteraction {
        val matcher = hasText(text, substring = substring)
        waitFor("row \"$text\"", 5_000) {
            runCatching { compose.onNode(hasScrollToIndexAction()).performScrollToNode(matcher) }.isSuccess
        }
        return compose.onAllNodes(matcher)[0]
    }

    private fun lastCatalogRequest() = fake.requests.lastOrNull { it.url.encodedPath == "/api/admin/catalog" && it.url.queryParameter("limit") != "1" }

    private fun catalogBooks() {
        fake.catalog += listOf(Title("b1", "Dune", 1965, type = "book"), Title("b2", "Sapiens", 2011, type = "book"), Title("m1", "Arrival", 2016))
        fake.autoCategories["b2"] = listOf("non_fiction")
        fake.bookAuthors["b1"] = listOf(herbert)
    }

    @Test
    fun catalogBooksHaveTheirOwnExplanationAndCategories() {
        catalogBooks()
        launchSignedIn(admin())
        openCatalogBooks()
        waitForText("How the catalog fills up")
        waitForText("Everyone on this server shares one catalog of books.", substring = true)
        // Books need no key: no link to the server settings for it.
        assertFalse(exists("How the catalog fills up →"))
        waitForText("Books: 2")
        row("Dune")
        row("Sapiens")
        assertFalse(exists("Arrival"))
        assertEquals("book", lastCatalogRequest()?.url?.queryParameter("type"))

        compose.onAllNodesWithText("Non-fiction")[0].performScrollTo().performClick()
        waitFor("the category", 5_000) { lastCatalogRequest()?.url?.queryParameter("category") == "non_fiction" }
        waitForText("Books: 1")
        waitUntilGone("Dune")
        // The categories of movies are not offered.
        assertFalse(exists("Anime"))
    }

    @Test
    fun aBookIsRefreshedFromOpenLibraryAndOpensItsPage() {
        catalogBooks()
        fake.refreshErrors["b2"] = "not_found"
        launchSignedIn(admin())
        openCatalogBooks()
        row("Not found on Open Library", substring = true)
        fake.refreshErrors.clear()
        compose.onAllNodesWithContentDescription("Refresh from Open Library now")[0].performClick()
        waitFor("the refresh", 5_000) { fake.refreshedTitles == listOf("b2") }
        assertEquals("POST", fake.lastRequest("/api/admin/catalog/b2/refresh")?.method)
        waitFor("the new row", 5_000) { !exists("Not found on Open Library", substring = true) }

        row("Dune").performClick()
        waitFor("the book page", 5_000) { fake.lastRequest("/api/books/b1") != null }
        waitForText("Mine")
    }

    @Test
    fun theRefreshRunsWithoutATmdbKeyBecauseBooksNeedNone() {
        catalogBooks()
        fake.refreshKeySet = false
        launchSignedIn(admin())
        openCatalogBooks()
        waitForText("Movies and series are paused: there is no TMDB key. Books and manga are refreshed all the same.")
        // The last round shows all the same.
        waitForText("37 refreshed", substring = true)
        compose.onNode(hasText("Run now") and hasClickAction()).performScrollTo().assertIsEnabled().performClick()
        waitFor("the run", 5_000) { fake.refreshRuns == 1 }
        waitForText("The refresh has started")
        fake.refreshRunning = false
    }

    @Test
    fun anAdministratorEditsTheCategoriesOfABook() {
        catalogBooks()
        launchSignedIn(admin())
        openCatalogBooks()
        row("Dune").performClick()
        waitForText("Edit categories").performClick()
        waitForText("Set automatically from the book’s subjects on Open Library.")
        node("Japanese illustrated short novels").performClick()
        node("Save").performClick()
        waitForText("Categories saved")
        assertEquals("PUT", fake.lastRequest("/api/admin/catalog/b1/categories")?.method)
        assertEquals(listOf("fiction", "light_novel"), fake.titleCategories["b1"])
        waitForText("Categories set by hand")

        node("Edit categories").performClick()
        waitForText("Set by hand: updates from Open Library keep them.")
        node("Back to automatic").performClick()
        waitForText("Categories are set automatically again")
        assertEquals("DELETE", fake.lastRequest("/api/admin/catalog/b1/categories")?.method)
    }

    @Test
    fun peopleShowTheirBooks() {
        fake.people += listOf(
            FakePerson("p1", "Frank Herbert", knownFor = "Writing", movies = 0, books = 2),
            FakePerson("p2", "Example Actor", movies = 2),
        )
        launchSignedIn(admin())
        tab("Menu").performClick()
        waitForText("Administration")
        compose.onNodeWithContentDescription("Catalog: People").performScrollTo().performClick()
        waitForText("Catalog · People")
        row("2 books in the catalog")
        row("only from books")
        row("Author")
        row("2 movies in the catalog")
        row("only from credits", substring = true).let { }
    }

    @Test
    fun theMenuHasBooksInTheAdministrationToo() {
        catalogBooks()
        launchSignedIn(admin())
        tab("Menu").performClick()
        waitForText("Administration")
        compose.onNodeWithContentDescription("Catalog: Books").performScrollTo()
        waitFor("the counts", 5_000) { exists("2") }
    }
}
