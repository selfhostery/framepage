import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { hasLibraryType, useAccount } from '../api/auth'
import type { TFunction } from 'i18next'
import { midSentence } from '../i18n'
import { useWindowVirtualizer } from '@tanstack/react-virtual'
import { RefreshCw, Search } from 'lucide-react'
import {
  SUGGESTION_GROUPS,
  useMedia,
  useSyncAnswers,
  useSyncScreen,
  type SuggestionGroup,
  type SuggestionRef,
  type SuggestionRow,
  type MediaLibrary,
  type SyncFilters,
} from '../api/media'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { Poster } from '../components/Poster'
import { StatusChip } from '../components/StatusChip'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'
import { formatRating } from '../lib/rating'
import { STATUS_TEXT } from '../lib/status'
import { episodesText } from '../lib/suggestions'
import { selectedTotals, sumText, type Picked } from '../lib/syncScreen'
import { useDebounced } from '../lib/useDebounced'
import { useAccountLocale, useLocale } from '../lib/useLocale'
import { useToast } from '../lib/toast'
import { cn } from '../lib/utils'

const GROUP_LABELS = {
  add: 'sync.group.add',
  status: 'sync.group.status',
  episodes: 'sync.group.episodes',
  rating: 'sync.group.rating',
} as const satisfies Record<SuggestionGroup, string>

/** A line of the virtual list: a group's heading or a row of it. */
type Line = { kind: 'head'; group: SuggestionGroup; rows: SuggestionRow[] } | { kind: 'row'; row: SuggestionRow; last: boolean }

const NO_FILTERS: SyncFilters = {
  type: null,
  server: null,
  library: null,
  q: '',
}

/**
 * /media/sync — the sync screen (docs/media-servers.md, "Screens"): what Plex
 * would change in the library, one row per suggestion, in groups, with filters
 * and a tick on every row (none ticked at first). Sync accepts the ticked
 * rows; on the first connection it declines the others too. Decline declines
 * the ticked rows, Decline all every row. The list is read as of the moment
 * the screen opened and doesn't fill up while the user looks at it; it is
 * read from Framepage's database only, and drawn as it scrolls, so thousands
 * of rows stay quick.
 */
