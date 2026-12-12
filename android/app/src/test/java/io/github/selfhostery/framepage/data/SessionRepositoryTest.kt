package io.github.selfhostery.framepage.data

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.data.session.TokenCipher
import io.github.selfhostery.framepage.testing.FakeCipher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files

/** What is kept on the phone between runs of the app. */
class SessionRepositoryTest {
    private val dir: File = Files.createTempDirectory("session-test").toFile()
    private val file = File(dir, "session.preferences_pb")
    private val server = "https://framepage.example.com/".toHttpUrl()
    private val account = Account(2, "anna@example.com", "Anna", "user")

    @After
    fun tearDown() {
        dir.deleteRecursively()
    }

    /** One run of the app: a repository over the file, closed at the end like a process that ends. */
    private fun <T> run(cipher: TokenCipher = FakeCipher(), block: suspend (SessionRepository) -> T): T = runBlocking {
        val job = Job()
        val repo = SessionRepository(PreferenceDataStoreFactory.create(scope = CoroutineScope(Dispatchers.IO + job)) { file }, cipher)
        repo.load()
        try {
            block(repo)
        } finally {
            job.cancelAndJoin()
        }
    }

    @Test
    fun theSessionSurvivesARestart() {
        run { it.setServer(server); it.signedIn(server, "the-key", account, "anna@example.com") }
        run { repo ->
            val s = repo.state.value
            assertEquals(server, s.server)
            assertEquals("the-key", s.token)
            assertEquals(account, s.account)
            assertEquals("anna@example.com", s.email)
            assertFalse(s.expired)
        }
        assertFalse("the key is sealed on disk", file.readText(Charsets.ISO_8859_1).contains("the-key"))
    }

    @Test
    fun aKeyThatCantBeOpenedMeansSignedOut() {
        run { it.setServer(server); it.signedIn(server, "the-key", account, "anna@example.com") }
        val broken = object : TokenCipher {
            override fun encrypt(plain: String) = plain
            override fun decrypt(sealed: String): String? = null
        }
        run(broken) { repo ->
            assertNull(repo.state.value.token)
            assertEquals(server, repo.state.value.server)
        }
    }

    @Test
    fun signingOutKeepsTheServerAndTheEmail() {
        run { it.setServer(server); it.signedIn(server, "the-key", account, "anna@example.com"); it.signOut() }
        run { repo ->
            assertNull(repo.state.value.token)
            assertNull(repo.state.value.account)
            assertEquals(server, repo.state.value.server)
            assertEquals("anna@example.com", repo.state.value.email)
        }
    }

    @Test
    fun anotherServerForgetsTheSession() {
        run { it.setServer(server); it.signedIn(server, "the-key", account, "anna@example.com") }
        run { it.setServer("https://other.example.com/".toHttpUrl()) }
        run { repo ->
            assertNull(repo.state.value.token)
            assertEquals("", repo.state.value.email)
        }
    }

    @Test
    fun aKeyFromAServerNoLongerChosenIsDropped() {
        // Signing in to one server, the person changed the server before the answer came.
        val other = "https://other.example.com/".toHttpUrl()
        run { repo ->
            repo.setServer(server)
            repo.setServer(other)
            assertFalse(repo.signedIn(server, "the-key", account, "anna@example.com"))
            assertNull(repo.state.value.token)
            assertEquals(other, repo.state.value.server)
        }
        run { assertNull(it.state.value.token) }
    }

    @Test
    fun onlyTheCurrentKeyCanExpire() {
        run { repo ->
            repo.setServer(server)
            repo.signedIn(server, "old-key", account, "anna@example.com")
            repo.signedIn(server, "new-key", account, "anna@example.com")
            repo.markExpired("old-key")
            assertFalse(repo.state.value.expired)
            repo.markExpired("new-key")
            assertTrue(repo.state.value.expired)
        }
    }
}
