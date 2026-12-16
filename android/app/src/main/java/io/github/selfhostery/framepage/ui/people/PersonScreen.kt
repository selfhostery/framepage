package io.github.selfhostery.framepage.ui.people

import io.github.selfhostery.framepage.data.api.SearchItem
import androidx.compose.foundation.clickable
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.FilmographyGroup
import io.github.selfhostery.framepage.data.api.FilmographyItem
import io.github.selfhostery.framepage.data.api.PersonPage
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.library.StatusPill
import io.github.selfhostery.framepage.ui.manga.mangaJobName
import io.github.selfhostery.framepage.ui.shell.LocalShell
import java.time.LocalDate
import java.time.Period
import java.util.Locale

/** A biography longer than this is shown cut, with "Show all" (as on the website). */
private const val LONG_BIOGRAPHY = 800

/**
 * A person's page (the website's /people/:id): the photo, the name, the facts
 * (born, died, place of birth, their movies in the library), the biography,
 * the links to TMDB, IMDb, Open Library and AniList, then an author's books, a mangaka's manga and the
 * whole filmography by job, each title with the user's status when it is in the library. A movie or a series opens its page in
 * the app; one the catalog doesn't have yet is imported there. [name]: known
 * from where the person was tapped, shown while the page loads.
 */
@Composable
fun PersonScreen(vm: PersonViewModel, name: String?, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }
    val person = state.person

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.back)) }
        }
        when {
            person != null -> PersonContent(person, locale)
            state.failure != null -> PersonFailure(state.failure!!, serverName, vm::retry)
            else -> Column(
                Modifier.fillMaxWidth().padding(28.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                // The first open of a person waits for the import from TMDB.
                CircularProgressIndicator(Modifier.size(28.dp))
                if (name != null) Text(name, style = MaterialTheme.typography.titleMedium)
                Text(stringResource(R.string.person_loading), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

@Composable
private fun PersonFailure(failure: ApiFailure, server: String, onRetry: () -> Unit) {
    when ((failure as? ApiFailure.Server)?.code) {
        "person_not_found" -> MessageState(Icons.Outlined.Person, stringResource(R.string.error_person_not_found), "")
        "tmdb_unavailable", "tmdb_rate_limited", "openlibrary_unavailable", "openlibrary_rate_limited", "anilist_unavailable", "anilist_rate_limited" -> MessageState(
            Icons.Outlined.Person, stringResource(R.string.error_server_title), stringResource(R.string.error_tmdb_unavailable_people),
            action = { PrimaryButton(stringResource(R.string.retry), onRetry) },
        )
        "tmdb_key_missing", "tmdb_key_rejected" -> MessageState(
            Icons.Outlined.Person, stringResource(R.string.error_server_title), stringResource(R.string.error_people_not_set_up),
            action = { PrimaryButton(stringResource(R.string.retry), onRetry) },
        )
        else -> ErrorState(failure, server, onRetry)
    }
}

@Composable
private fun PersonContent(p: PersonPage, locale: Locale) {
    val res = LocalResources.current
    LazyColumn(Modifier.fillMaxSize()) {
        item(key = "head") { Head(p, locale) }
        if (p.books.isNotEmpty()) {
            item(key = "g-books") {
                Text(
                    "${stringResource(R.string.person_books)} ${p.books.size}",
                    style = MaterialTheme.typography.titleLarge,
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 24.dp, bottom = 4.dp).semantics { heading() },
                )
            }
            items(p.books, key = { "book-${it.id}" }) { BookRow(it) }
        }
        if (p.manga.isNotEmpty()) {
            item(key = "g-manga") {
                Text(
                    "${stringResource(R.string.person_manga)} ${p.manga.size}",
                    style = MaterialTheme.typography.titleLarge,
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 24.dp, bottom = 4.dp).semantics { heading() },
                )
            }
            items(p.manga, key = { "manga-${it.id}" }) { BookRow(it, manga = true) }
        }
        if (p.filmography.isEmpty() && p.books.isEmpty() && p.manga.isEmpty()) {
            item(key = "none") {
                Text(
                    stringResource(R.string.person_no_movies),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(16.dp),
                )
            }
        }
        for (g in p.filmography) {
            item(key = "g-${g.job}") {
                Text(
                    "${jobsText(res, listOf(g.job))} ${g.items.size}",
                    style = MaterialTheme.typography.titleLarge,
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 24.dp, bottom = 4.dp).semantics { heading() },
                )
            }
            items(g.items, key = { "${g.job}-${it.title.type}-${it.title.id}" }) { TitleRow(it, g) }
        }
        item(key = "end") { Spacer(Modifier.height(16.dp)) }
    }
}

@Composable
private fun Head(p: PersonPage, locale: Locale) {
    val res = LocalResources.current
    val container = LocalAppContainer.current
    val context = LocalContext.current
    val subtitle = listOfNotNull(p.originalName, p.knownFor?.let { knownForName(res, it, p.onlyBooks, p.onlyManga) }).joinToString(" · ")
    val age = yearsBetween(p.birthday, p.deathday)
    Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        PersonPhoto(p.name, p.profilePath, Modifier.width(160.dp), size = "h632")
        Text(p.name, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.ExtraBold, modifier = Modifier.semantics { heading() })
        if (subtitle.isNotEmpty()) Text(subtitle, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            p.birthday?.let { b ->
                val extra = if (age != null && p.deathday == null) " (${pluralStringResource(R.plurals.person_age, age, age)})" else ""
                Fact(stringResource(R.string.person_born), longDate(b, locale) + extra)
            }
            p.deathday?.let { d ->
                val extra = if (age != null) " (${pluralStringResource(R.plurals.person_aged_at, age, age)})" else ""
                Fact(stringResource(R.string.person_died), longDate(d, locale) + extra)
            }
            p.placeOfBirth?.let { Fact(stringResource(R.string.person_birthplace), it) }
            if (p.inLibrary.total > 0) {
                // Movies and series on one line, books and manga on others: watched and read are not the same thing.
                val watched = p.inLibrary.moviesAndSeries
                val read = p.inLibrary.books
                val readManga = p.inLibrary.manga
                Fact(
                    stringResource(R.string.person_in_library),
                    listOfNotNull(
                        watched.takeIf { it.total > 0 }?.let { pluralStringResource(R.plurals.person_library, it.total, it.total, it.completed) },
                        read.takeIf { it.total > 0 }?.let { pluralStringResource(R.plurals.person_library_books, it.total, it.total, it.completed) },
                        readManga.takeIf { it.total > 0 }?.let { pluralStringResource(R.plurals.person_library_manga, it.total, it.total, it.completed) },
                    ).joinToString("\n"),
                )
            }
        }
        p.biography?.takeIf { it.isNotBlank() }?.let { Biography(it) }
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            p.tmdbId?.let { id ->
                val tmdb = "https://www.themoviedb.org/person/$id" + when (locale.language) {
                    "ru" -> "?language=ru-RU"
                    "de" -> "?language=de-DE"
                    else -> ""
                }
                TextButton(onClick = { container.browser.open(context, tmdb) }) { Text(stringResource(R.string.person_link_tmdb), fontWeight = FontWeight.Bold) }
            }
            p.imdbId?.let { imdb ->
                TextButton(onClick = { container.browser.open(context, "https://www.imdb.com/name/$imdb/") }) {
                    Text(stringResource(R.string.person_link_imdb), fontWeight = FontWeight.Bold)
                }
            }
            p.openLibraryUrl?.takeIf { it.isNotEmpty() }?.let { url ->
                TextButton(onClick = { container.browser.open(context, url) }) {
                    Text(stringResource(R.string.person_link_openlibrary), fontWeight = FontWeight.Bold)
                }
            }
            p.anilistUrl?.takeIf { it.isNotEmpty() }?.let { url ->
                TextButton(onClick = { container.browser.open(context, url) }) {
                    Text(stringResource(R.string.person_link_anilist), fontWeight = FontWeight.Bold)
                }
            }
        }
    }
}

