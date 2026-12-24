import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAuthStore } from '@/stores/auth'
import type { AuthUser } from '@/types/auth'
import {
  changePassword,
  getCurrentUser,
  login,
  logout,
  recoverAccount,
} from '@/services/auth.service'

vi.mock('@/services/auth.service', () => ({
  login: vi.fn(),
  logout: vi.fn(),
  getCurrentUser: vi.fn(),
  recoverAccount: vi.fn(),
  changePassword: vi.fn(),
}))

const adminUser: AuthUser = {
  user_id: 'u1',
  username: 'archivist',
  role: 'ADMIN',
  status: 'ACTIVE',
  expires_at: '2026-12-31T00:00:00Z',
  vault_unlocked: true,
}

const readerUser: AuthUser = {
  user_id: 'u2',
  username: 'reader',
  role: 'USER',
  status: 'ACTIVE',
  expires_at: '2026-12-31T00:00:00Z',
  vault_unlocked: false,
}

describe('useAuthStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(login).mockResolvedValue({
      user_id: 'u1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
    })
    vi.mocked(getCurrentUser).mockResolvedValue(adminUser)
    vi.mocked(logout).mockResolvedValue()
    vi.mocked(recoverAccount).mockResolvedValue({ message: 'Recovered' })
    vi.mocked(changePassword).mockResolvedValue({ message: 'Changed' })
  })

  it('starts signed out and uninitialized', () => {
    const store = useAuthStore()

    expect(store.user).toBeNull()
    expect(store.initialized).toBe(false)
    expect(store.isAuthenticated()).toBe(false)
    expect(store.isVaultUnlocked()).toBe(false)
    expect(store.isAdmin()).toBe(false)
  })

  it('logs in and hydrates the current user', async () => {
    const store = useAuthStore()

    await store.login({ username: 'archivist', password: 'secret' })

    expect(login).toHaveBeenCalledWith({
      username: 'archivist',
      password: 'secret',
    })
    expect(store.user).toEqual(adminUser)
    expect(store.isAuthenticated()).toBe(true)
    expect(store.isVaultUnlocked()).toBe(true)
    expect(store.isAdmin()).toBe(true)
    expect(store.loading).toBe(false)
  })

  it('clears loading and keeps user signed out when login fails', async () => {
    const store = useAuthStore()
    vi.mocked(login).mockRejectedValue(new Error('Invalid credentials'))

    await expect(
      store.login({ username: 'archivist', password: 'wrong' }),
    ).rejects.toThrow('Invalid credentials')

    expect(store.user).toBeNull()
    expect(store.loading).toBe(false)
    expect(store.isAuthenticated()).toBe(false)
  })

  it('differentiates regular users from admins', async () => {
    const store = useAuthStore()
    store.user = readerUser

    expect(store.isAuthenticated()).toBe(true)
    expect(store.isAdmin()).toBe(false)
    expect(store.isVaultUnlocked()).toBe(false)
  })

  it('logs out and clears the user even if the request fails', async () => {
    const store = useAuthStore()
    store.user = adminUser
    vi.mocked(logout).mockRejectedValue(new Error('already signed out'))

    await expect(store.logout()).rejects.toThrow('already signed out')
    expect(store.user).toBeNull()
    expect(store.loading).toBe(false)
  })

  it('hydrates and marks the store initialized on fetch', async () => {
    const store = useAuthStore()

    await store.fetchCurrentUser()

    expect(store.user).toEqual(adminUser)
    expect(store.initialized).toBe(true)
    expect(store.loading).toBe(false)
  })

  it('clears the user and marks initialized when session hydration fails', async () => {
    const store = useAuthStore()
    store.user = adminUser
    vi.mocked(getCurrentUser).mockRejectedValue(new Error('Unauthorized'))

    await store.fetchCurrentUser()

    expect(store.user).toBeNull()
    expect(store.initialized).toBe(true)
    expect(store.loading).toBe(false)
  })

  it('recovers an account and clears any current session', async () => {
    const store = useAuthStore()
    store.user = adminUser

    const response = await store.recover({
      username: 'archivist',
      recovery_key: 'KEY',
      new_password: 'NewPassword123!',
    })

    expect(response).toEqual({ message: 'Recovered' })
    expect(recoverAccount).toHaveBeenCalledWith({
      username: 'archivist',
      recovery_key: 'KEY',
      new_password: 'NewPassword123!',
    })
    expect(store.user).toBeNull()
    expect(store.loading).toBe(false)
  })

  it('changes password and clears the session', async () => {
    const store = useAuthStore()
    store.user = adminUser

    const response = await store.changePassword({
      current_password: 'old',
      new_password: 'new-password',
    })

    expect(response).toEqual({ message: 'Changed' })
    expect(store.user).toBeNull()
    expect(store.initialized).toBe(true)
    expect(store.loading).toBe(false)
  })
})
