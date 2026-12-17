package io.github.selfhostery.framepage.data.api

import kotlinx.serialization.Serializable

// The parts of the API's answers (api/openapi.yaml) the app reads. Fields the
// app doesn't use are left out; unknown fields are ignored (ApiClient.json).

@Serializable
data class Health(val status: String? = null)

@Serializable
data class DeviceCredentials(val email: String, val password: String, val deviceName: String)

@Serializable
data class DeviceSession(val token: String, val expiresAt: String, val account: Account)

@Serializable
data class Account(
    val id: Long,
    val email: String,
    val displayName: String,
    val role: String,
    /** The types the user's library holds (`movie`, `series`, `book`, `manga`); a type that is not here is off: no menu, Home or Plex suggestions. */
    val libraryTypes: List<String> = listOf("movie", "series"),
    /** False until the user answered "What will your library hold?". */
    val libraryTypesChosen: Boolean = true,
    val preferences: AccountPreferences = AccountPreferences(),
) {
    /** The role itself: only the administrator's view switch asks it (it is there in both views). */
    val isAdmin: Boolean get() = role == "admin"

    /**
     * Whether the app shows the administration: an administrator with the
     * administrator's view on. Every place that differs for administrators asks
     * this, never [isAdmin], so with the view off an administrator sees exactly
     * what an ordinary user sees. The rights don't depend on it: the server checks the role.
     */
    val adminView: Boolean get() = isAdmin && preferences.adminView

    fun holds(type: String): Boolean = type in libraryTypes

    /** The one type the library holds, or null when it holds more. */
    val onlyType: String? get() = libraryTypes.singleOrNull()

    /** The name to show: the display name, or the e-mail until one is set. */
    val shownName: String get() = displayName.ifBlank { email }
}

/** The types of titles a library may hold, in the API's order. */
val LIBRARY_TYPES = listOf("movie", "series", "book", "manga")

/**
 * [types] with [type] turned on or off, in the API's order. A type the app
 * doesn't know (one the server added later) is kept, so a save never drops it.
 */
fun libraryTypesWith(types: List<String>, type: String, on: Boolean): List<String> =
    LIBRARY_TYPES.filter { if (it == type) on else it in types } + types.filter { it !in LIBRARY_TYPES && it != type }

/** The account's interface choices the app reads (the language and the theme are kept on the phone). */
@Serializable
data class AccountPreferences(
    /** An administrator's choice to see the administration (true, the default) or what an ordinary user sees. */
    val adminView: Boolean = true,
)

/** `PATCH /api/me` with the administrator's view only. */
@Serializable
data class AdminViewUpdate(val adminView: Boolean)

/** `PATCH /api/me` with the library types only. */
@Serializable
data class LibraryTypesUpdate(val libraryTypes: List<String>)

/** `GET /api/me/media`: the connected media server accounts, with the servers and libraries the sync screen filters by. */
@Serializable
data class MediaServerAccounts(val accounts: List<MediaServerAccount> = emptyList())

@Serializable
data class MediaServerAccount(val id: Long, val servers: List<MediaServer> = emptyList())

@Serializable
data class MediaServer(val id: Long, val name: String, val libraries: List<MediaLibrary> = emptyList())

/** A library of a media server; [type] is `movie` or `show`. */
@Serializable
data class MediaLibrary(val key: String, val title: String, val type: String) {
    /** The type of titles it holds, as the API's lists name it. */
    val titleType: String get() = if (type == "show") "series" else "movie"
}

/** The user's own data for a title in their library. */
@Serializable
data class LibraryEntry(
    val status: String,
    val rating: Double? = null,
    val addedAt: String? = null,
    val updatedAt: String? = null,
)

@Serializable
data class MovieLibraryItem(
    val id: String,
    val title: String,
    val year: Int? = null,
    val posterPath: String = "",
    val entry: LibraryEntry,
    val categories: List<String> = emptyList(),
    val onServer: Boolean = false,
    /** A play in progress on the user's media servers. */
    val serverProgress: ServerProgress? = null,
)

