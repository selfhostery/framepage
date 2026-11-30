// Same rules as the server (internal/server/validate.go). The server is the
// authority; these checks only give instant feedback in forms.

export const LIMITS = {
  emailMax: 254,
  displayNameMax: 64,
  tokenNameMax: 100,
  passwordMin: 10,
  passwordMax: 256,
} as const

export type Problem = 'required' | 'too_short' | 'too_long' | 'invalid' | 'weak' | 'mismatch'

const len = (s: string) => [...s].length

export function normalizeEmail(s: string): string {
  return s.trim().toLowerCase()
}

/** Practical e-mail check: one "@", text before it, a dotted domain after it, no spaces. */
export function checkEmail(raw: string): Problem | null {
  const e = normalizeEmail(raw)
  if (!e) return 'required'
  if (e.length > LIMITS.emailMax) return 'too_long'
  const at = e.indexOf('@')
  if (at <= 0 || e.indexOf('@', at + 1) !== -1 || /\s/.test(e)) return 'invalid'
  const domain = e.slice(at + 1)
  const dot = domain.lastIndexOf('.')
  if (dot <= 0 || dot === domain.length - 1 || domain.includes('..')) return 'invalid'
  return null
}

/** The optional name: only its length is limited (spaces around it are trimmed, as on the server). */
export function checkDisplayName(raw: string): Problem | null {
  return len(raw.trim()) > LIMITS.displayNameMax ? 'too_long' : null
}

/** An access token's name: required, up to 100 characters after trimming. */
export function checkTokenName(raw: string): Problem | null {
  const n = len(raw.trim())
  if (n === 0) return 'required'
  return n > LIMITS.tokenNameMax ? 'too_long' : null
}

export type PasswordRule = 'length' | 'lower' | 'upper' | 'digit' | 'symbol'
export const PASSWORD_RULES: PasswordRule[] = ['length', 'lower', 'upper', 'digit', 'symbol']

/** Which password rules are met (any alphabet counts for letters). */
export function passwordRules(p: string): Record<PasswordRule, boolean> {
  const n = len(p)
  return {
    length: n >= LIMITS.passwordMin && n <= LIMITS.passwordMax,
    lower: /\p{Ll}/u.test(p),
    upper: /\p{Lu}/u.test(p),
    digit: /\p{Nd}/u.test(p),
    symbol: /[^\p{L}\p{Nd}]/u.test(p),
  }
}

export function checkPassword(p: string): Problem | null {
  if (!p) return 'required'
  const n = len(p)
  if (n < LIMITS.passwordMin) return 'too_short'
  if (n > LIMITS.passwordMax) return 'too_long'
  const r = passwordRules(p)
  return r.lower && r.upper && r.digit && r.symbol ? null : 'weak'
}

/** Drops empty entries so `Object.keys(result).length === 0` means valid. */
export function collect(problems: Record<string, Problem | null>): Record<string, Problem> {
  return Object.fromEntries(Object.entries(problems).filter(([, p]) => p !== null)) as Record<string, Problem>
}
