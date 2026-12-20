export type PreviewKind = 'image' | 'video' | 'pdf' | 'text' | 'unsupported'

const IMAGE_MIME_ALLOWLIST = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
  'image/gif',
  'image/bmp',
  'image/avif',
])

const VIDEO_MIME_ALLOWLIST = new Set([
  'video/mp4',
  'video/webm',
  'video/ogg',
])

const TEXT_MIME_ALLOWLIST = new Set([
  'text/plain',
  'text/csv',
  'application/json',
  'application/xml',
  'text/xml',
  'text/markdown',
])

export function resolvePreviewKind(mimeType: string): PreviewKind {
  const normalized = (mimeType || '').split(';')[0]?.trim().toLowerCase() ?? ''

  if (IMAGE_MIME_ALLOWLIST.has(normalized)) {
    return 'image'
  }

  if (VIDEO_MIME_ALLOWLIST.has(normalized)) {
    return 'video'
  }

  if (normalized === 'application/pdf') {
    return 'pdf'
  }

  if (TEXT_MIME_ALLOWLIST.has(normalized) || normalized.startsWith('text/')) {
    if (normalized === 'text/html') {
      return 'unsupported'
    }
    return 'text'
  }

  return 'unsupported'
}
