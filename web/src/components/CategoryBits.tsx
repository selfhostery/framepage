import { useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog } from 'radix-ui'
import { Pencil, X } from 'lucide-react'
import { useAdminView, useMe } from '../api/auth'
import { useSetCategories } from '../api/categories'
import { errorMessage } from '../lib/errors'
import { CATEGORY_HINT, CATEGORY_TEXT, categoriesOf, labelledCategories, type Category, type CategoryFilter, type CategoryKind } from '../lib/categories'
import { useToast } from '../lib/toast'
import { cn } from '@/lib/utils'
import { Button } from './ui/Button'
import { SOFT_TINT } from '../lib/buttonTint'
import { FormError } from './ui/FormError'

/**
 * The category filter (All · Live action · Animation · Anime · Documentary; for books All · Fiction · Non-fiction · Light novel; for manga All · Manga · Manhwa · Manhua · Manfra · OEL manga): a
 * segmented control, one choice at a time; it scrolls sideways on a phone, and
 * the chosen one is scrolled to the middle of it (the bar only, never the page,
 * and without animation, so reduced motion is kept). counts, when given, are shown beside each category.
 */
export function CategoryFilterControl({
  value,
  onChange,
  counts,
  kind = 'title',
}: {
  value: CategoryFilter
  onChange: (k: CategoryFilter) => void
  counts?: Partial<Record<CategoryFilter, number>>
  kind?: CategoryKind
}) {
  const { t, i18n } = useTranslation()
  const bar = useRef<HTMLDivElement>(null)
  // Also after the counts arrive, the language changes or a font loads: the chips get wider.
  useLayoutEffect(() => {
    const el = bar.current
    if (!el) return
    function center() {
      const chip = el?.querySelector<HTMLElement>('[aria-pressed="true"]')
      if (!el || !chip) return
      const left = Math.min(el.scrollWidth - el.clientWidth, Math.max(0, chip.offsetLeft + chip.offsetWidth / 2 - el.clientWidth / 2))
      if (Math.abs(el.scrollLeft - left) <= 1) return
      el.scrollTo({ left, behavior: 'instant' })
    }
    center()
    const group = el.firstElementChild
    if (!group || typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(center)
    watch.observe(group)
    watch.observe(el) // the bar itself gets narrower when the window does
    return () => watch.disconnect()
  }, [value, counts, i18n.language])
  return (
    <div ref={bar} className="relative max-w-full overflow-x-auto [scrollbar-width:none]">
      <div role="group" aria-label={t('category.filter')} className="inline-flex gap-0.5 rounded-xl bg-raised p-1">
        {(['all', ...categoriesOf(kind)] as CategoryFilter[]).map((k) => (
          <button
            key={k}
            type="button"
            aria-pressed={value === k}
            onClick={() => onChange(k)}
            className={cn(
              'inline-flex min-h-9 shrink-0 cursor-pointer items-baseline gap-1.5 rounded-lg px-3 py-1.5 text-sm font-semibold whitespace-nowrap [@media(pointer:coarse)]:min-h-11',
              value === k ? 'bg-surface text-text shadow-sm' : 'text-muted hover:text-text',
            )}
          >
            {k === 'all' ? t('category.all') : t(CATEGORY_TEXT[k])}
            {counts?.[k] !== undefined && <span className="text-xs font-medium tabular-nums opacity-80">{counts[k]}</span>}
          </button>
        ))}
      </div>
    </div>
  )
}

/**
 * A title's categories as small labels; live action alone gets none (it is the
 * ordinary case). A list on a page; inline (plain spans) inside a row of a
 * list, where a nested list would read as more rows.
 */
export function CategoryLabels({ categories, className, inline }: { categories: Category[]; className?: string; inline?: boolean }) {
  const { t } = useTranslation()
  const shown = labelledCategories(categories)
  if (!shown.length) return null
  if (inline)
    return (
      <span className="flex flex-wrap gap-1.5">
        {shown.map((k) => (
          <span key={k} className={cn('rounded-full px-2.5 py-0.5 text-xs font-bold', className ?? 'bg-amber/20 text-text')}>
            {t(CATEGORY_TEXT[k])}
          </span>
        ))}
      </span>
    )
  return (
    <ul aria-label={t('category.label')} className="flex flex-wrap gap-1.5">
      {shown.map((k) => (
        <li key={k} className={cn('rounded-full px-2.5 py-0.5 text-xs font-bold', className ?? 'bg-amber/20 text-text')}>
          {t(CATEGORY_TEXT[k])}
        </li>
      ))}
    </ul>
  )
}

/**
 * The categories in a title's hero: the labels and, for an administrator, the
 * "Edit categories" button with its dialog (a bottom sheet on a phone) and a note
 * when the categories were set by hand.
 */
export function HeroCategories({ id, categories, categoriesManual, kind = 'title' }: { id: string; categories: Category[]; categoriesManual: boolean; kind?: CategoryKind }) {
  const { t } = useTranslation()
  const me = useMe()
  const admin = useAdminView(me.data)
  if (!admin) return <CategoryLabels categories={categories} className="bg-amber text-brand" />
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <CategoryLabels categories={categories} className="bg-amber text-brand" />
        {/* Not keyed by the categories: a save must not draw the button anew, or the focus is lost when the dialog closes. Opening takes a fresh draft. */}
        <CategoriesDialog id={id} categories={categories} categoriesManual={categoriesManual} kind={kind} />
      </div>
      {categoriesManual && <p className="text-xs text-white/80">{t('category.byHand')}</p>}
    </div>
  )
}

