package io.github.selfhostery.framepage.data

import io.github.selfhostery.framepage.data.api.LibraryEntry
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow

/**
 * A title of the user's library got this entry (`null`: it was removed). A null
 * [id]: titles changed on the server in ways the app didn't see (accepted
 * suggestions of Plex), so a screen that shows any asks for them again.
 */
data class LibraryChange(val id: String?, val entry: LibraryEntry?) {
    val known: Boolean get() = id != null

    fun concerns(titleId: String): Boolean = id == null || id == titleId
}

/**
 * Tells the screens kept underneath (Search, Library) that the user changed
 * their library on another screen, so they follow without a reload by hand.
 */
class LibraryChanges {
    private val flow = MutableSharedFlow<LibraryChange>(extraBufferCapacity = 16)
    val changes: SharedFlow<LibraryChange> = flow.asSharedFlow()

    fun changed(id: String, entry: LibraryEntry?) {
        flow.tryEmit(LibraryChange(id, entry))
    }

    /** Titles changed by the server (accepted suggestions): what they have now is asked again where shown. */
    fun changedOnServer() {
        flow.tryEmit(LibraryChange(null, null))
    }
}
