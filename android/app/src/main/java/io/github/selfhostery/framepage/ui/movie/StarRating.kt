package io.github.selfhostery.framepage.ui.movie

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.ui.library.formatRating
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors
import kotlin.math.ceil
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.sin

/** The rating at [x] of a row [width] wide: halves of ten stars, 0.5 at least. */
fun ratingAt(x: Float, width: Float): Double {
    if (width <= 0f) return 0.5
    return (ceil(x / width * 20.0) / 2.0).coerceIn(0.5, 10.0)
}

/**
 * Ten stars in halves, set by dragging along the row (48 dp high) or by a
 * tap: half a star is too small to hit on its own. The value follows the
 * finger and is saved when it is lifted. For TalkBack the row is a slider
 * (0 is no rating), changed with the volume keys or a swipe.
 */
@Composable
fun StarRating(value: Double?, enabled: Boolean, onChange: (Double?) -> Unit, modifier: Modifier = Modifier) {
    var dragging by remember { mutableStateOf<Double?>(null) }
    val change by rememberUpdatedState(onChange)
    val shown = dragging ?: value ?: 0.0
    val label = stringResource(R.string.my_rating_label)
    val state = if (shown > 0) stringResource(R.string.rating_value, formatRating(shown)) else stringResource(R.string.no_rating)
    val star = LocalExtraColors.current.star
    val empty = MaterialTheme.colorScheme.outlineVariant

    val input = if (!enabled) {
        Modifier
    } else {
        Modifier
            .pointerInput(Unit) {
                detectTapGestures(onTap = { o -> change(ratingAt(o.x, size.width.toFloat())) })
            }
            .pointerInput(Unit) {
                detectHorizontalDragGestures(
                    onDragStart = { o -> dragging = ratingAt(o.x, size.width.toFloat()) },
                    onDragEnd = {
                        dragging?.let { change(it) }
                        dragging = null
                    },
                    onDragCancel = { dragging = null },
                    onHorizontalDrag = { c, _ ->
                        c.consume()
                        dragging = ratingAt(c.position.x, size.width.toFloat())
                    },
                )
            }
    }

    Canvas(
        modifier.fillMaxWidth().height(48.dp)
            .semantics {
                contentDescription = label
                stateDescription = state
                progressBarRangeInfo = ProgressBarRangeInfo(shown.toFloat(), 0f..10f, steps = 19)
                if (enabled) {
                    setProgress { v ->
                        val r = (v * 2).roundToInt() / 2.0
                        change(if (r <= 0) null else r.coerceAtMost(10.0))
                        true
                    }
                } else {
                    disabled()
                }
            }
            .then(input),
    ) {
        val slot = size.width / 10f
        val d = min(slot * 0.92f, size.height * 0.62f)
        for (i in 0 until 10) {
            val center = Offset(slot * i + slot / 2f, size.height / 2f)
            val path = starPath(center, d / 2f)
            drawPath(path, if (enabled) empty else empty.copy(alpha = 0.5f))
            val fill = (shown - i).coerceIn(0.0, 1.0).toFloat()
            if (fill > 0f) {
                clipRect(left = center.x - d / 2f, right = center.x - d / 2f + d * fill) { drawPath(path, star) }
            }
        }
    }
}

/** A five-pointed star around [c] with the outer radius [r]. */
private fun starPath(c: Offset, r: Float): Path = Path().apply {
    val inner = r * 0.45f
    for (k in 0 until 10) {
        val radius = if (k % 2 == 0) r else inner
        val angle = Math.toRadians(-90.0 + k * 36.0)
        val x = c.x + radius * cos(angle).toFloat()
        val y = c.y + radius * sin(angle).toFloat()
        if (k == 0) moveTo(x, y) else lineTo(x, y)
    }
    close()
}