export function SyncPage() {
  const { t } = useTranslation()
  const lang = useLocale()
  const number = useMemo(() => new Intl.NumberFormat(lang), [lang])
  const toast = useToast()
  const media = useMedia()

  const [filters, setFilters] = useState<SyncFilters>(NO_FILTERS)
  const [query, setQuery] = useState('')
  const q = useDebounced(query, 250)
  const [asOf, setAsOf] = useState<string | null>(null)
  const [snapshot, setSnapshot] = useState(0)
  const [picked, setPicked] = useState<Map<number, Picked>>(() => new Map())
  const [askingAll, setAskingAll] = useState(false)
  // The rows the last answer couldn't apply: named above the list and marked in it.
  const [stale, setStale] = useState<{ ids: Set<number>; names: string[] } | null>(null)

  const screen = useSyncScreen(lang, { ...filters, q }, snapshot, asOf, useAccountLocale() !== null)
  const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = screen
  // Every page of what matches: the ticks of a group and "Select all" act on all of it.
  // After a page failed, only Retry asks again.
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage && !isFetchNextPageError) void fetchNextPage()
  }, [hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage])

  const answers = useSyncAnswers()
  const head = screen.data?.pages[0]
  // The moment the list is read as of: kept for the other filters (a list
  // from the cache brings its own); a new one after an answer. Not while
  // Plex is still read: the suggestions come after.
  if (asOf === null && head && !head.reading && !screen.isPlaceholderData) setAsOf(head.asOf)
  const rows = useMemo(() => screen.data?.pages.flatMap((p) => p.items) ?? [], [screen.data])
  const complete = screen.data !== undefined && !hasNextPage

  // The servers and their libraries for the filters: not a library of a type
  // the user has turned off (Settings → Library).
  const account = useAccount()
  const servers = useMemo(() => {
    const seen = new Map<number, { id: number; name: string; libraries: { key: string; title: string }[] }>()
    const shownLibrary = (l: MediaLibrary) => hasLibraryType(account, l.type === 'show' ? 'series' : 'movie')
    for (const a of media.data?.accounts ?? [])
      for (const s of a.servers) if (!seen.has(s.id)) seen.set(s.id, { id: s.id, name: s.name, libraries: s.libraries.filter(shownLibrary) })
    return [...seen.values()]
  }, [media.data, account])

  const lines = useMemo(() => {
    const out: Line[] = []
    for (const g of SUGGESTION_GROUPS) {
      const rs = rows.filter((r) => r.group === g)
      if (rs.length === 0) continue
      out.push({ kind: 'head', group: g, rows: rs })
      rs.forEach((row, i) => out.push({ kind: 'row', row, last: i === rs.length - 1 }))
    }
    return out
  }, [rows])

  const toggle = (rs: SuggestionRow[], on: boolean) =>
    setPicked((prev) => {
      const next = new Map(prev)
      for (const r of rs) {
        if (on) next.set(r.id, { version: r.version, group: r.group, title: r.title.title })
        else next.delete(r.id)
      }
      return next
    })
  const toggleRow = useMemo(() => (row: SuggestionRow, on: boolean) => toggle([row], on), [])

  const first = head?.first ?? false
  const totals = selectedTotals(picked)
  const total = head?.total ?? 0
  // The library changes before the ratings: a rating may need its title in the library.
  const refs = (): SuggestionRef[] =>
    [...picked].sort(([, a], [, b]) => Number(a.group === 'rating') - Number(b.group === 'rating')).map(([id, p]) => ({ id, version: p.version }))

  /** After an answer: a new list, as of now, with nothing ticked. */
  const reread = () => {
    setAsOf(null)
    setPicked(new Map())
    setSnapshot((n) => n + 1)
  }
  const skippedNote = (n: number) => (n > 0 ? ` ${t('sync.skipped', { count: n, n: number.format(n) })}` : '')
  /** Keeps what wasn't applied in view: the titles above the list, the rows marked. */
  const keepSkipped = (skipped: { id: number }[]) => {
    if (skipped.length === 0) return setStale(null)
    const ids = new Set(skipped.map((s) => s.id))
    const names = [...new Set([...ids].flatMap((id) => picked.get(id)?.title ?? []))]
    setStale({ ids, names })
  }

  const sync = () => {
    answers.mutate(first ? { accept: refs(), declineRest: true, asOf: head?.asOf } : { accept: refs() }, {
      onSuccess: (r) => {
        const parts = [
          r.added > 0 && t('sync.done.added', { n: number.format(r.added) }),
          r.changed > 0 && t('sync.done.changed', { n: number.format(r.changed) }),
          r.rated > 0 && t('sync.done.rated', { n: number.format(r.rated) }),
          r.declined > 0 && t('sync.done.declined', { n: number.format(r.declined) }),
        ].filter(Boolean)
        toast.show((parts.length > 0 ? t('sync.done', { what: parts.join(', ') }) : `${t('sync.doneNothing')}.`) + skippedNote(r.skipped.length))
        keepSkipped(r.skipped)
        reread()
      },
    })
  }
  const decline = () =>
    answers.mutate(
      { decline: refs() },
      {
        onSuccess: (r) => {
          toast.show(
            t('sync.declined', {
              count: r.declined,
              n: number.format(r.declined),
            }) + skippedNote(r.skipped.length),
          )
          keepSkipped(r.skipped)
          reread()
        },
      },
    )
  const declineAll = () => {
    setAskingAll(false)
    answers.mutate(
      { declineRest: true, asOf: head?.asOf },
      {
        onSuccess: () => {
          toast.show(t('sync.allDeclined'))
          setStale(null)
          reread()
        },
      },
    )
  }

  // Ticked rows the filters hide now: Clear all takes them away too, so say they are there.
  const shownIds = useMemo(() => new Set(rows.map((r) => r.id)), [rows])
  const hidden = complete && !screen.isPlaceholderData ? [...picked.keys()].filter((id) => !shownIds.has(id)).length : 0
  const filtered = filters.type !== null || filters.server !== null || q.trim() !== ''
  const reading = head?.reading ?? false
  const empty = head !== undefined && !reading && total === 0
  const listed = head !== undefined && !reading && !empty
  // A filter the server refused (a search too long) stays there to be changed.
  const showFilters = listed || (screen.isError && !screen.data && filtered)

  return (
    <div className="mx-auto flex w-full max-w-[60rem] flex-col gap-5">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-3xl font-extrabold tracking-tight">{t('sync.title')}</h1>
        {listed && (
          <p className="max-w-[68ch] text-muted">
            {first ? (
              <>
                {t('sync.aboutFirst')} <b className="text-text">{t('sync.aboutFirstDeclined')}</b> {t('sync.aboutFirstEnd')}
              </>
            ) : (
              t('sync.aboutLater')
            )}
          </p>
        )}
      </div>

      {screen.isPending && (
        <p role="status" className="text-muted">
          {t('common.loading')}
        </p>
      )}
      {screen.isError && !screen.data && (
        <div className="flex flex-wrap items-center gap-3">
          <FormError>{errorMessage(t, screen.error)}</FormError>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void screen.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      )}

      {showFilters && <Filters filters={filters} onFilters={setFilters} query={query} onQuery={setQuery} servers={servers} />}

      {reading && (
        <div className="flex flex-col items-center gap-2 rounded-2xl border border-line bg-surface px-6 py-14 text-center">
          <h2 className="text-lg font-bold">{t('sync.readingTitle')}</h2>
          <p className="max-w-[44ch] text-muted">{t('sync.readingText')}</p>
          <Link
            to="/settings/media"
            className="mt-1 font-semibold text-accent-text underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            {t('sync.readingLink')}
          </Link>
        </div>
      )}

      {empty && (
        <div className="flex flex-col items-center gap-2 rounded-2xl border border-line bg-surface px-6 py-14 text-center">
          <h2 className="text-lg font-bold">{t('sync.emptyTitle')}</h2>
          <p className="max-w-[44ch] text-muted">{t('sync.emptyText')}</p>
        </div>
      )}

      {listed && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm text-muted tabular-nums" role="status">
              {t('sync.shown', {
                count: total,
                shown: number.format(head.matching),
                n: number.format(total),
              })}{' '}
              ·{' '}
              {t('sync.titles', {
                count: head.titles,
                n: number.format(head.titles),
              })}
            </p>
            <div className="flex gap-2">
              <Button variant="ghost" size="sm" disabled={!complete || rows.length === 0} onClick={() => toggle(rows, true)}>
                {t('sync.selectAll')}
              </Button>
              <Button variant="ghost" size="sm" disabled={picked.size === 0} onClick={() => setPicked(new Map())}>
                {t('sync.clearAll')}
              </Button>
            </div>
          </div>
          {stale && stale.names.length > 0 && (
            <div role="status" className="flex flex-wrap items-start justify-between gap-2 rounded-xl border border-amber/60 bg-amber/10 px-4 py-3 text-sm">
              <p>
                {t('sync.staleNote', {
                  names:
                    stale.names.length > 3
                      ? t('sync.namesMore', { names: stale.names.slice(0, 3).join(', '), count: stale.names.length - 3, n: number.format(stale.names.length - 3) })
                      : stale.names.join(', '),
                })}
              </p>
              <Button variant="ghost" size="sm" onClick={() => setStale(null)}>
                {t('sync.staleDismiss')}
              </Button>
            </div>
          )}
          {rows.length === 0 && complete && filtered ? (
            <p className="py-8 text-center text-muted">{t('sync.noMatch')}</p>
          ) : (
            <Rows lines={lines} picked={picked} stale={stale?.ids} complete={complete} onToggle={toggle} onToggleRow={toggleRow} />
          )}
          {isFetchNextPageError && (
            <div className="flex flex-wrap items-center gap-3">
              <FormError>{errorMessage(t, screen.error)}</FormError>
              <Button variant="ghost" className="px-3 py-1.5" onClick={() => void fetchNextPage()}>
                {t('splash.retry')}
              </Button>
            </div>
          )}
          <FormError>{answers.error ? errorMessage(t, answers.error) : null}</FormError>
          <SumBar>
            <div className="min-w-40 flex-1 font-bold tabular-nums" aria-live="polite">
              <span className="sr-only">{t('sync.summary')}: </span>
              <span>{sumText(t, number, totals) ?? t('sync.nothingSelected')}</span>
              <small className="block text-xs font-medium text-muted">
                {first
                  ? t('sync.willDecline', {
                      count: total - picked.size,
                      n: number.format(Math.max(total - picked.size, 0)),
                    })
                  : t('sync.staysOpen')}
                {hidden > 0 && ` · ${t('sync.hiddenPicked', { count: hidden, n: number.format(hidden) })}`}
              </small>
            </div>
            <Button variant="secondary" disabled={picked.size === 0 || answers.isPending} onClick={decline}>
              {t('sync.decline')}
            </Button>
            <Button variant="ghost" disabled={answers.isPending} onClick={() => setAskingAll(true)}>
              {t('sync.declineAll')}
            </Button>
            <Button disabled={(picked.size === 0 && !first) || answers.isPending} onClick={sync}>
              <RefreshCw aria-hidden="true" className={answers.isPending ? 'motion-safe:animate-spin' : undefined} />
              {t('sync.sync')}
            </Button>
          </SumBar>
        </>
      )}

      {askingAll && (
        <ConfirmDialog
          title={t('sync.declineAllTitle', {
            count: total,
            n: number.format(total),
          })}
          text={t('sync.declineAllText')}
          confirmLabel={t('sync.declineAll')}
          onCancel={() => setAskingAll(false)}
          onConfirm={declineAll}
        />
      )}
    </div>
  )
}

