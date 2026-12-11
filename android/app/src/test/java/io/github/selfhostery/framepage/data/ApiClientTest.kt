package io.github.selfhostery.framepage.data

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.DeviceCredentials
import io.github.selfhostery.framepage.data.api.User
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.testing.FakeCipher
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeNetwork
import io.github.selfhostery.framepage.testing.newPassword
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.Request
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.File
import java.nio.file.Files

/** The API client against the fake server: the key, where it goes, and how failures are told apart. */
class ApiClientTest {
    private lateinit var fake: FakeFramepage
    private lateinit var dir: File
    private lateinit var session: SessionRepository
    private lateinit var client: ApiClient
    private val network = FakeNetwork()

    @Before
    fun setUp() {
        fake = FakeFramepage().start()
        dir = Files.createTempDirectory("api-test").toFile()
        session = SessionRepository(PreferenceDataStoreFactory.create { File(dir, "s.preferences_pb") }, FakeCipher())
        client = ApiClient(session)
        runBlocking {
            session.load()
            session.setServer(fake.url)
        }
    }

    @After
    fun tearDown() {
        fake.stop()
        dir.deleteRecursively()
    }

    private fun signIn(): String = runBlocking {
        val anna = fake.addAccount("anna@example.com")
        val answer = client.api(fake.url).createSession(DeviceCredentials(anna.email, anna.password, "Android · Test"))
        session.signedIn(fake.url, answer.token, answer.user, anna.email)
        answer.token
    }

    @Test
    fun signedInRequestsCarryTheKey() {
        val token = signIn()
        runBlocking { client.api()!!.me() }
        assertEquals("Bearer $token", fake.lastRequest("/api/me")!!.headers["Authorization"])
        assertNull(fake.lastRequest("/api/auth/sessions")!!.headers["Authorization"])
    }

    @Test
    fun theKeyNeverGoesToAnotherServer() {
        signIn()
        MockWebServer().use { other ->
            other.enqueue(MockResponse.Builder().code(200).body("{}").build())
            other.start()
            client.okHttp.newCall(Request.Builder().url(other.url("/api/me")).build()).execute().close()
            assertNull(other.takeRequest().headers["Authorization"])
        }
    }

    @Test
    fun aRedirectToAnotherSchemeIsNotFollowed() {
        // Such a redirect could carry the sign-in's password from https to plain http.
        MockWebServer().use { other ->
            other.start()
            val elsewhere = other.url("/api/auth/sessions").newBuilder().scheme("https").build()
            other.enqueue(MockResponse.Builder().code(307).addHeader("Location", elsewhere.toString()).build())
            val answer = client.okHttp.newCall(Request.Builder().url(other.url("/api/auth/sessions")).build()).execute()
            answer.use { assertEquals(307, it.code) }
            assertEquals(1, other.requestCount)
        }
    }

    @Test
    fun aRefusedKeyEndsTheSession() {
        signIn()
        fake.endAllSessions()
        val result = runBlocking { apiCall(network) { client.api()!!.me() } }
        assertEquals(ApiResult.Err(ApiFailure.SessionExpired), result)
        assertTrue(session.state.value.expired)
    }

    @Test
    fun aWrongPasswordIsNotAnEndedSession() {
        fake.addAccount("anna@example.com")
        val result = runBlocking {
            apiCall(network, signedIn = false) {
                client.api(fake.url).createSession(DeviceCredentials("anna@example.com", newPassword(), "Android · Test"))
            }
        }
        assertEquals(ApiResult.Err(ApiFailure.Server(401, "invalid_credentials")), result)
        assertFalse(session.state.value.expired)
    }

    @Test
    fun lockReadsRetryAfter() {
        val anna = fake.addAccount("anna@example.com")
        fake.lockedSeconds = 900
        val result = runBlocking {
            apiCall(network, signedIn = false) {
                client.api(fake.url).createSession(DeviceCredentials(anna.email, anna.password, "Android · Test"))
            }
        }
        val failure = (result as ApiResult.Err).failure as ApiFailure.Server
        assertEquals(429, failure.status)
        assertEquals("too_many_attempts", failure.code)
        assertEquals(900L, failure.retryAfterSeconds)
    }

    @Test
    fun noAnswerIsUnreachableOrOffline() {
        signIn()
        fake.stop()
        val unreachable = runBlocking { apiCall(network) { client.api()!!.me() } }
        assertEquals(ApiResult.Err(ApiFailure.Unreachable), unreachable)
        network.online = false
        val offline = runBlocking { apiCall(network) { client.api()!!.me() } }
        assertEquals(ApiResult.Err(ApiFailure.Offline), offline)
    }

    @Test
    fun logoutSendsJson() {
        val token = signIn()
        runBlocking { client.api()!!.logout() }
        val request = fake.lastRequest("/api/auth/logout")!!
        assertEquals("Bearer $token", request.headers["Authorization"])
        assertTrue(request.headers["Content-Type"]!!.startsWith("application/json"))
    }
}
