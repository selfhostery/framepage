import { useDeferredValue, useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams, useSearchParams } from 'react-router'
import { Bell, Check, ChevronLeft, CircleCheck, EyeOff, Film, History, KeyRound, RefreshCw, Search, Tv, X } from 'lucide-react'
import { useAccount, useAdminView } from '../api/auth'
import type { Status } from '../api/catalog'
import {
  useApplyPlexImport,
  useIgnoreMediaItem,
  useMedia,
  usePlexImport,
  useSyncMedia,
  type ImportFilter,
  type ImportResult,
  type ImportRow,
  type ImportType,
  type MediaServerAccount,
} from '../api/media'
import { LibrariesDialog, LibraryChooser, Switch } from '../components/PlexLibraries'
import { PlexReadProgress } from '../components/PlexReadProgress'
import { Poster } from '../components/Poster'
import { StatusChip } from '../components/StatusChip'
import { SumBar } from '../components/SumBar'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { ApiError } from '../api/client'
import { errorMessage } from '../lib/errors'
import { CATEGORIES, CATEGORY_TEXT, type MovieCategory } from '../lib/categories'
import { effectOf, pickable, readKept, statusesOf, writeKept, type Pick } from '../lib/plexImport'
import { formatRating } from '../lib/rating'
import { STATUS_TEXT } from '../lib/status'
import { useToast } from '../lib/toast'
import { turnTypeOnKey, typeOffKey } from '../lib/unsupportedLibrary'
import { useLocale } from '../lib/useLocale'
import { cn } from '../lib/utils'

/** The filters of a type's tab; Not matched is a tab of its own. */
const STATES = ['new', 'different', 'same'] as const satisfies readonly ImportFilter[]
type State = (typeof STATES)[number]
const MOVIE_CATEGORIES = CATEGORIES as MovieCategory[]

// Spelled out so TypeScript checks that every key exists.
const TYPE_TAB = { movie: 'plexImport.tab.movie', series: 'plexImport.tab.series' } as const satisfies Record<ImportType, string>
const FILTER_TEXT = {
  new: 'plexImport.filter.new',
  different: 'plexImport.filter.different',
  same: 'plexImport.filter.same',
  unmatched: 'plexImport.filter.unmatched',
} as const satisfies Record<ImportFilter, string>
const FILTER_HELP = {
  new: 'plexImport.help.new',
  different: 'plexImport.help.different',
  same: 'plexImport.help.same',
  unmatched: 'plexImport.help.unmatched',
} as const satisfies Record<ImportFilter, string>
const FILTER_EMPTY = {
  new: 'plexImport.empty.new',
  different: 'plexImport.empty.different',
  same: 'plexImport.empty.same',
  unmatched: 'plexImport.empty.unmatched',
} as const satisfies Record<ImportFilter, string>
const REASON_NAME = {
  no_ids: 'plexImport.reason.no_ids',
  unknown_id: 'plexImport.reason.unknown_id',
  no_year: 'plexImport.reason.no_year',
  several: 'plexImport.reason.several',
} as const satisfies Record<NonNullable<ImportRow['reason']>, string>
const HINTS = {
  no_ids: 'unmatched.hint.no_ids_movie',
  unknown_id: 'unmatched.hint.unknown_id',
  no_year: 'unmatched.hint.no_year',
  several: 'unmatched.hint.several',
} as const satisfies Record<NonNullable<ImportRow['reason']>, string>

/** How often the page asks how far the read got while it runs. */
const READ_POLL_MS = 2000

const withYear = (title: string, year: number | null) => (year ? `${title} (${year})` : title)
/** A tab of the page: a type of titles, or the items not matched. */
type Tab = ImportType | 'unmatched'
const titlePath = (r: ImportRow) => `/${r.type === 'movie' ? 'movies' : 'series'}/${r.titleId}`

/**
 * /media/import/:id — Import from Plex (docs/media-servers.md, "Import from
 * Plex"), one page per Plex account: first which libraries Framepage reads,
 * then how far the read got, then the movies and series read (one row a title,
 * however many libraries it is in) compared with the user's library, to import
 * the ones the user picks; what isn't matched has a tab of its own.
 * Everything shown comes from Framepage's database.
 */
export function PlexImportPage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  const media = useMedia()
  const account = media.data?.accounts.find((a) => a.id === id) ?? null
  const reading = account !== null && (account.phase !== 'ready' || account.checkedAt === null)
  // While the read runs the page asks how far it got (useMedia polls only a sync the user asked for).
  const { refetch } = media
  useEffect(() => {
    if (!reading) return
    const timer = window.setInterval(() => void refetch(), READ_POLL_MS)
    return () => window.clearInterval(timer)
  }, [reading, refetch])
  // The steps show while the account is new (never read whole yet), until its first import.
  const [firstRun, setFirstRun] = useState(false)
  if (account && !firstRun && (account.phase === 'choose' || (account.firstRead !== null && account.syncedAt === null))) setFirstRun(true)

  return (
    <div className="mx-auto flex w-full max-w-[74rem] flex-col gap-5 @container">
      <div className="flex flex-col gap-2">
        <Link to="/settings/media" className="inline-flex items-center gap-1.5 self-start text-sm font-bold text-muted hover:text-text">
          <ChevronLeft aria-hidden="true" className="size-4" />
          {t('plexImport.back')}
        </Link>
        <h1 className="text-3xl font-extrabold tracking-tight">{t('plexImport.title')}</h1>
        {account && (
          <p className="text-muted">
            {[t('media.account', { name: account.name }), ...account.servers.filter((s) => s.error === null).map((s) => s.name)].join(' · ')}
          </p>
        )}
      </div>
      {media.isPending && <p className="text-muted">{t('common.loading')}</p>}
      {media.isError && !media.data && <FormError>{errorMessage(t, media.error)}</FormError>}
      {media.data && !account && (
        <p className="rounded-xl border border-dashed border-line p-5 text-center text-sm text-muted">
          {t('plexImport.notConnected')}{' '}
          <Link to="/settings/media" className="font-bold text-accent-text underline underline-offset-3">
            {t('plexImport.toSettings')}
          </Link>
        </p>
      )}
      {account?.error === 'token_invalid' && <p className="text-sm text-muted">{t('media.expiredText')}</p>}
      {account && account.error === null && (
        <AccountImport key={account.id} account={account} firstRun={firstRun} onImported={() => setFirstRun(false)} />
      )}
    </div>
  )
}

