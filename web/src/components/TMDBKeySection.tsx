import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ApiError } from '../api/client'
import { useDeleteTMDBKey, useSetTMDBKey, useTMDBKey } from '../api/tmdb'
import { errorMessage, fieldMessage } from '../lib/errors'
import { Button } from './ui/Button'
import { SOFT_TINT } from '../lib/buttonTint'
import { FormError } from './ui/FormError'

/**
 * Administrator: the server's TMDB key. The administrator pastes a key and
 * presses "Check and save" (nothing happens on paste by itself); the key is
 * checked with TMDB and only a working key is saved. The page shows the
 * format and the last four characters, never the key.
 */
export function TMDBKeySection() {
  const { t, i18n } = useTranslation()
  const info = useTMDBKey()
  const save = useSetTMDBKey()
  const remove = useDeleteTMDBKey()
  const [replacing, setReplacing] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [key, setKey] = useState('')
  const [localProblem, setLocalProblem] = useState<string | null>(null)

  const configured = info.data?.configured ?? false
  const editing = !configured || replacing

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (!key.trim()) {
      setLocalProblem('required')
      return
    }
    setLocalProblem(null)
    save.mutate(key.trim(), {
      onSuccess: () => {
        setKey('')
        setReplacing(false)
      },
    })
  }

  const serverProblem = save.error instanceof ApiError && save.error.code === 'validation_failed' ? save.error.fields.key : null
  const problem = localProblem ?? serverProblem
  const formError = save.error && !serverProblem ? errorMessage(t, save.error) : null
  const checkedAt = info.data?.checkedAt
    ? new Intl.DateTimeFormat(i18n.resolvedLanguage, { dateStyle: 'long', timeStyle: 'short' }).format(new Date(info.data.checkedAt))
    : null

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="server-tmdb">
      <h2 id="server-tmdb" className="text-lg font-bold">
        {t('tmdb.title')}
      </h2>
      <p className="text-sm text-muted">
        {t('tmdb.about')}{' '}
        <Link to="/catalog" className="font-semibold text-accent-text hover:underline">
          {t('tmdb.catalogLink')}
        </Link>
      </p>

      {info.isPending ? null : info.isError ? (
        <p role="alert" className="text-sm font-semibold text-status-drop">
          {errorMessage(t, info.error)}
        </p>
      ) : !editing ? (
        <div className="flex flex-col gap-3">
          <p className="flex items-center gap-2 text-sm font-semibold text-status-done">
            ✓ {t('tmdb.works')} · {info.data?.format === 'token' ? t('tmdb.formatToken') : t('tmdb.formatApiKey')}
          </p>
          <div className="w-fit rounded-xl border border-line bg-bg px-3 py-2 font-mono text-sm">••••••••••••{info.data?.last4}</div>
          {checkedAt && <p className="text-xs text-muted">{t('tmdb.checkedAt', { date: checkedAt })}</p>}
          {save.isSuccess && (
            <p role="status" className="text-sm font-semibold text-status-done">
              ✓ {t('tmdb.saved')}
            </p>
          )}
          {confirmDelete ? (
            <div
              role="alertdialog"
              aria-label={t('tmdb.deleteQuestion')}
              className="flex flex-col gap-2 rounded-xl border border-status-drop/40 bg-status-drop/10 p-3"
            >
              <p className="text-sm font-semibold">{t('tmdb.deleteQuestion')}</p>
              <p className="text-sm text-muted">{t('tmdb.deleteExplain')}</p>
              <FormError>{remove.error ? errorMessage(t, remove.error) : null}</FormError>
              <div className="flex gap-2">
                <Button
                  className="bg-status-drop text-white"
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(undefined, { onSuccess: () => setConfirmDelete(false) })}
                >
                  {t('tmdb.deleteConfirm')}
                </Button>
                <Button
                  variant="ghost"
                  // Not while deleting: the request can't be called back, and a
                  // replacement saved meanwhile could be deleted by it.
                  disabled={remove.isPending}
                  onClick={() => {
                    remove.reset()
                    setConfirmDelete(false)
                  }}
                >
                  {t('common.cancel')}
                </Button>
              </div>
            </div>
          ) : (
            <div className="flex flex-wrap gap-2">
              <Button
                variant="ghost"
                onClick={() => {
                  save.reset()
                  setReplacing(true)
                }}
              >
                {t('tmdb.replace')}
              </Button>
              <Button variant="ghost" className={`text-status-drop ${SOFT_TINT}`} onClick={() => setConfirmDelete(true)}>
                {t('tmdb.delete')}
              </Button>
            </div>
          )}
        </div>
      ) : (
        <form className="flex flex-col gap-3" onSubmit={onSubmit} noValidate>
          <FormError>{formError}</FormError>
          <label htmlFor="tmdb-key" className="text-sm font-semibold">
            {t('tmdb.keyLabel')}
          </label>
          <div className="flex flex-wrap gap-2">
            <input
              id="tmdb-key"
              type="password"
              autoComplete="off"
              spellCheck={false}
              placeholder={t('tmdb.keyPlaceholder')}
              aria-invalid={problem ? true : undefined}
              aria-describedby="tmdb-key-help"
              value={key}
              onChange={(e) => {
                setKey(e.target.value)
                setLocalProblem(null)
                save.reset()
              }}
              disabled={save.isPending}
              className={`min-w-0 flex-1 rounded-xl border bg-bg px-3 py-2.5 font-mono text-sm outline-none focus:border-focus focus:ring-3 focus:ring-focus/50 ${
                problem ? 'border-status-drop' : 'border-line'
              }`}
            />
            <Button type="submit" disabled={save.isPending}>
              {t('tmdb.check')}
            </Button>
            {replacing && (
              <Button
                variant="ghost"
                disabled={save.isPending}
                onClick={() => {
                  setReplacing(false)
                  setKey('')
                  setLocalProblem(null)
                  save.reset()
                }}
              >
                {t('common.cancel')}
              </Button>
            )}
          </div>
          <div id="tmdb-key-help" className="flex flex-col gap-1">
            {save.isPending && (
              <p role="status" className="text-sm font-semibold text-muted">
                {t('tmdb.checking')}
              </p>
            )}
            {problem && <p className="text-sm font-semibold text-status-drop">{fieldMessage(t, 'key', problem)}</p>}
            <p className="text-xs text-muted">{t('tmdb.where')}</p>
          </div>
        </form>
      )}
    </section>
  )
}
