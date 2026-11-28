import { useHealth } from './api/health'
import { Logo } from './components/Logo'

// Start screen: proves the whole chain works (browser → /api → database).
// Real screens replace it as features land; languages and themes come next.
export function App() {
  const health = useHealth()
  const state = health.isPending ? 'pending' : health.isSuccess ? 'ok' : 'down'

  return (
    <div className="min-h-dvh">
      <header className="border-b border-line">
        <div className="mx-auto flex max-w-6xl items-center gap-2.5 px-4 py-3">
          <Logo size={30} />
          <span className="text-lg font-extrabold tracking-tight">Framepage</span>
        </div>
      </header>

      <main className="mx-auto flex max-w-6xl flex-col gap-4 px-4 py-10">
        <div className="flex items-center gap-4">
          <Logo size={64} />
          <div>
            <h1 className="text-4xl font-extrabold tracking-tight">Framepage</h1>
            <p className="text-muted">Your own log of everything you watch and read</p>
          </div>
        </div>
        <p className="max-w-prose">This is the start of the web app. Features arrive step by step.</p>
        <p data-testid="server-status" data-state={state} className="flex items-center gap-2 text-sm font-semibold">
          <span
            aria-hidden="true"
            className={`inline-block size-2.5 rounded-full ${state === 'ok' ? 'bg-status-done' : state === 'down' ? 'bg-status-drop' : 'bg-muted'}`}
          />
          {state === 'pending' && 'Checking the server…'}
          {state === 'ok' && (
            <>
              Server is up <span className="font-normal text-muted">· version {health.data?.version}</span>
            </>
          )}
          {state === 'down' && 'Server is not answering'}
        </p>
      </main>
    </div>
  )
}
