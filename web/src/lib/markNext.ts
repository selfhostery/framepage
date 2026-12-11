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
 * back (the series page, its phone bar and Home).
 */
export function useMarkNext(seriesId: string) {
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
      watch.mutate(
        { target, watched: true },
        {
          onSuccess: () =>
            toast.show(t('series.markNext', { code: code(n) }), { label: t('toast.undo'), onClick: () => watch.mutate({ target, watched: false }) }),
          // Not every place has an error line of its own: the toast says it as well.
          onError: (err) => toast.show(seriesErrorMessage(t, err)),
        },
      )
    },
  }
}
