import type { ComponentType } from 'react'
import { useTranslation } from 'react-i18next'
import { Book, BookOpen, Clapperboard, Tv, type LucideProps } from 'lucide-react'
import { LIBRARY_TYPES, type LibraryType } from '../api/auth'
import { cn } from '@/lib/utils'

const TYPES = {
  movie: { label: 'nav.movies', icon: Clapperboard },
  series: { label: 'nav.series', icon: Tv },
} as const satisfies Record<LibraryType, { label: string; icon: ComponentType<LucideProps> }>

/** The types Framepage doesn't know yet: shown, never chosen (a new type starts turned off). */
const SOON = [
  { label: 'nav.manga', icon: BookOpen },
  { label: 'nav.books', icon: Book },
] as const

const card = 'flex min-h-14 items-center gap-3 rounded-2xl border px-4 py-3 font-semibold'

/**
 * The library types as cards with a checkbox each: Movies and TV Series,
 * then Manga and Books marked "Soon". The last type that is on can't be
 * turned off (its box is disabled and says why). Used by "What will your
 * library hold?" and by Settings → Library.
 */
export function LibraryTypesPicker({ value, onChange, disabled = false }: {
  value: readonly LibraryType[]
  onChange: (next: LibraryType[]) => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const toggle = (type: LibraryType, on: boolean) => onChange(LIBRARY_TYPES.filter((x) => (x === type ? on : value.includes(x))))
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="sr-only">{t('libraryTypes.types')}</legend>
      <div className="grid grid-cols-1 gap-2 min-[420px]:grid-cols-2">
        {LIBRARY_TYPES.map((type) => {
          const on = value.includes(type)
          const last = on && value.length === 1
          const { label, icon: Icon } = TYPES[type]
          return (
            <label
              key={type}
              className={cn(
                card,
                'cursor-pointer has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-focus',
                on ? 'border-amber/70 bg-amber/10' : 'border-line bg-bg hover:bg-raised',
                (last || disabled) && 'cursor-default',
              )}
            >
              <input
                type="checkbox"
                checked={on}
                disabled={last || disabled}
                aria-describedby={last ? 'library-types-at-least-one' : undefined}
                onChange={(e) => toggle(type, e.target.checked)}
                className="size-5 shrink-0 cursor-pointer accent-amber focus-visible:outline-none disabled:cursor-default"
              />
              <Icon aria-hidden="true" strokeWidth={1.75} className={cn('size-5 shrink-0', on ? 'text-accent-text' : 'text-muted')} />
              <span className="min-w-0 flex-1">{t(label)}</span>
            </label>
          )
        })}
        {SOON.map(({ label, icon: Icon }) => (
          <label key={label} className={cn(card, 'cursor-default border-line bg-bg text-muted')}>
            <input type="checkbox" checked={false} disabled className="size-5 shrink-0 accent-amber" />
            <Icon aria-hidden="true" strokeWidth={1.75} className="size-5 shrink-0" />
            <span className="min-w-0 flex-1">{t(label)}</span>
            <span className="rounded-full bg-raised px-2 py-0.5 text-[11px] font-semibold">{t('nav.soon')}</span>
          </label>
        ))}
      </div>
      <p id="library-types-at-least-one" className="text-xs text-muted">
        {t('libraryTypes.atLeastOne')}
      </p>
    </fieldset>
  )
}
