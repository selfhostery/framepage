package io.github.selfhostery.framepage.ui.series

import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.UpNext
import io.github.selfhostery.framepage.data.api.WatchResult
import io.github.selfhostery.framepage.data.api.WatchedUpTo
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Message
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

/** What a mark is for: one episode, a whole season, or everything up to an episode. */
sealed interface WatchTarget {
    data class Episode(val season: Int, val episode: Int) : WatchTarget

    data class Season(val season: Int) : WatchTarget

    data class UpTo(val season: Int, val episode: Int) : WatchTarget
}

/** The season as it shows right after a mark (before the server answers): [target]'s aired episodes watched at [now], or not. */
fun io.github.selfhostery.framepage.data.api.Season.withMarks(target: WatchTarget, watched: Boolean, now: String): io.github.selfhostery.framepage.data.api.Season {
    val marked = episodes.map { e ->
        val hit = when (target) {
            is WatchTarget.Episode -> e.number == target.episode
            is WatchTarget.Season -> !watched || hasAired(e.airDate)
            is WatchTarget.UpTo -> e.number <= target.episode && hasAired(e.airDate)
        }
        when {
            !hit -> e
            watched -> if (e.watchedAt == null) e.copy(watchedAt = now) else e
            else -> e.copy(watchedAt = null)
        }
    }
    return copy(episodes = marked, watchedCount = marked.count { it.watchedAt != null })
}

/**
 * Marking a series' episodes watched, and the messages that follow, as the
 * website does (web/src/lib/markNext.ts). The status never changes by itself:
 * after the last episode of a finished series the app offers Watched, and
 * after unmarking one of a Watched series it offers Watching. The work runs in
 * the app's scope, so an answer, an offer or Undo still comes after the screen
 * was left; the screens kept underneath follow through [LibraryChanges].
 */
