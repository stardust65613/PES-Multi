import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ApiError,
  apiBlobRequest,
  apiRequest,
  checkHealth,
  uploadWithProgress,
} from '@/services/api'

function jsonResponse(
  body: unknown,
  init: ResponseInit = {},
): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
}

describe('apiRequest', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('performs JSON GET requests with credentials and no CSRF header', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))

    const result = await apiRequest<{ ok: boolean }>('/health')

    expect(result).toEqual({ ok: true })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, init] = fetchMock.mock.calls[0]!
    expect(url).toBe('/api/health')
    expect(init?.method).toBe('GET')
    expect(init?.credentials).toBe('include')
    const headers = new Headers(init?.headers)
    expect(headers.get('Accept')).toBe('application/json')
    expect(headers.get('X-PES-Request')).toBeNull()
    expect(headers.get('Content-Type')).toBeNull()
  })

  it('adds the CSRF request header and JSON content type for mutations', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValue(jsonResponse({ id: 'inv-1' }))

    await apiRequest('/admin/users/u2/invitations', {
      method: 'post',
      body: JSON.stringify({ username: 'reader' }),
    })

    const [, init] = fetchMock.mock.calls[0]!
    expect(init?.method).toBe('POST')
    const headers = new Headers(init?.headers)
    expect(headers.get('X-PES-Request')).toBe('1')
    expect(headers.get('Content-Type')).toBe('application/json')
  })

  it('does not set a JSON content type for FormData uploads', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    const formData = new FormData()
    formData.append('field', 'value')

    await apiRequest('/files', { method: 'POST', body: formData })

    const headers = new Headers(fetchMock.mock.calls[0]![1]?.headers)
    expect(headers.get('X-PES-Request')).toBe('1')
    expect(headers.get('Content-Type')).toBeNull()
  })

  it('returns undefined for 204 No Content responses', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }))

    await expect(apiRequest<void>('/files/1', { method: 'DELETE' })).resolves.toBeUndefined()
  })

  it('turns structured API errors into ApiError with status and Retry-After', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValue(
      jsonResponse(
        { error: 'Too many attempts' },
        { status: 429, headers: { 'Retry-After': '120' } },
      ),
    )

    const error = await apiRequest('/auth/login', {
      method: 'POST',
      body: '{}',
    }).catch((err: unknown) => err)

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      message: 'Too many attempts',
      status: 429,
      retryAfter: '120',
    })
  })

  it('supports message fields, plain text errors, and empty error bodies', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValueOnce(
      jsonResponse({ message: 'Message field' }, { status: 400 }),
    )
    await expect(apiRequest('/a')).rejects.toMatchObject({
      message: 'Message field',
      status: 400,
    })

    fetchMock.mockResolvedValueOnce(
      new Response('plain failure', { status: 500 }),
    )
    await expect(apiRequest('/b')).rejects.toMatchObject({
      message: 'plain failure',
      status: 500,
    })

    fetchMock.mockResolvedValueOnce(new Response('', { status: 503 }))
    await expect(apiRequest('/c')).rejects.toMatchObject({
      message: 'HTTP error: 503',
      status: 503,
    })
  })
})

describe('apiBlobRequest', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('returns blob data with the response content type', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValue(
      new Response('hello', {
        status: 200,
        headers: { 'Content-Type': 'text/plain' },
      }),
    )

    const result = await apiBlobRequest('/files/f1/download')

    expect(await result.blob.text()).toBe('hello')
    expect(result.contentType).toBe('text/plain')
    const [, init] = fetchMock.mock.calls[0]!
    expect(init?.credentials).toBe('include')
  })

  it('sends the CSRF header on blob mutations and surfaces errors', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValueOnce(
      new Response('blocked', { status: 403 }),
    )

    await expect(
      apiBlobRequest('/files/f1', { method: 'POST' }),
    ).rejects.toMatchObject({ message: 'blocked', status: 403 })

    const headers = new Headers(fetchMock.mock.calls[0]![1]?.headers)
    expect(headers.get('X-PES-Request')).toBe('1')
  })
})

