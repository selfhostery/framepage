package io.github.selfhostery.framepage.ui.common

import android.content.res.Resources
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.ApiFailure
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow

/**
 * A short message at the bottom of the app (a snackbar), maybe with an action
 * such as Undo, and maybe a second one beside it ("Mark watched" and "Undo").
 */
class Message(
    val text: (Resources) -> String,
    val actionLabel: Int? = null,
    val secondLabel: Int? = null,
    val onSecond: (() -> Unit)? = null,
    // Last, so that a trailing lambda is the action.
    val onAction: (() -> Unit)? = null,
)

/**
 * The app's messages, shown by the main screen's snackbar. They come from
 * ViewModels too, and outlive the screen that sent them: "Undo" still works
 * after the movie page was left.
 */
class Messages {
    private val flow = MutableSharedFlow<Message>(extraBufferCapacity = 16)
    val messages: SharedFlow<Message> = flow.asSharedFlow()

    fun show(message: Message) {
        flow.tryEmit(message)
    }

    fun show(text: (Resources) -> String) = show(Message(text))
}

/**
 * Why a change wasn't made, in a sentence: no network, the server doesn't
 * answer, or the API's error code (the movie ones as the web app words them).
 */
fun failureText(res: Resources, failure: ApiFailure, server: String): String = when (failure) {
    ApiFailure.Offline -> res.getString(R.string.action_offline)
    ApiFailure.Unreachable -> res.getString(R.string.action_unreachable, server)
    ApiFailure.SessionExpired -> res.getString(R.string.expired_short)
    is ApiFailure.Server -> when (failure.code) {
        "tmdb_unavailable", "tmdb_rate_limited" -> res.getString(R.string.error_tmdb_unavailable)
        "tmdb_key_missing", "tmdb_key_rejected" -> res.getString(R.string.error_not_set_up)
        "movie_not_found" -> res.getString(R.string.error_movie_not_found)
        "series_not_found" -> res.getString(R.string.error_series_not_found)
        "book_not_found" -> res.getString(R.string.error_book_not_found)
        // Only books come from Open Library.
        "openlibrary_unavailable" -> res.getString(R.string.error_openlibrary_unavailable_books)
        "openlibrary_rate_limited" -> res.getString(R.string.error_openlibrary_rate_limited_books)
        "manga_not_found" -> res.getString(R.string.error_manga_not_found)
        // Only manga come from AniList.
        "anilist_unavailable" -> res.getString(R.string.error_anilist_unavailable_manga)
        "anilist_rate_limited" -> res.getString(R.string.error_anilist_rate_limited_manga)
        "not_in_library" -> res.getString(R.string.error_not_in_library)
        "season_not_found" -> res.getString(R.string.error_season_not_found)
        "episode_not_found" -> res.getString(R.string.error_episode_not_found)
        "account_not_found" -> res.getString(R.string.error_account_not_found)
        "title_not_found" -> res.getString(R.string.error_title_not_found)
        "cannot_delete_self" -> res.getString(R.string.error_cannot_delete_self)
        "last_admin" -> res.getString(R.string.error_last_admin)
        "cannot_block_admin" -> res.getString(R.string.error_cannot_block_admin)
        "forbidden" -> res.getString(R.string.error_admins_only)
        "validation_failed" ->
            if (failure.fields["episode"] == "not_allowed") res.getString(R.string.error_not_aired) else res.getString(R.string.error_server_text)
        else -> res.getString(R.string.error_server_text)
    }
    ApiFailure.Unexpected -> res.getString(R.string.error_server_text)
}
