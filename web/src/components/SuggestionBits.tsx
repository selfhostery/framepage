import { useTranslation } from 'react-i18next'
import { Sparkles } from 'lucide-react'
import type { LibraryEntry } from '../api/catalog'
import { useApplySuggestions, type Suggestion } from '../api/media'
import { errorMessage } from '../lib/errors'
import { returnFocus } from '../lib/focusReturn'
import { ratingWaits, suggestionText } from '../lib/suggestions'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'

/**
 * The open suggestions from Plex for a title, at the top of its Mine card
 * (docs/media-servers.md): each says what Plex saw and what accepting it
 * changes, with Accept and No thanks. Nothing changes until the user answers.
 */
export function PlexSuggestions({ suggestions, entry }: { suggestions: Suggestion[]; entry: LibraryEntry | null }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const toast = useToast()
  const apply = useApplySuggestions()
  if (suggestions.length === 0) return null
  const answer = (button: HTMLElement, s: Suggestion, accept: boolean) => {
    // The box goes away with the answer: the focus moves to the next control of the card.
    returnFocus(button)
    const ref = [{ id: s.id, version: s.version }]
    apply.mutate(accept ? { accept: ref } : { decline: ref }, {
      onSuccess: (r) => {
        if (r.skipped.length > 0) toast.show(t('suggest.changed'))
        else toast.show(t(accept ? 'suggest.accepted' : 'suggest.declined'))
      },
    })
  }
  return (
    <div className="flex flex-col gap-3">
      {suggestions.map((s) => {
        const waits = ratingWaits(s, entry)
        return (
          <div
            key={s.id}
            role="group"
            aria-label={t('suggest.group')}
            className="flex flex-col gap-2 rounded-2xl border-[1.5px] border-amber/70 bg-amber/10 px-3.5 py-3"
          >
            <span className="flex items-center gap-1.5 text-xs font-bold text-accent-text">
              <Sparkles aria-hidden="true" strokeWidth={2} className="size-3.5" />
              {t('suggest.from')}
            </span>
            <p className="text-sm font-semibold">{suggestionText(t, locale, s, entry)}</p>
            {waits && <p className="text-xs text-muted">{t('suggest.ratingWaits')}</p>}
            <div className="flex flex-wrap gap-2">
              <Button size="sm" disabled={apply.isPending || waits} onClick={(e) => answer(e.currentTarget, s, true)}>
                {t('suggest.accept')}
              </Button>
              <Button size="sm" variant="secondary" disabled={apply.isPending} onClick={(e) => answer(e.currentTarget, s, false)}>
                {t('suggest.decline')}
              </Button>
            </div>
          </div>
        )
      })}
      <FormError>{apply.error ? errorMessage(t, apply.error) : null}</FormError>
    </div>
  )
}