function CategoriesDialog({ id, categories, categoriesManual, kind }: { id: string; categories: Category[]; categoriesManual: boolean; kind: CategoryKind }) {
  const all = categoriesOf(kind)
  const { t } = useTranslation()
  const toast = useToast()
  const [open, setOpen] = useState(false)
  const [draft, setDraft] = useState<Category[]>(categories)
  const save = useSetCategories(id)
  const none = draft.length === 0

  function change(open: boolean) {
    // A save still on its way keeps its state (and its error, if it fails).
    if (open && !save.isPending) {
      setDraft(categories)
      save.reset()
    }
    setOpen(open)
  }
  function submit(next: Category[] | null) {
    save.mutate(next, {
      onSuccess: () => {
        setOpen(false)
        toast.show(t(next === null ? 'category.resetDone' : 'category.saved'))
      },
    })
  }

  return (
    <Dialog.Root open={open} onOpenChange={change}>
      <Dialog.Trigger asChild>
        <button
          type="button"
          className="inline-flex min-h-7 cursor-pointer items-center gap-1.5 rounded-full bg-white/15 px-2.5 py-0.5 text-xs font-bold text-white hover:bg-white/25 active:bg-white/35 [@media(pointer:coarse)]:min-h-11"
        >
          <Pencil aria-hidden="true" strokeWidth={1.75} className="size-3.5" />
          {t('category.edit')}
        </button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-bg/70 backdrop-blur-sm data-[state=open]:animate-in data-[state=open]:fade-in-0 motion-reduce:animate-none" />
        <Dialog.Content
          className={cn(
            'fixed z-50 flex max-h-[calc(100dvh-1rem)] flex-col gap-3 overflow-y-auto border-line bg-overlay text-text shadow-2xl motion-reduce:animate-none',
            // A bottom sheet on a phone, a dialog from 600 px.
            'inset-x-0 bottom-0 rounded-t-2xl border-t px-5 pt-5 pb-[calc(1.25rem+env(safe-area-inset-bottom,0px))] data-[state=open]:animate-in data-[state=open]:slide-in-from-bottom',
            'min-[600px]:inset-x-auto min-[600px]:top-1/2 min-[600px]:bottom-auto min-[600px]:left-1/2 min-[600px]:w-[min(26rem,calc(100%-2rem))] min-[600px]:-translate-x-1/2 min-[600px]:-translate-y-1/2 min-[600px]:rounded-2xl min-[600px]:border min-[600px]:p-6 min-[600px]:data-[state=open]:slide-in-from-bottom-0',
          )}
        >
          <div className="flex items-start justify-between gap-3">
            <div>
              <Dialog.Title className="text-fluid-lg font-bold">{t('category.dialogTitle')}</Dialog.Title>
              <Dialog.Description className="mt-1 text-sm text-muted">
                {t(kind === 'book' ? (categoriesManual ? 'category.dialogManualBook' : 'category.dialogAutoBook') : kind === 'manga' ? (categoriesManual ? 'category.dialogManualManga' : 'category.dialogAutoManga') : categoriesManual ? 'category.dialogManual' : 'category.dialogAuto')}
              </Dialog.Description>
            </div>
            <Dialog.Close aria-label={t('movie.closeSheet')} className="grid size-11 shrink-0 place-items-center rounded-lg text-muted hover:bg-raised hover:text-text">
              <X strokeWidth={1.75} aria-hidden="true" className="size-5" />
            </Dialog.Close>
          </div>
          <fieldset className="flex flex-col">
            <legend className="sr-only">{t('category.dialogTitle')}</legend>
            {all.map((k) => (
              <label key={k} className="flex min-h-11 cursor-pointer items-start gap-3 rounded-lg px-2 py-2 hover:bg-raised">
                <input
                  type="checkbox"
                  checked={draft.includes(k)}
                  onChange={(e) => setDraft((d) => (e.target.checked ? all.filter((x) => x === k || d.includes(x)) : d.filter((x) => x !== k)))}
                  className="mt-0.5 size-5 shrink-0 accent-amber"
                />
                <span className="flex flex-col font-semibold">
                  {t(CATEGORY_TEXT[k])}
                  <span className="text-sm font-normal text-muted">{t(CATEGORY_HINT[k])}</span>
                </span>
              </label>
            ))}
          </fieldset>
          {none && (
            <p role="alert" className="text-sm font-semibold text-status-drop">
              {t('category.needOne')}
            </p>
          )}
          {save.isError && <FormError>{errorMessage(t, save.error)}</FormError>}
          <div className="flex flex-wrap items-center gap-2">
            {categoriesManual && (
              <Button variant="ghost" className={`px-3 py-2 text-accent-text ring-0 ${SOFT_TINT}`} disabled={save.isPending} onClick={() => submit(null)}>
                {t('category.reset')}
              </Button>
            )}
            <span className="flex-1" />
            <Dialog.Close asChild>
              <Button variant="secondary" className="px-4 py-2">
                {t('common.cancel')}
              </Button>
            </Dialog.Close>
            <Button className="px-4 py-2" disabled={none || save.isPending} onClick={() => submit(draft)}>
              {t('category.save')}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