@Serializable
data class MovieList(
    val items: List<MovieLibraryItem>,
    override val total: Int,
    override val hasServers: Boolean,
    override val counts: Map<String, Int>,
    override val categoryCounts: Map<String, Int>,
) : ListCounts

/** What a list's answer has besides its items: the counts of the filters. */
interface ListCounts {
    val total: Int
    val hasServers: Boolean
    val counts: Map<String, Int>
    val categoryCounts: Map<String, Int>
}

/** The first aired regular episode the user hasn't watched. */
@Serializable
data class UpNext(
    val season: Int,
    val episode: Int,
    val name: String? = null,
    val airDate: String? = null,
    val stillPath: String? = null,
)

/** The user's progress in a series: regular episodes only (Specials don't count). */
@Serializable
data class Progress(
    val watched: Int = 0,
    val aired: Int = 0,
    val total: Int = 0,
    val upNext: UpNext? = null,
) {
    val left: Int get() = (aired - watched).coerceAtLeast(0)
}

@Serializable
data class SeriesLibraryItem(
    val id: String,
    val title: String,
    val year: Int? = null,
    val posterPath: String = "",
    val entry: LibraryEntry,
    val categories: List<String> = emptyList(),
    val onServer: Boolean = false,
    val progress: Progress = Progress(),
)

@Serializable
data class SeriesList(
    val items: List<SeriesLibraryItem>,
    override val total: Int,
    override val hasServers: Boolean,
    override val counts: Map<String, Int>,
    override val categoryCounts: Map<String, Int>,
) : ListCounts

/** Only the size of a list (`total`), for the counts in the menu. */
@Serializable
data class LibraryTotal(val total: Int)

/**
 * A search result (`SearchHit`): a title (`movie`, `series`, `book`, `manga`) or a
 * person (`person`: `name`, `photoPath`, `knownFor`, `knownWorks`; no title).
 */
@Serializable
data class SearchItem(
    val id: String,
    val type: String,
    val title: String = "",
    val originalTitle: String = "",
    val year: Int? = null,
    val posterPath: String = "",
    val entry: LibraryEntry? = null,
    /** A book's authors' or a manga's makers' names, in the source's order; empty for a movie or a series. */
    val authors: List<String> = emptyList(),
    /** A person's name (in the asked language). */
    val name: String = "",
    val photoPath: String = "",
    /** TMDB's department a person is known for ("Acting", …); "" when unknown. */
    val knownFor: String = "",
    /** A person known only from books: "Writing" reads "Author". */
    val onlyBooks: Boolean = false,
    /** A person known only from manga: "Writing" reads "Mangaka". */
    val onlyManga: Boolean = false,
    /** One or two titles a person is known by. */
    val knownWorks: List<String> = emptyList(),
    /** On a person's page, a manga's: what the person did on it (`Story`, `Art`, `Story & Art`). */
    val role: String = "",
) {
    val isSeries: Boolean get() = type == "series"
    val isBook: Boolean get() = type == "book"
    val isManga: Boolean get() = type == "manga"

    /** A book or a manga: the statuses are named for reading and the line under the title is the makers' names. */
    val isRead: Boolean get() = isBook || isManga
    val isPerson: Boolean get() = type == "person"

    /** What the row is called: a title's title, a person's name. */
    val label: String get() = if (isPerson) name else title
}

/** A section of the search's results: one type (`movie`, `series`, `book`, `manga`, `person`), best first. */
@Serializable
data class SearchSection(
    val type: String,
    val items: List<SearchItem>,
    /** More were found than `items` shows: All links to the type's tab. */
    val more: Boolean = false,
)

/**
 * `GET /api/search/sections`: on All the best result (`top`) and a section per
 * type, in their order; `tmdb` is `ok`, `no_key`, `failed` or null (not asked).
 */
@Serializable
data class SearchSections(
    val top: SearchItem? = null,
    val sections: List<SearchSection> = emptyList(),
    val tmdb: String? = null,
)

/**
 * `GET /api/search/books`: the books with Open Library's and the authors whose
 * name matched; `openLibrary` is `ok`, `busy` (it asked to slow down),
 * `failed` or `unavailable`.
 */