class EpisodeMarks(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    private val messages: Messages,
    private val libraryChanges: LibraryChanges,
    private val appScope: CoroutineScope,
) {
    private val serverName: String get() = session.state.value.server?.let(ServerAddress::display).orEmpty()

    /**
     * Marks go to the server one at a time, in the order they were made: a tick
     * and its quick untick must not arrive the other way round. The mutex is fair,
     * and the coroutines that send start at once, so they queue in call order.
     */
    private val order = Mutex()

    private suspend fun send(seriesId: String, target: WatchTarget, watched: Boolean, generation: Int): ApiResult<WatchResult> = order.withLock {
        // A mark queued by a session that has ended since is not sent with the next session's key.
        if (session.state.value.generation != generation) return@withLock ApiResult.Err(ApiFailure.SessionExpired)
        val server = api.api() ?: return@withLock ApiResult.Err(ApiFailure.SessionExpired)
        val lang = language.current()
        apiCall(network) {
            when (target) {
                is WatchTarget.Episode ->
                    if (watched) {
                        server.markEpisode(seriesId, target.season, target.episode, lang)
                    } else {
                        server.unmarkEpisode(seriesId, target.season, target.episode, lang)
                    }
                is WatchTarget.Season ->
                    if (watched) server.markSeason(seriesId, target.season, lang) else server.unmarkSeason(seriesId, target.season, lang)
                is WatchTarget.UpTo -> server.markWatchedUpTo(seriesId, WatchedUpTo(target.season, target.episode), lang)
            }
        }
    }

    private fun showFailure(failure: ApiFailure) {
        // An ended session has its own dialog.
        if (failure == ApiFailure.SessionExpired) return
        val server = serverName
        messages.show { res -> failureText(res, failure, server) }
    }

    /**
     * Marks or unmarks; [onDone] gets the answer, or null when it failed (a
     * message says why). An answer that asks for it offers a status.
     */
    fun mark(seriesId: String, title: String, target: WatchTarget, watched: Boolean, onDone: (WatchResult?) -> Unit = {}) {
        val generation = session.state.value.generation
        appScope.launch(start = CoroutineStart.UNDISPATCHED) {
            val result = send(seriesId, target, watched, generation)
            if (session.state.value.generation != generation) return@launch onDone(null)
            when (result) {
                is ApiResult.Ok -> {
                    libraryChanges.changed(seriesId, result.value.entry)
                    onDone(result.value)
                    offer(seriesId, title, result.value)
                }
                is ApiResult.Err -> {
                    onDone(null)
                    showFailure(result.failure)
                }
            }
        }
    }

    /**
     * Marks the episode up next (My series, the series page) with "S2 E5
     * watched" and Undo; after the last episode of a finished series the
     * message offers Watched instead, with Undo beside it. Undo takes back the
     * mark only.
     */
    fun markNext(seriesId: String, title: String, next: UpNext, onDone: (WatchResult?) -> Unit = {}) {
        val generation = session.state.value.generation
        val target = WatchTarget.Episode(next.season, next.episode)
        appScope.launch(start = CoroutineStart.UNDISPATCHED) {
            val result = send(seriesId, target, true, generation)
            if (session.state.value.generation != generation) return@launch onDone(null)
            when (result) {
                is ApiResult.Ok -> {
                    libraryChanges.changed(seriesId, result.value.entry)
                    onDone(result.value)
                    val undo = { undo(seriesId, title, next, generation) }
                    if (result.value.allWatched) {
                        messages.show(
                            Message(
                                text = { res -> res.getString(R.string.offer_watched, title) },
                                actionLabel = R.string.offer_watched_action,
                                onAction = { setStatus(seriesId, title, "completed", generation) },
                                secondLabel = R.string.undo,
                                onSecond = undo,
                            ),
                        )
                    } else {
                        messages.show(Message({ res -> res.getString(R.string.episode_marked, code(res, next)) }, R.string.undo, onAction = undo))
                    }
                }
                is ApiResult.Err -> {
                    onDone(null)
                    showFailure(result.failure)
                }
            }
        }
    }

    private fun code(res: android.content.res.Resources, n: UpNext) = res.getString(R.string.episode_code, n.season, n.episode)

    private fun undo(seriesId: String, title: String, next: UpNext, generation: Int) {
        if (session.state.value.generation != generation) return
        appScope.launch(start = CoroutineStart.UNDISPATCHED) {
            val result = send(seriesId, WatchTarget.Episode(next.season, next.episode), false, generation)
            if (session.state.value.generation != generation) return@launch
            when (result) {
                is ApiResult.Ok -> {
                    libraryChanges.changed(seriesId, result.value.entry)
                    offer(seriesId, title, result.value)
                }
                is ApiResult.Err -> {
                    val failure = result.failure
                    if (failure == ApiFailure.SessionExpired) return@launch
                    val server = serverName
                    messages.show(
                        Message({ res -> res.getString(R.string.unmark_failed, code(res, next), failureText(res, failure, server)) }, R.string.undo) {
                            undo(seriesId, title, next, generation)
                        },
                    )
                }
            }
        }
    }

    /** The status the answer asks to offer, if any: Watched after the last episode, Watching after unmarking one. */
    private fun offer(seriesId: String, title: String, result: WatchResult) {
        val generation = session.state.value.generation
        when {
            result.allWatched -> messages.show(
                Message({ res -> res.getString(R.string.offer_watched, title) }, R.string.offer_watched_action) {
                    setStatus(seriesId, title, "completed", generation)
                },
            )
            result.notAllWatched -> messages.show(
                Message({ res -> res.getString(R.string.offer_watching, title) }, R.string.offer_watching_action) {
                    setStatus(seriesId, title, "watching", generation)
                },
            )
        }
    }

    /** The offered status, set when the user says so. */
    private fun setStatus(seriesId: String, title: String, status: String, generation: Int) {
        if (session.state.value.generation != generation) return
        val server = api.api() ?: return
        appScope.launch {
            val result = apiCall(network) { server.updateEntry(seriesId, buildJsonObject { put("status", JsonPrimitive(status)) }) }
            if (session.state.value.generation != generation) return@launch
            when (result) {
                is ApiResult.Ok -> libraryChanges.changed(seriesId, result.value)
                is ApiResult.Err -> {
                    val failure = result.failure
                    if (failure == ApiFailure.SessionExpired) return@launch
                    val server = serverName
                    val text = if (status == "completed") R.string.offer_watched_failed else R.string.offer_watching_failed
                    messages.show { res -> res.getString(text, title, failureText(res, failure, server)) }
                }
            }
        }
    }
}
