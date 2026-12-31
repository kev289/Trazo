// Trazo's HTTP client: a small wrapper around fetch.
//
// Every API call goes through here, so a single place decides the base URL,
// that the cookie is sent, how the JSON is read and how a backend error turns
// into a JavaScript error.

// In development Vite forwards /api to the Go API (see vite.config.ts).
const BASE = '/api'

// Shape of backend errors: {"code": "...", "message": "...", "details": {...}}
type ErrorBody = {
  code?: string
  message?: string
  details?: Record<string, string>
}

// ApiError keeps everything the backend said, so each screen decides what to
// show: the status (401, 409...), the fixed code and the invalid fields.
// The user never sees `message` (it is in English for developers): screens
// translate `code` with i18n (see lib/errors.ts).
export class ApiError extends Error {
  status: number
  code: string
  details: Record<string, string>

  constructor(status: number, body: ErrorBody) {
    super(body.message ?? 'Something went wrong')
    this.name = 'ApiError'
    this.status = status
    this.code = body.code ?? 'unknown'
    this.details = body.details ?? {}
  }
}

// api sends the request and returns the JSON already typed (T).
//
//   const me = await api<Profile>('/me')
//   await api('/auth/login', { method: 'POST', body: { email, password } })
export async function api<T = void>(
  path: string,
  options: { method?: string; body?: unknown } = {},
): Promise<T> {
  let response: Response
  try {
    response = await fetch(BASE + path, {
      method: options.method ?? 'GET',
      // "same-origin": sends the session cookie. Since the frontend and the
      // API share the same origin (thanks to the proxy), nothing else is needed.
      credentials: 'same-origin',
      headers: options.body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    })
  } catch {
    // fetch only fails like this when there was no response (API down, no network).
    throw new ApiError(0, { code: 'no_connection', message: 'Cannot reach the server' })
  }

  // 204 No Content (logout, for example): there is no body to read.
  if (response.status === 204) {
    return undefined as T
  }

  // If the body is not JSON (a 502 from the proxy, for example), carry on with {}.
  const body = await response.json().catch(() => ({}))

  if (!response.ok) {
    throw new ApiError(response.status, body)
  }
  return body as T
}

// isApiError says whether an error is an API error with a given status. It is
// handy in components: if (isApiError(error, 404)) ...
export function isApiError(error: unknown, status: number): error is ApiError {
  return error instanceof ApiError && error.status === status
}
