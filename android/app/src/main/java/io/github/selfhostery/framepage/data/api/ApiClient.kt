package io.github.selfhostery.framepage.data.api

import io.github.selfhostery.framepage.data.session.SessionRepository
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Response
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import java.util.concurrent.TimeUnit

/**
 * The HTTP client of the app: one OkHttp client (shared with the image
 * loader) that adds the session's key to requests to the signed-in server,
 * and a Retrofit [FramepageApi] per server address.
 */
class ApiClient(private val session: SessionRepository, baseClient: OkHttpClient = OkHttpClient()) {
    val okHttp: OkHttpClient = baseClient.newBuilder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        // A redirect from https to http would send the sign-in's password unencrypted.
        .followSslRedirects(false)
        .addInterceptor(BearerInterceptor(session))
        .build()

    @Volatile
    private var cached: Pair<HttpUrl, FramepageApi>? = null

    /** The API of the server at [server] (the one being connected to, or the signed-in one). */
    fun api(server: HttpUrl): FramepageApi {
        cached?.let { (url, api) -> if (url == server) return api }
        val api = Retrofit.Builder()
            .baseUrl(server)
            .client(okHttp)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(FramepageApi::class.java)
        cached = server to api
        return api
    }

    /** The signed-in server's API; null before a server is chosen. */
    fun api(): FramepageApi? = session.state.value.server?.let(::api)

    companion object {
        /** Lenient about fields the app doesn't know, so a newer server still works. */
        val json = Json {
            ignoreUnknownKeys = true
            explicitNulls = false
        }
    }
}

/**
 * Sends `Authorization: Bearer <key>` to the signed-in server only (never to
 * another host), and marks the session ended when the server refuses the key.
 * The sign-in request itself goes without a key: a new session is asked for
 * only when there is no working one. No `Origin` header is ever added: the
 * server refuses a sign-in whose Origin names another host (403 cross_site).
 */
private class BearerInterceptor(private val session: SessionRepository) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        val state = session.state.value
        val token = state.token
        val server = state.server
        if (token == null || server == null || !sameServer(request.url, server) || request.url.encodedPath.endsWith("/api/auth/sessions")) {
            return chain.proceed(request)
        }
        val response = chain.proceed(request.newBuilder().header("Authorization", "Bearer $token").build())
        if (response.code == 401) session.markExpired(token)
        return response
    }

    private fun sameServer(url: HttpUrl, server: HttpUrl): Boolean =
        url.scheme == server.scheme && url.host == server.host && url.port == server.port &&
            url.encodedPath.startsWith(server.encodedPath)
}
