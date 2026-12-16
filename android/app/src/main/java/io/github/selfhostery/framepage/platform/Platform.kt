package io.github.selfhostery.framepage.platform

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.appcompat.app.AppCompatDelegate
import androidx.browser.customtabs.CustomTabsIntent
import androidx.core.net.toUri
import androidx.core.os.LocaleListCompat
import java.util.Locale

/** Opens a page of the website, in a Custom Tab (the browser's own, sharing its sign-in). */
interface Browser {
    fun open(context: Context, url: String)

    /**
     * Opens a link in the app that handles it (a title on a Plex server opens
     * in the Plex app when it takes such links), otherwise in the browser.
     */
    fun view(context: Context, url: String) {
        val intent = Intent(Intent.ACTION_VIEW, url.toUri()).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        try {
            context.startActivity(intent)
        } catch (_: ActivityNotFoundException) {
            open(context, url)
        }
    }
}

object CustomTabsBrowser : Browser {
    override fun open(context: Context, url: String) {
        val uri = url.toUri()
        try {
            CustomTabsIntent.Builder().setShowTitle(true).build().launchUrl(context, uri)
        } catch (_: ActivityNotFoundException) {
            // No browser with Custom Tabs: any app that opens web pages will do.
            runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, uri).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
        }
    }
}

/** The language of the app's texts: the phone's, or one chosen in Settings. */
interface AppLanguage {
    /** `en`, `ru` or `de`, or null to follow the phone. */
    fun chosen(): String?

    fun choose(tag: String?)

    /** The language the texts are shown in now: `en`, `ru` or `de`. Also the API's `lang`. */
    fun current(): String = appLanguageOf(chosen() ?: Locale.getDefault().language)
}

/** The app's languages; English is the default, as for its texts. */
val APP_LANGUAGES = listOf("en", "ru", "de")

/** The app's language for a language tag: English when the app doesn't have it. */
fun appLanguageOf(tag: String?): String = tag?.takeIf { it in APP_LANGUAGES } ?: "en"

/**
 * Android's per-app language: kept by the system from Android 13 and by
 * AppCompat before (the `autoStoreLocales` service in the manifest), so it is
 * stored on the phone and shown in the system's app settings too.
 */
object SystemAppLanguage : AppLanguage {
    override fun chosen(): String? =
        AppCompatDelegate.getApplicationLocales().takeUnless { it.isEmpty }?.get(0)?.language

    override fun choose(tag: String?) {
        AppCompatDelegate.setApplicationLocales(
            if (tag == null) LocaleListCompat.getEmptyLocaleList() else LocaleListCompat.forLanguageTags(tag),
        )
    }

    override fun current(): String {
        return appLanguageOf(chosen() ?: LocaleListCompat.getAdjustedDefault()[0]?.language)
    }
}

/** The name of this phone for the server's list of sessions: "Android · Pixel 8". */
fun deviceName(): String {
    val model = Build.MODEL.orEmpty().trim()
    val maker = Build.MANUFACTURER.orEmpty().trim()
    val name = when {
        model.isEmpty() -> "Android"
        maker.isNotEmpty() && !model.startsWith(maker, ignoreCase = true) && maker.lowercase() != "google" ->
            "Android · ${maker.replaceFirstChar { it.titlecase() }} $model"
        else -> "Android · $model"
    }
    // The server takes 1–64 characters without control or invisible format characters.
    return name.filter { !Character.isISOControl(it) && Character.getType(it) != Character.FORMAT.toInt() }.take(64)
}