/** The bottom line: sticky at the bottom of the window, above a phone's navigation bar; toasts rise above it. */
function SumBar({ children }: { children: ReactNode }) {
  const bar = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = bar.current
    if (!el) return
    const root = document.documentElement.style
    const place = () => root.setProperty('--toast-bottom', `${Math.ceil(window.innerHeight - el.getBoundingClientRect().top + 12)}px`)
    place()
    const watch = new ResizeObserver(place)
    watch.observe(el)
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, { passive: true })
    return () => {
      watch.disconnect()
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place)
      root.removeProperty('--toast-bottom')
    }
  }, [])
  return (
    <div
      ref={bar}
      className="sticky bottom-[calc(3.5rem+1px+env(safe-area-inset-bottom,0px))] z-20 -mx-4 border-t border-line bg-surface/95 backdrop-blur min-[600px]:bottom-0"
    >
      <div className="flex flex-wrap items-center gap-2 px-4 py-3">{children}</div>
    </div>
  )
}

function Filters({
  filters,
  onFilters,
  query,
  onQuery,
  servers,
}: {
  filters: SyncFilters
  onFilters: (f: SyncFilters) => void
  query: string
  onQuery: (q: string) => void
  servers: {
    id: number
    name: string
    libraries: { key: string; title: string }[]
  }[]
}) {
  const { t } = useTranslation()
  const account = useAccount()
  const types = [
    [null, 'sync.all'],
    ['movie', 'sync.movies'],
    ['series', 'sync.series'],
  ] as const
  const select =
    'min-h-11 cursor-pointer rounded-xl border border-line bg-raised px-3 text-sm font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent'
  const shown = filters.server === null ? servers : servers.filter((s) => s.id === filters.server)
  return (
    <div className="flex flex-wrap items-center gap-2.5">
      {/* With one library type (Settings → Library) there is nothing to choose. */}
      {account.libraryTypes.length > 1 && (
      <div role="group" aria-label={t('sync.type')} className="inline-flex gap-0.5 rounded-xl bg-raised p-1">
        {types.map(([v, label]) => (
          <button
            key={label}
            type="button"
            aria-pressed={filters.type === v}
            onClick={() => onFilters({ ...filters, type: v })}
            className={cn(
              'inline-flex min-h-9 cursor-pointer items-center rounded-lg px-3 py-1.5 text-sm font-semibold [@media(pointer:coarse)]:min-h-11',
              filters.type === v ? 'bg-surface text-text shadow-sm' : 'text-muted hover:text-text',
            )}
          >
            {t(label)}
          </button>
        ))}
      </div>
      )}
      {servers.length > 0 && (
        <>
          <label className="sr-only" htmlFor="sync-server">
            {t('sync.server')}
          </label>
          <select
            id="sync-server"
            className={select}
            value={filters.server ?? ''}
            onChange={(e) =>
              onFilters({
                ...filters,
                server: e.target.value ? Number(e.target.value) : null,
                library: null,
              })
            }
          >
            <option value="">{t('sync.allServers')}</option>
            {servers.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
          <label className="sr-only" htmlFor="sync-library">
            {t('sync.library')}
          </label>
          <select
            id="sync-library"
            className={select}
            value={filters.server !== null && filters.library !== null ? `${filters.server}/${filters.library}` : ''}
            onChange={(e) => {
              const v = e.target.value
              if (!v) return onFilters({ ...filters, library: null })
              const at = v.indexOf('/')
              onFilters({
                ...filters,
                server: Number(v.slice(0, at)),
                library: v.slice(at + 1),
              })
            }}
          >
            <option value="">{t('sync.allLibraries')}</option>
            {shown.map((s) =>
              s.libraries.map((l) => (
                <option key={`${s.id}/${l.key}`} value={`${s.id}/${l.key}`}>
                  {shown.length > 1 ? `${s.name} · ${l.title}` : l.title}
                </option>
              )),
            )}
          </select>
        </>
      )}
      <div className="relative min-w-0 flex-[1_1_14rem]">
        <Search aria-hidden="true" className="pointer-events-none absolute top-3 left-3 size-5 text-muted" />
        <label className="sr-only" htmlFor="sync-q">
          {t('sync.search')}
        </label>
        <input
          id="sync-q"
          type="search"
          maxLength={200}
          autoComplete="off"
          placeholder={t('sync.search')}
          value={query}
          onChange={(e) => onQuery(e.target.value)}
          className="min-h-11 w-full rounded-xl border border-line bg-raised py-2 pr-3 pl-10 text-base placeholder:text-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
        />
      </div>
    </div>
  )
}

/** The groups and their rows, drawn as the window scrolls. */
function Rows({
  lines,
  picked,
  stale,
  complete,
  onToggle,
  onToggleRow,
}: {
  lines: Line[]
  picked: Map<number, Picked>
  stale: Set<number> | undefined
  complete: boolean
  onToggle: (rows: SuggestionRow[], on: boolean) => void
  onToggleRow: (row: SuggestionRow, on: boolean) => void
}) {
  const list = useRef<HTMLDivElement>(null)
  const [top, setTop] = useState(0)
  useLayoutEffect(() => {
    const el = list.current
    if (!el) return
    const measure = () => setTop(el.getBoundingClientRect().top + window.scrollY)
    measure()
    const watch = new ResizeObserver(measure)
    watch.observe(document.body)
    return () => watch.disconnect()
  }, [])
  const virtual = useWindowVirtualizer({
    count: lines.length,
    estimateSize: (i) => (lines[i]?.kind === 'head' ? 68 : 96),
    overscan: 10,
    scrollMargin: top,
    getItemKey: (i) => {
      const l = lines[i]
      if (!l) return i
      return l.kind === 'head' ? `head-${l.group}` : l.row.id
    },
  })
  return (
    <div ref={list} className="relative" style={{ height: virtual.getTotalSize() }}>
      {virtual.getVirtualItems().map((v) => {
        const l = lines[v.index]
        if (!l) return null
        return (
          <div
            key={v.key}
            data-index={v.index}
            ref={virtual.measureElement}
            className="absolute inset-x-0 top-0"
            style={{
              transform: `translateY(${v.start - virtual.options.scrollMargin}px)`,
            }}
          >
            {l.kind === 'head' ? (
              <GroupHead group={l.group} rows={l.rows} picked={picked} complete={complete} first={v.index === 0} onToggle={onToggle} />
            ) : (
              <Row row={l.row} last={l.last} on={picked.has(l.row.id)} stale={stale?.has(l.row.id) ?? false} onToggle={onToggleRow} />
            )}
          </div>
        )
      })}
    </div>
  )
}

function GroupHead({
  group,
  rows,
  picked,
  complete,
  first,
  onToggle,
}: {
  group: SuggestionGroup
  rows: SuggestionRow[]
  picked: Map<number, Picked>
  complete: boolean
  first: boolean
  onToggle: (rows: SuggestionRow[], on: boolean) => void
}) {
  const { t } = useTranslation()
  const number = new Intl.NumberFormat(useLocale())
  const on = rows.filter((r) => picked.has(r.id)).length
  const box = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (box.current) box.current.indeterminate = on > 0 && on < rows.length
  }, [on, rows.length])
  return (
    <div className={first ? '' : 'pt-5'}>
      <div className="flex items-center gap-3 rounded-t-2xl border border-line bg-raised px-4 py-3">
        <h2 className="flex-1">
          <label className="flex cursor-pointer items-center gap-2.5 font-bold">
            <input
              ref={box}
              type="checkbox"
              checked={on === rows.length && rows.length > 0}
              disabled={!complete}
              onChange={() => onToggle(rows, on < rows.length)}
              className="size-5 shrink-0 cursor-pointer accent-amber"
            />
            <span>{t(GROUP_LABELS[group])}</span>
            <span className="text-[13px] font-medium text-muted tabular-nums">
              {on > 0
                ? t('sync.groupSelected', {
                    on: number.format(on),
                    n: number.format(rows.length),
                  })
                : number.format(rows.length)}
            </span>
          </label>
        </h2>
        <span className="hidden text-sm text-muted sm:inline" aria-hidden="true">
          {t('sync.groupSelect')}
        </span>
      </div>
    </div>
  )
}

