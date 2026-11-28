// Vite empties dist/ on every build, which deletes the committed placeholder
// that lets `go build` embed web/dist before the UI is built. Put it back.
import { writeFileSync } from 'node:fs'

writeFileSync(new URL('../dist/.gitkeep', import.meta.url), '')
