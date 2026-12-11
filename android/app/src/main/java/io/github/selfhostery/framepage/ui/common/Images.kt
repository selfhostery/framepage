package io.github.selfhostery.framepage.ui.common

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import io.github.selfhostery.framepage.ui.LocalAppContainer

/** The address of an image the server keeps (`/api/images/{size}{path}`), or null. */
@Composable
fun imageUrl(path: String?, size: String): String? {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val server = session.server ?: return null
    if (path.isNullOrEmpty()) return null
    return server.resolve("api/images/$size$path")?.toString()
}

/** An image of the server (with the session's key), cropped to its box. */
@Composable
fun ServerImage(url: String, modifier: Modifier, contentScale: ContentScale = ContentScale.Crop) {
    AsyncImage(
        model = url,
        imageLoader = LocalAppContainer.current.imageLoader,
        contentDescription = null,
        contentScale = contentScale,
        modifier = modifier,
    )
}

/** A poster in 2:3, or its title on a plain ground when there is none. */
@Composable
fun PosterImage(path: String, title: String, modifier: Modifier = Modifier, size: String = "w342", corner: Dp = 10.dp) {
    val box = modifier.fillMaxWidth().aspectRatio(2f / 3f).clip(RoundedCornerShape(corner)).background(MaterialTheme.colorScheme.surfaceVariant)
    val url = imageUrl(path, size)
    if (url != null) {
        ServerImage(url, box)
    } else {
        Box(box.padding(4.dp), contentAlignment = Alignment.BottomStart) {
            Text(
                title,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}
