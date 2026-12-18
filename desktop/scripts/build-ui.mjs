// Builds the address screen into dist/ (Tauri's frontendDist): the files of
// ui/ as they are, plus Noto Sans from npm (DESIGN.md), as the web app has it.
// No bundler: the screen is a page with a little plain JavaScript.
import { cpSync, mkdirSync, readdirSync, rmSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const dist = join(root, 'dist')
const font = dirname(createRequire(import.meta.url).resolve('@fontsource-variable/noto-sans/index.css'))

rmSync(dist, { recursive: true, force: true })
cpSync(join(root, 'ui'), dist, { recursive: true })
mkdirSync(join(dist, 'fonts', 'files'), { recursive: true })
cpSync(join(font, 'index.css'), join(dist, 'fonts', 'noto-sans.css'))
for (const file of readdirSync(join(font, 'files'))) {
  if (file.endsWith('-wght-normal.woff2')) cpSync(join(font, 'files', file), join(dist, 'fonts', 'files', file))
}
console.log('address screen built into dist/')