const Row = memo(function Row({
  row,
  last,
  on,
  stale,
  onToggle,
}: {
  row: SuggestionRow
  last: boolean
  on: boolean
  stale: boolean
  onToggle: (row: SuggestionRow, on: boolean) => void
}) {
  const { t } = useTranslation()
  const locale = useLocale()
  const date = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })
  const when = date.format(new Date(row.eventAt))
  const source =
    row.kind === 'rating'
      ? t(row.rating === null ? 'sync.seenAt' : 'sync.ratedAt', { date: when })
      : row.episodes?.length
        ? t(row.episodes.length > 1 ? 'sync.lastEpisodeAt' : 'sync.watchedAt', {
            date: when,
          })
        : t(row.status === 'completed' ? 'sync.watchedAt' : 'sync.startedAt', {
            date: when,
          }) + (row.progress !== null && row.status !== 'completed' ? ` · ${t('sync.inPlex', { percent: row.progress })}` : '')
  const notes = rowNotes(t, date, row)
  return (
    <label
      className={cn(
        'flex cursor-pointer items-start gap-3.5 border-x border-b border-line px-4 py-3.5 hover:bg-raised/50',
        on ? 'bg-amber/8' : 'bg-surface',
        stale && 'border-l-4 border-l-amber',
        last && 'rounded-b-2xl',
      )}
    >
      <input type="checkbox" checked={on} onChange={(e) => onToggle(row, e.target.checked)} className="mt-0.5 size-5 shrink-0 cursor-pointer accent-amber" />
      <Poster path={row.title.posterPath} title={row.title.title} size="xs" className="w-10 shrink-0" />
      <span className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="font-bold break-words">
          {row.title.title}
          {row.title.year !== null && <span className="font-medium text-muted"> ({row.title.year})</span>}
          {row.title.type === 'series' && ' '}
          {row.title.type === 'series' && (
            <span className="ml-1 rounded-md bg-raised px-1.5 py-0.5 align-[1px] text-xs font-semibold text-muted">{t('sync.seriesTag')}</span>
          )}
        </span>
        {stale && <span className="w-fit rounded-md bg-amber/20 px-2 py-0.5 text-xs font-bold text-accent-text">{t('sync.staleTag')}</span>}
        <Change row={row} />
        {notes.map((n) => (
          <span key={n} className="text-sm text-muted">
            {n}
          </span>
        ))}
        <span className="text-xs text-muted">{[row.server, row.library, source].filter(Boolean).join(' · ')}</span>
      </span>
    </label>
  )
})

