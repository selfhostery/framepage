package io.github.selfhostery.framepage.data.api

import kotlinx.serialization.Serializable

// The parts of the API's answers (api/openapi.yaml) the app reads. Fields the
// app doesn't use are left out; unknown fields are ignored (ApiClient.json).

@Serializable
data class Health(val status: String? = null)

@Serializable
data class DeviceCredentials(val email: String, val password: String, val deviceName: String)

@Serializable
data class DeviceSession(val token: String, val expiresAt: String, val user: User)

@Serializable
data class User(
    val id: Long,
    val email: String,
    val displayName: String,
    val role: String,
) {
    val isAdmin: Boolean get() = role == "admin"

    /** The name to show: the display name, or the e-mail until one is set. */
    val shownName: String get() = displayName.ifBlank { email }
}

/** The user's own data for a title in their list. */
@Serializable
data class Entry(
    val status: String,
    val rating: Double? = null,
    val addedAt: String? = null,
    val updatedAt: String? = null,
)

@Serializable
data class MovieListItem(
    val id: String,
    val title: String,
    val year: Int? = null,
    val posterPath: String = "",
    val entry: Entry,
    val kinds: List<String> = emptyList(),
    val onServer: Boolean = false,
)

@Serializable
data class MovieList(
    val items: List<MovieListItem>,
    val total: Int,
    val hasServers: Boolean,
    val counts: Map<String, Int>,
    val kindCounts: Map<String, Int>,
)

/** Only the size of a list (`total`), for the counts in the menu. */
@Serializable
data class ListTotal(val total: Int)

/** A search result (`SearchItem`; TMDB's have the same fields). */
@Serializable
data class SearchItem(
    val id: String,
    val type: String,
    val title: String,
    val originalTitle: String = "",
    val year: Int? = null,
    val posterPath: String = "",
    val entry: Entry? = null,
) {
    val isSeries: Boolean get() = type == "series"
}

@Serializable
data class CatalogSearch(val results: List<SearchItem>)

/** `available` is false when the server has no TMDB key: then only the catalog is searched. */
@Serializable
data class TmdbSearch(val available: Boolean, val results: List<SearchItem>)

@Serializable
data class AddRequest(val id: String, val status: String)

/** The answer to adding: the title with its new entry. */
@Serializable
data class AddedTitle(val id: String, val title: String, val entry: Entry)

/** A whole entry sent back after a removal (Undo); `updatedAt` is the server's. */
@Serializable
data class EntryRestore(val status: String, val rating: Double? = null, val addedAt: String? = null)

/** A movie with its details (`GET /api/movies/{id}`): the parts the movie page shows. */
@Serializable
data class Movie(
    val id: String,
    val title: String,
    val originalTitle: String = "",
    val year: Int? = null,
    val posterPath: String = "",
    val backdropPath: String? = null,
    val releaseDate: String? = null,
    val runtime: Int? = null,
    val genres: List<String> = emptyList(),
    val kinds: List<String> = emptyList(),
    val countries: List<String> = emptyList(),
    val originalLanguage: String? = null,
    val budget: Long? = null,
    val revenue: Long? = null,
    val companies: List<String> = emptyList(),
    val release: Release? = null,
    val overview: String? = null,
    val voteAverage: Double? = null,
    val voteCount: Long? = null,
    val ratings: Ratings? = null,
    val cast: List<CastCredit> = emptyList(),
    val makers: List<Maker> = emptyList(),
    val onServers: List<OnServer> = emptyList(),
    val serverRating: ServerRating? = null,
    val serverProgress: ServerProgress? = null,
    val watches: Watches = Watches(),
    val suggestions: List<Suggestion> = emptyList(),
    val entry: Entry? = null,
) {
    val directors: List<String> get() = makers.filter { "Director" in it.jobs }.map { it.person.name }
}

@Serializable
data class Release(val country: String = "", val date: String? = null, val certification: String? = null)

@Serializable
data class RatingValue(val value: Double, val votes: Long? = null)

@Serializable
data class CriticsAudience(val critics: RatingValue? = null, val audience: RatingValue? = null)

@Serializable
data class CriticsUsers(val critics: RatingValue? = null, val users: RatingValue? = null)

@Serializable
data class Ratings(
    val imdb: RatingValue? = null,
    val rottenTomatoes: CriticsAudience? = null,
    val metacritic: CriticsUsers? = null,
)

@Serializable
data class Person(val id: String, val name: String, val profilePath: String? = null)

@Serializable
data class CastCredit(val person: Person, val character: String? = null)

@Serializable
data class Maker(val person: Person, val jobs: List<String> = emptyList())

/** A media server (Plex) where the title is; `url` opens it there. */
@Serializable
data class OnServer(val name: String, val kind: String = "plex", val url: String)

@Serializable
data class ServerRating(val value: Double, val server: String, val ratedAt: String? = null)

@Serializable
data class ServerProgress(
    val percent: Int,
    val position: Int,
    val duration: Int,
    val server: String,
    val at: String? = null,
    val season: Int? = null,
    val episode: Int? = null,
    val rewatch: Boolean = false,
)

@Serializable
data class Play(val at: String, val server: String, val season: Int? = null, val episode: Int? = null)

@Serializable
data class Watches(
    val count: Int = 0,
    val lastAt: String? = null,
    val lastServer: String? = null,
    val plays: List<Play> = emptyList(),
)

@Serializable
data class EpisodeRef(val season: Int, val number: Int)

/** An open suggestion from Plex: `list` (a status, maybe episodes) or `rating` (`null` removes it). */
@Serializable
data class Suggestion(
    val id: Long,
    val version: Int,
    val kind: String,
    val status: String? = null,
    val episodes: List<EpisodeRef> = emptyList(),
    val rating: Double? = null,
    val server: String? = null,
    val eventAt: String = "",
)

@Serializable
data class SuggestionRef(val id: Long, val version: Int)

@Serializable
data class SuggestionAnswers(val accept: List<SuggestionRef>? = null, val decline: List<SuggestionRef>? = null)

@Serializable
data class SkippedSuggestion(val id: Long, val reason: String)

@Serializable
data class SuggestionsApplied(val skipped: List<SkippedSuggestion> = emptyList())

@Serializable
data class ErrorBody(val error: ErrorDetail)

@Serializable
data class ErrorDetail(
    val code: String,
    val message: String = "",
    val fields: Map<String, String> = emptyMap(),
    val retryAfter: Long? = null,
)
