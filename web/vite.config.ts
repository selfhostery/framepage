import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// In development the Vite dev server serves the web app with hot reload and
// forwards /api to the Go server. In production the Go binary embeds web/dist
// and serves both itself.
//
// VITE_API_PROXY: where the Go server is (Docker: http://server:4080).
// VITE_POLL=1: check files for changes regularly; file events from the host
// don't always reach a container (Docker Desktop on Windows and macOS).
const apiProxy = process.env.VITE_API_PROXY ?? 'http://127.0.0.1:4080'
const poll = process.env.VITE_POLL === '1'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: { '/api': apiProxy },
    watch: poll ? { usePolling: true, interval: 300 } : undefined,
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
