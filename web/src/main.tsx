import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
// Self-hosted font (no requests to Google Fonts); Latin, Cyrillic and other subsets load on demand.
import '@fontsource-variable/noto-sans'
import './index.css'
import './i18n' // sets up the interface language before the first render
import { applyTheme, storedTheme } from './lib/theme'
import { App } from './App'

// Apply the saved theme before the first render, so the page doesn't flash the other one.
applyTheme(storedTheme())

const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 30_000, refetchOnWindowFocus: false } },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
)
