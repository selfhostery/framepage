import { useTranslation } from 'react-i18next'
import { hasAired, type Episode, type SeasonSummary } from '../api/series'
import { longDate } from './format'
import { useLocale } from './useLocale'

/** An episode's texts as the season's list and the episode's page show them. */
export function useEpisodeText(season: number, e: Episode) {
  const { t } = useTranslation()
  const locale = useLocale()
  const code = t('series.code', { s: season, e: e.number })
  const name = e.name ?? t('series.episode', { n: e.number })
  const aired = hasAired(e.airDate)
  const when = e.airDate ? (aired ? longDate(locale, e.airDate) : t('series.airs', { date: longDate(locale, e.airDate) })) : t('series.notAired')
  const kind = e.kind === 'finale' ? t('series.finale') : e.kind === 'mid_season' ? t('series.midSeason') : null
  return { code, name, aired, when, kind }
}

/** The address of an episode's page. */
export const episodePath = (seriesId: string, season: number, episode: number) => `/series/${seriesId}/seasons/${season}/episodes/${episode}`

/**
 * The season an episode's previous (dir -1) or next (dir 1) one is in when the
 * episode is the first or the last of its own: the nearest regular season with
 * episodes. Specials (season 0) have neighbours only among themselves.
 */
export function adjacentSeason(seasons: SeasonSummary[], current: number, dir: 1 | -1): number | null {
  if (current === 0) return null
  const numbers = seasons.filter((s) => s.number >= 1 && s.episodeCount > 0 && (dir > 0 ? s.number > current : s.number < current)).map((s) => s.number)
  if (numbers.length === 0) return null
  return dir > 0 ? Math.min(...numbers) : Math.max(...numbers)
}
