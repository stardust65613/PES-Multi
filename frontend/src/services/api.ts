import type { HealthResponse } from '@/types/health'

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

  if (!text.trim()) {
    return fallback
  }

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

export async function apiBlobRequest(
  path: string,
  options: RequestInit = {},
): Promise<{ blob: Blob; contentType: string }> {
  const method = (options.method || 'GET').toUpperCase()
  const headers = new Headers(options.headers)

  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    headers.set('X-PES-Request', '1')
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

  const blob = await response.blob()
  const contentType =
    response.headers.get('Content-Type') ||
    blob.type ||
    'application/octet-stream'

  return { blob, contentType }
}

export function uploadWithProgress<T>(
  path: string,
  formData: FormData,
  onProgress?: (percent: number) => void,
  signal?: AbortSignal,
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', buildUrl(path))
    xhr.withCredentials = true
    xhr.setRequestHeader('Accept', 'application/json')
    xhr.setRequestHeader('X-PES-Request', '1')

    if (xhr.upload && onProgress) {
      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable && event.total > 0) {
          onProgress(Math.round((event.loaded / event.total) * 100))
        }
      }
    }

    const onAbort = () => {
      xhr.abort()
      reject(new DOMException('Upload aborted', 'AbortError'))
    }

    if (signal) {
      if (signal.aborted) {
        onAbort()
        return
      }
      signal.addEventListener('abort', onAbort, { once: true })
    }

    xhr.onload = () => {
      if (signal) {
        signal.removeEventListener('abort', onAbort)
      }

      const raw = xhr.responseText || ''
      if (xhr.status >= 200 && xhr.status < 300) {
        if (xhr.status === 204 || !raw) {
          resolve(undefined as T)
          return
        }
        try {
          resolve(JSON.parse(raw) as T)
        } catch {
          reject(new ApiError('Invalid JSON response from server', xhr.status))
        }
        return
      }

      let message = `HTTP error: ${xhr.status}`
      if (raw.trim()) {
        try {
          const parsed = JSON.parse(raw) as { error?: string; message?: string }
          message = parsed.error || parsed.message || raw.trim()
        } catch {
          message = raw.trim()
        }
      }

      reject(
        new ApiError(
          message,
          xhr.status,
          xhr.getResponseHeader('Retry-After'),
        ),
      )
    }

    xhr.onerror = () => {
      if (signal) {
        signal.removeEventListener('abort', onAbort)
      }
      reject(new ApiError('Network error during upload', 0))
    }

    xhr.send(formData)
  })
}

export function checkHealth(): Promise<HealthResponse> {
  return apiRequest<HealthResponse>('/health')
}
