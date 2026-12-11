package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.testing.newPassword
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** Connecting to a server and signing in, with every error the screens tell apart. */
@RunWith(RobolectricTestRunner::class)
class SignInTest : AppTestBase() {
    private fun field(label: String) = compose.onNode(hasSetTextAction() and hasText(label))

    private fun connect(address: String = fake.url.toString()) {
        waitForText("Connect to your Framepage")
        field("Server address").performTextReplacement(address)
        node("Continue").performClick()
    }

    private fun signIn(email: String, password: String) {
        field("E-mail").performTextReplacement(email)
        field("Password").performTextReplacement(password)
        compose.onAllNodesWithText("Sign in")[1].performClick()
    }

    @Test
    fun connectsSignsInAndShowsHome() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += io.github.selfhostery.framepage.testing.FakeFramepage.sampleMovies()
        launch()

        waitForText("Connect to your Framepage")
        field("Server address").performTextInput(fake.url.toString())
        // The fake server is plain http: the app warns about it.
        waitForText("Plain http", substring = true)
        node("Continue").performClick()

        waitForText(ServerAddress.display(fake.url))
        signIn("Anna@example.com", anna.password)
        waitForDescription("Oppenheimer", substring = true)

        val request = fake.lastRequest("/api/auth/sessions")!!
        val body = request.body!!.utf8()
        assertTrue(body, body.contains("\"deviceName\":\"Android · Test phone\""))
        assertTrue(body, body.contains("\"email\":\"Anna@example.com\""))
        assertNull("no key on sign-in", request.headers["Authorization"])
        assertNull("a native app sends no Origin", request.headers["Origin"])
        assertTrue(request.headers["Content-Type"]!!.startsWith("application/json"))

        // Every later request carries the session's key.
        val list = fake.lastRequest("/api/library")!!
        assertTrue(list.headers["Authorization"]!!.startsWith("Bearer "))
        assertEquals("en", list.url.queryParameter("lang"))
    }

    @Test
    fun notAFramepageServer() {
        fake.healthBody = "<html>hello</html>"
        fake.healthContentType = "text/html"
        launch()
        connect()
        waitForText("isn’t a Framepage server", substring = true)
    }

    @Test
    fun serverDoesNotAnswer() {
        val address = fake.url.toString()
        fake.stop()
        launch()
        connect(address)
        waitForText("Can’t reach ${ServerAddress.hostOf(address)}", substring = true, timeoutMs = 15_000)
    }

    @Test
    fun phoneOffline() {
        val address = fake.url.toString()
        fake.stop()
        app.network.online = false
        launch()
        connect(address)
        waitForText("No connection", substring = true, timeoutMs = 15_000)
    }

    @Test
    fun notAnAddress() {
        launch()
        connect("http://")
        waitForText("doesn’t look like a web address", substring = true)
    }

    @Test
    fun wrongPassword() {
        fake.addAccount("anna@example.com")
        launch()
        connect()
        waitForText("Sign in")
        signIn("anna@example.com", newPassword())
        waitForText("Wrong e-mail or password.")
        assertNull(app.container.session.state.value.token)
    }

    @Test
    fun lockedAfterTooManyAttempts() {
        val anna = fake.addAccount("anna@example.com")
        fake.lockedSeconds = 841
        launch()
        connect()
        waitForText("Sign in")
        signIn("anna@example.com", anna.password)
        waitForText("Too many failed attempts. Try again in 15 minutes.")
        // Typing again doesn't lift the lock: the button stays off.
        field("Password").performTextReplacement(newPassword())
        compose.onAllNodesWithText("Sign in")[1].assertIsNotEnabled()
    }

    @Test
    fun blockedAccount() {
        val anna = fake.addAccount("anna@example.com")
        anna.blocked = true
        launch()
        connect()
        waitForText("Sign in")
        signIn("anna@example.com", anna.password)
        waitForText("Your account is blocked", substring = true)
    }

    @Test
    fun noConnectionWhileSigningIn() {
        val anna = fake.addAccount("anna@example.com")
        launch()
        connect()
        waitForText("Sign in")
        app.serverDown = true
        app.network.online = false
        signIn("anna@example.com", anna.password)
        waitForText("No connection to", substring = true, timeoutMs = 15_000)
    }

    @Test
    fun changeServerGoesBackToConnect() {
        launch()
        connect()
        waitForText("Change").performClick()
        waitForText("Connect to your Framepage")
    }

    @Test
    fun theKeyIsStoredSealed() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += io.github.selfhostery.framepage.testing.FakeFramepage.sampleMovies()
        launch()
        connect()
        waitForText("Sign in")
        signIn("anna@example.com", anna.password)
        waitForDescription("Oppenheimer", substring = true)
        val token = app.container.session.state.value.token!!
        val stored = app.dir.walkTopDown().filter { it.isFile }.joinToString("") { it.readText(Charsets.ISO_8859_1) }
        assertTrue("the key is not stored in the clear", !stored.contains(token))
        assertTrue(stored.contains("sealed:"))
    }
}
