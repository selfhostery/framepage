package io.github.selfhostery.framepage.data

import io.github.selfhostery.framepage.data.api.Entry
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow

/** A title of the user's list got this entry (`null`: it was removed). */
data class ListChange(val id: String, val entry: Entry?)

/**
 * Tells the screens kept underneath (Search, Library) that the user changed
 * their list on another screen, so they follow without a reload by hand.
 */
class ListChanges {
    private val flow = MutableSharedFlow<ListChange>(extraBufferCapacity = 16)
    val changes: SharedFlow<ListChange> = flow.asSharedFlow()

    fun changed(id: String, entry: Entry?) {
        flow.tryEmit(ListChange(id, entry))
    }
}