@Serializable
data class BookSearch(
    val openLibrary: String,
    val books: List<SearchItem> = emptyList(),
    val authors: List<SearchItem> = emptyList(),
)

/**
 * `GET /api/search/manga`: the catalog's manga with AniList's and the people
 * who made manga and whose name matched; `anilist` is `ok`, `busy` (it asked
 * to slow down), `failed` or `unavailable`.
 */
@Serializable
data class MangaSearch(
    val anilist: String,
    val manga: List<SearchItem> = emptyList(),
    val people: List<SearchItem> = emptyList(),
)

/** One of a manga's makers: the person and the job (`Story`, `Art` or `Story & Art`). */
@Serializable
data class MangaCreator(val person: Person, val job: String)

/** A manga (an AniList entry, a manga or a one-shot) with its details (`GET /api/manga/{id}`): the parts the manga page shows. */
@Serializable
data class Manga(
    val id: String,
    val title: String,
    val originalTitle: String = "",
    val year: Int? = null,
    val posterPath: String = "",
    val entry: LibraryEntry? = null,
    val anilistUrl: String = "",
    val titleRomaji: String? = null,
    val creators: List<MangaCreator> = emptyList(),
    /** `manga` or `one_shot`. */
    val format: String = "manga",
    /** `finished`, `releasing`, `not_yet_released`, `cancelled`, `hiatus`; null when AniList doesn't say. */
    val publication: String? = null,
    val endYear: Int? = null,
    val chapters: Int? = null,
    val volumes: Int? = null,
    val genres: List<String> = emptyList(),
    val tags: List<String> = emptyList(),
    val overview: String? = null,
    /** `manga`, `manhwa`, `manhua`, `manfra`, `oel_manga`. */
    val categories: List<String> = emptyList(),
    /** True when an administrator set the categories by hand. */
    val categoriesManual: Boolean = false,
)

/** A book (a work on Open Library) with its details (`GET /api/books/{id}`): the parts the book page shows. */
@Serializable
data class Book(
    val id: String,
    val title: String,
    val originalTitle: String = "",
    val year: Int? = null,
    val posterPath: String = "",
    val openLibraryUrl: String = "",
    /** In Open Library's order; each opens a person's page. */
    val authors: List<Person> = emptyList(),
    val overview: String? = null,
    /** At most ten, in English. */
    val subjects: List<String> = emptyList(),
    /** `fiction`, `non_fiction`, `light_novel`. */
    val categories: List<String> = emptyList(),
    /** True when an administrator set the categories by hand. */
    val categoriesManual: Boolean = false,
    val entry: LibraryEntry? = null,
)

/** A book in the user's library, with its authors' names. */
@Serializable
data class BookLibraryItem(
    val id: String,
    val title: String,
    val year: Int? = null,
    val posterPath: String = "",
    val entry: LibraryEntry,
    val categories: List<String> = emptyList(),
    val authors: List<String> = emptyList(),
)

/** The user's books (`GET /api/library?type=book`); books are never on a media server. */
@Serializable
data class BookList(
    val items: List<BookLibraryItem>,
    override val total: Int,
    override val hasServers: Boolean = false,
    override val counts: Map<String, Int>,
    override val categoryCounts: Map<String, Int>,
) : ListCounts

@Serializable
data class AddRequest(val id: String, val status: String)

/** The answer to adding: the title with its new entry. */
@Serializable
data class AddedTitle(val id: String, val title: String, val entry: LibraryEntry)

/** A whole entry sent back after a removal (Undo); `updatedAt` is the server's. */
@Serializable
data class LibraryEntryRestore(val status: String, val rating: Double? = null, val addedAt: String? = null)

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
    val categories: List<String> = emptyList(),
    /** True when an administrator set the categories by hand. */
    val categoriesManual: Boolean = false,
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
    /** How many different people are in the whole cast and crew (`getMovieCredits`). */
    val castCount: Int = 0,
    val crewCount: Int = 0,
    val onServers: List<OnServer> = emptyList(),
    val serverRating: ServerRating? = null,
    val serverProgress: ServerProgress? = null,
    val watches: Watches = Watches(),
    val suggestions: List<Suggestion> = emptyList(),
    val entry: LibraryEntry? = null,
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

