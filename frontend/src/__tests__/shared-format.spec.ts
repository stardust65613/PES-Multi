import { describe, expect, it } from 'vitest'
import {
  formatBytes,
  formatDateTime,
  formatShortDate,
} from '@shared/format'

describe('formatBytes', () => {
  it('formats bytes across unit thresholds', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(1024)).toBe('1.0 KB')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(10 * 1024)).toBe('10 KB')
    expect(formatBytes(1024 * 1024)).toBe('1.0 MB')
    expect(formatBytes(5.5 * 1024 * 1024)).toBe('5.5 MB')
    expect(formatBytes(1024 ** 4)).toBe('1.0 TB')
  })

  it('caps units at TB for very large values', () => {
    expect(formatBytes(2048 * 1024 ** 4)).toBe('2048 TB')
  })

  it('returns 0 B for invalid and negative values', () => {
    expect(formatBytes(-1)).toBe('0 B')
    expect(formatBytes(Number.NaN)).toBe('0 B')
    expect(formatBytes(Number.POSITIVE_INFINITY)).toBe('0 B')
  })
})

describe('formatDateTime', () => {
  it('returns an em dash for empty values', () => {
    expect(formatDateTime(null)).toBe('—')
    expect(formatDateTime(undefined)).toBe('—')
    expect(formatDateTime('')).toBe('—')
  })

  it('formats ISO and SQL timestamps', () => {
    const iso = formatDateTime('2026-03-04T13:45:00Z')
    const sql = formatDateTime('2026-03-04 13:45:00')

    expect(iso).toMatch(/^[A-Z][a-z]{2} \d{2}, 2026/)
    expect(sql).toMatch(/^[A-Z][a-z]{2} \d{2}, 2026/)
    expect(iso).toBe(sql)
  })

  it('returns unparseable input unchanged', () => {
    expect(formatDateTime('not-a-date')).toBe('not-a-date')
  })
})

describe('formatShortDate', () => {
  it('returns an em dash for empty values and formats valid dates', () => {
    expect(formatShortDate(null)).toBe('—')
    expect(formatShortDate('2026-03-04T13:45:00Z')).toMatch(
      /^[A-Z][a-z]{2} \d{2}, 2026$/,
    )
  })

  it('treats SQL timestamps as UTC', () => {
    expect(formatShortDate('2026-03-04 13:45:00')).toBe(
      formatShortDate('2026-03-04T13:45:00Z'),
    )
  })

  it('returns unparseable input unchanged', () => {
    expect(formatShortDate('later')).toBe('later')
  })
})