function rowNotes(t: TFunction, date: Intl.DateTimeFormat, row: SuggestionRow): string[] {
  const out: string[] = []
  if (row.kind === 'library') {
    if (row.removedAt && row.current.status === null) out.push(t('sync.noteRemoved', { date: date.format(new Date(row.removedAt)) }))
    if (row.title.type === 'series' && !row.episodes?.length) out.push(t('sync.noteStarted'))
    if (row.group === 'episodes' && row.status === 'completed' && row.current.status !== 'completed') out.push(t('sync.noteAllTicked'))
  } else if (row.rating !== null) {
    if (row.current.status === null) out.push(t('sync.noteRatingWithAdd'))
    else if (row.current.status === 'planning') out.push(t('sync.noteRatingWithStatus'))
  }
  return out
}

/** What the row changes: the user's value beside the suggested one. */
function Change({ row }: { row: SuggestionRow }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const arrow = (
    <span aria-hidden="true" className="text-muted">
      →
    </span>
  )
  const star = (v: number | null) =>
    v === null ? (
      t('sync.ratingNone')
    ) : (
      <span className="whitespace-nowrap">
        <span aria-hidden="true" className="text-star">
          ★
        </span>{' '}
        {formatRating(locale, v)}
      </span>
    )
  const both = (text: string) => <span className="text-xs font-bold text-accent-text">{text}</span>
  const line = 'flex flex-wrap items-center gap-1.5 text-sm'
  if (row.kind === 'rating') {
    const to = row.rating ?? null
    const mine = row.current.rating
    if (to === null)
      return (
        <span className={line}>
          {t('sync.ratingRemoved')} {t('sync.ratingYours')} {star(mine)} {arrow} {t('sync.ratingNone')}
        </span>
      )
    if (mine === null)
      return (
        <span className={line}>
          {t('sync.rating')} {t('sync.ratingNone')} {arrow} {star(to)}
        </span>
      )
    return (
      <span className={line}>
        {t('sync.rating')} {t('sync.ratingYours')} {star(mine)} {arrow} {t('sync.ratingPlex')} {star(to)}
        {both(t('sync.ratingDiffers'))}
      </span>
    )
  }
  const to = row.status ?? 'watching'
  const from = row.current.status
  const eps = row.episodes?.length ? episodesText(t, row.episodes) : ''
  const other = from === 'dropped' || from === 'paused' ? both(t('sync.youSet', { status: t(STATUS_TEXT[from]) })) : null
  if (from !== null && from === to && eps)
    return (
      <span className={line}>
        <span>{t('sync.tick', { episodes: eps })}</span>
        <span className="text-muted">· {t('sync.stays', { status: t(STATUS_TEXT[to]) })}</span>
      </span>
    )
  return (
    <span className={line}>
      {from === null ? (
        <span className="rounded-md bg-raised px-2 py-0.5 text-xs font-bold text-muted">{t('sync.notInLibrary')}</span>
      ) : (
        <StatusChip status={from} />
      )}
      {arrow}
      <StatusChip status={to} />
      {eps && <span>, {midSentence(t('sync.tick', { episodes: eps }))}</span>}
      {other}
    </span>
  )
}
