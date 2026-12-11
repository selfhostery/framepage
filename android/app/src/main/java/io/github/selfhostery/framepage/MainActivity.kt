package io.github.selfhostery.framepage

import android.os.Bundle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.appcompat.app.AppCompatActivity
import io.github.selfhostery.framepage.ui.FramepageApp

/**
 * The one activity. AppCompatActivity, because AppCompat applies the language
 * chosen in Settings on Android versions before 13.
 */
class MainActivity : AppCompatActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        val container = (application as FramepageApplication).container
        setContent { FramepageApp(container) }
    }
}
