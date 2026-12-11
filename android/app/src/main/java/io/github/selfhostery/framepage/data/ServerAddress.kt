package io.github.selfhostery.framepage.data

import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/** What the person types as the server's address, and how it is shown back. */
object ServerAddress {
    /**
     * The server's base URL from what was typed: `https://` when no scheme is
     * given, no query or fragment, and a path that ends in `/` (a server may
     * live under a path, `https://example.com/framepage/`). Null when it is
     * not an http(s) address.
     */
    fun parse(input: String): HttpUrl? {
        var text = input.trim()
        if (text.isEmpty()) return null
        if (!text.contains("://")) text = "https://$text"
        val url = text.toHttpUrlOrNull() ?: return null
        val path = if (url.encodedPath.endsWith("/")) url.encodedPath else url.encodedPath + "/"
        return url.newBuilder().query(null).fragment(null).encodedPath(path).build()
    }

    /** True when the address is plain http, which sends the password unencrypted. */
    fun isPlainHttp(input: String): Boolean = input.trim().startsWith("http://", ignoreCase = true)

    /** The address as a person reads it: host, a port that isn't the default, a path; no scheme. */
    fun display(url: HttpUrl): String {
        val port = if (url.port != HttpUrl.defaultPort(url.scheme)) ":${url.port}" else ""
        return url.host + port + url.encodedPath.trimEnd('/')
    }

    /** The host part of what was typed, for messages about an address that didn't work. */
    fun hostOf(input: String): String = parse(input)?.let(::display) ?: input.trim()
}
