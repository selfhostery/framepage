package io.github.selfhostery.framepage.data

import io.github.selfhostery.framepage.data.api.Entry
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow

/** A title of the user's library got this entry (`null`: it was removed). */
data class LibraryChange(val id: String, val entry: Entry?)

/**
 * Tells the screens kept underneath (Search, Library) that the user changed
 * their library on another screen, so they follow without a reload by hand.
 */
class LibraryChanges {
    private val flow = MutableSharedFlow<LibraryChange>(extraBufferCapacity = 16)
    val changes: SharedFlow<LibraryChange> = flow.asSharedFlow()

    fun changed(id: String, entry: Entry?) {
        flow.tryEmit(LibraryChange(id, entry))
    }
}
