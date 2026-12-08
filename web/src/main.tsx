import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
// Self-hosted font (no requests to Google Fonts); Latin, Cyrillic and other subsets load on demand.
import '@fontsource-variable/noto-sans'
import './index.css'
import './i18n' // sets up the interface language before the first render
import { applyTheme, storedTheme } from './lib/theme'
import { ScrollManager } from './components/ScrollManager'
import { App } from './App'
import { isSessionLost, signOutLostSession } from './api/auth'

// index.html already applied the saved theme before the first paint; this keeps
// the page and the theme module in step (e.g. a value that index.html ignored).
applyTheme(storedTheme())

// A session the server no longer accepts signs the browser out (to the sign-in
// page, then back here) instead of showing an error; it is not worth a retry.
const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError: (error) => signOutLostSession(queryClient, error) }),
  mutationCache: new MutationCache({ onError: (error) => signOutLostSession(queryClient, error) }),
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      retry: (failures, error) => failures < 1 && !isSessionLost(error),
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <ScrollManager />
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
