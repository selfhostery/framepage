package io.github.selfhostery.framepage.data

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map

enum class ThemeMode { SYSTEM, LIGHT, DARK }

enum class LibrarySection { MOVIES, SERIES, BOOKS, MANGA }

/**
 * Choices that belong to this phone, not to the account: the theme and the
 * library section opened last. (The language is kept by Android itself,
 * see AppLanguage.)
 */
class DevicePrefs(private val store: DataStore<Preferences>) {
    val theme: Flow<ThemeMode> = store.data.map { p ->
        ThemeMode.entries.firstOrNull { it.name == p[THEME] } ?: ThemeMode.SYSTEM
    }

    val librarySection: Flow<LibrarySection> = store.data.map { p ->
        LibrarySection.entries.firstOrNull { it.name == p[SECTION] } ?: LibrarySection.MOVIES
    }

    suspend fun setTheme(mode: ThemeMode) {
        store.edit { it[THEME] = mode.name }
    }

    suspend fun setLibrarySection(section: LibrarySection) {
        store.edit { it[SECTION] = section.name }
    }

    private companion object {
        val THEME = stringPreferencesKey("theme")
        val SECTION = stringPreferencesKey("library_section")
    }
}
