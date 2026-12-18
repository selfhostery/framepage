// Builds the address screen into dist/ (Tauri's frontendDist): the files of
// ui/ as they are, plus Noto Sans from npm (DESIGN.md), as the web app has it,
// and the core of @tauri-apps/api (invoke), which the screen imports itself:
// the app puts no Tauri API on the pages it shows (withGlobalTauri is off).
// No bundler: the screen is a page with a little plain JavaScript.
import { cpSync, mkdirSync, readdirSync, rmSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const dist = join(root, 'dist')
const require = createRequire(import.meta.url)
const font = dirname(require.resolve('@fontsource-variable/noto-sans/index.css'))
const api = dirname(require.resolve('@tauri-apps/api/core'))

rmSync(dist, { recursive: true, force: true })
cpSync(join(root, 'ui'), dist, { recursive: true })
mkdirSync(join(dist, 'fonts', 'files'), { recursive: true })
cpSync(join(font, 'index.css'), join(dist, 'fonts', 'noto-sans.css'))
for (const file of readdirSync(join(font, 'files'))) {
  if (file.endsWith('-wght-normal.woff2')) cpSync(join(font, 'files', file), join(dist, 'fonts', 'files', file))
}
for (const file of ['core.js', 'external/tslib/tslib.es6.js', 'LICENSE-MIT', 'LICENSE-APACHE-2.0']) {
  cpSync(join(api, file), join(dist, 'vendor', 'tauri-api', file))
}
console.log('address screen built into dist/')
