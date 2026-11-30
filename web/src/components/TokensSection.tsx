import { useEffect, useRef, useState, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { useCreateToken, useDeleteToken, useTokens, type AccessToken, type AccessTokenCreated, type AccessTokenInput } from '../api/tokens'
import { errorMessage, fieldMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'
import { checkTokenName } from '../lib/validation'
import { ConfirmDialog } from './ConfirmDialog'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'
import { TextField } from './ui/TextField'

const PERMISSIONS = [
  { w: false, label: 'tokens.read', hint: 'tokens.readHint' },
  { w: true, label: 'tokens.write', hint: 'tokens.writeHint' },
] as const

const EXPIRIES = [
  { value: '90', days: 90, label: 'tokens.days90' },
  { value: '30', days: 30, label: 'tokens.days30' },
  { value: '365', days: 365, label: 'tokens.days365' },
  { value: 'never', days: null, label: 'tokens.never' },
] as const satisfies readonly { value: string; days: AccessTokenInput['expiresInDays']; label: string }[]

/**
 * Personal access tokens for AI assistants (MCP). A new token is shown once,
 * and only from this component's state: it is in no cache or storage.
 */
export function TokensSection() {
  const { t } = useTranslation()
  const locale = useLocale()
  const tokens = useTokens()
  const remove = useDeleteToken()
  const [formOpen, setFormOpen] = useState(false)
  const [created, setCreated] = useState<AccessTokenCreated | null>(null)
  const [asking, setAsking] = useState<AccessToken | null>(null)
  const date = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })

  const meta = (k: AccessToken) =>
    [
      t('tokens.created', { date: date.format(new Date(k.createdAt)) }),
      k.expiresAt === null
        ? t('tokens.neverExpires')
        : t(k.expired ? 'tokens.expiredOn' : 'tokens.expiresOn', { date: date.format(new Date(k.expiresAt)) }),
      k.lastUsedAt === null ? t('tokens.neverUsed') : t('tokens.lastUsed', { date: date.format(new Date(k.lastUsedAt)) }),
    ].join(' · ')

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-tokens">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex max-w-xl flex-col gap-1.5">
          <h2 id="settings-tokens" className="text-lg font-bold">
            {t('tokens.title')}
          </h2>
          <p className="text-sm text-muted">{t('tokens.about')}</p>
        </div>
        {!formOpen && !created && <Button onClick={() => setFormOpen(true)}>{t('tokens.new')}</Button>}
      </div>

      {formOpen && (
        <NewTokenForm
          onCancel={() => setFormOpen(false)}
          onCreated={(k) => {
            setFormOpen(false)
            setCreated(k)
          }}
        />
      )}
      {created && <CreatedToken token={created} onDone={() => setCreated(null)} />}

      <FormError>{remove.error ? errorMessage(t, remove.error) : null}</FormError>
      {tokens.isError && !tokens.data && (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-sm font-semibold text-status-drop">
            {errorMessage(t, tokens.error)}
          </p>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void tokens.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      )}
      {tokens.isPending && <p className="text-sm text-muted">{t('common.loading')}</p>}
      {tokens.data && tokens.data.length === 0 && (
        <p className="rounded-xl border border-dashed border-line p-5 text-center text-sm text-muted">{t('tokens.empty')}</p>
      )}
      {tokens.data && tokens.data.length > 0 && (
        <ul aria-label={t('tokens.list')} className="flex flex-col divide-y divide-line rounded-xl border border-line">
          {tokens.data.map((k) => (
            <li key={k.id} className="flex flex-wrap items-center justify-between gap-3 p-3.5">
              <div className="flex min-w-0 flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold break-words">{k.name}</span>
                  <span className="rounded-full bg-bg px-2 py-0.5 text-xs font-bold text-muted ring-1 ring-line ring-inset">
                    {t(k.scopes.includes('write') ? 'tokens.write' : 'tokens.read')}
                  </span>
                  {k.expired && (
                    <span className="rounded-full bg-status-drop/15 px-2 py-0.5 text-xs font-bold text-status-drop">{t('tokens.expired')}</span>
                  )}
                </div>
                <span className="text-xs text-muted">{meta(k)}</span>
              </div>
              <Button variant="ghost" className="px-3 py-1.5" aria-label={t('tokens.deleteLabel', { name: k.name })} onClick={() => setAsking(k)}>
                {t('tokens.delete')}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <p className="text-xs text-muted">{t('tokens.footnote')}</p>

      {asking && (
        <ConfirmDialog
          title={t('tokens.confirmTitle', { name: asking.name })}
          text={t('tokens.confirmText')}
          confirmLabel={t('tokens.confirmYes')}
          onCancel={() => setAsking(null)}
          onConfirm={() => {
            remove.mutate(asking.id)
            setAsking(null)
          }}
        />
      )}
    </section>
  )
}

function NewTokenForm({ onCancel, onCreated }: { onCancel: () => void; onCreated: (k: AccessTokenCreated) => void }) {
  const { t } = useTranslation()
  const create = useCreateToken()
  const [name, setName] = useState('')
  const [write, setWrite] = useState(false)
  const [expiry, setExpiry] = useState<string>('90')
  const [local, setLocal] = useState<string | null>(null)

  const serverProblem =
    create.error instanceof ApiError && create.error.code === 'validation_failed' ? (create.error.fields.name ?? null) : null
  const problem = local ?? serverProblem
  const formError = create.error && !serverProblem ? errorMessage(t, create.error) : null

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const found = checkTokenName(name)
    // flushSync: the error must be on the page before the field gets focus,
    // so a screen reader reads it with the field.
    flushSync(() => setLocal(found))
    if (found) {
      const input = (e.currentTarget as HTMLFormElement).elements.namedItem('tokenName')
      if (input instanceof HTMLInputElement) input.focus()
      return
    }
    create.mutate(
      {
        name: name.trim(),
        scopes: write ? ['read', 'write'] : ['read'],
        expiresInDays: (EXPIRIES.find((x) => x.value === expiry) ?? EXPIRIES[0]).days,
      },
      {
        onSuccess: (k) => {
          onCreated(k)
          // The result holds the token: don't leave it in the mutation.
          create.reset()
        },
      },
    )
  }

  return (
    <form className="flex flex-col gap-4 rounded-xl border border-line bg-bg p-4" onSubmit={submit} noValidate>
      <FormError>{formError}</FormError>
      <TextField
        label={t('tokens.name')}
        name="tokenName"
        autoComplete="off"
        className="max-w-md"
        placeholder={t('tokens.namePlaceholder')}
        hint={t('tokens.nameHint')}
        value={name}
        onChange={(e) => {
          setName(e.target.value)
          setLocal(null)
          if (!create.isPending) create.reset()
        }}
        error={problem ? fieldMessage(t, 'name', problem) : null}
      />
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 text-sm font-semibold">{t('tokens.permissions')}</legend>
        {PERMISSIONS.map((o) => (
          <label key={o.label} className="flex cursor-pointer items-start gap-2.5">
            <input type="radio" name="scope" className="mt-1" checked={write === o.w} onChange={() => setWrite(o.w)} />
            <span>
              <span className="block text-sm font-semibold">{t(o.label)}</span>
              <span className="block text-xs text-muted">{t(o.hint)}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <div className="flex flex-col gap-1.5">
        <label htmlFor="token-expiry" className="text-sm font-semibold">
          {t('tokens.expiry')}
        </label>
        <select
          id="token-expiry"
          className="max-w-xs rounded-xl border border-line bg-surface px-3 py-2.5"
          value={expiry}
          onChange={(e) => setExpiry(e.target.value)}
        >
          {EXPIRIES.map((x) => (
            <option key={x.value} value={x.value}>
              {t(x.label)}
            </option>
          ))}
        </select>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={create.isPending}>
          {create.isPending ? t('tokens.creating') : t('tokens.create')}
        </Button>
        {/* Not while creating: the token would be made and never shown. */}
        <Button variant="ghost" onClick={onCancel} disabled={create.isPending}>
          {t('common.cancel')}
        </Button>
      </div>
    </form>
  )
}

/** The new token, shown once with the safe setup for Claude Code (the token is not put into the command). */
function CreatedToken({ token, onDone }: { token: AccessTokenCreated; onDone: () => void }) {
  const { t } = useTranslation()
  const box = useRef<HTMLDivElement>(null)
  const [copy, setCopy] = useState<'idle' | 'done' | 'failed'>('idle')
  // Keyboard and screen reader users land on the box that has just appeared.
  useEffect(() => box.current?.focus(), [])

  const command = `read -rs FRAMEPAGE_TOKEN
claude mcp add --transport http framepage ${window.location.origin}/mcp \\
  --header "Authorization: Bearer $FRAMEPAGE_TOKEN"
unset FRAMEPAGE_TOKEN`

  const code = useRef<HTMLElement>(null)
  const doCopy = async () => {
    try {
      await navigator.clipboard.writeText(token.token)
      setCopy('done')
      return
    } catch {
      // The Clipboard API exists only on https (and localhost); a server on a
      // plain http address, a tailnet one say, gets the older way below.
    }
    const sel = window.getSelection()
    if (code.current && sel) {
      sel.selectAllChildren(code.current)
      // execCommand is deprecated but still the only way without https.
      const ok = document.execCommand('copy')
      setCopy(ok ? 'done' : 'failed')
      return
    }
    setCopy('failed')
  }

  return (
    <div
      ref={box}
      tabIndex={-1}
      role="group"
      aria-labelledby="token-created-title"
      className="flex flex-col gap-3 rounded-xl border-2 border-amber bg-amber/10 p-4 outline-none"
    >
      <h3 id="token-created-title" className="font-bold">
        {t('tokens.createdTitle', { name: token.name })}
      </h3>
      <p className="text-sm font-semibold">{t('tokens.createdWarning')}</p>
      <div className="flex flex-wrap items-center gap-2">
        <code ref={code} aria-label={t('tokens.tokenLabel')} className="min-w-0 flex-1 rounded-lg bg-bg px-3 py-2 font-mono text-sm break-all select-all">
          {token.token}
        </code>
        <Button variant="ghost" onClick={() => void doCopy()}>
          {copy === 'done' ? `✓ ${t('tokens.copied')}` : t('tokens.copy')}
        </Button>
      </div>
      {copy === 'failed' && (
        <p role="alert" className="text-sm font-semibold text-status-drop">
          {t('tokens.copyFailed')}
        </p>
      )}
      <p className="text-sm">{t('tokens.connect')}</p>
      <pre className="overflow-x-auto rounded-lg bg-bg px-3 py-2 font-mono text-xs">
        <code>{command}</code>
      </pre>
      <p className="text-xs text-muted">{t('tokens.shared')}</p>
      <div>
        <Button onClick={onDone}>{t('tokens.done')}</Button>
      </div>
    </div>
  )
}
