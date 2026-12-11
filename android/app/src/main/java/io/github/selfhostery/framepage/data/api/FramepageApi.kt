package io.github.selfhostery.framepage.data.api

import kotlinx.serialization.json.JsonObject
import okhttp3.ResponseBody
import retrofit2.Response
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.HTTP
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.Path
import retrofit2.http.Query

/**
 * The endpoints of api/openapi.yaml the app calls. Paths are relative, so a
 * server that lives under a path (`https://example.com/framepage/`) works.
 */
interface FramepageApi {
    /** Read as raw text: an address that answers with something else is not a Framepage server. */
    @GET("api/health")
    suspend fun health(): Response<ResponseBody>

    @POST("api/auth/sessions")
    suspend fun createSession(@Body body: DeviceCredentials): DeviceSession

    /** The server wants `Content-Type: application/json` even without a body, so `{}` is sent. */
    @POST("api/auth/logout")
    suspend fun logout(@Body body: JsonObject = JsonObject(emptyMap())): Response<Unit>

    @GET("api/me")
    suspend fun me(): User

    @GET("api/list")
    suspend fun movies(
        @Query("type") type: String = "movie",
        @Query("status") status: String,
        @Query("kind") kind: String,
        @Query("onServer") onServer: String,
        @Query("sort") sort: String,
        @Query("lang") lang: String,
    ): MovieList

    @GET("api/list")
    suspend fun listTotal(@Query("type") type: String): ListTotal

    @GET("api/search")
    suspend fun search(@Query("q") q: String, @Query("type") type: String, @Query("lang") lang: String): CatalogSearch

    @GET("api/search/tmdb")
    suspend fun searchTmdb(@Query("q") q: String, @Query("type") type: String, @Query("lang") lang: String): TmdbSearch

    @POST("api/list")
    suspend fun addToList(@Body body: AddRequest, @Query("lang") lang: String): AddedTitle

    /** The first open of a movie the catalog doesn't have waits for its import from TMDB. */
    @GET("api/movies/{id}")
    suspend fun movie(@Path("id") id: String, @Query("lang") lang: String): Movie

    /** Only what changes; `"rating": null` removes the rating, so the body is built by hand. */
    @PATCH("api/list/{id}")
    suspend fun updateEntry(@Path("id") id: String, @Body body: JsonObject): Entry

    /** The server wants JSON with every change, so the removal sends `{}`. */
    @HTTP(method = "DELETE", path = "api/list/{id}", hasBody = true)
    suspend fun removeEntry(@Path("id") id: String, @Body body: JsonObject = JsonObject(emptyMap())): Entry

    @POST("api/list/{id}/restore")
    suspend fun restoreEntry(@Path("id") id: String, @Body body: EntryRestore): Entry

    @POST("api/me/media/suggestions/apply")
    suspend fun applySuggestions(@Body body: SuggestionAnswers): SuggestionsApplied
}
