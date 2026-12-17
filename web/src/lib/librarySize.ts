import { useTranslation } from 'react-i18next'
import type { MediaLibrary } from '../api/media'
import { useLocale } from './useLocale'

/** "21 movies", "8 series · 412 episodes", "1,240 tracks": a library's size on the server. */
export function useLibrarySize() {
  const { t } = useTranslation()
  const number = new Intl.NumberFormat(useLocale())
  return (l: MediaLibrary) => {
    const n = { count: l.size, n: number.format(l.size) }
    switch (l.type) {
      case 'movie':
        return t('media.library.movies', n)
      case 'show':
        return l.episodes === null
          ? t('media.library.shows', n)
          : `${t('media.library.shows', n)} · ${t('plexImport.size.episodes', { count: l.episodes, n: number.format(l.episodes) })}`
      case 'artist':
        return t('plexImport.size.tracks', n)
      case 'photo':
        return t('plexImport.size.photos', n)
      default:
        return ''
    }
  }
}
