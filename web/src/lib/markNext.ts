import { useTranslation } from 'react-i18next'
import { useWatch, type UpNext } from '../api/series'
import { seriesErrorMessage } from './errors'
import { useToast } from './toast'
import { useLocale } from './useLocale'

/** "S2 E5" in the interface language. */
export function useEpisodeCode() {
  const { t } = useTranslation()
  return (n: { season: number; episode: number }) => t('series.code', { s: n.season, e: n.episode })
}

/**
 * Marking a series' next episode watched, with a toast that offers to take it
 * back (the series page, its phone bar and Home). onUndo runs as Undo is
 * pressed: the toast goes away with the keyboard on it, and the caller says
 * where it goes.
 */
export function useMarkNext(seriesId: string, opts: { onUndo?: () => void } = {}) {
  const { t } = useTranslation()
  const locale = useLocale()
  const watch = useWatch(seriesId, locale)
  const toast = useToast()
  const code = useEpisodeCode()
  return {
    pending: watch.isPending,
    error: watch.error,
    mark: (n: UpNext) => {
      const target = { kind: 'episode' as const, season: n.season, episode: n.episode }
      // Undo may run after the card is gone (Home drops a series that got finished): a failure says so and offers it again.
      const undo = () => {
        opts.onUndo?.()
        watch.mutateAsync({ target, watched: false }).catch((err: unknown) =>
          toast.show(t('series.unmarkFailed', { code: code(n), reason: seriesErrorMessage(t, err) }), { label: t('toast.undo'), onClick: undo }),
        )
      }
      // Promises, not mutate's callbacks: the toast comes also when the user has left the page meanwhile.
      watch
        .mutateAsync({ target, watched: true })
        .then(() => toast.show(t('series.markNext', { code: code(n) }), { label: t('toast.undo'), onClick: undo }))
        // Not every place has an error line of its own: the toast says it as well.
        .catch((err: unknown) => toast.show(seriesErrorMessage(t, err)))
    },
  }
}