/** A department of the crew with its people, each once with all their jobs there. */
@Serializable
data class Department(val department: String, val people: List<Maker> = emptyList())

/** The whole cast and crew of a movie (`GET /api/movies/{id}/credits`). */
@Serializable
data class Credits(val cast: List<CastCredit> = emptyList(), val departments: List<Department> = emptyList())

/** The whole cast and crew of a series over all its seasons (`GET /api/series/{id}/credits`). */
@Serializable
data class SeriesCredits(val cast: List<SeriesCast> = emptyList(), val departments: List<Department> = emptyList())

/** A person's page (`GET /api/people/{id}`); the first open of one the catalog has no details of waits for the import. */
@Serializable
data class PersonPage(
    val id: String,
    val name: String,
    val originalName: String? = null,
    val knownFor: String? = null,
    val profilePath: String? = null,
    val birthday: String? = null,
    val deathday: String? = null,
    val placeOfBirth: String? = null,
    val biography: String? = null,
    val tmdbId: Long? = null, // null for an author TMDB doesn't know
    val imdbId: String? = null,
    /** The author's page on openlibrary.org; null for anyone who is no author there. */
    val openLibraryUrl: String? = null,
    val inLibrary: InLibrary = InLibrary(),
    val filmography: List<FilmographyGroup> = emptyList(),
    /** An author's books (`type` `book`), newest first, books without a year last; empty for anyone else. */
    val books: List<SearchItem> = emptyList(),
    /** The person's page on anilist.co; null for anyone who is not on AniList. */
    val anilistUrl: String? = null,
    /** A mangaka's manga (`type` `manga`), each with the person's `role`, newest first; empty for anyone else. */
    val manga: List<SearchItem> = emptyList(),
) {
    /** Known only as an author of books: the department reads "Author", not "Writing". */
    val onlyBooks: Boolean get() = books.isNotEmpty() && filmography.isEmpty() && manga.isEmpty()

    /** Known only as a maker of manga: the department reads "Mangaka". */
    val onlyManga: Boolean get() = manga.isNotEmpty() && filmography.isEmpty() && books.isEmpty()
}

/** The person's titles in the user's library, in all and by kind (watched and read are not the same thing). */
@Serializable
data class InLibrary(
    val total: Int = 0,
    val completed: Int = 0,
    val moviesAndSeries: LibraryCount = LibraryCount(),
    /** `completed`: read. */
    val books: LibraryCount = LibraryCount(),
    val manga: LibraryCount = LibraryCount(),
)

@Serializable
data class LibraryCount(val total: Int = 0, val completed: Int = 0)

/** What the person did (`Actor` or a crew job) and the movies and series they did it in, newest first. */
@Serializable
data class FilmographyGroup(val job: String, val department: String = "", val items: List<FilmographyItem> = emptyList())

@Serializable
data class FilmographyItem(
    /** A movie or a series (`type`), with the user's entry when it is in the library. */
    val title: SearchItem,
    val character: String? = null,
    val jobs: List<String> = emptyList(),
    /** A series: how many episodes the person is in; null for a movie. */
    val episodes: Int? = null,
    /** An actor of a series in the catalog: in how many regular seasons; else null. */
    val seasons: Int? = null,
)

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

/** An open suggestion from Plex: `library` (a status, maybe episodes) or `rating` (`null` removes it). */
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

/** [declineRest] with the sync screen's [asOf] declines every other suggestion that list had. */
@Serializable
data class SuggestionAnswers(
    val accept: List<SuggestionRef>? = null,
    val decline: List<SuggestionRef>? = null,
    val declineRest: Boolean? = null,
    val asOf: String? = null,
)

@Serializable
data class SkippedSuggestion(val id: Long, val reason: String)

@Serializable
data class SuggestionsApplied(
    val added: Int = 0,
    val changed: Int = 0,
    val rated: Int = 0,
    val declined: Int = 0,
    val skipped: List<SkippedSuggestion> = emptyList(),
)

