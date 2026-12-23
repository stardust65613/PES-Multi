import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createAdminRouter } from '@/router'
import { getCurrentUser, logout } from '@/services/auth.service'
import type { AuthUser } from '@/types/auth'

vi.mock('@/services/auth.service', () => ({
  getCurrentUser: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  changePassword: vi.fn(),
}))

const admin: AuthUser = {
  user_id: 'admin-1',
  username: 'archivist',
  role: 'ADMIN',
  status: 'ACTIVE',
  expires_at: '2026-12-31T00:00:00Z',
  vault_unlocked: true,
}

const regularUser: AuthUser = {
  user_id: 'u2',
  username: 'reader',
  role: 'USER',
  status: 'ACTIVE',
  expires_at: '2026-12-31T00:00:00Z',
  vault_unlocked: true,
}

describe('admin router guards', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(getCurrentUser).mockRejectedValue(new Error('Unauthorized'))
    vi.mocked(logout).mockResolvedValue()
  })

  it('redirects unauthenticated visitors to login with returnTo', async () => {
    const router = createAdminRouter()

    await router.push('/users')

    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.returnTo).toBe('/users')
  })

  it('allows active admins into protected pages', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(admin)
    const router = createAdminRouter()

    await router.push('/users/u2')

    expect(router.currentRoute.value.name).toBe('user-detail')
    expect(router.currentRoute.value.params.id).toBe('u2')
  })

  it('signs out authenticated non-admin users and flags admin-required', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(regularUser)
    const router = createAdminRouter()

    await router.push('/users')

    expect(logout).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.reason).toBe('admin-required')
    expect(getCurrentUser).toHaveBeenCalledTimes(1)
  })

  it('treats disabled admins as non-admin sessions', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue({
      ...admin,
      status: 'DISABLED',
    })
    const router = createAdminRouter()

    await router.push('/audit')

    expect(logout).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.query.reason).toBe('admin-required')
  })

  it('still redirects non-admin users when logout fails', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(regularUser)
    vi.mocked(logout).mockRejectedValue(new Error('offline'))
    const router = createAdminRouter()

    await router.push('/account')

    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.reason).toBe('admin-required')
  })

  it('redirects signed-in admins away from login to the overview', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(admin)
    const router = createAdminRouter()

    await router.push('/login')

    expect(router.currentRoute.value.name).toBe('overview')
  })
})
