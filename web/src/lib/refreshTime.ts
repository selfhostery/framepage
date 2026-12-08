/**
 * When a title is refreshed next, for the catalog rows: "due now" once the
 * time has passed, "today" with the time, "tomorrow", or a date with its text.
 */
export function nextRefreshWhen(iso: string, lang: string, now = new Date()): { when: 'due' | 'today' | 'tomorrow' | 'date'; text: string } {
  const at = new Date(iso)
  if (at.getTime() <= now.getTime()) return { when: 'due', text: '' }
  const day = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
  const days = Math.round((day(at) - day(now)) / 86_400_000)
  if (days === 0) return { when: 'today', text: new Intl.DateTimeFormat(lang, { timeStyle: 'short' }).format(at) }
  if (days === 1) return { when: 'tomorrow', text: '' }
  return { when: 'date', text: new Intl.DateTimeFormat(lang, { dateStyle: 'medium' }).format(at) }
}
