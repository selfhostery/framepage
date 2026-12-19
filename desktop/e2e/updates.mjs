// The Linux run's update server: what GitHub's releases are to the app.
// e2e/run-linux.sh builds the app with a key pair made for that run (never
// kept) and this server's address as the updater's endpoint; here a stand-in
// update file is signed with that key for a newer version and listed in a
// latest.json made by the release's own script. The server writes down what
// the app asks for, so the tests see it look for updates and download one
// only when told to.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { manifest } from '../scripts/update-manifest.mjs'

export const VERSION = '9.9.9'
const FILE = `Framepage_${VERSION}_amd64.AppImage`

/** Starts the server at 127.0.0.1:port; resolves to the paths asked for and a stop. */
export async function startUpdates({ port, key }) {
  const dir = mkdtempSync(join(tmpdir(), 'framepage-updates-'))
  const file = join(dir, FILE)
  // Not an AppImage: the app downloads and checks it, and then can't install it.
  writeFileSync(file, `a stand-in for Framepage ${VERSION}\n`)
  // The key's password is empty (run-linux.sh); --app-version as `tauri build` signs.
  execFileSync('npx', ['tauri', 'signer', 'sign', '--private-key-path', key, '--password', '', '--app-version', VERSION, file], {
    cwd: join(import.meta.dirname, '..'),
    stdio: ['ignore', 'ignore', 'inherit'],
  })
  const base = `http://127.0.0.1:${port}/`
  const latest = JSON.stringify(manifest({ version: VERSION, baseUrl: base, files: { 'linux-x86_64': file } }))

  const asked = []
  const server = createServer((req, res) => {
    asked.push(req.url)
    if (req.url === '/latest.json') {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(latest)
    } else if (req.url === `/${FILE}`) {
      res.writeHead(200, { 'Content-Type': 'application/octet-stream' })
      res.end(readFileSync(file))
    } else {
      res.writeHead(404)
      res.end()
    }
  })
  await new Promise((resolve) => server.listen(port, '127.0.0.1', resolve))
  return {
    /** The paths the app asked for, in order. */
    asked: () => [...asked],
    file: `/${FILE}`,
    stop: () => server.close(),
  }
}
