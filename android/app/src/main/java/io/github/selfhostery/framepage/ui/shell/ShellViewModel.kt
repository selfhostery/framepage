package io.github.selfhostery.framepage.ui.shell

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.DevicePrefs
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.apiCall
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/** The sizes of the user's lists, next to the sections in the menu; null until known. */
data class LibraryCounts(val movies: Int? = null, val series: Int? = null)

/** The menu and the library section: which one is open, and the counts beside them. */
class ShellViewModel(
    private val api: ApiClient,
    private val network: NetworkMonitor,
    private val prefs: DevicePrefs,
) : ViewModel() {
    private val _counts = MutableStateFlow(LibraryCounts())
    val counts: StateFlow<LibraryCounts> = _counts.asStateFlow()

    val section: StateFlow<LibrarySection> =
        prefs.librarySection.stateIn(viewModelScope, SharingStarted.Eagerly, LibrarySection.MOVIES)

    fun chooseSection(section: LibrarySection) {
        viewModelScope.launch { prefs.setLibrarySection(section) }
    }

    /** Asked whenever the menu opens, so the numbers follow the lists. A failure keeps the old ones. */
    fun refreshCounts() {
        val server = api.api() ?: return
        viewModelScope.launch {
            val movies = async { apiCall(network) { server.listTotal("movie").total } }
            val series = async { apiCall(network) { server.listTotal("series").total } }
            val m = movies.await()
            val s = series.await()
            _counts.value = LibraryCounts(
                movies = (m as? ApiResult.Ok)?.value ?: _counts.value.movies,
                series = (s as? ApiResult.Ok)?.value ?: _counts.value.series,
            )
        }
    }
}
