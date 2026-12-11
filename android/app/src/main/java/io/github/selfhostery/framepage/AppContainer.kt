package io.github.selfhostery.framepage

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.Preferences
import coil3.ImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import io.github.selfhostery.framepage.data.AndroidNetworkMonitor
import io.github.selfhostery.framepage.data.DevicePrefs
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
) {
    private fun dataStore(name: String): DataStore<Preferences> =
        PreferenceDataStoreFactory.create { File(filesDir, "datastore/$name.preferences_pb") }

    val session = SessionRepository(dataStore("session"), cipher)
    val prefs = DevicePrefs(dataStore("device"))
    val api = ApiClient(session, baseHttpClient)

    /** Posters come from the server with the session's key, through the API's client. */
    val imageLoader: ImageLoader = ImageLoader.Builder(context)
        .components { add(OkHttpNetworkFetcherFactory(callFactory = { api.okHttp })) }
        .build()
}
