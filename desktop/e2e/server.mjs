// The Framepage server of the UI tests, through its API: what the tests need
// to make the bell ring. Its plex.tv and Plex servers are the fake Plex
// (cmd/tmdbfake at TMDB_FAKE_URL), whose owner account takes the first code.
import assert from 'node:assert/strict'
import { setTimeout as sleep } from 'node:timers/promises'

const JSON_HEADERS = { 'Content-Type': 'application/json' }
/** The fake Plex Home's owner profile (internal/mediaserver/plex/plexfake). */
const OWNER_PROFILE = 31337001

export function api(server, cookie) {
  const call = async (method, path, body) => {
    const res = await fetch(`${server}${path}`, {
      method,
      headers: { ...JSON_HEADERS, Cookie: cookie },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const text = await res.text()
    return { status: res.status, json: text ? JSON.parse(text) : null, text }
  }
  const ok = async (method, path, body, want = 200) => {
    const res = await call(method, path, body)
    assert.equal(res.status, want, `${method} ${path}: ${res.text}`)
    return res.json
  }
  const until = async (what, check, timeout = 90_000) => {
    const end = Date.now() + timeout
    for (;;) {
      const value = await check()
      if (value) return value
      if (Date.now() > end) throw new Error(`waited ${timeout / 1000} s for ${what}`)
      await sleep(1000)
    }
  }
  return {
    bell: () => ok('GET', '/api/me/notifications?lang=en'),

    /** Saves the fake TMDB's key, as the administrator would. */
    async tmdbKey(fake) {
      const keys = await (await fetch(`${fake}/fake/keys`)).json()
      await ok('PUT', '/api/admin/tmdb', { key: keys.token })
    },

    /**
     * Connects the fake Plex owner and reads its movie libraries: once the
     * first read is done, the bell says the titles are ready to import.
     * Resolves to the Plex account's id.
     */
    async connectPlex() {
      const { id } = await ok('POST', '/api/me/media/plex/pin', undefined, 201)
      await ok('POST', `/api/me/media/plex/pin/${id}`)
      const { accountId } = await ok('POST', `/api/me/media/plex/pin/${id}/profile`, { profileId: OWNER_PROFILE })
      const libraries = await until('the Plex servers to be read', async () => {
        const { accounts } = await ok('GET', '/api/me/media')
        const account = accounts.find((a) => a.id === accountId)
        const found = (account?.servers ?? []).flatMap((s) =>
          s.libraries.filter((l) => l.type === 'movie' && l.supported && !l.typeOff).map((l) => ({ server: s.id, key: l.key })),
        )
        return found.length > 0 && found
      })
      await ok('PUT', `/api/me/media/server-accounts/${accountId}/libraries`, { libraries })
      await until('the bell to say Plex is read', async () => (await this.bell()).notifications.some((n) => n.kind === 'import_ready'))
      return accountId
    },

    /** A play of Arrival in Plex, then "Sync now": a suggestion comes to the bell. */
    async playAndSync(fake) {
      const at = Math.floor(Date.now() / 1000) - 60
      const play = await fetch(`${fake}/fake/plex/play`, {
        method: 'POST',
        headers: JSON_HEADERS,
        body: JSON.stringify({ server: 'home', account: 'owner', key: '1', at }),
      })
      assert.equal(play.status, 204, 'the fake Plex took the play')
      await ok('POST', '/api/me/media/sync', undefined, 202)
      await until('a suggestion in the bell', async () => (await this.bell()).suggestions.titles > 0)
    },
  }
}
