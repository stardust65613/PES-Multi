import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createAppRouter, resetSetupCache } from '@/router'
import { getSetupStatus } from '@/services/setup.service'
import { getCurrentUser } from '@/services/auth.service'
import type { AuthUser } from '@/types/auth'

vi.mock('@/services/setup.service', () => ({
  getSetupStatus: vi.fn(),
  setupAccount: vi.fn(),
}))

vi.mock('@/services/auth.service', () => ({
  getCurrentUser: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  recoverAccount: vi.fn(),
  changePassword: vi.fn(),
  validateInvitation: vi.fn(),
  activateAccount: vi.fn(),
}))

const reader: AuthUser = {
  user_id: 'u2',
  username: 'reader',
  role: 'USER',
  status: 'ACTIVE',
  expires_at: '2026-12-31T00:00:00Z',
  vault_unlocked: true,
}

describe('user router guards', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetSetupCache()
    vi.mocked(getSetupStatus).mockResolvedValue({ initialized: true })
    vi.mocked(getCurrentUser).mockRejectedValue(new Error('Unauthorized'))
  })

  it('redirects every route to setup while the instance is uninitialized', async () => {
    vi.mocked(getSetupStatus).mockResolvedValue({ initialized: false })
    const router = createAppRouter()

    await router.push('/files')

    expect(router.currentRoute.value.name).toBe('setup')
    expect(getSetupStatus).toHaveBeenCalledTimes(1)
  })

  it('redirects setup to login once initialized', async () => {
    const router = createAppRouter()

    await router.push('/setup')

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('sends unauthenticated visitors to login with a returnTo target', async () => {
    const router = createAppRouter()

    await router.push('/files')

    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.returnTo).toBe('/files')
    expect(getCurrentUser).toHaveBeenCalledTimes(1)
  })

  it('allows authenticated users into protected routes', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(reader)
    const router = createAppRouter()

    await router.push('/files')

    expect(router.currentRoute.value.name).toBe('files')
  })

  it('redirects authenticated users away from guest-only pages', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(reader)
    const router = createAppRouter()

    await router.push('/login')

    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('caches the setup status across navigations', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(reader)
    const router = createAppRouter()

    await router.push('/files')
    await router.push('/folders')
    await router.push('/account')

    expect(getSetupStatus).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.name).toBe('account')
  })

  it('does not block sign-in when the setup check fails', async () => {
    vi.mocked(getSetupStatus).mockRejectedValue(new Error('offline'))
    const router = createAppRouter()

    await router.push('/login')

    expect(router.currentRoute.value.name).toBe('login')
  })
})
