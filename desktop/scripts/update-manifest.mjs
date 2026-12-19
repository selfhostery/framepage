// Writes the updater's manifest, latest.json (Tauri's static JSON format):
// the version, where the notes are, and for each platform the update file's
// address and its signature (the `.sig` the build wrote beside it).
//
//   node scripts/update-manifest.mjs --version 0.4.0 --base-url https://github.com/<repo>/releases/download/v0.4.0/ \
//     --notes https://github.com/<repo>/releases/tag/v0.4.0 --out latest.json \
//     windows-x86_64-nsis=path/Framepage_0.4.0_x64-setup.exe windows-x86_64-msi=path/Framepage_0.4.0_x64_en-US.msi
//
// The release (.github/workflows/desktop-release.yml) makes the real one; the
// Linux UI tests make one of their own for a test server (e2e/updates.mjs).
import { readFileSync, writeFileSync } from 'node:fs'
import { basename } from 'node:path'
import { parseArgs } from 'node:util'

/** The manifest for `version`, its files at `baseUrl` (a folder's address, ending in "/"). */
export function manifest({ version, notes, baseUrl, pubDate = new Date(), files }) {
  if (!/^\d+\.\d+\.\d+$/.test(version)) throw new Error(`the version ${version} is not X.Y.Z`)
  if (!baseUrl.endsWith('/')) throw new Error(`the base address ${baseUrl} must end in /`)
  const platforms = {}
  for (const [platform, path] of Object.entries(files)) {
    const signature = readFileSync(`${path}.sig`, 'utf8').trim()
    if (!signature) throw new Error(`${path}.sig is empty`)
    platforms[platform] = { signature, url: new URL(encodeURIComponent(basename(path)), baseUrl).href }
  }
  if (Object.keys(platforms).length === 0) throw new Error('no update files')
  return {
    version,
    ...(notes ? { notes } : {}),
    pub_date: pubDate.toISOString().replace(/\.\d{3}Z$/, 'Z'),
    platforms,
  }
}

if (import.meta.main) {
  const { values, positionals } = parseArgs({
    options: {
      version: { type: 'string' },
      'base-url': { type: 'string' },
      notes: { type: 'string' },
      out: { type: 'string' },
    },
    allowPositionals: true,
  })
  const files = Object.fromEntries(
    positionals.map((arg) => {
      const at = arg.indexOf('=')
      if (at < 1) throw new Error(`"${arg}" is not platform=file`)
      return [arg.slice(0, at), arg.slice(at + 1)]
    }),
  )
  const json = manifest({ version: values.version ?? '', notes: values.notes, baseUrl: values['base-url'] ?? '', files })
  const text = `${JSON.stringify(json, null, 2)}\n`
  if (values.out) writeFileSync(values.out, text)
  else process.stdout.write(text)
}
