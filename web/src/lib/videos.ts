import type { useTranslation } from 'react-i18next'
import type { Movie } from '../api/catalog'
import type { MessageKey } from '../i18n/en'

type TFunction = ReturnType<typeof useTranslation>['t']

/** A YouTube video id: the server only hands out ones of this shape, and the player address is made from it. */
const KEY = /^[A-Za-z0-9_-]{11}$/

/** The player's address: YouTube's privacy-friendly embed (no cookies until played), starting at once. */
export function embedUrl(key: string): string | null {
  return KEY.test(key) ? `https://www.youtube-nocookie.com/embed/${key}?autoplay=1&rel=0` : null
}

/** The video's page on YouTube, for the link that opens it there. */
export function watchUrl(key: string): string {
  return `https://www.youtube.com/watch?v=${encodeURIComponent(key)}`
}

/** The kinds of videos the page names, in the order of the full list; every other kind is "Other". */
export const VIDEO_TYPES = ['Trailer', 'Teaser', 'Clip', 'Featurette', 'Behind the Scenes', 'Bloopers'] as const

const TYPES = {
  Trailer: 'videos.type.trailer',
  Teaser: 'videos.type.teaser',
  Clip: 'videos.type.clip',
  Featurette: 'videos.type.featurette',
  'Behind the Scenes': 'videos.type.behind',
  Bloopers: 'videos.type.bloopers',
} as const satisfies Record<(typeof VIDEO_TYPES)[number], MessageKey>

/** The headings of the groups on the videos page (plural of the kind). */
export const GROUPS = {
  Trailer: 'videos.group.trailer',
  Teaser: 'videos.group.teaser',
  Clip: 'videos.group.clip',
  Featurette: 'videos.group.featurette',
  'Behind the Scenes': 'videos.group.behind',
  Bloopers: 'videos.group.bloopers',
  Other: 'videos.group.other',
} as const satisfies Record<(typeof VIDEO_TYPES)[number] | 'Other', MessageKey>

/** A kind of video in the interface language; a kind we don't know keeps its own name. */
export function videoTypeName(t: TFunction, type: string): string {
  return Object.hasOwn(TYPES, type) ? t(TYPES[type as keyof typeof TYPES]) : type
}

/** The group a kind of video belongs to on the videos page. */
export function videoGroup(type: string): keyof typeof GROUPS {
  return (VIDEO_TYPES as readonly string[]).includes(type) ? (type as (typeof VIDEO_TYPES)[number]) : 'Other'
}

/** A language's name in the interface language ("Russian", "русский" capitalised); the code itself when the browser doesn't know it. */
export function languageName(code: string, locale: string): string {
  let name = code
  try {
    name = new Intl.DisplayNames([locale], { type: 'language' }).of(code) ?? code
  } catch {
    // an odd code: show it as it is
  }
  return name.charAt(0).toLocaleUpperCase(locale) + name.slice(1)
}

/** The videos besides the main trailer: how many the movie has to show in its row (0 hides the row). */
export const moreVideosCount = (m: Movie) => Math.max(0, m.videoCount - (m.trailer ? 1 : 0))
