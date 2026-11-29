import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMe } from '../api/auth'
import { useSetPoster, useUndoPoster, type Movie } from '../api/catalog'
import type { Language } from '../i18n'
import { errorMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'
import { useToast } from '../lib/toast'
import { Poster } from './Poster'
import { PosterPicker, PosterViewer } from './PosterPicker'

/**
 * The poster in the movie page's hero. A click opens it at full size. For a
 * movie in my list there is also "Change poster": a personal poster for the
 * interface language, picked from the posters TMDB has.
 */
export function HeroPoster({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const toast = useToast()
  const titleId = m.entry ? m.titleId : undefined
  const set = useSetPoster(titleId)
  const userId = useMe().data?.id ?? 0
  const [viewer, setViewer] = useState(false)
  const [picker, setPicker] = useState(false)
  // Read in the save's continuation, which outlives the render it started in.
  const pickerOpen = useRef(false)
  useEffect(() => {
    pickerOpen.current = picker
  }, [picker])
  const changeRef = useRef<HTMLButtonElement>(null)

  const savePoster = useUndoPoster()
  // The save finishes (and is announced) even after the user left the page; the dialog and the focus are only touched while it is here.
  const here = useRef(true)
  useEffect(() => {
    here.current = true
    return () => {
      here.current = false
    }
  }, [])

  // Undo runs from the toast, after the picker is gone, and maybe from another movie's page:
  // it is saved in its own movie's scope. A failure is shown in a new toast that keeps "Undo",
  // so it can be tried again. It restores the language the choice was made in, whatever the
  // interface language is by then.
  const undo = (id: number, lang: Language, path: string | null, user: number) => {
    savePoster({ titleId: id, lang, path, userId: user }).catch((err: unknown) => {
      toast.show(t('poster.undoFailed', { reason: errorMessage(t, err) }), {
        label: t('toast.undo'),
        onClick: () => undo(id, lang, path, user),
      })
    })
  }

  const choose = (next: string | null) => {
    if (titleId === undefined) return
    const lang = locale
    // mutateAsync, not per-call callbacks: those don't run once the user has left the page,
    // and the toast must appear anyway. Undo restores what the server says this save replaced;
    // the picker's "current" can be stale while an earlier save is still queued.
    set
      .mutateAsync({ titleId, lang, path: next, userId })
      .then(({ previous }) => {
        toast.show(next === null ? t('poster.changedToDefault') : t('poster.changed'), {
          label: t('toast.undo'),
          onClick: () => undo(titleId, lang, previous, userId),
        })
        if (here.current) {
          setPicker(false)
          changeRef.current?.focus()
        }
      })
      .catch((err: unknown) => {
        // While the picker is open the failure shows in it (set.error); once it is closed or the
        // user has left, only a toast can tell.
        if (!here.current || !pickerOpen.current) toast.show(t('poster.saveFailed', { reason: errorMessage(t, err) }))
      })
  }
  const openPicker = () => {
    // Not while a save is running: resetting would detach the reopened picker from it,
    // and its result (or failure) would show nowhere.
    if (!set.isPending) set.reset()
    setViewer(false)
    setPicker(true)
  }

  return (
    <>
      <div role="group" aria-label={t('poster.title')} className="group relative w-40 shrink-0 sm:w-48">
        {m.posterPath ? (
          <button
            type="button"
            aria-label={t('poster.zoom')}
            onClick={() => setViewer(true)}
            className="block w-full cursor-zoom-in rounded-lg shadow-2xl"
          >
            <Poster path={m.posterPath} title={m.title} />
          </button>
        ) : (
          <Poster path={m.posterPath} title={m.title} className="shadow-2xl" />
        )}
        {titleId !== undefined && (
          <button
            ref={changeRef}
            type="button"
            onClick={openPicker}
            className="absolute inset-x-2 bottom-2 flex items-center justify-center gap-1.5 rounded-[10px] bg-black/75 px-2 py-2 text-[13px] font-bold text-white opacity-0 backdrop-blur-sm transition-opacity group-hover:opacity-100 focus-visible:opacity-100 motion-reduce:transition-none [@media(hover:none)]:opacity-100"
          >
            <svg
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth={2.2}
              strokeLinecap="round"
              strokeLinejoin="round"
              aria-hidden="true"
              className="size-4"
            >
              <rect x="3" y="4" width="18" height="16" rx="2" />
              <path d="m3 16 5-5 4 4 3-3 6 6" />
            </svg>
            {t('poster.change')}
          </button>
        )}
      </div>

      {viewer && m.posterPath && (
        <PosterViewer
          paths={[m.posterPath]}
          index={0}
          onIndex={() => {}}
          onClose={() => setViewer(false)}
          action={
            titleId !== undefined && (
              <button
                type="button"
                onClick={openPicker}
                className="rounded-xl bg-white/15 px-4 py-2.5 text-sm font-bold text-white hover:bg-white/25"
              >
                {t('poster.change')}
              </button>
            )
          }
        />
      )}
      {picker && titleId !== undefined && (
        <PosterPicker
          titleId={titleId}
          error={set.error}
          onChoose={choose}
          onClose={() => {
            setPicker(false)
            changeRef.current?.focus()
          }}
        />
      )}
    </>
  )
}
