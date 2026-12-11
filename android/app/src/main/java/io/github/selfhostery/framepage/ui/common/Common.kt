package io.github.selfhostery.framepage.ui.common

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CloudOff
import androidx.compose.material.icons.outlined.HourglassEmpty
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.ApiFailure

/** The main action of a screen: amber, full width on the sign-in screens. */
@Composable
fun PrimaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    busy: Boolean = false,
    icon: ImageVector? = null,
) {
    Button(
        onClick = onClick,
        enabled = enabled && !busy,
        modifier = modifier.heightIn(min = 48.dp),
        colors = ButtonDefaults.buttonColors(
            containerColor = MaterialTheme.colorScheme.primaryContainer,
            contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
        ),
    ) {
        if (busy) {
            CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Spacer(Modifier.width(10.dp))
        } else if (icon != null) {
            Icon(icon, contentDescription = null, Modifier.size(20.dp))
            Spacer(Modifier.width(8.dp))
        }
        Text(text, style = MaterialTheme.typography.labelLarge)
    }
}

/** The app's mark: the logo on its navy tile. */
@Composable
fun Logo(size: Int = 64) {
    Image(
        painter = painterResource(R.drawable.ic_logo_tile),
        contentDescription = null,
        modifier = Modifier.size(size.dp).clip(RoundedCornerShape((size / 4.3).dp)),
    )
}

/** A centered message with an icon, a title, a text and maybe an action: empty lists, errors. */
@Composable
fun MessageState(
    icon: ImageVector,
    title: String,
    text: String,
    modifier: Modifier = Modifier,
    action: (@Composable () -> Unit)? = null,
) {
    Column(
        modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 28.dp, vertical = 56.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Box(
            Modifier.size(72.dp).clip(CircleShape).background(MaterialTheme.colorScheme.surfaceVariant),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, Modifier.size(34.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Spacer(Modifier.height(4.dp))
        Text(title, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
        Text(
            text,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
        if (action != null) {
            Spacer(Modifier.height(6.dp))
            action()
        }
    }
}

/** A list or a page that couldn't be loaded: no network, the server doesn't answer, it failed. */
@Composable
fun ErrorState(failure: ApiFailure, server: String, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    val (title, text) = when (failure) {
        ApiFailure.Offline -> stringResource(R.string.error_offline_title) to stringResource(R.string.error_offline_text)
        ApiFailure.Unreachable -> stringResource(R.string.error_unreachable_title) to stringResource(R.string.error_unreachable_text, server)
        ApiFailure.SessionExpired -> stringResource(R.string.expired_title) to stringResource(R.string.expired_short)
        else -> stringResource(R.string.error_server_title) to stringResource(R.string.error_server_text)
    }
    MessageState(
        icon = Icons.Outlined.CloudOff,
        title = title,
        text = text,
        modifier = modifier,
        action = { PrimaryButton(stringResource(R.string.retry), onRetry, icon = Icons.Outlined.Refresh) },
    )
}

/** The screens of later parts of the app: not in a release, only between steps. */
@Composable
fun ComingLater(modifier: Modifier = Modifier) {
    MessageState(
        icon = Icons.Outlined.HourglassEmpty,
        title = stringResource(R.string.later_title),
        text = stringResource(R.string.later_text),
        modifier = modifier,
    )
}

/** A full-width row of icon + text, for banners in forms. */
@Composable
fun Banner(icon: ImageVector, text: String, error: Boolean, modifier: Modifier = Modifier) {
    val colors = MaterialTheme.colorScheme
    Row(
        modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
            .background(if (error) colors.errorContainer else colors.surfaceVariant)
            .padding(12.dp),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Icon(icon, contentDescription = null, tint = if (error) colors.onErrorContainer else colors.onSurfaceVariant, modifier = Modifier.size(20.dp))
        Text(text, style = MaterialTheme.typography.bodyMedium, color = if (error) colors.onErrorContainer else colors.onSurface)
    }
}
