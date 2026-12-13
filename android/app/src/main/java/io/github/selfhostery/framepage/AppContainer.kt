package io.github.selfhostery.framepage

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.Preferences
import coil3.ImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import io.github.selfhostery.framepage.data.AndroidNetworkMonitor
import io.github.selfhostery.framepage.data.DevicePrefs
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.session.KeystoreTokenCipher
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.data.session.TokenCipher
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.platform.Browser
import io.github.selfhostery.framepage.platform.CustomTabsBrowser
import io.github.selfhostery.framepage.platform.SystemAppLanguage
import io.github.selfhostery.framepage.platform.deviceName
import io.github.selfhostery.framepage.ui.adminview.AdminViewSwitch
import io.github.selfhostery.framepage.ui.bell.BellModel
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.series.EpisodeMarks
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import okhttp3.OkHttpClient
import java.io.File

/**
 * Everything the screens use, made once per app. Tests build one with fakes
 * (a cipher without the Keystore, a fake network, browser and language).
 */
class AppContainer(
    context: Context,
    private val filesDir: File = context.filesDir,
    cipher: TokenCipher = KeystoreTokenCipher(),
    val network: NetworkMonitor = AndroidNetworkMonitor(context),
    val browser: Browser = CustomTabsBrowser,
    val language: AppLanguage = SystemAppLanguage,
    val deviceName: String = deviceName(),
    baseHttpClient: OkHttpClient = OkHttpClient(),
    /** Where the storage on the phone reads and writes; tests stop it before they delete their folder. */
    val storeScope: CoroutineScope = CoroutineScope(Dispatchers.IO + SupervisorJob()),
) {
    private fun dataStore(name: String): DataStore<Preferences> =
        PreferenceDataStoreFactory.create(scope = storeScope) { File(filesDir, "datastore/$name.preferences_pb") }

    val session = SessionRepository(dataStore("session"), cipher)
    val prefs = DevicePrefs(dataStore("device"))
    val api = ApiClient(session, baseHttpClient)

    /** For work that outlives a screen, such as "Undo" after the movie page was left. */
    val appScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    val messages = Messages()
    val libraryChanges = LibraryChanges()

    /** Marking episodes, with the offers of a status and Undo; it outlives the screens too. */
    val episodeMarks = EpisodeMarks(api, session, network, language, messages, libraryChanges, appScope)

    /** What waits for the user's decision: the bell's count and list, shared by the screens. */
    val bell = BellModel(api, session, network, language, libraryChanges, appScope)

    /** The administrator's view switch: its save outlives the screen it was made on. */
    val adminView = AdminViewSwitch(api, session, network, messages, appScope)

    /** Posters come from the server with the session's key, through the API's client. */
    val imageLoader: ImageLoader = ImageLoader.Builder(context)
        .components { add(OkHttpNetworkFetcherFactory(callFactory = { api.okHttp })) }
        .build()
}
