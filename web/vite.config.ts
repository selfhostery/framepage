import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import path from 'node:path'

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
  resolve: { alias: { '@': path.resolve(import.meta.dirname, 'src') } },
  server: {
    port: 5173,
    strictPort: true,
    // changeOrigin: false keeps the browser's Host (127.0.0.1:5173). The Go
    // server's cross-site guard compares it with Origin; the short form
    // `'/api': url` would rewrite Host to the target and every POST would be refused.
    proxy: { '/api': { target: apiProxy, changeOrigin: false } },
    watch: poll ? { usePolling: true, interval: 300 } : undefined,
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
