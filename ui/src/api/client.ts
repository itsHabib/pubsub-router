export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details: Record<string, string>
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

interface ErrorResponseBody {
  error?: string
  message?: string
  details?: Record<string, string>
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)

  if (init?.body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  let response: Response
  try {
    response = await fetch(path, { ...init, headers })
  } catch (err) {
    const message = err instanceof Error ? err.message : 'Network request failed'
    throw new ApiError(0, 'NETWORK_ERROR', message, {})
  }

  if (!response.ok) {
    let code = 'UNKNOWN_ERROR'
    let message = `Request failed with status ${response.status}`
    let details: Record<string, string> = {}

    try {
      const body = (await response.json()) as ErrorResponseBody
      if (body.error) code = body.error
      if (body.message) message = body.message
      if (body.details) details = body.details
    } catch {
      // Response body could not be parsed; use defaults set above
    }

    throw new ApiError(response.status, code, message, details)
  }

  if (response.status === 204) {
    return undefined as T
  }

  return response.json() as Promise<T>
}