@Composable
private fun Fact(label: String, value: String) {
    Row(Modifier.semantics(mergeDescendants = true) { }, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
        Text(label, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.width(120.dp))
        Text(value, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
    }
}

/** The biography; a long one is cut to a few lines with a button for the rest. */
@Composable
private fun Biography(text: String) {
    var open by rememberSaveable { mutableStateOf(false) }
    val long = text.length > LONG_BIOGRAPHY
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(
            text,
            style = MaterialTheme.typography.bodyMedium,
            maxLines = if (long && !open) 5 else Int.MAX_VALUE,
            overflow = TextOverflow.Ellipsis,
        )
        if (long) {
            TextButton(onClick = { open = !open }) {
                Text(stringResource(if (open) R.string.person_show_less else R.string.person_show_all), fontWeight = FontWeight.Bold)
            }
        }
    }
}

/** An author's book (or a mangaka's manga, with their role in words): the year, the cover, the title and the user's status. */
@Composable
private fun BookRow(b: SearchItem, manga: Boolean = false) {
    val shell = LocalShell.current
    Column {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 64.dp).clickable(role = Role.Button) { shell.openTitle(if (manga) "manga" else "book", b.id, b.title) }
                .semantics(mergeDescendants = true) { }.padding(horizontal = 16.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                b.year?.toString() ?: stringResource(R.string.person_no_year),
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.width(40.dp),
            )
            PosterImage(b.posterPath, b.title, Modifier.width(40.dp), size = "w185", corner = 6.dp)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(b.title, style = MaterialTheme.typography.titleSmall)
                if (manga && b.role.isNotEmpty()) {
                    Text(mangaJobName(b.role), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                b.entry?.let { StatusPill(it.status, book = true) }
            }
        }
        HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
    }
}

