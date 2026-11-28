import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// In development the Vite dev server serves the UI with hot reload and
// forwards /api to the Go server (`npm run dev:server` in the repo root).
// In production the Go binary embeds web/dist and serves both itself.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:4080',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
