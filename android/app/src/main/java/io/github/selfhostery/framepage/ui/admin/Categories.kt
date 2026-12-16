package io.github.selfhostery.framepage.ui.admin

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.CategoriesUpdate
import io.github.selfhostery.framepage.data.api.TitleCategories
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Banner
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.library.categoriesOf
import io.github.selfhostery.framepage.ui.library.categoryLabel
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** The administrator's edit of a title's categories: open with a draft, saving, and why a save failed. */
data class CategoriesEdit(
    val draft: List<String>,
    val manual: Boolean,
    val saving: Boolean = false,
    val failure: ApiFailure? = null,
)

/**
 * Edit categories on a title's page, as the website's dialog: the categories
 * by hand (`PUT …/categories`) or back to the automatic rule (`DELETE`). The
 * server checks the role; the page shows the button only with the
 * administrator's view on. [onSaved] puts the new categories on the page.
 * [type]: the title's type, whose set of categories is offered (a book's and a manga's are their own).
 */
class CategoriesEditor(
    private val id: String,
    private val api: ApiClient,
    private val network: NetworkMonitor,
    private val messages: Messages,
    private val scope: CoroutineScope,
    val type: String = "movie",
    private val onSaved: (TitleCategories) -> Unit,
) {
    private val _edit = MutableStateFlow<CategoriesEdit?>(null)
    val edit: StateFlow<CategoriesEdit?> = _edit.asStateFlow()

    /** The categories offered, in the server's order. */
    val all: List<String> = categoriesOf(type)

    /** Opening takes a fresh draft; a save still on its way keeps its state. */
    fun open(categories: List<String>, manual: Boolean) {
        if (_edit.value?.saving == true) return
        _edit.value = CategoriesEdit(all.filter { it in categories }, manual)
    }

    fun close() {
        if (_edit.value?.saving == true) return
        _edit.value = null
    }

    fun toggle(category: String) = _edit.update { e ->
        e?.copy(draft = if (category in e.draft) e.draft - category else all.filter { it == category || it in e.draft })
    }

    fun save() = submit(reset = false)

    fun reset() = submit(reset = true)

    private fun submit(reset: Boolean) {
        val e = _edit.value ?: return
        if (e.saving || (!reset && e.draft.isEmpty())) return
        val server = api.api() ?: return
        _edit.value = e.copy(saving = true, failure = null)
        scope.launch {
            val r = apiCall(network) { if (reset) server.resetCategories(id) else server.setCategories(id, CategoriesUpdate(e.draft)) }
            when (r) {
                is ApiResult.Ok -> {
                    _edit.value = null
                    onSaved(r.value)
                    messages.show { res -> res.getString(if (reset) R.string.category_reset_done else R.string.category_saved) }
                }
                is ApiResult.Err -> _edit.update { it?.copy(saving = false, failure = r.failure) }
            }
        }
    }
}

/** The hero's button (a translucent chip on the dark hero) that opens the edit; administrators' view only. */
@Composable
fun EditCategoriesButton(onClick: () -> Unit) {
    TextButton(
        onClick = onClick,
        modifier = Modifier.heightIn(min = 40.dp),
        colors = androidx.compose.material3.ButtonDefaults.textButtonColors(containerColor = Color.White.copy(alpha = 0.15f), contentColor = Color.White),
        contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 10.dp, vertical = 0.dp),
    ) {
        Icon(Icons.Outlined.Edit, contentDescription = null, Modifier.size(16.dp))
        Spacer(Modifier.size(6.dp))
        Text(stringResource(R.string.category_edit), style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.Bold)
    }
}

@Composable
private fun categoryHint(category: String): String = stringResource(
    when (category) {
        "animation" -> R.string.category_hint_animation
        "anime" -> R.string.category_hint_anime
        "documentary" -> R.string.category_hint_documentary
        "fiction" -> R.string.category_hint_fiction
        "non_fiction" -> R.string.category_hint_non_fiction
        "light_novel" -> R.string.category_hint_light_novel
        "manga" -> R.string.category_hint_manga
        "manhwa" -> R.string.category_hint_manhwa
        "manhua" -> R.string.category_hint_manhua
        "manfra" -> R.string.category_hint_manfra
        "oel_manga" -> R.string.category_hint_oel_manga
        else -> R.string.category_hint_live_action
    },
)

/** The edit as a bottom sheet: a box per category with its hint, "Back to automatic" when set by hand, Cancel and Save. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CategoriesSheet(editor: CategoriesEditor) {
    val e by editor.edit.collectAsStateWithLifecycle()
    val edit = e ?: return
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val resources = LocalResources.current
    ModalBottomSheet(onDismissRequest = editor::close) {
        Column(Modifier.navigationBarsPadding().padding(horizontal = 20.dp).padding(bottom = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(stringResource(R.string.category_dialog_title), style = MaterialTheme.typography.titleLarge)
            Text(
                stringResource(
                    when {
                        editor.type == "book" -> if (edit.manual) R.string.category_dialog_manual_book else R.string.category_dialog_auto_book
                        editor.type == "manga" -> if (edit.manual) R.string.category_dialog_manual_manga else R.string.category_dialog_auto_manga
                        edit.manual -> R.string.category_dialog_manual
                        else -> R.string.category_dialog_auto
                    },
                ),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            for (k in editor.all) {
                Row(
                    Modifier.fillMaxWidth().heightIn(min = 56.dp)
                        .toggleable(value = k in edit.draft, enabled = !edit.saving, role = Role.Checkbox) { editor.toggle(k) },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Checkbox(checked = k in edit.draft, onCheckedChange = null)
                    Column(Modifier.padding(start = 12.dp)) {
                        Text(categoryLabel(k), fontWeight = FontWeight.SemiBold)
                        Text(categoryHint(k), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
            if (edit.draft.isEmpty()) {
                Text(stringResource(R.string.category_need_one), color = MaterialTheme.colorScheme.error, fontWeight = FontWeight.SemiBold)
            }
            edit.failure?.let {
                Banner(Icons.Outlined.ErrorOutline, failureText(resources, it, session.server?.let(ServerAddress::display).orEmpty()), error = true)
            }
            // On its own line: three buttons in a row don't fit a narrow phone.
            if (edit.manual) {
                TextButton(onClick = editor::reset, enabled = !edit.saving) { Text(stringResource(R.string.category_reset)) }
            }
            Row(Modifier.fillMaxWidth().padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End)) {
                OutlinedButton(onClick = editor::close, enabled = !edit.saving) { Text(stringResource(R.string.cancel)) }
                PrimaryButton(stringResource(R.string.category_save), editor::save, enabled = edit.draft.isNotEmpty(), busy = edit.saving)
            }
        }
    }
}

/** Whether the signed-in account shows the administration (`Account.adminView`), for a screen's parts. */
@Composable
fun adminView(): Boolean {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    return session.account?.adminView == true
}