/**
 * A movie or a series of the filmography: the year, the poster, the title with the character or the jobs,
 * a series with a light "Series" mark and its episodes and seasons, and the user's status.
 */
@Composable
private fun TitleRow(item: FilmographyItem, group: FilmographyGroup) {
    val shell = LocalShell.current
    val res = LocalResources.current
    val m = item.title
    val line = if (group.job == "Actor") item.character else jobsText(res, item.jobs)
    Column {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 64.dp).clickable(role = Role.Button) { if (m.isSeries) shell.openSeries(m.id, m.title) else shell.openMovie(m.id, m.title) }
                .semantics(mergeDescendants = true) { }.padding(horizontal = 16.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                m.year?.toString() ?: stringResource(R.string.person_no_year),
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.width(40.dp),
            )
            PosterImage(m.posterPath, m.title, Modifier.width(40.dp), size = "w185", corner = 6.dp)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(m.title, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f, fill = false))
                    if (m.isSeries) {
                        Text(
                            stringResource(R.string.badge_series),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(4.dp)).padding(horizontal = 4.dp, vertical = 1.dp),
                        )
                    }
                }
                if (!line.isNullOrBlank()) Text(line, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                val size = listOfNotNull(
                    item.episodes?.let { pluralStringResource(R.plurals.episodes_count, it, it) },
                    item.seasons?.let { pluralStringResource(R.plurals.seasons_count, it, it) },
                ).joinToString(" · ")
                if (size.isNotEmpty()) Text(size, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                m.entry?.let { StatusPill(it.status) }
            }
        }
        HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
    }
}

/** Full years from [from] to [to] (today when null); null when a date is unreadable. */
fun yearsBetween(from: String?, to: String?): Int? {
    val start = from?.let { runCatching { LocalDate.parse(it) }.getOrNull() } ?: return null
    val end = if (to == null) LocalDate.now() else runCatching { LocalDate.parse(to) }.getOrNull() ?: return null
    return Period.between(start, end).years.takeIf { it >= 0 }
}