function AccountImport({ account, firstRun, onImported }: { account: MediaServerAccount; firstRun: boolean; onImported: () => void }) {
  const { t } = useTranslation()
  if (account.phase === 'choose')
    return (
      <>
        <Steps at={1} />
        <div className="flex items-start gap-3 rounded-2xl border border-status-done/40 bg-status-done/9 px-4 py-3.5">
          <CircleCheck aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-status-done" />
          <div>
            <p role="status" className="font-bold">
              {t('media.connected')}
            </p>
            <p className="text-sm text-muted">{t('plexImport.connectedText')}</p>
          </div>
        </div>
        <section aria-labelledby="choose-title" className="rounded-2xl border border-line bg-surface p-5 @3xl:p-6">
          <h2 id="choose-title" className="text-lg font-extrabold">
            {t('plexImport.choose.title')}
          </h2>
          <p className="mt-1 mb-4 text-sm text-muted">{t('plexImport.choose.text')}</p>
          {/* The servers are read first (right after connecting): their libraries come with them. */}
          {account.checkedAt === null ? <PlexReadProgress progress={account.firstRead} note={false} /> : <LibraryChooser account={account} first onSaved={() => {}} />}
        </section>
      </>
    )
  if (account.phase !== 'ready' || account.checkedAt === null) {
    const answering = account.servers.filter((s) => s.error === null)
    // With several servers a library is named with its server: the titles repeat.
    const names = answering.flatMap((s) => s.libraries.filter((l) => l.read).map((l) => (answering.length > 1 ? `${s.name} · ${l.title}` : l.title)))
    return (
      <>
        {firstRun && <Steps at={2} />}
        <section aria-labelledby="reading-title" className="max-w-3xl rounded-2xl border border-line bg-surface p-5 @3xl:p-6">
          <h2 id="reading-title" className="text-lg font-extrabold">
            {t('plexImport.reading.title')}
          </h2>
          <p className="mt-1 mb-4 text-sm text-muted">
            {names.length > 0 ? `${names.join(', ')}. ` : ''}
            {t('plexImport.reading.text')}
          </p>
          <PlexReadProgress progress={account.firstRead} phases note={false} />
          <p className="mt-4 flex items-start gap-2.5 rounded-xl bg-raised px-3.5 py-3 text-sm">
            <Bell aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
            {t('plexImport.reading.leave')}
          </p>
          <div className="mt-4">
            <Link to="/" className="inline-flex min-h-10 items-center rounded-xl bg-raised px-4 text-sm font-bold hover:bg-text/10">
              {t('plexImport.reading.home')}
            </Link>
          </div>
        </section>
      </>
    )
  }
  return (
    <>
      {firstRun && <Steps at={3} />}
      <ImportLists account={account} onImported={onImported} />
    </>
  )
}

/** Libraries → Reading → Import: where a new account's import stands. */
function Steps({ at }: { at: 1 | 2 | 3 }) {
  const { t } = useTranslation()
  const names = [t('plexImport.step.libraries'), t('plexImport.step.reading'), t('plexImport.step.import')]
  return (
    <>
      <ol aria-label={t('media.steps')} className="hidden items-center @xl:flex">
        {names.map((name, i) => {
          const n = i + 1
          return (
            <li key={name} aria-current={n === at ? 'step' : undefined} className={cn('flex items-center text-sm font-bold', n <= at ? 'text-text' : 'text-muted')}>
              {i > 0 && <span aria-hidden="true" className={cn('mx-2.5 h-0.5 w-10', n <= at ? 'bg-status-done' : 'bg-line')} />}
              <span
                className={cn(
                  'mr-2 grid size-[26px] place-items-center rounded-full border-2 text-[12.5px]',
                  n < at ? 'border-status-done bg-status-done text-bg' : n === at ? 'border-primary bg-primary text-primary-fg' : 'border-line',
                )}
              >
                {n < at ? <Check aria-hidden="true" className="size-3.5" /> : n}
              </span>
              {name}
            </li>
          )
        })}
      </ol>
      <p className="text-sm font-bold @xl:hidden">{t('plexImport.stepOf', { n: at, name: names[at - 1] ?? '' })}</p>
    </>
  )
}

