package io.github.selfhostery.framepage

import android.app.Application

class FramepageApplication : Application() {
    val container: AppContainer by lazy { AppContainer(this) }
}
