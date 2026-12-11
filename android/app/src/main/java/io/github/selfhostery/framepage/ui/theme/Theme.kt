package io.github.selfhostery.framepage.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.ExperimentalTextApi
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ThemeMode

// The palette of DESIGN.md (web/src/index.css): navy and amber, the status colors.

private val Navy = Color(0xFF071A33)
private val Amber = Color(0xFFFFB91F)

private val DarkColors = darkColorScheme(
    primary = Amber,
    onPrimary = Navy,
    primaryContainer = Amber,
    onPrimaryContainer = Navy,
    secondaryContainer = Color(0xFF3A3318),
    onSecondaryContainer = Color(0xFFFFD77A),
    background = Color(0xFF06111F),
    onBackground = Color(0xFFE8EEF6),
    surface = Color(0xFF06111F),
    onSurface = Color(0xFFE8EEF6),
    surfaceVariant = Color(0xFF12284A),
    onSurfaceVariant = Color(0xFF8FA0B6),
    surfaceContainerLowest = Color(0xFF06111F),
    surfaceContainerLow = Color(0xFF0A1A2E),
    surfaceContainer = Color(0xFF0C1D33),
    surfaceContainerHigh = Color(0xFF102540),
    surfaceContainerHighest = Color(0xFF12284A),
    outline = Color(0xFF4A5F7E),
    outlineVariant = Color(0xFF1C3150),
    error = Color(0xFFFF8A98),
    onError = Navy,
    errorContainer = Color(0xFF3B1620),
    onErrorContainer = Color(0xFFFFC9D0),
    inverseSurface = Color(0xFFE8EEF6),
    inverseOnSurface = Navy,
)

private val LightColors = lightColorScheme(
    // Amber text is too faint on white: links and focus use the dark amber of the web app.
    primary = Color(0xFF8A5800),
    onPrimary = Color.White,
    primaryContainer = Amber,
    onPrimaryContainer = Navy,
    secondaryContainer = Color(0xFFFFE3A3),
    onSecondaryContainer = Navy,
    background = Color(0xFFF3F6FA),
    onBackground = Color(0xFF0B1B30),
    surface = Color(0xFFF3F6FA),
    onSurface = Color(0xFF0B1B30),
    surfaceVariant = Color(0xFFEEF2F8),
    onSurfaceVariant = Color(0xFF546378),
    surfaceContainerLowest = Color.White,
    surfaceContainerLow = Color.White,
    surfaceContainer = Color.White,
    surfaceContainerHigh = Color(0xFFEEF2F8),
    surfaceContainerHighest = Color(0xFFE4EAF2),
    outline = Color(0xFF7D8A9C),
    outlineVariant = Color(0xFFDBE2EC),
    error = Color(0xFFC23B4E),
    onError = Color.White,
    errorContainer = Color(0xFFFDE7EA),
    onErrorContainer = Color(0xFF7A1626),
)

/** Colors Material doesn't name: the statuses and the rating star. */
@Immutable
data class ExtraColors(
    val planning: Color,
    val watching: Color,
    val completed: Color,
    val dropped: Color,
    val paused: Color,
    val star: Color,
)

private val DarkExtra = ExtraColors(
    planning = Color(0xFF8FA6FF),
    watching = Color(0xFF5FD3DC),
    completed = Color(0xFF6BD68F),
    dropped = Color(0xFFFF8A98),
    paused = Color(0xFFC3B2F0),
    star = Amber,
)

private val LightExtra = ExtraColors(
    planning = Color(0xFF3F63D8),
    watching = Color(0xFF0E7C86),
    completed = Color(0xFF2D8A4E),
    dropped = Color(0xFFC23B4E),
    paused = Color(0xFF6B55A8),
    star = Color(0xFFE8A10C),
)

val LocalExtraColors = staticCompositionLocalOf { DarkExtra }

@OptIn(ExperimentalTextApi::class)
private fun noto(weight: FontWeight) =
    Font(R.font.noto_sans, weight, variationSettings = FontVariation.Settings(FontVariation.weight(weight.weight)))

/** Noto Sans, as in the web app: one variable font with every weight. */
val NotoSans = FontFamily(
    noto(FontWeight.Normal),
    noto(FontWeight.Medium),
    noto(FontWeight.SemiBold),
    noto(FontWeight.Bold),
)

private val Base = Typography()
private val AppTypography = Typography(
    displayLarge = Base.displayLarge.copy(fontFamily = NotoSans),
    displayMedium = Base.displayMedium.copy(fontFamily = NotoSans),
    displaySmall = Base.displaySmall.copy(fontFamily = NotoSans),
    headlineLarge = Base.headlineLarge.copy(fontFamily = NotoSans, fontWeight = FontWeight.Bold),
    headlineMedium = Base.headlineMedium.copy(fontFamily = NotoSans, fontWeight = FontWeight.Bold),
    headlineSmall = Base.headlineSmall.copy(fontFamily = NotoSans, fontWeight = FontWeight.Bold),
    titleLarge = Base.titleLarge.copy(fontFamily = NotoSans, fontWeight = FontWeight.SemiBold),
    titleMedium = Base.titleMedium.copy(fontFamily = NotoSans, fontWeight = FontWeight.SemiBold),
    titleSmall = Base.titleSmall.copy(fontFamily = NotoSans, fontWeight = FontWeight.SemiBold),
    bodyLarge = Base.bodyLarge.copy(fontFamily = NotoSans),
    bodyMedium = Base.bodyMedium.copy(fontFamily = NotoSans),
    bodySmall = Base.bodySmall.copy(fontFamily = NotoSans),
    labelLarge = Base.labelLarge.copy(fontFamily = NotoSans, fontWeight = FontWeight.SemiBold),
    labelMedium = Base.labelMedium.copy(fontFamily = NotoSans, fontWeight = FontWeight.Medium),
    labelSmall = Base.labelSmall.copy(fontFamily = NotoSans, fontWeight = FontWeight.Medium),
)

@Composable
fun isDark(mode: ThemeMode): Boolean = when (mode) {
    ThemeMode.SYSTEM -> isSystemInDarkTheme()
    ThemeMode.LIGHT -> false
    ThemeMode.DARK -> true
}

@Composable
fun FramepageTheme(dark: Boolean, content: @Composable () -> Unit) {
    val colors: ColorScheme = if (dark) DarkColors else LightColors
    CompositionLocalProvider(LocalExtraColors provides if (dark) DarkExtra else LightExtra) {
        MaterialTheme(colorScheme = colors, typography = AppTypography, content = content)
    }
}
