const API_BASE_URL = (
  import.meta.env.VITE_API_BASE_URL || '/api'
).replace(/\/+$/, '')

export class ApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
    public readonly retryAfter?: string | null,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

function buildUrl(path: string): string {
  return `${API_BASE_URL}${path.startsWith('/') ? path : `/${path}`}`
}

async function parseErrorMessage(response: Response): Promise<string> {
  const fallback = `HTTP error: ${response.status}`
  const text = await response.text().catch(() => '')

  if (!text.trim()) return fallback

  try {
    const parsed = JSON.parse(text) as { error?: string; message?: string }
    return parsed.error || parsed.message || text.trim() || fallback
  } catch {
    return text.trim()
  }
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const method = (options.method || 'GET').toUpperCase()
  const headers = new Headers(options.headers)

  headers.set('Accept', 'application/json')

  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    headers.set('X-PES-Request', '1')
  }

  if (
    options.body &&
    !(options.body instanceof FormData) &&
    !headers.has('Content-Type')
  ) {
    headers.set('Content-Type', 'application/json')
  }

  const response = await fetch(buildUrl(path), {
    ...options,
    method,
    headers,
    credentials: 'include',
  })

  if (!response.ok) {
    const message = await parseErrorMessage(response)
    throw new ApiError(
      message,
      response.status,
      response.headers.get('Retry-After'),
    )
  }

  if (response.status === 204) {
    return undefined as T
  }

  return (await response.json()) as T
}

export interface HealthResponse {
  status: string
}

export function checkHealth(): Promise<HealthResponse> {
  return apiRequest<HealthResponse>('/health')
}

export function getSetupStatus(): Promise<{ initialized: boolean }> {
  return apiRequest<{ initialized: boolean }>('/setup/status')
}
