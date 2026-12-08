import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useRefreshStatus, useRunRefresh } from '../api/admin-catalog'
import { errorMessage, refreshErrorMessage } from '../lib/errors'
import { useToast } from '../lib/toast'
import { Button } from './ui/Button'

/** How long after "Run now" the panel keeps asking: a round starts a moment later than the answer. */
const POLL_AFTER_RUN_MS = 30_000

/**
 * The catalog refresh at a glance, above the Catalog tabs (administrators only):
 * what is due, whether a round runs, what the last one did, and "Run now".
 */
export function RefreshPanel() {
  const { t, i18n } = useTranslation()
  const toast = useToast()
  const [polling, setPolling] = useState(false)
  const stopPolling = useRef<number>(0)
  const status = useRefreshStatus(polling)
  const run = useRunRefresh()
  const number = new Intl.NumberFormat(i18n.resolvedLanguage)
  const time = new Intl.DateTimeFormat(i18n.resolvedLanguage, { timeStyle: 'short' })

  useEffect(() => () => window.clearTimeout(stopPolling.current), [])

  const onRun = () => {
    const wasRunning = status.data?.running ?? false
    run.mutate(undefined, {
      onSettled: () => {
        // Ask again every few seconds for half a minute (also after a network error, the round may have started); after that only while a round runs.
        setPolling(true)
        window.clearTimeout(stopPolling.current)
        stopPolling.current = window.setTimeout(() => setPolling(false), POLL_AFTER_RUN_MS)
      },
      onSuccess: () => {
        toast.show(t(wasRunning ? 'refresh.alreadyRunning' : 'refresh.started'))
      },
      onError: (e) => toast.show(refreshErrorMessage(t, e)),
    })
  }

  const s = status.data
  const round = s?.lastRound ?? null
  const stopText = round?.stoppedBy ? t(`refresh.stopped.${round.stoppedBy}`) : null
  const serverLink = (
    <Link to="/server" className="font-semibold text-accent-text hover:underline">
      {t('refresh.serverSettings')}
    </Link>
  )

  return (
    <section className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-4 text-sm leading-relaxed sm:p-6" aria-labelledby="refresh-title">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id="refresh-title" className="text-base font-bold">
          {t('refresh.title')}
        </h2>
        <Button variant="ghost" size="sm" onClick={onRun} disabled={!s || s.running || !s.keySet || run.isPending}>
          {t('refresh.run')}
        </Button>
      </div>

      {status.isError && !s ? (
        <p role="alert" className="font-semibold text-status-drop">
          {errorMessage(t, status.error)}
        </p>
      ) : !s ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : (
        <>
          <p>
            {t('refresh.counts', { now: number.format(s.dueNow), day: number.format(s.dueIn24Hours), week: number.format(s.dueIn7Days) })}
            {s.running && (
              <>
                {' '}
                <strong className="font-bold text-status-watch">
                  {t('refresh.running')}
                </strong>
              </>
            )}
          </p>

          {!s.keySet ? (
            <p className="font-semibold text-accent-text">
              {t('refresh.noKey')} {serverLink}
            </p>
          ) : (
            round && (
              <p className="text-muted">
                {round.finishedAt
                  ? t('refresh.lastRound', { from: time.format(new Date(round.startedAt)), to: time.format(new Date(round.finishedAt)), refreshed: round.refreshed, failed: round.failed })
                  : t('refresh.lastRoundRunning', { from: time.format(new Date(round.startedAt)), refreshed: round.refreshed, failed: round.failed })}
              </p>
            )
          )}

          {s.keySet && stopText && (
            <p className="font-semibold text-accent-text">
              ⚠ {stopText} {round?.stoppedBy === 'tmdb_key_rejected' && serverLink}
            </p>
          )}
          {s.failed > 0 && <p className="text-accent-text">{t('refresh.failed', { count: s.failed })}</p>}
        </>
      )}

      <details className="group">
        <summary className="inline-flex min-h-8 cursor-pointer [@media(any-pointer:coarse)]:min-h-11 items-center font-semibold text-accent-text hover:underline">{t('refresh.howTitle')}</summary>
        <div className="mt-2 flex flex-col gap-2 text-muted">
          <p>{t('refresh.howWhat')}</p>
          <ul className="list-disc ps-5">
            <li>{t('refresh.howMovies')}</li>
            <li>{t('refresh.howSeries')}</li>
            <li>{t('refresh.howEnded')}</li>
            <li>{t('refresh.howOther')}</li>
          </ul>
          <p>{t('refresh.howKept')}</p>
          <p>{t('refresh.howLimits')}</p>
        </div>
      </details>
    </section>
  )
}
