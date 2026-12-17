package io.github.selfhostery.framepage.ui.common

import android.icu.text.CompactDecimalFormat
import java.text.NumberFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Currency
import java.util.Locale

// How the app writes dates, times and numbers, in the language of its texts.

/** "12 March 2025" from an API date ("2025-03-12") or moment ("2025-03-12T20:15:00.000Z"); the text itself when unreadable. */
fun longDate(value: String, locale: Locale): String {
    val date = runCatching {
        if (value.length == 10) LocalDate.parse(value) else Instant.parse(value).atZone(ZoneId.systemDefault()).toLocalDate()
    }.getOrNull() ?: return value
    return date.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.LONG).withLocale(locale))
}

/** "12 Mar 2025" (the medium style, as the website's lists): an API moment; the text itself when unreadable. */
fun mediumDate(value: String, locale: Locale): String {
    val date = runCatching { Instant.parse(value).atZone(ZoneId.systemDefault()) }.getOrNull() ?: return value
    return date.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(locale))
}

/** "12 Mar 2025, 20:15": an API moment with its time on the phone's clock; the text itself when unreadable. */
fun dateTime(value: String, locale: Locale): String {
    val at = runCatching { Instant.parse(value).atZone(ZoneId.systemDefault()) }.getOrNull() ?: return value
    return at.format(DateTimeFormatter.ofLocalizedDateTime(FormatStyle.MEDIUM, FormatStyle.SHORT).withLocale(locale))
}

/** A position in a play: "1:12:05" for a long one, "42:10" otherwise. */
fun clockTime(seconds: Int, long: Boolean): String {
    val h = seconds / 3600
    val m = seconds % 3600 / 60
    val s = seconds % 60
    return if (long) "%d:%02d:%02d".format(Locale.ROOT, h, m, s) else "%d:%02d".format(Locale.ROOT, h * 60 + m, s)
}

/** US dollars, whole: "$165,000,000". */
fun dollars(amount: Long, locale: Locale): String =
    NumberFormat.getCurrencyInstance(locale).apply {
        currency = Currency.getInstance("USD")
        maximumFractionDigits = 0
    }.format(amount)

/** A count in short: "2.5M", "812K". */
fun compactNumber(n: Long, locale: Locale): String =
    CompactDecimalFormat.getInstance(locale, CompactDecimalFormat.CompactStyle.SHORT).apply { maximumFractionDigits = 1 }.format(n)

/** One decimal: "8.4" ("8,4" in Russian). */
fun decimal(value: Double, locale: Locale): String =
    NumberFormat.getNumberInstance(locale).apply {
        minimumFractionDigits = 1
        maximumFractionDigits = 1
    }.format(value)

/** A text with a small first letter, to go inside a sentence; German keeps it, as its nouns start with a capital. */
fun lowercaseFirst(text: String, locale: Locale): String =
    if (locale.language == "de") text else text.replaceFirstChar { it.lowercase(locale) }

fun countryName(code: String, locale: Locale): String =
    runCatching { Locale.Builder().setRegion(code).build().getDisplayCountry(locale) }.getOrNull()?.ifEmpty { null } ?: code

fun languageName(code: String, locale: Locale): String =
    (runCatching { Locale.Builder().setLanguage(code).build().getDisplayLanguage(locale) }.getOrNull()?.ifEmpty { null } ?: code)
        .replaceFirstChar { it.titlecase(locale) }