/** A title as the bell and the sync screen name it. */
@Serializable
data class TitleRef(val id: String, val type: String, val title: String, val year: Int? = null, val posterPath: String = "") {
    val isSeries: Boolean get() = type == "series"
}

/** `GET /api/me/notifications`: what waits for the user (only the library types are counted). */
@Serializable
data class Bell(
    val count: Int = 0,
    val suggestions: BellSuggestions = BellSuggestions(),
    val notifications: List<Notification> = emptyList(),
) {
    /** The notifications this app can show; a kind of a newer server is left out of the list and of [shownCount]. */
    val known: List<Notification> get() = notifications.filter { it.kind in Notification.KINDS }

    /** The server's [count] without the notifications of a kind this app doesn't know: the number matches the rows. */
    val shownCount: Int get() = (count - (notifications.size - known.size)).coerceAtLeast(0)
}

@Serializable
data class BellSuggestions(val titles: Int = 0, val recent: List<TitleRef> = emptyList())

/**
 * `import_ready` (the Plex [account] with [accountId] has [titles] titles waiting on its import page), or a
 * problem that lasts: `plex_signin` (with [account]), `server_down` (with [server]).
 */
@Serializable
data class Notification(
    val id: Long,
    val kind: String,
    val createdAt: String = "",
    val server: String? = null,
    val account: String? = null,
    val accountId: Long? = null,
    val titles: Int? = null,
) {
    companion object {
        val KINDS = setOf("import_ready", "plex_signin", "server_down")
    }
}

/** What the user has now: `status` null when the title is not in the library. */
@Serializable
data class CurrentValue(val status: String? = null, val rating: Double? = null)

/** A suggestion as the sync screen shows it: with its title, its group and what the user has now. */
@Serializable
data class SuggestionRow(
    val id: Long,
    val version: Int,
    val kind: String,
    val status: String? = null,
    val episodes: List<EpisodeRef> = emptyList(),
    val rating: Double? = null,
    val server: String? = null,
    val eventAt: String = "",
    /** `add`, `status`, `episodes` or `rating`. */
    val group: String,
    val title: TitleRef,
    val current: CurrentValue = CurrentValue(),
    val library: String? = null,
    val removedAt: String? = null,
    /** How far the movie was played in Plex, in percent. */
    val progress: Int? = null,
)

/** One page of the sync screen (`GET /api/me/media/suggestions`), read as of [asOf]. */
@Serializable
data class SuggestionsPage(
    val asOf: String,
    val first: Boolean = false,
    val reading: Boolean = false,
    val total: Int = 0,
    val titles: Int = 0,
    val matching: Int = 0,
    val items: List<SuggestionRow> = emptyList(),
    /** The offset of the next page; null after the last. */
    val next: Int? = null,
)

@Serializable
data class ErrorBody(val error: ErrorDetail)

@Serializable
data class ErrorDetail(
    val code: String,
    val message: String = "",
    val fields: Map<String, String> = emptyMap(),
    val retryAfter: Long? = null,
)

@Serializable
data class SeriesCast(val person: Person, val character: String? = null, val episodes: Int? = null)

@Serializable
data class AgeRating(val country: String = "", val rating: String = "")

@Serializable
data class SeasonSummary(
    val number: Int,
    val name: String? = null,
    val posterPath: String? = null,
    val airDate: String? = null,
    val episodeCount: Int = 0,
    val watchedCount: Int = 0,
)

