package io.github.selfhostery.framepage.ui

import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.test.core.app.ApplicationProvider
import android.content.Context
import io.github.selfhostery.framepage.platform.appLanguageOf
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import io.github.selfhostery.framepage.testing.FakeLanguage
import io.github.selfhostery.framepage.ui.common.decimal
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.common.lowercaseFirst
import io.github.selfhostery.framepage.ui.people.jobsText
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import java.util.Locale

/** German, the app's third language: its texts on the narrowest phone, the API asked in German, German dates and numbers. */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "de-w320dp-h891dp-port")
class GermanTest : AppTestBase() {
    @Test
    fun theAppIsInGermanAndAsksTheServerInGerman() {
        app.language.tag = "de"
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed", rating = 9.0)
        fake.catalog += Title("m9", "Arrival of the Birds", 2019)
        launchSignedIn(anna)

        tab("Bibliothek").performClick()
        waitForDescription("Arrival", substring = true)
        val list = fake.requests.last { it.url.encodedPath == "/api/library" && it.url.queryParameter("lang") != null }
        assertEquals("de", list.url.queryParameter("lang"))

        tab("Suche").performClick()
        compose.onNodeWithContentDescription("Filme, Serien, Bücher und Personen suchen").performTextInput("Arriv")
        waitForText("Arrival of the Birds")
        assertEquals("de", fake.lastRequest("/api/search/sections")?.url?.queryParameter("lang"))

        tab("Menü").performClick()
        waitForText("Einstellungen").performClick()
        waitForText("Sprache & Design")
        waitForText("Deutsch")
    }

    @Test
    fun theSeasonButtonFitsTheNarrowPhone() {
        app.language.tag = "de"
        val anna = fake.addAccount("anna@example.com")
        FakeFramepage.addSampleSeries(fake)
        launchSignedIn(anna)
        tab("Bibliothek").performClick()
        compose.onNodeWithContentDescription("Filme, Bereich der Bibliothek wechseln").performClick()
        choose("Serien")
        waitForDescription("Dark, Schaue ich", substring = true)
        compose.onNodeWithContentDescription("Dark, Schaue ich", substring = true).performClick()
        waitForText("Meins")
        compose.onNodeWithContentDescription("Staffel 1,", substring = true).performScrollTo().performClick()
        waitForText("Episode name", substring = true)
        node("Ganze Staffel gesehen").performClick()
        waitForText("Als ungesehen markieren")
        // On one line, inside the screen.
        val label = node("Als ungesehen markieren")
        val layouts = mutableListOf<TextLayoutResult>()
        label.fetchSemanticsNode().config[SemanticsActions.GetTextLayoutResult].action?.invoke(layouts)
        assertEquals(1, layouts.single().lineCount)
        val screen = compose.onAllNodes(isRoot())[0].fetchSemanticsNode().boundsInRoot
        assertTrue(label.fetchSemanticsNode().boundsInRoot.right <= screen.right)
    }

    @Test
    fun germanIsChosenInSettings() {
        launchSignedIn(fake.addAccount("anna@example.com"))
        tab("Menü").performClick()
        waitForText("Einstellungen").performClick()
        // The phone is German: the system default says so.
        waitForText("Systemstandard (Deutsch)")
        node("Sprache").performClick()
        choose("English")
        assertEquals("en", app.language.tag)
        node("Sprache").performClick()
        waitForText("Русский")
        choose("Deutsch")
        assertEquals("de", app.language.tag)
    }

    @Test
    fun theLanguageOfTheApiFollowsTheApp() {
        assertEquals("de", appLanguageOf("de"))
        assertEquals("ru", appLanguageOf("ru"))
        assertEquals("en", appLanguageOf("en"))
        // A language the app doesn't have: English, as its texts.
        assertEquals("en", appLanguageOf("fr"))
        assertEquals("en", appLanguageOf(null))
        assertEquals("de", FakeLanguage("de").current())
    }

    @Test
    fun datesNumbersAndJobsTheGermanWay() {
        assertEquals("12. März 2025", longDate("2025-03-12", Locale.GERMAN))
        assertEquals("8,4", decimal(8.4, Locale.GERMAN))
        // German nouns keep their capital inside a line.
        assertEquals("Folge 3 abhaken", lowercaseFirst("Folge 3 abhaken", Locale.GERMAN))
        assertEquals("tick episode 3", lowercaseFirst("Tick episode 3", Locale.ENGLISH))
        val res = ApplicationProvider.getApplicationContext<Context>().resources
        assertEquals("Regie, Drehbuch, Produktion", jobsText(res, listOf("Director", "Screenplay", "Producer")))
    }
}
