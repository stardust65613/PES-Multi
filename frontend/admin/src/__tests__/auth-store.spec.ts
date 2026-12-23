import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAuthStore } from '@/stores/auth'
import type { AuthUser } from '@/types/auth'
import {
  changePassword,
  getCurrentUser,
  login,
  logout,
} from '@/services/auth.service'

vi.mock('@/services/auth.service', () => ({
  login: vi.fn(),
  logout: vi.fn(),
  getCurrentUser: vi.fn(),
  changePassword: vi.fn(),
}))

const adminUser: AuthUser = {
  user_id: 'admin-1',
  username: 'archivist',
  role: 'ADMIN',
  status: 'ACTIVE',
  expires_at: '2026-12-31T00:00:00Z',
  vault_unlocked: true,
}

describe('useAuthStore (Admin)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(login).mockResolvedValue({
      user_id: 'admin-1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
    })
    vi.mocked(getCurrentUser).mockResolvedValue(adminUser)
    vi.mocked(logout).mockResolvedValue()
    vi.mocked(changePassword).mockResolvedValue({ message: 'Changed' })
  })

  it('starts signed out and not initialized', () => {
    const store = useAuthStore()

    expect(store.user).toBeNull()
    expect(store.initialized).toBe(false)
    expect(store.isAuthenticated()).toBe(false)
    expect(store.isAdmin()).toBe(false)
  })

  it('logs in and hydrates the current admin user', async () => {
    const store = useAuthStore()

    await store.login({ username: 'archivist', password: 'Secret123!' })

    expect(login).toHaveBeenCalledWith({
      username: 'archivist',
      password: 'Secret123!',
    })
    expect(store.user).toEqual(adminUser)
    expect(store.isAuthenticated()).toBe(true)
    expect(store.isAdmin()).toBe(true)
    expect(store.loading).toBe(false)
  })

  it('clears loading when login fails', async () => {
    const store = useAuthStore()
    vi.mocked(login).mockRejectedValue(new Error('Bad credentials'))

    await expect(
      store.login({ username: 'archivist', password: 'wrong' }),
    ).rejects.toThrow('Bad credentials')
    expect(store.user).toBeNull()
    expect(store.loading).toBe(false)
  })

  it('requires an active ADMIN role for isAdmin', () => {
    const store = useAuthStore()

    store.user = { ...adminUser, role: 'USER' }
    expect(store.isAuthenticated()).toBe(true)
    expect(store.isAdmin()).toBe(false)

    store.user = { ...adminUser, status: 'DISABLED' }
    expect(store.isAdmin()).toBe(false)

    store.user = { ...adminUser, status: 'PENDING' }
    expect(store.isAdmin()).toBe(false)

    store.user = { ...adminUser, status: '' }
    expect(store.isAdmin()).toBe(true)

    store.user = { ...adminUser, role: 'ADMIN', status: 'ACTIVE' }
    expect(store.isAdmin()).toBe(true)
  })

  it('logs out and clears the session even on request failure', async () => {
    const store = useAuthStore()
    store.user = adminUser
    vi.mocked(logout).mockRejectedValue(new Error('offline'))

    await expect(store.logout()).rejects.toThrow('offline')
    expect(store.user).toBeNull()
    expect(store.loading).toBe(false)
  })

  it('hydrates the session and marks initialized', async () => {
    const store = useAuthStore()

    await store.fetchCurrentUser()
    expect(store.user).toEqual(adminUser)
    expect(store.initialized).toBe(true)

    vi.mocked(getCurrentUser).mockRejectedValue(new Error('401'))
    await store.fetchCurrentUser()
    expect(store.user).toBeNull()
    expect(store.initialized).toBe(true)
    expect(store.loading).toBe(false)
  })

  it('changes password and clears the admin session', async () => {
    const store = useAuthStore()
    store.user = adminUser

    const response = await store.changePassword({
      current_password: 'Secret123!',
      new_password: 'NewSecret456!',
    })

    expect(response).toEqual({ message: 'Changed' })
    expect(store.user).toBeNull()
    expect(store.initialized).toBe(true)
    expect(store.loading).toBe(false)
  })
})