/** A series with its details (`GET /api/series/{id}`): the parts its page shows. */
@Serializable
data class Series(
    val id: String,
    val title: String,
    val originalTitle: String = "",
    val year: Int? = null,
    val posterPath: String = "",
    val backdropPath: String? = null,
    val firstAirDate: String? = null,
    val lastAirDate: String? = null,
    val nextAirDate: String? = null,
    val status: String? = null,
    val seasonCount: Int = 0,
    val episodeRuntime: Int? = null,
    val genres: List<String> = emptyList(),
    val categories: List<String> = emptyList(),
    /** True when an administrator set the categories by hand. */
    val categoriesManual: Boolean = false,
    val countries: List<String> = emptyList(),
    val originalLanguage: String? = null,
    val networks: List<String> = emptyList(),
    val companies: List<String> = emptyList(),
    val ageRating: AgeRating? = null,
    val overview: String? = null,
    val voteAverage: Double? = null,
    val voteCount: Long? = null,
    val cast: List<SeriesCast> = emptyList(),
    val makers: List<Maker> = emptyList(),
    val castCount: Int = 0,
    val crewCount: Int = 0,
    val seasons: List<SeasonSummary> = emptyList(),
    val progress: Progress = Progress(),
    val onServers: List<OnServer> = emptyList(),
    val serverRating: ServerRating? = null,
    val serverProgress: ServerProgress? = null,
    val watches: Watches = Watches(),
    val suggestions: List<Suggestion> = emptyList(),
    val entry: LibraryEntry? = null,
) {
    val creators: List<String> get() = makers.filter { "Creator" in it.jobs }.map { it.person.name }

    /** Ended or canceled: no new episodes are coming. */
    val isOver: Boolean get() = status == "Ended" || status == "Canceled"
}

@Serializable
data class SeriesRef(val id: String, val title: String)

@Serializable
data class Episode(
    val number: Int,
    val name: String? = null,
    val overview: String? = null,
    val airDate: String? = null,
    val runtime: Int? = null,
    val stillPath: String? = null,
    val voteAverage: Double? = null,
    val kind: String? = null,
    val watchedAt: String? = null,
    val serverProgress: ServerProgress? = null,
)

/** One season with its episodes (`GET /api/series/{id}/seasons/{n}`). */
@Serializable
data class Season(
    val series: SeriesRef,
    val number: Int,
    val name: String? = null,
    val posterPath: String? = null,
    val airDate: String? = null,
    val episodeCount: Int = 0,
    val watchedCount: Int = 0,
    val overview: String? = null,
    val episodes: List<Episode> = emptyList(),
    /** The season's first actors, its makers and the totals of its Cast & crew (as the series answer has them). */
    val cast: List<SeriesCast> = emptyList(),
    val makers: List<Maker> = emptyList(),
    val castCount: Int = 0,
    val crewCount: Int = 0,
)

/** An episode's people (`GET /api/series/{id}/seasons/{n}/episodes/{e}/credits`). */
@Serializable
data class EpisodeCredits(
    val cast: List<SeriesCast> = emptyList(),
    val guestStars: List<CastCredit> = emptyList(),
    val makers: List<Maker> = emptyList(),
    val departments: List<Department> = emptyList(),
)

/**
 * After marking or unmarking episodes: the entry (a mark may have added the
 * series or moved it to Watching) and the progress. `allWatched` and
 * `notAllWatched` ask the app to offer a status; the server never sets it.
 */
@Serializable
data class WatchResult(
    val entry: LibraryEntry? = null,
    val progress: Progress = Progress(),
    val allWatched: Boolean = false,
    val notAllWatched: Boolean = false,
)

@Serializable
data class WatchedUpTo(val season: Int, val episode: Int)

// The administrator's endpoints (`/api/admin/…`): the server refuses them to anyone else.

/** An account as the administrator's list of users shows it (`AdminAccount`). */
@Serializable
data class AdminAccount(
    val id: Long,
    val email: String,
    val displayName: String = "",
    val role: String,
    val createdAt: String,
    /** Null: no sign-in recorded. */
    val lastSignInAt: String? = null,
    /** How many titles are in the user's library. */
    val titles: Int = 0,
    /** When the administrator blocked the account; null: not blocked. */
    val blockedAt: String? = null,
) {
    val shownName: String get() = displayName.ifBlank { email }
    val isAdmin: Boolean get() = role == "admin"
}

/** `GET /api/admin/accounts`: a page of the accounts; [total] counts every match of the search. */
@Serializable
data class AdminAccountsPage(val total: Int, val accounts: List<AdminAccount>)

/** A one-time link to set a new password: the token comes only once. */
@Serializable
data class PasswordReset(val token: String, val expiresAt: String)

/** Only the total of a page of the administrator's catalog or people, for the menu's counts. */
@Serializable
data class AdminTotal(val total: Int)

