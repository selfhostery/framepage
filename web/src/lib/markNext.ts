import { useTranslation } from 'react-i18next'
import { useUpdateSeriesEntry, useWatch, type UpNext, type WatchResult } from '../api/series'
import { seriesErrorMessage } from './errors'
import { useToast, type ToastAction } from './toast'
import { useLocale } from './useLocale'

/** "S2 E5" in the interface language. */
export function useEpisodeCode() {
  const { t } = useTranslation()
  return (n: { season: number; episode: number }) => t('series.code', { s: n.season, e: n.episode })
}

/**
 * After marking: when that was the last episode of a finished series, offers
 * the status Watched in a toast (it never changes by itself). Returns whether
 * it offered, so the caller can leave its own message out. extra is a second
 * button of the toast ("Undo"). onAccept runs as "Mark watched" is pressed (a
 * card that leaves with the status says where the keyboard goes).
 */
export function useOfferWatched(seriesId: string, title: string, onAccept?: () => void) {
  const { t } = useTranslation()
  const locale = useLocale()
  const entry = useUpdateSeriesEntry(seriesId, locale)
  const toast = useToast()
  return (res: WatchResult, extra?: ToastAction): boolean => {
    if (!res.allWatched) return false
    toast.show(t('series.offerWatched', { title }), {
      label: t('series.offerAction'),
      onClick: () => {
        onAccept?.()
        // A promise: a failure is said also when the user has left the page meanwhile.
        entry.mutateAsync({ patch: { status: 'completed' } }).catch((err: unknown) => toast.show(t('series.offerFailed', { title, reason: seriesErrorMessage(t, err) })))
      },
      extra,
    })
    return true
  }
}

/**
 * After unmarking: when that left a Watched series with an aired episode
 * unwatched, offers the status Watching in a toast (it never changes by
 * itself). Returns whether it offered.
 */
export function useOfferWatching(seriesId: string, title: string) {
  const { t } = useTranslation()
  const locale = useLocale()
  const entry = useUpdateSeriesEntry(seriesId, locale)
  const toast = useToast()
  return (res: WatchResult): boolean => {
    if (!res.notAllWatched) return false
    toast.show(t('series.offerWatching', { title }), {
      label: t('series.offerWatchingAction'),
      onClick: () => {
        entry.mutateAsync({ patch: { status: 'watching' } }).catch((err: unknown) => toast.show(t('series.offerWatchingFailed', { title, reason: seriesErrorMessage(t, err) })))
      },
    })
    return true
  }
}

/**
 * Marking a series' next episode watched, with a toast that offers to take it
 * back (the series page, its phone bar and Home). onUndo runs as Undo is
 * pressed: the toast goes away with the keyboard on it, and the caller says
 * where it goes.
 */
export function useMarkNext(seriesId: string, title: string, opts: { onUndo?: () => void; onAccept?: () => void } = {}) {
  const { t } = useTranslation()
  const locale = useLocale()
  const watch = useWatch(seriesId, locale)
  const toast = useToast()
  const code = useEpisodeCode()
  const offer = useOfferWatched(seriesId, title, opts.onAccept)
  const offerWatching = useOfferWatching(seriesId, title)
  return {
    pending: watch.isPending,
    error: watch.error,
    mark: (n: UpNext) => {
      const target = { kind: 'episode' as const, season: n.season, episode: n.episode }
      // Undo may run after the card is gone (Home drops a series that got finished): a failure says so and offers it again.
      const undo = () => {
        opts.onUndo?.()
        watch
          .mutateAsync({ target, watched: false })
          .then((res) => offerWatching(res))
          .catch((err: unknown) =>
          toast.show(t('series.unmarkFailed', { code: code(n), reason: seriesErrorMessage(t, err) }), { label: t('toast.undo'), onClick: undo }),
        )
      }
      // Promises, not mutate's callbacks: the toast comes also when the user has left the page meanwhile.
      watch
        .mutateAsync({ target, watched: true })
        .then((res) => {
          const action = { label: t('toast.undo'), onClick: undo }
          // The last episode of a finished series offers the status; Undo stays beside it.
          if (!offer(res, action)) toast.show(t('series.markNext', { code: code(n) }), action)
        })
        // Not every place has an error line of its own: the toast says it as well.
        .catch((err: unknown) => toast.show(seriesErrorMessage(t, err)))
    },
  }
}