function ImportLists({ account, onImported }: { account: MediaServerAccount; onImported: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const toast = useToast()
  const number = new Intl.NumberFormat(locale)
  const dateTime = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
  // The tab, the filter and the categories are in the address (replaced, not pushed: no history of every click).
  const [params, setParams] = useSearchParams()
  const asked = params.get('filter') ?? ''
  const filter: ImportFilter = asked === 'unmatched' || (STATES as readonly string[]).includes(asked) ? (asked as ImportFilter) : 'new'
  // What the account reads, as the Libraries dialog shows it on: a library of a type turned off too (it has no tab).
  const read = account.servers.filter((s) => s.error === null).flatMap((s) => s.libraries.filter((l) => l.read))
  const hiddenTypes = [...new Set(read.filter((l) => l.typeOff).map((l) => l.type))].sort()
  // A type is asked for only when it has a tab: on, and a library of it read (else the server would refuse it).
  const tabTypes = new Set(read.filter((l) => !l.typeOff).map((l) => (l.type === 'show' ? 'series' : 'movie')))
  const askedType = params.get('type')
  const type: ImportType | null = (askedType === 'movie' || askedType === 'series') && tabTypes.has(askedType) ? askedType : null
  const categories = MOVIE_CATEGORIES.filter((c) => params.getAll('category').includes(c))
  // From the address as it is now: two changes in a row (a tab, then a filter) must not undo each other.
  const setView = (view: { type?: ImportType | null; filter?: ImportFilter; categories?: MovieCategory[] }) =>
    setParams(
      () => {
        const next = new URLSearchParams(window.location.search)
        if (view.type !== undefined) {
          if (view.type) next.set('type', view.type)
          else next.delete('type')
        }
        if (view.filter !== undefined) {
          if (view.filter === 'new') next.delete('filter')
          else next.set('filter', view.filter)
        }
        if (view.categories !== undefined) {
          next.delete('category')
          for (const c of view.categories) next.append('category', c)
        }
        return next
      },
      { replace: true },
    )
  const setFilter = (f: ImportFilter) => setView({ filter: f })
  const toggleCategory = (c: MovieCategory) => setView({ categories: categories.includes(c) ? categories.filter((k) => k !== c) : MOVIE_CATEGORIES.filter((k) => k === c || categories.includes(k)) })
  const [q, setQ] = useState('')
  const query = useDeferredValue(q)
  const [showIgnored, setShowIgnored] = useState(false)
  // The picks and the switches are kept for the session: looking at a title and coming back loses nothing.
  const [kept] = useState(() => readKept(account.id))
  const [statuses, setStatuses] = useState(kept?.statuses ?? true)
  const [ratings, setRatings] = useState(kept?.ratings ?? true)
  const [picks, setPicks] = useState<Map<string, Pick>>(() => kept?.picks ?? new Map())
  useEffect(() => writeKept(account.id, picks, statuses, ratings), [account.id, picks, statuses, ratings])
  const [result, setResult] = useState<(ImportResult & { type: ImportType | null }) | null>(null)
  const [imported, setImported] = useState<Set<string>>(() => new Set())
  const [editing, setEditing] = useState(false)
  const admin = useAdminView(useAccount())
  const sync = useSyncMedia()
  const syncing = useMedia().data?.syncing ?? false
  const apply = useApplyPlexImport()
  const ignore = useIgnoreMediaItem()
  const list = usePlexImport(locale, account.id, { type, filter, categories, q: query, ignored: showIgnored && filter === 'unmatched' }, true)
  const page = list.data?.pages[0]
  // The rows of another tab or filter (the previous answer, kept while the next one comes) aren't shown: their kind differs.
  const rows = page?.filter === filter ? (list.data?.pages.flatMap((p) => p.items) ?? []) : []
  // While the next answer comes the previous rows stay on the screen, but nothing is picked from them.
  const stale = list.isPlaceholderData
  const types = page?.types ?? []
  // The tab shown: Not matched, or the type the server answered for (the first with something to import when none was asked).
  const current: Tab | null = filter === 'unmatched' ? 'unmatched' : (page?.type ?? null)
  const tabs: Tab[] = types.length > 0 ? [...types.map((x) => x.type), 'unmatched'] : []

  // A type no longer a tab (turned off, its libraries no longer read): the first tab instead.
  const gone = (askedType !== null && type === null) || (list.error instanceof ApiError && list.error.fields.type !== undefined)
  useEffect(() => {
    if (!gone) return
    const next = new URLSearchParams(window.location.search)
    next.delete('type')
    setParams(next, { replace: true })
  }, [gone, setParams])

  const openTab = (to: Tab) => {
    if (to === 'unmatched') setView({ filter: 'unmatched' })
    // The categories are each type's own: another type starts with all.
    else setView({ type: to, ...(to !== current ? { categories: [] } : {}), ...(filter === 'unmatched' ? { filter: 'new' } : {}) })
    setQ('')
  }
  const tabRefs = useRef(new Map<Tab, HTMLButtonElement>())
  const onTabKey = (e: KeyboardEvent) => {
    const focused = tabs.findIndex((x) => tabRefs.current.get(x) === document.activeElement)
    const at = focused >= 0 ? focused : current ? tabs.indexOf(current) : 0
    const n = tabs.length
    const to = e.key === 'ArrowRight' ? (at + 1) % n : e.key === 'ArrowLeft' ? (at + n - 1) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1
    const x = tabs[to]
    if (!x) return
    e.preventDefault()
    openTab(x)
    tabRefs.current.get(x)?.focus()
  }
  const pick = (r: ImportRow, change: Partial<Pick> & { selected?: boolean }) => {
    if (!r.titleId) return
    const { selected = true, ...rest } = change
    setPicks((prev) => {
      const next = new Map(prev)
      const was = prev.get(r.titleId!)
      if (!selected) next.delete(r.titleId!)
      else
        next.set(r.titleId!, {
          row: r,
          status: was?.status ?? r.defaultStatus ?? 'planning',
          rating: was?.rating ?? true,
          ...rest,
        })
      return next
    })
  }
  const shownPickable = rows.filter(pickable)
  const selectAll = async () => {
    let all = rows
    if (list.hasNextPage) {
      let r = await list.fetchNextPage()
      while (r.hasNextPage) r = await list.fetchNextPage()
      all = r.data?.pages.flatMap((p) => p.items) ?? all
    }
    for (const r of all.filter(pickable)) if (!picks.has(r.titleId!)) pick(r, {})
  }
  const clearShown = () =>
    setPicks((prev) => {
      const next = new Map(prev)
      for (const r of rows) if (r.titleId) next.delete(r.titleId)
      return next
    })

  const all = [...picks.values()]
  const effects = all.map((p) => ({ pick: p, effect: effectOf(p, statuses, ratings) }))
  const work = effects.filter((e) => e.effect.any)
  const nAdd = work.filter((e) => e.effect.add).length
  const nUpdate = work.filter((e) => e.effect.update).length
  const nRated = work.filter((e) => e.effect.rated).length
  const byType = (x: ImportType) => all.filter((p) => p.row.type === x).length
  const perType = (['movie', 'series'] as const).filter((x) => byType(x) > 0).map((x) => `${t(TYPE_TAB[x])} ${number.format(byType(x))}`)
  const parts = [
    nAdd > 0 && t('plexImport.sum.add', { n: number.format(nAdd) }),
    nUpdate > 0 && t('plexImport.sum.update', { n: number.format(nUpdate) }),
    nRated > 0 && t('plexImport.sum.ratings', { count: nRated, n: number.format(nRated) }),
  ].filter(Boolean)

  const doImport = () => {
    if (work.length === 0 || apply.isPending) return
    apply.mutate(
      {
        accountId: account.id,
        statuses,
        ratings,
        titles: work.map(({ pick: p }) => ({
          id: p.row.titleId!,
          // The status shown is the one imported, even when Plex's changed since the pick (a kept pick, a read meanwhile).
          status: p.status,
          ...(p.rating ? {} : { rating: false }),
        })),
      },
      {
        onSuccess: (res) => {
          setImported(new Set(all.map((p) => p.row.titleId!)))
          setPicks(new Map())
          // The links of the answer go to the tab of the first title imported.
          setResult({ ...res, type: work[0]?.pick.row.type ?? null })
          onImported()
          window.scrollTo({ top: 0, behavior: 'smooth' })
        },
      },
    )
  }

  const counts = page?.type ? page.counts : undefined
  const statusesId = useId()
  const ratingsId = useId()
  const lastRead = account.syncedAt ? dateTime.format(new Date(account.syncedAt)) : null
  const readingAgain = sync.isPending || syncing

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        {lastRead && <p className="text-xs text-muted">{t('plexImport.lastRead', { date: lastRead })}</p>}
        <div className="ml-auto flex flex-wrap gap-2">
          <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
            <Film aria-hidden="true" className="size-4" />
            {t('plexImport.libraries', { n: read.length })}
          </Button>
          <Button variant="ghost" size="sm" onClick={() => sync.mutate()} disabled={readingAgain}>
            <RefreshCw aria-hidden="true" className={cn('size-4', readingAgain && 'motion-safe:animate-spin')} />
            {readingAgain ? t('plexImport.readingAgain') : t('plexImport.readAgain')}
          </Button>
        </div>
      </div>
      {editing && (
        <LibrariesDialog
          account={account}
          onClose={() => setEditing(false)}
          onSaved={(added) => {
            if (added.length > 0) toast.show(t('plexImport.readingLibraries', { names: added.join(', ') }))
          }}
        />
      )}

      {result && (
        <div role="status" className="flex items-start gap-3 rounded-2xl border border-status-done/40 bg-status-done/9 px-4 py-3.5">
          <CircleCheck aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-status-done" />
          <div className="min-w-0 flex-1">
            <p className="font-bold">{t('plexImport.result', { count: result.titles, n: number.format(result.titles) })}</p>
            <p className="mt-0.5 text-sm">
              {[
                result.added > 0 && t('plexImport.result.added', { n: number.format(result.added) }),
                result.updated > 0 && t('plexImport.result.updated', { n: number.format(result.updated) }),
                result.ratings > 0 && t('plexImport.result.ratings', { count: result.ratings, n: number.format(result.ratings) }),
                result.plays > 0 && t('plexImport.result.plays', { count: result.plays, n: number.format(result.plays) }),
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
            <div className="mt-1.5 flex flex-wrap gap-4 text-sm">
              {result.movies > 0 && (
                <Link to="/movies" className="font-bold text-accent-text underline underline-offset-3">
                  {t('plexImport.openMovies')}
                </Link>
              )}
              {result.series > 0 && (
                <Link to="/series" className="font-bold text-accent-text underline underline-offset-3">
                  {t('plexImport.openSeries')}
                </Link>
              )}
              {result.different === 0 && result.type && (
                <button type="button" onClick={() => setView({ type: result.type, filter: 'same', categories: [] })} className="cursor-pointer font-bold text-accent-text underline underline-offset-3">
                  {t('plexImport.underSame')}
                </button>
              )}
              {result.different > 0 && result.type && (
                <button type="button" onClick={() => setView({ type: result.type, filter: 'different', categories: [] })} className="cursor-pointer font-bold text-accent-text underline underline-offset-3">
                  {t('plexImport.stillDifferent', { count: result.different, n: number.format(result.different) })}
                </button>
              )}
            </div>
          </div>
          <Button variant="ghost" size="icon" className="size-8 ring-0" aria-label={t('picker.close')} onClick={() => setResult(null)}>
            <X aria-hidden="true" className="size-4" />
          </Button>
        </div>
      )}

      <div className="grid overflow-hidden rounded-2xl border border-line bg-surface [grid-template-columns:repeat(auto-fit,minmax(260px,1fr))]">
        <div className="flex items-start gap-3 px-4 py-3.5 shadow-[-1px_-1px_0_var(--line)]">
          <Switch labelledBy={statusesId} checked={statuses} onChange={() => setStatuses((v) => !v)} />
          <div>
            <b id={statusesId}>{t('plexImport.statuses')}</b>
            <p className="text-xs text-muted">{t('plexImport.statusesText')}</p>
          </div>
        </div>
        <div className="flex items-start gap-3 px-4 py-3.5 shadow-[-1px_-1px_0_var(--line)]">
          <Switch labelledBy={ratingsId} checked={ratings} onChange={() => setRatings((v) => !v)} />
          <div>
            <b id={ratingsId}>{t('plexImport.ratings')}</b>
            <p className="text-xs text-muted">{t('plexImport.ratingsText')}</p>
          </div>
        </div>
      </div>
      <p className="-mt-2.5 flex items-start gap-2 text-sm text-muted">
        <History aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
        {t('plexImport.history')}
      </p>

      {page && page.noKey === 0 && page.waiting > 0 && (
        <div role="status" className="flex items-start gap-3 rounded-2xl border border-line bg-raised px-4 py-3.5">
          <RefreshCw aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <p className="font-bold">{t('plexImport.waiting', { count: page.waiting, n: number.format(page.waiting) })}</p>
        </div>
      )}
      {page && page.noKey > 0 && (
        <div role="status" className="flex items-start gap-3 rounded-2xl border border-line bg-raised px-4 py-3.5">
          <KeyRound aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <div className="min-w-0 flex-1">
            <p className="font-bold">{t('plexImport.noKey', { count: page.noKey, n: number.format(page.noKey) })}</p>
            <p className="mt-0.5 text-sm">
              {!admin && `${t('plexImport.noKeyUser')} `}
              {t('plexImport.noKeyThen')}
            </p>
            {admin && (
              <Link to="/server" className="mt-1.5 inline-block text-sm font-bold text-accent-text underline underline-offset-3">
                {t('plexImport.noKeyLink')}
              </Link>
            )}
          </div>
        </div>
      )}

      {list.isError && !list.data && !gone && <FormError>{errorMessage(t, list.error)}</FormError>}
      {page && types.length === 0 && hiddenTypes.length === 0 && (
        <p className="rounded-xl border border-dashed border-line p-5 text-center text-sm text-muted">{t('plexImport.empty.noLibraries')}</p>
      )}
      {page && types.length === 0 && hiddenTypes.length > 0 && (
        <div className="flex flex-col gap-1 rounded-xl border border-dashed border-line p-5 text-center text-sm text-muted">
          {hiddenTypes.map((type) => (
            <p key={type}>
              {t(typeOffKey(type))}.{' '}
              <Link to="/settings/library" aria-label={t(turnTypeOnKey(type))} className="font-bold text-accent-text underline underline-offset-3">
                {t('plexImport.choose.turnOn')}
              </Link>
            </p>
          ))}
          <p>{t('plexImport.empty.typeOff')}</p>
        </div>
      )}
      {tabs.length > 0 && (
        <div className="flex flex-col">
          <div role="tablist" aria-label={t('plexImport.tabs')} onKeyDown={onTabKey} className="flex flex-wrap gap-x-1 border-b border-line">
            {tabs.map((x) => {
              const selected = x === current
              // A type's tab counts what it can import; Not matched its items.
              const count = x === 'unmatched' ? (page?.unmatched ?? 0) : (types.find((y) => y.type === x)?.ready ?? 0)
              const n = x === 'unmatched' ? 0 : byType(x)
              return (
                <button
                  key={x}
                  ref={(el) => {
                    if (el) tabRefs.current.set(x, el)
                    else tabRefs.current.delete(x)
                  }}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  tabIndex={selected ? 0 : -1}
                  onClick={() => openTab(x)}
                  className={cn(
                    'relative -mb-px inline-flex cursor-pointer items-center gap-1.5 border-b-[3px] px-3.5 py-2.5 text-sm font-bold whitespace-nowrap',
                    selected ? 'border-primary text-text' : 'border-transparent text-muted hover:text-text',
                  )}
                >
                  {x === 'unmatched' ? t('plexImport.filter.unmatched') : t(TYPE_TAB[x])}{' '}
                  <span className="font-semibold tabular-nums opacity-80">{number.format(count)}</span>
                  {n > 0 && (
                    <>
                      {' '}
                      <span aria-hidden="true" title={t('plexImport.tabSelected', { n })} className="inline-grid h-[18px] min-w-[18px] place-items-center rounded-full bg-primary px-1.5 text-[11px] font-extrabold text-primary-fg">
                        {t('plexImport.tabCount', { n })}
                      </span>
                      <span className="sr-only">{t('plexImport.tabSelected', { n })}</span>
                    </>
                  )}
                </button>
              )
            })}
          </div>

          <div role="tabpanel" className="mt-4 flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-2.5">
              {filter !== 'unmatched' && (
                <div role="group" aria-label={t('plexImport.show')} className="grid w-full grid-cols-3 gap-0.5 rounded-xl bg-raised p-1 @xl:inline-flex @xl:w-auto">
                  {STATES.map((f) => (
                    <button
                      key={f}
                      type="button"
                      aria-pressed={filter === f}
                      onClick={() => setFilter(f)}
                      className={cn(
                        'inline-flex min-h-9 cursor-pointer items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-[13.5px] font-bold whitespace-nowrap [@media(pointer:coarse)]:min-h-11',
                        filter === f ? 'bg-surface text-text shadow-sm' : 'text-muted hover:text-text',
                      )}
                    >
                      {t(FILTER_TEXT[f])}{' '}
                      <span className="font-semibold tabular-nums opacity-80">{number.format(counts?.[f as State] ?? 0)}</span>
                    </button>
                  ))}
                </div>
              )}
              <label className="flex h-[38px] min-w-44 flex-1 basis-full items-center gap-2 rounded-xl border border-line bg-surface px-3 focus-within:outline-2 focus-within:outline-accent @xl:max-w-80 @xl:basis-auto">
                <Search aria-hidden="true" className="size-4 text-muted" />
                <input type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('plexImport.search')} aria-label={t('plexImport.search')} className="w-full bg-transparent text-sm outline-none" />
              </label>
            </div>
            {filter !== 'unmatched' && (
              // Several at once (any of them); none is every category. On a phone the chips wrap: none is hidden past the edge.
              <div>
                <div role="group" aria-label={t('category.filter')} className="flex flex-wrap gap-1.5">
                  {(['all', ...MOVIE_CATEGORIES] as const).map((c) => {
                    const on = c === 'all' ? categories.length === 0 : categories.includes(c)
                    return (
                      <button
                        key={c}
                        type="button"
                        aria-pressed={on}
                        onClick={() => (c === 'all' ? setView({ categories: [] }) : toggleCategory(c))}
                        className={cn(
                          'inline-flex min-h-8 shrink-0 cursor-pointer items-baseline gap-1.5 rounded-full border px-3 py-1 text-[13px] font-semibold whitespace-nowrap [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:items-center',
                          on ? 'border-primary bg-primary/12 text-text' : 'border-line text-muted hover:text-text',
                        )}
                      >
                        {c === 'all' ? t('category.all') : t(CATEGORY_TEXT[c])}
                        {c !== 'all' && ' '}
                        {c !== 'all' && <span className="text-xs font-medium tabular-nums opacity-80">{number.format(page?.categoryCounts[c] ?? 0)}</span>}
                      </button>
                    )
                  })}
                </div>
              </div>
            )}
            <div className="flex min-h-8 flex-wrap items-center justify-between gap-3">
              <p className="min-w-52 flex-1 text-sm text-muted">{t(FILTER_HELP[filter])}</p>
              {(filter === 'new' || filter === 'different') && (
                <span className="flex gap-1.5">
                  <Button variant="ghost" size="sm" onClick={() => void selectAll()} disabled={page === undefined || stale || page.matching === 0 || (!list.hasNextPage && shownPickable.every((r) => picks.has(r.titleId!)))}>
                    {t('plexImport.selectAll', { n: number.format(page?.matching ?? 0) })}
                  </Button>
                  <Button variant="ghost" size="sm" onClick={clearShown} disabled={!rows.some((r) => r.titleId && picks.has(r.titleId))}>
                    {t('plexImport.clear')}
                  </Button>
                </span>
              )}
              {filter === 'unmatched' && page && (page.ignored > 0 || showIgnored) && (
                <label className="flex cursor-pointer items-center gap-2 text-sm">
                  <input type="checkbox" checked={showIgnored} onChange={(e) => setShowIgnored(e.target.checked)} className="size-[18px] accent-primary" />
                  {t('plexImport.showIgnored', { n: number.format(page.ignored) })}
                </label>
              )}
            </div>

            <FormError>{ignore.error ? errorMessage(t, ignore.error) : null}</FormError>
            {page && page.filter === filter && rows.length === 0 ? (
              <p className="rounded-2xl border border-line bg-surface px-4 py-10 text-center text-muted">
                {query.trim()
                  ? t('plexImport.empty.search', { q: query.trim() })
                  : filter === 'unmatched' && page.ignored > 0 && !showIgnored
                    ? t('plexImport.empty.allIgnored', { count: page.ignored, n: number.format(page.ignored) })
                    : filter !== 'unmatched' && categories.length > 0
                      ? t('plexImport.empty.categories')
                      : filter === 'new' && page.noKey > 0
                        ? t('plexImport.empty.newNoKey')
                        : filter === 'new' && page.waiting > 0
                          ? t('plexImport.empty.newWaiting')
                          : t(FILTER_EMPTY[filter])}
              </p>
            ) : filter === 'unmatched' ? (
              <ul aria-label={t('plexImport.filter.unmatched')} className="overflow-hidden rounded-2xl border border-line bg-surface">
                <li aria-hidden="true" className="hidden gap-4 bg-raised px-4 py-2.5 text-xs font-bold tracking-wider text-muted uppercase @3xl:grid @3xl:grid-cols-[minmax(0,1fr)_380px_150px]">
                  <span>{t('plexImport.col.item')}</span>
                  <span>{t('plexImport.col.why')}</span>
                  <span />
                </li>
                {rows.map((r) => (
                  <UnmatchedItem key={r.id} row={r} busy={ignore.isPending} onIgnore={(ignored) => ignore.mutate({ id: r.id, ignored }, { onSuccess: () => ignored && toast.show(t('plexImport.ignoredToast', { title: r.title })) })} />
                ))}
              </ul>
            ) : (
              <ul aria-label={t('plexImport.listOf', { filter: t(FILTER_TEXT[filter]) })} inert={stale || undefined} className={cn('overflow-hidden rounded-2xl border border-line bg-surface', stale && 'opacity-60')}>
                <li className="hidden items-center gap-4 bg-raised px-4 py-2.5 text-xs font-bold tracking-wider text-muted uppercase @3xl:grid @3xl:grid-cols-[24px_minmax(0,1fr)_170px_230px_150px]">
                  <span>
                    {(filter === 'new' || filter === 'different') && (
                      <input
                        type="checkbox"
                        aria-label={t('plexImport.selectShown')}
                        checked={shownPickable.length > 0 && shownPickable.every((r) => picks.has(r.titleId!))}
                        onChange={(e) => (e.target.checked ? shownPickable.forEach((r) => !picks.has(r.titleId!) && pick(r, {})) : clearShown())}
                        className="size-[18px] cursor-pointer accent-primary"
                      />
                    )}
                  </span>
                  <span aria-hidden="true">{t('plexImport.col.title')}</span>
                  <span aria-hidden="true">{t('plexImport.col.mine')}</span>
                  <span aria-hidden="true">{t('plexImport.col.status')}</span>
                  <span aria-hidden="true">{t('plexImport.col.rating')}</span>
                </li>
                {rows.map((r) => (
                  <TitleItem
                    key={r.id}
                    row={r}
                    pick={r.titleId ? (picks.get(r.titleId) ?? null) : null}
                    statuses={statuses}
                    ratings={ratings}
                    imported={r.titleId !== null && imported.has(r.titleId)}
                    onPick={(change) => pick(r, change)}
                  />
                ))}
              </ul>
            )}
            {list.hasNextPage && (
              <Button variant="ghost" className="self-center" onClick={() => void list.fetchNextPage()} disabled={list.isFetchingNextPage}>
                {t('plexImport.more')}
              </Button>
            )}
          </div>
        </div>
      )}

      <SumBar label={t('plexImport.bar')}>
        <div className="min-w-0 flex-1 max-[759px]:basis-full">
          {all.length > 0 ? (
            <>
              <b>{t('plexImport.selected', { n: number.format(all.length) })}</b>
              <p className="text-sm text-muted">
                {parts.length > 0 ? parts.join(', ') : t('plexImport.sum.nothing')} · {perType.join(', ')}
              </p>
            </>
          ) : (
            <>
              <b className="text-muted">{t('plexImport.nothingSelected')}</b>
              <p className="text-xs text-muted">{t('plexImport.tickHint')}</p>
            </>
          )}
        </div>
        <FormError>{apply.error ? errorMessage(t, apply.error) : null}</FormError>
        {all.length > 0 && (
          <Button variant="ghost" onClick={() => setPicks(new Map())} className="max-[759px]:ml-auto">
            {t('plexImport.clearAll')}
          </Button>
        )}
        <Button onClick={doImport} disabled={work.length === 0 || apply.isPending} className={all.length > 0 ? undefined : 'max-[759px]:ml-auto'}>
          {apply.isPending ? (
            <>
              <RefreshCw aria-hidden="true" className="motion-safe:animate-spin" />
              {t('plexImport.importing')}
            </>
          ) : work.length > 0 ? (
            t('plexImport.import', { count: work.length, n: number.format(work.length) })
          ) : (
            t('plexImport.importNone')
          )}
        </Button>
      </SumBar>
    </>
  )
}

/** "Plex: watched 3 Mar 2025", "Plex: 40% watched", "Plex: 12 of 19 episodes". */
function usePlexLine() {
  const { t } = useTranslation()
  const locale = useLocale()
  const date = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })
  return (r: ImportRow) => {
    const p = r.plex
    if (!p) return ''
    if (r.type === 'movie') {
      if (p.status === 'completed' && p.watchedAt) return t('plexImport.plex.watched', { date: date.format(new Date(p.watchedAt)) })
      if (p.progress !== null) return t('plexImport.plex.progress', { p: p.progress })
      return t('plexImport.plex.notStarted')
    }
    const n = p.episodesWatched ?? 0
    return p.episodesAired ? t('plexImport.plex.episodesOf', { count: p.episodesAired, n, total: p.episodesAired }) : t('plexImport.plex.episodes', { count: n, n })
  }
}