describe('uploadWithProgress', () => {
  class MockXMLHttpRequest {
    static instances: MockXMLHttpRequest[] = []

    method = ''
    url = ''
    withCredentials = false
    requestHeaders: Record<string, string> = {}
    upload: {
      onprogress: ((event: ProgressEvent) => void) | null
    } = { onprogress: null }
    status = 0
    responseText = ''
    sentBody: unknown = null
    aborted = false
    onload: (() => void) | null = null
    onerror: (() => void) | null = null

    constructor() {
      MockXMLHttpRequest.instances.push(this)
    }

    open(method: string, url: string) {
      this.method = method
      this.url = url
    }

    setRequestHeader(name: string, value: string) {
      this.requestHeaders[name] = value
    }

    getResponseHeader(name: string) {
      return name.toLowerCase() === 'retry-after' ? '30' : null
    }

    send(body: unknown) {
      this.sentBody = body
    }

    abort() {
      this.aborted = true
    }
  }

  beforeEach(() => {
    MockXMLHttpRequest.instances = []
    vi.stubGlobal('XMLHttpRequest', MockXMLHttpRequest)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('uploads multipart data with credentials, CSRF header, and progress', async () => {
    const formData = new FormData()
    const progress = vi.fn()
    const promise = uploadWithProgress(
      '/files',
      formData,
      progress,
    )

    const xhr = MockXMLHttpRequest.instances[0]!
    expect(xhr.method).toBe('POST')
    expect(xhr.url).toBe('/api/files')
    expect(xhr.withCredentials).toBe(true)
    expect(xhr.requestHeaders['X-PES-Request']).toBe('1')
    expect(xhr.requestHeaders['Accept']).toBe('application/json')
    expect(xhr.sentBody).toBe(formData)

    xhr.upload.onprogress?.({
      lengthComputable: true,
      loaded: 50,
      total: 100,
    } as ProgressEvent)
    expect(progress).toHaveBeenCalledWith(50)

    xhr.status = 201
    xhr.responseText = JSON.stringify({ file_id: 'f1' })
    xhr.onload?.()

    await expect(promise).resolves.toEqual({ file_id: 'f1' })
  })

  it('resolves undefined for empty success responses', async () => {
    const promise = uploadWithProgress('/files', new FormData())
    const xhr = MockXMLHttpRequest.instances[0]!
    xhr.status = 204
    xhr.onload?.()

    await expect(promise).resolves.toBeUndefined()
  })

  it('rejects with structured API errors and Retry-After', async () => {
    const promise = uploadWithProgress('/files', new FormData())
    const xhr = MockXMLHttpRequest.instances[0]!
    xhr.status = 413
    xhr.responseText = JSON.stringify({ error: 'File too large' })
    xhr.onload?.()

    await expect(promise).rejects.toMatchObject({
      message: 'File too large',
      status: 413,
      retryAfter: '30',
    })
  })

  it('rejects invalid JSON success and network failures', async () => {
    const invalidPromise = uploadWithProgress('/files', new FormData())
    const invalidXhr = MockXMLHttpRequest.instances[0]!
    invalidXhr.status = 200
    invalidXhr.responseText = 'not json'
    invalidXhr.onload?.()
    await expect(invalidPromise).rejects.toMatchObject({
      message: 'Invalid JSON response from server',
      status: 200,
    })

    const networkPromise = uploadWithProgress('/files', new FormData())
    const networkXhr = MockXMLHttpRequest.instances[1]!
    networkXhr.onerror?.()
    await expect(networkPromise).rejects.toMatchObject({
      message: 'Network error during upload',
      status: 0,
    })
  })

  it('rejects immediately when given an already aborted signal', async () => {
    const controller = new AbortController()
    controller.abort()

    await expect(
      uploadWithProgress('/files', new FormData(), undefined, controller.signal),
    ).rejects.toMatchObject({ name: 'AbortError' })
    expect(MockXMLHttpRequest.instances[0]?.aborted).toBe(true)
  })
})

describe('checkHealth', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('requests the health endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ status: 'ok' }))
    vi.stubGlobal('fetch', fetchMock)

    await expect(checkHealth()).resolves.toEqual({ status: 'ok' })
    expect(fetchMock.mock.calls[0]![0]).toBe('/api/health')
  })
})
