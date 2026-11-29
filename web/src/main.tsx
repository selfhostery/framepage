import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
// Self-hosted font (no requests to Google Fonts); Latin, Cyrillic and other subsets load on demand.
import '@fontsource-variable/noto-sans'
import './index.css'
import './i18n' // sets up the interface language before the first render
import { applyTheme, storedTheme } from './lib/theme'
import { App } from './App'

// index.html already applied the saved theme before the first paint; this keeps
// the page and the theme module in step (e.g. a value that index.html ignored).
applyTheme(storedTheme())

const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 30_000, refetchOnWindowFocus: false, retry: 1 } },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