/** A movie or a series of the shared catalog, as the administrator's catalog lists it (`CatalogItem`, `CatalogSeriesItem`). */
@Serializable
data class CatalogItem(
    val id: String,
    val title: String,
    val originalTitle: String = "",
    val year: Int? = null,
    val posterPath: String = "",
    val categories: List<String> = emptyList(),
    val addedAt: String,
    val refreshedAt: String,
    /** When the catalog refresh brings it up to date next; a time in the past: due now. */
    val nextRefreshAt: String,
    /** Why its last refresh failed; null when it worked. */
    val refreshError: RefreshError? = null,
    // A series' own fields.
    val firstAirDate: String? = null,
    val lastAirDate: String? = null,
    /** TMDB's status of a series: Returning Series, Ended, Canceled, … */
    val status: String? = null,
    val seasonCount: Int = 0,
    val episodeCount: Int = 0,
)

/** `not_found` or `wrong_answer`, and when. */
@Serializable
data class RefreshError(val code: String, val at: String)

@Serializable
data class CatalogPage(val total: Int, val items: List<CatalogItem>)

/** A person of the shared catalog, as the administrator's people list shows them (`AdminPerson`). */
@Serializable
data class AdminPerson(
    val id: String,
    val name: String,
    val originalName: String? = null,
    /** TMDB's department (Acting, Directing, …). */
    val knownFor: String? = null,
    val profilePath: String? = null,
    /** Catalog movies and series with a credit of theirs. */
    val movies: Int = 0,
    /** Catalog books they wrote. */
    val books: Int = 0,
    /** Catalog manga they made. */
    val manga: Int = 0,
    val pageLoaded: Boolean = false,
    val addedAt: String,
) {
    /** Known only from books: "Author" and "only from books". */
    val onlyBooks: Boolean get() = movies == 0 && books > 0 && manga == 0

    /** Known only from manga: "Mangaka" and "only from manga". */
    val onlyManga: Boolean get() = movies == 0 && books == 0 && manga > 0
}

@Serializable
data class AdminPeoplePage(val total: Int, val pagesLoaded: Int = 0, val people: List<AdminPerson>)

/** The catalog refresh at a glance (`RefreshStatus`). */
@Serializable
data class RefreshStatus(
    val keySet: Boolean,
    val running: Boolean,
    val dueNow: Int,
    val dueIn24Hours: Int,
    val dueIn7Days: Int,
    val failed: Int,
    val lastRound: RefreshRound? = null,
)

@Serializable
data class RefreshRound(
    val startedAt: String,
    /** Null while the round runs. */
    val finishedAt: String? = null,
    val refreshed: Int = 0,
    val failed: Int = 0,
    /** `tmdb_key_rejected`, `tmdb_rate_limited`, `tmdb_unavailable`, `openlibrary_rate_limited`, `openlibrary_unavailable`, `anilist_rate_limited`, `anilist_unavailable`, `internal`; null when it went through. */
    val stoppedBy: String? = null,
)

/** A title's categories (`TitleCategories`): the answer of setting them by hand or back to automatic. */
@Serializable
data class TitleCategories(val categories: List<String>, val categoriesManual: Boolean)

/** `PUT /api/admin/catalog/{id}/categories`. */
@Serializable
data class CategoriesUpdate(val categories: List<String>)

/** Whether anyone may create an account (`Registration`). */
@Serializable
data class Registration(val open: Boolean)

/** Sign-in protection (`SecuritySettings`): failed attempts before an e-mail is locked, 3 to 20. */
@Serializable
data class SecuritySettings(val maxLoginAttempts: Int)

/** The server's TMDB or MDBList key, described (`TMDBKey`, `MDBListKey`): never the key itself. */
@Serializable
data class ServiceKey(
    val configured: Boolean,
    /** TMDB only: `token` or `api_key`. */
    val format: String? = null,
    val last4: String? = null,
    val checkedAt: String? = null,
)

/** `PUT /api/admin/tmdb`, `PUT /api/admin/mdblist`. */
@Serializable
data class ServiceKeyInput(val key: String)