/** A row's cells on a phone: a label beside each value; from 768 px the columns of the head. */
function Cell({ label, children, className, stacked = false }: { label: string; children: ReactNode; className?: string; stacked?: boolean }) {
  return (
    <div className={cn('col-start-2 grid items-center gap-2 @3xl:col-start-auto @3xl:block', stacked ? 'grid-cols-1 gap-1' : 'grid-cols-[96px_minmax(0,1fr)]', className)}>
      <span className="text-xs font-bold text-muted @3xl:sr-only">{label}</span>
      <div className="min-w-0 text-[13.5px]">{children}</div>
    </div>
  )
}

function TitleItem({
  row: r,
  pick,
  statuses,
  ratings,
  imported,
  onPick,
}: {
  row: ImportRow
  pick: Pick | null
  statuses: boolean
  ratings: boolean
  imported: boolean
  onPick: (change: Partial<Pick> & { selected?: boolean }) => void
}) {
  const { t } = useTranslation()
  const locale = useLocale()
  const plexLine = usePlexLine()
  const can = pickable(r)
  const mine = r.mine
  const plex = r.plex!
  const chosen = pick?.status ?? r.defaultStatus ?? 'planning'
  const shown: Status = statuses ? chosen : (mine?.status ?? 'planning')
  const label = withYear(r.title, r.year)
  const rate = (n: number) => formatRating(locale, n)

  let status: ReactNode
  if (!can) {
    status =
      r.heldBack && mine ? (
        <div className="text-sm">
          <b>{t('plexImport.stays', { status: t(STATUS_TEXT[mine.status]) })}</b>
          <div className="text-xs text-muted">{t('plexImport.staysWhy', { status: t(STATUS_TEXT[plex.status]) })}</div>
        </div>
      ) : (
        <span className="flex items-center gap-1.5 text-sm text-muted">
          <Check aria-hidden="true" className="size-3.5" />
          {t('plexImport.upToDate')}
        </span>
      )
  } else {
    const option = (s: Status) =>
      mine && s === mine.status ? t('plexImport.keepYours', { status: t(STATUS_TEXT[s]) }) : s === plex.status ? t('plexImport.fromPlex', { status: t(STATUS_TEXT[s]) }) : t(STATUS_TEXT[s])
    const ticks = statuses && r.episodesToTick > 0 && (shown === 'watching' || shown === 'completed')
    status = (
      <div>
        {r.conflict && mine && (
          <div className="mb-1.5 flex flex-wrap items-center gap-1 text-xs">
            <span className="font-bold text-accent-text">{t('plexImport.yours')}</span>
            <StatusChip status={mine.status} />
            <span className="font-bold text-accent-text">· Plex</span>
            <StatusChip status={plex.status} />
          </div>
        )}
        <select
          value={shown}
          disabled={!statuses}
          aria-label={t('plexImport.statusFor', { title: label })}
          onChange={(e) => onPick({ status: e.target.value as Status })}
          className="h-9 w-full cursor-pointer rounded-lg border border-line bg-surface px-2.5 text-[13.5px] font-semibold disabled:cursor-not-allowed disabled:opacity-55"
        >
          {statusesOf(r.type).map((s) => (
            <option key={s} value={s}>
              {option(s)}
            </option>
          ))}
        </select>
        {ticks && <div className="mt-1 text-xs text-muted">{t('plexImport.ticks', { count: r.episodesToTick, n: r.episodesToTick })}</div>}
        {!statuses && <div className="mt-1 text-xs text-muted">{mine ? t('plexImport.statusesOffMine') : t('plexImport.statusesOffNew')}</div>}
      </div>
    )
  }

  let rating: ReactNode
  if (plex.rating === null) rating = <span className="text-sm text-muted">{t('plexImport.noRating')}</span>
  else if (!can || mine?.rating === plex.rating)
    rating = (
      <span className="text-sm">
        <span className="text-star">★</span> {rate(plex.rating)} <span className="text-muted">· {t('plexImport.ratingSame')}</span>
      </span>
    )
  else {
    const blocked = !ratings || shown === 'planning'
    const why = !ratings ? t('plexImport.ratingsOff') : shown === 'planning' ? t('plexImport.ratingPlanning') : null
    rating = (
      <div className="flex flex-col gap-0.5 text-[13.5px]">
        <label className={cn('inline-flex items-center gap-2', blocked ? 'cursor-not-allowed text-muted' : 'cursor-pointer')}>
          <input
            type="checkbox"
            checked={!blocked && (pick?.rating ?? true)}
            disabled={blocked}
            onChange={(e) => onPick({ rating: e.target.checked })}
            aria-label={t('plexImport.ratingOf', { title: label, rating: rate(plex.rating) })}
            className="size-[18px] cursor-pointer accent-primary disabled:cursor-not-allowed"
          />
          <span>
            <span className="text-star">★</span> <b>{rate(plex.rating)}</b>
            {mine?.rating != null && <span className="text-muted"> {t('plexImport.ratingYours', { r: rate(mine.rating) })}</span>} · {t('plexImport.ratingImport')}
          </span>
        </label>
        {why && <span className="text-xs text-muted">{why}</span>}
      </div>
    )
  }

  return (
    <li
      aria-label={label}
      className={cn(
        'grid grid-cols-[24px_minmax(0,1fr)] items-center gap-x-3 gap-y-2 border-t border-line px-3.5 py-3.5 first:border-t-0 @3xl:grid-cols-[24px_minmax(0,1fr)_170px_230px_150px] @3xl:gap-4 @3xl:px-4 @3xl:py-3',
        pick && 'bg-primary/6',
      )}
    >
      <span className="self-start pt-0.5 @3xl:self-center">
        {can && (
          <input
            type="checkbox"
            checked={pick !== null}
            onChange={(e) => onPick({ selected: e.target.checked })}
            aria-label={t('plexImport.select', { title: label })}
            className="size-[18px] cursor-pointer accent-primary"
          />
        )}
      </span>
      <div className="flex min-w-0 items-center gap-3">
        <Poster path={r.posterPath} title={r.title} size="xs" className="w-10 shrink-0 rounded-md" />
        <div className="min-w-0">
          <div className="leading-tight font-bold [overflow-wrap:anywhere]">
            {/* The title's page; the picks and the switches are kept for the way back. */}
            {r.titleId ? (
              <Link to={titlePath(r)} className="hover:underline hover:underline-offset-3">
                {r.title}
              </Link>
            ) : (
              r.title
            )}{' '}
            {r.year && <span className="font-normal text-muted">{r.year}</span>}
          </div>
          <div className="mt-0.5 flex flex-wrap gap-x-2.5 gap-y-0.5 text-[12.5px] text-muted">
            {r.categories.length > 0 && <span>{r.categories.map((c) => t(CATEGORY_TEXT[c])).join(', ')}</span>}
            <span>{plexLine(r)}</span>
            {imported && (
              <span className="inline-flex items-center gap-1 rounded-md bg-status-done/12 px-2 text-xs font-bold text-status-done">
                <Check aria-hidden="true" className="size-3.5" />
                {t('plexImport.imported')}
              </span>
            )}
          </div>
        </div>
      </div>
      <Cell label={t('plexImport.col.mine')}>
        {mine ? (
          <span className="flex flex-wrap items-center gap-1.5">
            <span className="text-sm">{t('plexImport.inLibrary')}</span>
            <StatusChip status={mine.status} />
            {mine.rating !== null && (
              <span className="text-sm">
                <span className="text-star">★</span> {rate(mine.rating)}
              </span>
            )}
          </span>
        ) : (
          <span className="text-sm text-muted">{t('plexImport.notInLibrary')}</span>
        )}
      </Cell>
      {/* On a phone the choice takes the row's width: "— from Plex", "— keep yours" must show. */}
      <Cell label={t('plexImport.col.status')} stacked={can}>
        {status}
      </Cell>
      <Cell label={t('plexImport.col.rating')}>{rating}</Cell>
    </li>
  )
}

