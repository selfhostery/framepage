import { useTranslation } from 'react-i18next'
import { PASSWORD_RULES, passwordRules, type PasswordRule } from '../lib/validation'

// Spelled out so TypeScript checks that every key exists.
const RULE_TEXT = {
  length: 'password.rule.length',
  lower: 'password.rule.lower',
  upper: 'password.rule.upper',
  digit: 'password.rule.digit',
  symbol: 'password.rule.symbol',
} as const satisfies Record<PasswordRule, string>

/** Password rules under the field; each turns green once it is met. */
export function PasswordRules({ password, id }: { password: string; id?: string }) {
  const { t } = useTranslation()
  const met = passwordRules(password)
  return (
    <ul id={id} className="flex flex-col gap-0.5 text-xs" data-testid="password-rules" aria-label={t('password.rulesTitle')}>
      {PASSWORD_RULES.map((rule) => (
        <li
          key={rule}
          data-rule={rule}
          data-met={met[rule]}
          className={`flex items-center gap-1.5 transition-colors ${met[rule] ? 'font-semibold text-status-done' : 'text-muted'}`}
        >
          <span aria-hidden="true" className="inline-block w-3 text-center">
            {met[rule] ? '✓' : '•'}
          </span>
          {t(RULE_TEXT[rule])}
          <span className="sr-only">{met[rule] ? ` — ${t('password.ruleMet')}` : ''}</span>
        </li>
      ))}
    </ul>
  )
}
