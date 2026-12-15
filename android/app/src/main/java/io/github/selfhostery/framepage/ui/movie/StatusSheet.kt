package io.github.selfhostery.framepage.ui.movie

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.clickable
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.ui.library.statusLabel
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors

/**
 * The statuses of a title as a sheet: for adding it ("Add to library") or
 * changing it ("Status", with the current one ticked and "Remove from library").
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun StatusSheet(
    title: String,
    subtitle: String,
    statuses: List<String>,
    current: String?,
    onChoose: (String) -> Unit,
    onDismiss: () -> Unit,
    onRemove: (() -> Unit)? = null,
    /** A book's statuses are named for reading. */
    book: Boolean = false,
) {
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 24.dp))
            Text(
                subtitle,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 24.dp, end = 24.dp, top = 2.dp, bottom = 8.dp),
            )
            for (s in statuses) {
                val selected = s == current
                ListItem(
                    headlineContent = { Text(statusLabel(s, book)) },
                    leadingContent = { StatusDot(s, Modifier.padding(horizontal = 6.dp)) },
                    trailingContent = if (selected) {
                        { Icon(Icons.Filled.Check, contentDescription = null, tint = MaterialTheme.colorScheme.primary) }
                    } else {
                        null
                    },
                    colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                    modifier = Modifier.selectable(selected = selected, role = Role.RadioButton) {
                        onDismiss()
                        if (!selected) onChoose(s)
                    },
                )
            }
            if (onRemove != null) {
                HorizontalDivider(Modifier.padding(vertical = 4.dp))
                val danger = MaterialTheme.colorScheme.error
                ListItem(
                    headlineContent = { Text(stringResource(R.string.remove_from_library), color = danger) },
                    leadingContent = { Icon(Icons.Outlined.Delete, contentDescription = null, tint = danger) },
                    colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                    modifier = Modifier.clickable(role = Role.Button) {
                        onDismiss()
                        onRemove()
                    },
                )
            }
        }
    }
}

@Composable
fun StatusDot(status: String, modifier: Modifier = Modifier) {
    Box(modifier.size(12.dp).clip(CircleShape).background(statusColor(status)))
}

@Composable
fun statusColor(status: String): Color {
    val extra = LocalExtraColors.current
    return when (status) {
        "planning" -> extra.planning
        "watching" -> extra.watching
        "completed" -> extra.completed
        "dropped" -> extra.dropped
        else -> extra.paused
    }
}
