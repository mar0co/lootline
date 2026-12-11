// Thin wrapper around fetch for our own API.
// Every backend error has the shape {"error": {"code", "message"}}; we turn it
// into an ApiError so components can show a message or react to a code.

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** The whole response body: some errors carry extra data, e.g. a fresh cart quote. */
  readonly body: unknown

  constructor(status: number, code: string, message: string, body: unknown = null) {
    super(message)
    this.status = status
    this.code = code
    this.body = body
  }
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api${path}`, {
    ...init,
    credentials: 'same-origin', // send the session cookie
    headers: { Accept: 'application/json', ...(init?.body ? { 'Content-Type': 'application/json' } : {}), ...init?.headers },
  })
  const body = res.status === 204 ? null : await res.json().catch(() => null)
  if (!res.ok) {
    throw new ApiError(res.status, body?.error?.code ?? 'unknown', body?.error?.message ?? res.statusText, body)
  }
  // Not JSON, so not from our API (a proxy's error page, say). Report it now:
  // a page given nothing to show would crash.
  if (body === null && res.status !== 204) throw new ApiError(502, 'bad_response', 'Unexpected reply from the server.')
  return body as T
}

/** Calls fetch for a JSON POST. */
export function apiPost<T>(path: string, body?: unknown): Promise<T> {
  return apiFetch<T>(path, { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) })
}

/** A user-facing message for any error from apiFetch. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError && err.status < 500 && err.message) return err.message
  if (err instanceof ApiError) return 'Something went wrong on our side. Please try again.'
  return 'Could not reach Lootline. Check your connection and try again.'
}
