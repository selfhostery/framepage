import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Info, Server } from 'lucide-react'
import { useAdminMedia, useAdminUnmatched } from '../api/admin-media'
import { useMedia, useUnmatchedMedia, type UnmatchedItem } from '../api/media'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'

// Spelled out so TypeScript checks that every key exists.
const HINTS = {
  no_ids: 'unmatched.hint.no_ids_movie',
  unknown_id: 'unmatched.hint.unknown_id',
  no_year: 'unmatched.hint.no_year',
  several: 'unmatched.hint.several',
} as const satisfies Record<UnmatchedItem['reason'], string>

const withYear = (title: string, year: number | null) => (year ? `${title} (${year})` : title)

/**
 * /settings/media/unmatched — the movies and series of the user's libraries
 * that Framepage couldn't match to TMDB, by server and library, with why and
 * what to do in Plex; /media-servers/unmatched (admin) the same for every
 * library of the administrator's servers. Read from Framepage's database only.
 */
export function UnmatchedMediaPage({ admin = false }: { admin?: boolean }) {
  return admin ? <AdminUnmatched /> : <UserUnmatched />
}

function UserUnmatched() {
  // Follows a sync that is still running, and reloads the list when it ends.
  useMedia()
  return <UnmatchedList admin={false} list={useUnmatchedMedia()} />
}

function AdminUnmatched() {
  useAdminMedia()
  return <UnmatchedList admin list={useAdminUnmatched()} />
}

function UnmatchedList({ admin, list }: { admin: boolean; list: ReturnType<typeof useUnmatchedMedia> }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const Heading = admin ? 'h1' : 'h2'
  // The libraries sit one level under the page's heading.
  const LibraryHeading = admin ? 'h2' : 'h3'

  const groups = new Map<string, { server: string; library: string; items: UnmatchedItem[] }>()
  for (const it of list.data?.items ?? []) {
    const key = `${it.server.id}/${it.library.key}`
    const g = groups.get(key) ?? { server: it.server.name, library: it.library.title, items: [] }
    g.items.push(it)
    groups.set(key, g)
  }

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <Link to={admin ? '/media-servers' : '/settings/media'} className="self-start text-sm font-semibold text-accent-text hover:underline">
          {admin ? t('unmatched.adminBack') : t('unmatched.back')}
        </Link>
        {/* In the settings the page title is theirs (h1); this is a section of it. */}
        <Heading className={admin ? 'text-3xl font-extrabold tracking-tight' : 'text-2xl font-extrabold tracking-tight'}>{t('unmatched.title')}</Heading>
        <p className="text-muted">{admin ? t('unmatched.adminAbout') : t('unmatched.about')}</p>
      </div>
      <p className="flex gap-2.5 rounded-xl border border-line bg-raised/50 px-4 py-3 text-sm">
        <Info aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-muted" />
        <span>{admin ? t('unmatched.adminFixInPlex') : t('unmatched.fixInPlex')}</span>
      </p>

      {list.isPending && (
        <p role="status" className="text-muted">
          {t('common.loading')}
        </p>
      )}
      {list.isError && !list.data && (
        <div className="flex flex-wrap items-center gap-3">
          <FormError>{errorMessage(t, list.error)}</FormError>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void list.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      )}
      {list.data && list.data.pending > 0 && <p className="text-sm text-muted">{t('unmatched.pending', { count: list.data.pending, n: new Intl.NumberFormat(locale).format(list.data.pending) })}</p>}
      {list.data && groups.size === 0 && list.data.pending === 0 && (
        <p className="rounded-xl border border-dashed border-line p-5 text-center text-sm text-muted">{admin ? t('unmatched.adminEmpty') : t('unmatched.empty')}</p>
      )}

      {[...groups.entries()].map(([key, g]) => {
        const headingId = `unmatched-${key.replace('/', '-')}`
        return (
          <section key={key} aria-labelledby={headingId} className="overflow-hidden rounded-2xl border border-line bg-surface">
            <LibraryHeading id={headingId} className="flex flex-wrap items-center gap-2 border-b border-line bg-raised/50 px-4 py-3 font-bold">
              <Server aria-hidden="true" className="size-4 text-muted" />
              <span className="break-words">
                {g.server} · {g.library}
              </span>
              <span className="font-medium text-muted">· {g.items.length}</span>
            </LibraryHeading>
            <ul className="divide-y divide-line">
              {g.items.map((it) => (
                <Item key={it.id} item={it} />
              ))}
            </ul>
          </section>
        )
      })}
    </div>
  )
}

function Item({ item }: { item: UnmatchedItem }) {
  const { t } = useTranslation()
  const names = item.candidates.map((c) => withYear(c.title, c.year)).join(', ')
  const id = item.imdbId ? `IMDb ${item.imdbId}` : item.tvdbId ? `TVDB ${item.tvdbId}` : ''
  const reason =
    item.reason === 'no_year'
      ? t('unmatched.reason.no_year', { count: item.candidates.length, names })
      : item.reason === 'several'
        ? t('unmatched.reason.several', { count: item.candidates.length, names })
        : item.reason === 'unknown_id'
          ? t('unmatched.reason.unknown_id', { id })
          : t('unmatched.reason.no_ids')
  const example = withYear(item.title, item.candidates[0]?.year ?? null)
  return (
    <li className="flex flex-col gap-1.5 px-4 py-3.5">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-bold break-words">{withYear(item.title, item.year)}</span>
        <span className="text-xs text-muted">{item.type === 'show' ? t('unmatched.series') : t('unmatched.movie')}</span>
        <span className="rounded-full bg-amber/15 px-2.5 py-0.5 text-xs font-semibold text-text">{reason}</span>
      </div>
      <p className="text-sm text-muted">
        {t(item.reason === 'no_ids' && item.type === 'show' ? 'unmatched.hint.no_ids_show' : HINTS[item.reason], {
          example,
        })}
      </p>
      {item.file && <code className="text-xs break-all text-muted">{item.file}</code>}
    </li>
  )
}
