// Thin wrapper over fetch for the Framepage REST API (/api/...).
// Errors from the server come as {"error": {"code", "message", "fields"?}}.

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** Field problems of a 422 validation_failed: {field: code}. */
  readonly fields: Record<string, string>

  constructor(status: number, code: string, message: string, fields: Record<string, string> = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.fields = fields
  }
}

/** Thrown when the server can't be reached at all. */
export class NetworkError extends Error {
  constructor(cause: unknown) {
    super('network error', { cause })
    this.name = 'NetworkError'
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method ?? 'GET').toUpperCase()
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  // The server refuses state-changing requests that aren't JSON (CSRF guard).
  if (method !== 'GET' && method !== 'HEAD') headers.set('Content-Type', 'application/json')

  let res: Response
  try {
    res = await fetch(`/api${path}`, { ...init, method, headers, credentials: 'same-origin' })
  } catch (e) {
    throw new NetworkError(e)
  }
  if (!res.ok) {
    let code = 'http_' + res.status
    let message = res.statusText
    let fields: Record<string, string> = {}
    try {
      const body = (await res.json()) as { error?: { code?: string; message?: string; fields?: Record<string, string> } }
      code = body.error?.code ?? code
      message = body.error?.message ?? message
      fields = body.error?.fields ?? {}
    } catch {
      // not JSON
    }
    throw new ApiError(res.status, code, message, fields)
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

/** JSON body helper: api('/x', post({a: 1})) */
export function post(body?: unknown): RequestInit {
  return { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) }
}
