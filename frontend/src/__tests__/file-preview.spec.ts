import { describe, expect, it } from 'vitest'
import { resolvePreviewKind } from '@/utils/file-preview'

describe('resolvePreviewKind', () => {
  it('allows only the explicit image MIME allowlist', () => {
    for (const mime of [
      'image/png',
      'image/jpeg',
      'image/webp',
      'image/gif',
      'image/bmp',
      'image/avif',
    ]) {
      expect(resolvePreviewKind(mime)).toBe('image')
    }

    expect(resolvePreviewKind('image/svg+xml')).toBe('unsupported')
    expect(resolvePreviewKind('image/tiff')).toBe('unsupported')
  })

  it('handles casing, whitespace, and MIME parameters', () => {
    expect(resolvePreviewKind('  IMAGE/PNG ; charset=binary')).toBe('image')
    expect(resolvePreviewKind('Text/Plain; charset=utf-8')).toBe('text')
  })

  it('allows the explicit video and PDF preview types', () => {
    expect(resolvePreviewKind('video/mp4')).toBe('video')
    expect(resolvePreviewKind('video/webm')).toBe('video')
    expect(resolvePreviewKind('video/ogg')).toBe('video')
    expect(resolvePreviewKind('application/pdf')).toBe('pdf')
    expect(resolvePreviewKind('video/quicktime')).toBe('unsupported')
  })

  it('treats safe text MIME types as text except HTML', () => {
    expect(resolvePreviewKind('text/plain')).toBe('text')
    expect(resolvePreviewKind('text/csv')).toBe('text')
    expect(resolvePreviewKind('text/markdown')).toBe('text')
    expect(resolvePreviewKind('text/x-python')).toBe('text')
    expect(resolvePreviewKind('application/json')).toBe('text')
    expect(resolvePreviewKind('application/xml')).toBe('text')
    expect(resolvePreviewKind('text/xml')).toBe('text')
    expect(resolvePreviewKind('text/html')).toBe('unsupported')
    expect(resolvePreviewKind('text/html; charset=utf-8')).toBe('unsupported')
  })

  it('rejects unsupported and empty MIME types', () => {
    expect(resolvePreviewKind('application/octet-stream')).toBe('unsupported')
    expect(resolvePreviewKind('application/zip')).toBe('unsupported')
    expect(resolvePreviewKind('')).toBe('unsupported')
    expect(resolvePreviewKind('; charset=utf-8')).toBe('unsupported')
  })
})
