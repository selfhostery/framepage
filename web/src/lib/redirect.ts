/** Only allow redirects inside the app ("/path"), never to other sites ("//evil", "https://…"). */
export function safeNext(next: string | null | undefined): string {
  // Tabs and newlines first: the URL parser drops them, so "/\t/evil" would become "//evil".
  if (!next || /[\t\n\r]/.test(next) || !next.startsWith('/') || next.startsWith('//') || next.startsWith('/\\') || next.startsWith('/login')) return '/'
  return next
}