function UnmatchedItem({ row: r, busy, onIgnore }: { row: ImportRow; busy: boolean; onIgnore: (ignored: boolean) => void }) {
  const { t } = useTranslation()
  const reason = r.reason ?? 'no_ids'
  const names = r.candidates.map((c) => withYear(c.title, c.year)).join(', ')
  const detail =
    reason === 'no_year'
      ? t('unmatched.reason.no_year', { count: r.candidates.length, names })
      : reason === 'several'
        ? t('unmatched.reason.several', { count: r.candidates.length, names })
        : reason === 'unknown_id'
          ? t('unmatched.reason.unknown_id')
          : t('unmatched.reason.no_ids')
  const hint = t(reason === 'no_ids' && r.type === 'series' ? 'unmatched.hint.no_ids_show' : HINTS[reason], { example: withYear(r.title, r.candidates[0]?.year ?? null) })
  const Icon = r.type === 'movie' ? Film : Tv
  return (
    <li aria-label={withYear(r.title, r.year)} className={cn('grid gap-x-4 gap-y-2 border-t border-line px-3.5 py-3.5 first:border-t-0 @3xl:grid-cols-[minmax(0,1fr)_380px_150px] @3xl:items-center @3xl:px-4 @3xl:py-3', r.ignored && 'opacity-60')}>
      <div className="flex min-w-0 items-center gap-3">
        <span aria-hidden="true" className="grid h-[60px] w-10 shrink-0 place-items-center rounded-md bg-raised text-muted">
          <Icon className="size-4" />
        </span>
        <div className="min-w-0">
          <div className="leading-tight font-bold [overflow-wrap:anywhere]">
            {r.title} <span className="font-normal text-muted">{r.year ?? `· ${t('plexImport.noYear')}`}</span>
          </div>
          <div className="mt-0.5 flex flex-wrap gap-x-2.5 gap-y-0.5 text-[12.5px] text-muted">
            {/* Where it is in Plex: the library and the server. */}
            {r.library && <span>{t('plexImport.inPlexLibrary', { library: r.library.title, server: r.library.server.name })}</span>}
            {r.file && <span className="[overflow-wrap:anywhere]">{r.file}</span>}
          </div>
        </div>
      </div>
      <div className="text-[13.5px]">
        <span className="mr-1.5 inline-flex rounded-md bg-raised px-2 py-0.5 text-xs font-bold text-muted">{t(REASON_NAME[reason])}</span>
        <span className="text-sm">{detail}</span>
        <div className="mt-1 text-xs text-muted">
          {hint} {t('plexImport.readAgainHint')}
        </div>
      </div>
      <div>
        {r.ignored ? (
          <Button variant="ghost" size="sm" disabled={busy} onClick={() => onIgnore(false)} aria-label={t('plexImport.showAgainOf', { title: r.title })}>
            {t('plexImport.showAgain')}
          </Button>
        ) : (
          <Button variant="ghost" size="sm" disabled={busy} onClick={() => onIgnore(true)} aria-label={t('plexImport.ignoreOf', { title: r.title })}>
            <EyeOff aria-hidden="true" className="size-4" />
            {t('plexImport.ignore')}
          </Button>
        )}
      </div>
    </li>
  )
}
