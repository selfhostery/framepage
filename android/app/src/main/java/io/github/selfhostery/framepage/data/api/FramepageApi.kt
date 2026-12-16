package io.github.selfhostery.framepage.data.api

import kotlinx.serialization.json.JsonObject
import okhttp3.ResponseBody
import retrofit2.Response
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.HTTP
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.PUT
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
    suspend fun me(): Account

    @PATCH("api/me")
    suspend fun updateLibraryTypes(@Body body: LibraryTypesUpdate): Account

    @PATCH("api/me")
    suspend fun updateAdminView(@Body body: AdminViewUpdate): Account

    @GET("api/me/media")
    suspend fun myMedia(): MediaServerAccounts

    @GET("api/library")
    suspend fun movies(
        @Query("type") type: String = "movie",
        @Query("status") status: String,
        @Query("category") category: String,
        @Query("onServer") onServer: String,
        @Query("sort") sort: String,
        @Query("lang") lang: String,
    ): MovieList

    @GET("api/library")
    suspend fun seriesList(
        @Query("status") status: String,
        @Query("category") category: String,
        @Query("onServer") onServer: String,
        @Query("sort") sort: String,
        @Query("lang") lang: String,
        @Query("type") type: String = "series",
    ): SeriesList

    /** The user's books (`type` book) or manga (`type` manga): the same answer, the makers' names in `authors`. */
    @GET("api/library")
    suspend fun bookList(
        @Query("status") status: String,
        @Query("category") category: String,
        @Query("sort") sort: String,
        @Query("lang") lang: String,
        @Query("type") type: String = "book",
    ): BookList

    @GET("api/library")
    suspend fun libraryTotal(@Query("type") type: String): LibraryTotal

    /** Like a movie, the first open of a book the catalog doesn't have waits for its import from Open Library. */
    @GET("api/books/{id}")
    suspend fun book(@Path("id") id: String, @Query("lang") lang: String): Book

    /** The books with Open Library's and the matching authors: the same answer for All, Books and People. */
    @GET("api/search/books")
    suspend fun searchBooks(@Query("q") q: String, @Query("lang") lang: String): BookSearch

    /** Like a book, the first open of a manga the catalog doesn't have waits for its import from AniList. */
    @GET("api/manga/{id}")
    suspend fun manga(@Path("id") id: String, @Query("lang") lang: String): Manga

    /** The manga with AniList's and the matching people: the same answer for All, Manga and People. */
    @GET("api/search/manga")
    suspend fun searchManga(@Query("q") q: String, @Query("lang") lang: String): MangaSearch

    /** Like a movie, the first open of a series the catalog doesn't have waits for its import. */
    @GET("api/series/{id}")
    suspend fun series(@Path("id") id: String, @Query("lang") lang: String): Series

    /** Never imports: the series' own request does. */
    @GET("api/series/{id}/credits")
    suspend fun seriesCredits(@Path("id") id: String, @Query("lang") lang: String): SeriesCredits

    @GET("api/series/{id}/seasons/{number}")
    suspend fun season(@Path("id") id: String, @Path("number") number: Int, @Query("lang") lang: String): Season

    /** Never imports. */
    @GET("api/series/{id}/seasons/{number}/credits")
    suspend fun seasonCredits(@Path("id") id: String, @Path("number") number: Int, @Query("lang") lang: String): SeriesCredits

    /** Never imports. */
    @GET("api/series/{id}/seasons/{number}/episodes/{episode}/credits")
    suspend fun episodeCredits(
        @Path("id") id: String,
        @Path("number") number: Int,
        @Path("episode") episode: Int,
        @Query("lang") lang: String,
    ): EpisodeCredits

    /** The marks of episodes: the server wants JSON with every change, so `{}` is sent. */
    @PUT("api/series/{id}/seasons/{number}/episodes/{episode}/watched")
    suspend fun markEpisode(
        @Path("id") id: String,
        @Path("number") number: Int,
        @Path("episode") episode: Int,
        @Query("lang") lang: String,
        @Body body: JsonObject = JsonObject(emptyMap()),
    ): WatchResult

    @HTTP(method = "DELETE", path = "api/series/{id}/seasons/{number}/episodes/{episode}/watched", hasBody = true)
    suspend fun unmarkEpisode(
        @Path("id") id: String,
        @Path("number") number: Int,
        @Path("episode") episode: Int,
        @Query("lang") lang: String,
        @Body body: JsonObject = JsonObject(emptyMap()),
    ): WatchResult

    @PUT("api/series/{id}/seasons/{number}/watched")
    suspend fun markSeason(
        @Path("id") id: String,
        @Path("number") number: Int,
        @Query("lang") lang: String,
        @Body body: JsonObject = JsonObject(emptyMap()),
    ): WatchResult

    @HTTP(method = "DELETE", path = "api/series/{id}/seasons/{number}/watched", hasBody = true)
    suspend fun unmarkSeason(
        @Path("id") id: String,
        @Path("number") number: Int,
        @Query("lang") lang: String,
        @Body body: JsonObject = JsonObject(emptyMap()),
    ): WatchResult

    @POST("api/series/{id}/watched-up-to")
    suspend fun markWatchedUpTo(@Path("id") id: String, @Body body: WatchedUpTo, @Query("lang") lang: String): WatchResult

    /** Never imports: the movie's own request does. */
    @GET("api/movies/{id}/credits")
    suspend fun movieCredits(@Path("id") id: String, @Query("lang") lang: String): Credits

    /** The first open of a person the catalog has no details of waits for their import from TMDB. */
    @GET("api/people/{id}")
    suspend fun person(@Path("id") id: String, @Query("lang") lang: String): PersonPage

    /** The catalog and TMDB, ranked by the server: `type` is `all`, `movie`, `series`, `book`, `manga` or `person`. */
    @GET("api/search/sections")
    suspend fun search(@Query("q") q: String, @Query("type") type: String, @Query("lang") lang: String): SearchSections

    @POST("api/library")
    suspend fun addToLibrary(@Body body: AddRequest, @Query("lang") lang: String): AddedTitle

    /** The first open of a movie the catalog doesn't have waits for its import from TMDB. */
    @GET("api/movies/{id}")
    suspend fun movie(@Path("id") id: String, @Query("lang") lang: String): Movie

    /** Only what changes; `"rating": null` removes the rating, so the body is built by hand. */
    @PATCH("api/library/{id}")
    suspend fun updateEntry(@Path("id") id: String, @Body body: JsonObject): LibraryEntry

    /** The server wants JSON with every change, so the removal sends `{}`. */
    @HTTP(method = "DELETE", path = "api/library/{id}", hasBody = true)
    suspend fun removeEntry(@Path("id") id: String, @Body body: JsonObject = JsonObject(emptyMap())): LibraryEntry

    @POST("api/library/{id}/restore")
    suspend fun restoreEntry(@Path("id") id: String, @Body body: LibraryEntryRestore): LibraryEntry

    /** The bell: the titles with suggestions (the newest named in [lang]) and the notifications. */
    @GET("api/me/notifications")
    suspend fun notifications(@Query("lang") lang: String): Bell

    /** One page of the sync screen; the filters left null are not sent. */
    @GET("api/me/media/suggestions")
    suspend fun suggestions(
        @Query("type") type: String?,
        @Query("server") server: Long?,
        @Query("library") library: String?,
        @Query("q") q: String?,
        @Query("asOf") asOf: String?,
        @Query("offset") offset: Int,
        @Query("lang") lang: String,
    ): SuggestionsPage

    @POST("api/me/media/suggestions/apply")
    suspend fun applySuggestions(@Body body: SuggestionAnswers): SuggestionsApplied

    // The administrator's endpoints: the server checks the role on every call.

    /** A page of every account, the newest first; [q] narrows it by a part of the e-mail or the name. */
    @GET("api/admin/accounts")
    suspend fun adminAccounts(@Query("q") q: String?, @Query("offset") offset: Int, @Query("limit") limit: Int): AdminAccountsPage

    /** The server wants `Content-Type: application/json` even without a body, so `{}` is sent. */
    @HTTP(method = "DELETE", path = "api/admin/accounts/{id}", hasBody = true)
    suspend fun deleteAccount(@Path("id") id: Long, @Body body: JsonObject = JsonObject(emptyMap()))

    @POST("api/admin/accounts/{id}/block")
    suspend fun blockAccount(@Path("id") id: Long, @Body body: JsonObject = JsonObject(emptyMap()))

    @POST("api/admin/accounts/{id}/unblock")
    suspend fun unblockAccount(@Path("id") id: Long, @Body body: JsonObject = JsonObject(emptyMap()))

    @POST("api/admin/accounts/{id}/password-reset")
    suspend fun createPasswordReset(@Path("id") id: Long, @Body body: JsonObject = JsonObject(emptyMap())): PasswordReset

    /** The size of the catalog of a type (`movie` or `series`): one row is asked, only `total` is read. */
    @GET("api/admin/catalog")
    suspend fun adminCatalogTotal(@Query("type") type: String, @Query("offset") offset: Int = 0, @Query("limit") limit: Int = 1): AdminTotal

    /** A page of the catalog of a type, the newest first; [q] and [category] (null: every category) narrow it. */
    @GET("api/admin/catalog")
    suspend fun adminCatalog(
        @Query("type") type: String,
        @Query("q") q: String?,
        @Query("category") category: String?,
        @Query("lang") lang: String,
        @Query("offset") offset: Int,
        @Query("limit") limit: Int,
    ): CatalogPage

    /** Fetches one title from TMDB now; the answer is its catalog row. */
    @POST("api/admin/catalog/{id}/refresh")
    suspend fun refreshTitle(@Path("id") id: String, @Query("lang") lang: String, @Body body: JsonObject = JsonObject(emptyMap())): CatalogItem

    @PUT("api/admin/catalog/{id}/categories")
    suspend fun setCategories(@Path("id") id: String, @Body body: CategoriesUpdate): TitleCategories

    @HTTP(method = "DELETE", path = "api/admin/catalog/{id}/categories", hasBody = true)
    suspend fun resetCategories(@Path("id") id: String, @Body body: JsonObject = JsonObject(emptyMap())): TitleCategories

    @GET("api/admin/people")
    suspend fun adminPeople(@Query("q") q: String?, @Query("lang") lang: String, @Query("offset") offset: Int, @Query("limit") limit: Int): AdminPeoplePage

    @GET("api/admin/refresh")
    suspend fun refreshStatus(): RefreshStatus

    /** Starts a round of the catalog refresh; it doesn't wait for it. */
    @POST("api/admin/refresh/run")
    suspend fun runRefresh(@Body body: JsonObject = JsonObject(emptyMap())): RefreshStatus

    @GET("api/admin/people")
    suspend fun adminPeopleTotal(@Query("offset") offset: Int = 0, @Query("limit") limit: Int = 1): AdminTotal

    /** Whether registration is open; anyone may ask. */
    @GET("api/registration")
    suspend fun registration(): Registration

    @PUT("api/admin/registration")
    suspend fun setRegistration(@Body body: Registration): Registration

    @GET("api/admin/security")
    suspend fun security(): SecuritySettings

    @PUT("api/admin/security")
    suspend fun setSecurity(@Body body: SecuritySettings): SecuritySettings

    @GET("api/admin/tmdb")
    suspend fun tmdbKey(): ServiceKey

    /** Checked with TMDB first; only a working key is saved. */
    @PUT("api/admin/tmdb")
    suspend fun setTmdbKey(@Body body: ServiceKeyInput): ServiceKey

    @HTTP(method = "DELETE", path = "api/admin/tmdb", hasBody = true)
    suspend fun deleteTmdbKey(@Body body: JsonObject = JsonObject(emptyMap()))

    @GET("api/admin/mdblist")
    suspend fun mdblistKey(): ServiceKey

    /** Checked with MDBList first; only a working key is saved. */
    @PUT("api/admin/mdblist")
    suspend fun setMdblistKey(@Body body: ServiceKeyInput): ServiceKey

    @HTTP(method = "DELETE", path = "api/admin/mdblist", hasBody = true)
    suspend fun deleteMdblistKey(@Body body: JsonObject = JsonObject(emptyMap()))
}
