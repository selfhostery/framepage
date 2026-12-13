package io.github.selfhostery.framepage.testing

import android.content.Context
import android.os.Looper
import androidx.test.core.app.ApplicationProvider
import io.github.selfhostery.framepage.AppContainer
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.session.TokenCipher
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.platform.Browser
import org.robolectric.Shadows.shadowOf
import kotlinx.coroutines.cancel
import kotlinx.coroutines.job
import okhttp3.OkHttpClient
import java.io.File
import java.io.IOException
import java.nio.file.Files
import java.util.Base64
import java.util.concurrent.CopyOnWriteArrayList

/** Robolectric has no Android Keystore: the tests' cipher only encodes, and marks what it sealed. */
class FakeCipher : TokenCipher {
    override fun encrypt(plain: String): String = "sealed:" + Base64.getEncoder().encodeToString(plain.toByteArray())
    override fun decrypt(sealed: String): String? =
        sealed.removePrefix("sealed:").takeIf { sealed.startsWith("sealed:") }?.let { String(Base64.getDecoder().decode(it)) }
}

class FakeNetwork(@Volatile var online: Boolean = true) : NetworkMonitor {
    override fun isOnline() = online
}

class RecordingBrowser : Browser {
    val opened = CopyOnWriteArrayList<String>()

    /** The links opened in the app that takes them (Plex). */
    val viewed = CopyOnWriteArrayList<String>()

    override fun open(context: Context, url: String) {
        opened += url
    }

    override fun view(context: Context, url: String) {
        viewed += url
    }
}

class FakeLanguage(var tag: String? = null) : AppLanguage {
    override fun chosen() = tag
    override fun choose(tag: String?) {
        this.tag = tag
    }
}

/** An [AppContainer] on a fresh folder, with fakes for what Robolectric can't do. */
class TestApp {
    val context: Context = ApplicationProvider.getApplicationContext()
    val dir: File = Files.createTempDirectory("framepage-test").toFile()
    val network = FakeNetwork()
    val browser = RecordingBrowser()
    val language = FakeLanguage()

    /** While true, every request fails as if the server didn't answer. */
    @Volatile var serverDown = false

    val container = AppContainer(
        context = context,
        filesDir = dir,
        cipher = FakeCipher(),
        network = network,
        browser = browser,
        language = language,
        deviceName = "Android · Test phone",
        baseHttpClient = OkHttpClient.Builder()
            .addInterceptor { chain -> if (serverDown) throw IOException("server down") else chain.proceed(chain.request()) }
            .build(),
    )

    /**
     * The screens of the test may still be saving (a ViewModel's write after
     * the test's last check): the storage is stopped, and a write already
     * under way finishes, before the folder goes. A write asked for later is
     * cancelled instead of failing on a folder that is gone. The main looper
     * keeps running meanwhile: DataStore runs an edit's change on the caller's
     * thread, so blocking it here would never let a write under way end.
     */
    fun close() {
        container.appScope.cancel()
        val store = container.storeScope.coroutineContext.job
        store.cancel()
        awaitUntil { store.isCompleted }
        dir.deleteRecursively()
    }
}

/** Runs the main looper until [condition] holds, while network threads do their work; fails after [timeoutMs]. */
fun awaitUntil(timeoutMs: Long = 5_000, condition: () -> Boolean) {
    val end = System.currentTimeMillis() + timeoutMs
    while (System.currentTimeMillis() < end) {
        // idleFor, not idle: delayed work (a debounce) needs the clock of the paused looper to move.
        shadowOf(Looper.getMainLooper()).idleFor(java.time.Duration.ofMillis(10))
        if (condition()) return
        Thread.sleep(10)
    }
    throw AssertionError("condition not met within $timeoutMs ms")
}
