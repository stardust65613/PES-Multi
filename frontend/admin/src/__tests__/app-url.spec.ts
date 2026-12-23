import { afterEach, describe, expect, it, vi } from 'vitest'
import { userAppUrl } from '@/utils/app-url'

describe('userAppUrl', () => {
  afterEach(() => {
    vi.unstubAllEnvs()
  })

  it('uses the configured user app URL and trims trailing slashes', () => {
    vi.stubEnv('VITE_USER_APP_URL', 'https://pes-multi.home.arpa///')

    expect(userAppUrl()).toBe('https://pes-multi.home.arpa')
    expect(userAppUrl('/login')).toBe('https://pes-multi.home.arpa/login')
    expect(userAppUrl('setup')).toBe('https://pes-multi.home.arpa/setup')
  })

  it('falls back to a same-machine user port when unconfigured', () => {
    vi.stubEnv('VITE_USER_APP_URL', '')

    const expectedOrigin = `${window.location.protocol}//${window.location.hostname}:${window.location.port || '5173'}`
    expect(userAppUrl()).toBe(expectedOrigin)
    expect(userAppUrl('/recovery')).toBe(`${expectedOrigin}/recovery`)
  })
})
