import { useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { clampRating, formatRating } from '../lib/rating'
import { useLocale } from '../lib/useLocale'

const STAR = 'M12 2.6l2.85 5.95 6.55.85-4.8 4.5 1.22 6.5L12 17.25 6.18 20.4l1.22-6.5-4.8-4.5 6.55-.85z'

/**
 * My rating: a big number and ten stars with halves (0.5 … 10). Clicking the
 * left half of a star gives ".5"; clicking the current value again clears it.
 * Keyboard: the stars are one slider — ← → ↑ ↓ by a half, Home/End, Delete clears.
 * The slider runs 0 (no rating) to 10; a saved rating is 0.5 … 10.
 * Each half has a title ("7.5 out of 10") for the mouse; the slider alone is
 * what assistive technology sees.
 */
export function StarRating({ value, onChange, labelId }: { value: number | null; onChange: (v: number | null) => void; labelId: string }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const [hover, setHover] = useState<number | null>(null)
  const shown = hover ?? value
  const set = (v: number | null) => {
    setHover(null)
    if (v !== value) onChange(v)
  }

  const onKey = (e: KeyboardEvent) => {
    const cur = value ?? 0
    const next: Record<string, number | null> = {
      ArrowRight: cur + 0.5,
      ArrowUp: cur + 0.5,
      ArrowLeft: cur - 0.5,
      ArrowDown: cur - 0.5,
      Home: 0.5,
      End: 10,
      Delete: null,
      Backspace: null,
    }
    if (!(e.key in next)) return
    e.preventDefault()
    const v = next[e.key]
    set(v === null || v === undefined ? null : clampRating(v))
  }

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex min-w-21 items-baseline gap-1" aria-hidden="true">
          {shown ? (
            <b className="text-[40px] leading-none font-extrabold tracking-tight tabular-nums">{formatRating(locale, shown)}</b>
          ) : (
            <b className="text-[26px] leading-none font-extrabold text-muted">—</b>
          )}
          <span className="text-[15px] font-bold text-muted">/ 10</span>
        </div>
        <div
          role="slider"
          tabIndex={0}
          aria-labelledby={labelId}
          aria-valuemin={0}
          aria-valuemax={10}
          aria-valuenow={value ?? 0}
          aria-valuetext={value ? t('movie.ratingValue', { n: formatRating(locale, value) }) : t('movie.noRating')}
          onKeyDown={onKey}
          onMouseLeave={() => setHover(null)}
          className="inline-flex touch-manipulation gap-0.5 rounded-lg p-1 outline-none focus-visible:ring-2 focus-visible:ring-amber"
        >
          {Array.from({ length: 10 }, (_, i) => {
            const fill = Math.max(0, Math.min(1, (shown ?? 0) - i))
            return (
              <span key={i} className="relative size-6.5 flex-none">
                <svg viewBox="0 0 24 24" className="absolute inset-0 size-full fill-line">
                  <path d={STAR} />
                </svg>
                <span className="absolute inset-0 overflow-hidden" style={{ width: `${fill * 100}%` }}>
                  <svg viewBox="0 0 24 24" className={`absolute inset-y-0 left-0 size-6.5 ${hover !== null ? 'fill-star/70' : 'fill-star'}`}>
                    <path d={STAR} />
                  </svg>
                </span>
                {[i + 0.5, i + 1].map((v, half) => (
                  <button
                    key={v}
                    type="button"
                    tabIndex={-1}
                    aria-hidden="true"
                    title={t('movie.ratingValue', { n: formatRating(locale, v) })}
                    onMouseEnter={() => setHover(v)}
                    onClick={() => set(v === value ? null : v)}
                    className={`absolute inset-y-0 w-1/2 cursor-pointer ${half ? 'right-0' : 'left-0'}`}
                  />
                ))}
              </span>
            )
          })}
        </div>
      </div>
      <div className="min-h-5 text-[13px] text-muted">
        {!!value && (
          <button type="button" className="font-semibold text-accent-text hover:underline" onClick={() => set(null)}>
            {t('movie.clearRating')}
          </button>
        )}
      </div>
    </div>
  )
}
