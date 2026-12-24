import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import AdminLoginPage from '@/pages/AdminLoginPage.vue'
import { getSetupStatus } from '@/services/api'
import {
  getCurrentUser,
  login,
  logout,
} from '@/services/auth.service'
import type { AuthUser } from '@/types/auth'
import { makeAdminTestRouter } from './helpers'

vi.mock('@/services/api', () => ({
  getSetupStatus: vi.fn(),
}))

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

const regularUser: AuthUser = {
  user_id: 'user-1',
  username: 'reader',
  role: 'USER',
  status: 'ACTIVE',
  expires_at: '2026-12-31T00:00:00Z',
  vault_unlocked: true,
}

describe('AdminLoginPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(getSetupStatus).mockResolvedValue({ initialized: true })
    vi.mocked(login).mockResolvedValue({
      user_id: 'admin-1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
    })
    vi.mocked(getCurrentUser).mockResolvedValue(adminUser)
    vi.mocked(logout).mockResolvedValue()
  })

  async function mountPage(path = '/login') {
    const router = makeAdminTestRouter()
    await router.push(path)
    await router.isReady()
    const wrapper = mount(AdminLoginPage, {
      global: { plugins: [router] },
    })
    await flushPromises()
    return { router, wrapper }
  }

  it('shows setup guidance and blocks login when PES is uninitialized', async () => {
    vi.mocked(getSetupStatus).mockResolvedValueOnce({ initialized: false })
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('PES is not initialized yet.')
    expect(wrapper.find('form').exists()).toBe(false)
    const setupLink = wrapper
      .findAll('a')
      .find((link) => link.text().includes('Open initial setup'))!
    expect(setupLink.attributes('href')).toMatch(/\/setup$/)
  })

  it('can recheck initialization status', async () => {
    vi.mocked(getSetupStatus)
      .mockResolvedValueOnce({ initialized: false })
      .mockResolvedValueOnce({ initialized: true })
    const { wrapper } = await mountPage()
    expect(wrapper.find('form').exists()).toBe(false)

    const recheck = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Check again'))!
    await recheck.trigger('click')
    await flushPromises()

    expect(getSetupStatus).toHaveBeenCalledTimes(2)
    expect(wrapper.find('form').exists()).toBe(true)
  })

  it('allows login with a warning when setup status cannot be checked', async () => {
    vi.mocked(getSetupStatus).mockRejectedValue(new Error('offline'))
    const { wrapper } = await mountPage()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Could not reach the PES backend.',
    )
    expect(wrapper.find('form').exists()).toBe(true)
  })

  it('signs in an admin and redirects to a safe returnTo', async () => {
    const { router, wrapper } = await mountPage(
      '/login?returnTo=/users/user-1',
    )

    await wrapper.find('#admin-username').setValue(' archivist ')
    await wrapper.find('#admin-password').setValue('ArchivePass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(login).toHaveBeenCalledWith({
      username: 'archivist',
      password: 'ArchivePass123!',
    })
    expect(getCurrentUser).toHaveBeenCalled()
    expect(router.currentRoute.value.fullPath).toBe('/users/user-1')
    expect(
      (wrapper.find('#admin-password').element as HTMLInputElement).value,
    ).toBe('')
  })

  it('ignores unsafe returnTo values', async () => {
    const { router, wrapper } = await mountPage(
      '/login?returnTo=//evil.example',
    )

    await wrapper.find('#admin-username').setValue('archivist')
    await wrapper.find('#admin-password').setValue('ArchivePass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe('/')
  })

  it('rejects non-admin accounts, signs them out, and explains why', async () => {
    vi.mocked(getCurrentUser).mockResolvedValue(regularUser)
    const { router, wrapper } = await mountPage()

    await wrapper.find('#admin-username').setValue('reader')
    await wrapper.find('#admin-password').setValue('ReaderPass789!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(logout).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.path).toBe('/login')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'This site is for administrators only.',
    )
    expect(wrapper.text()).toContain('Administrator access is required')
  })

  it('shows credential errors from the backend', async () => {
    vi.mocked(login).mockRejectedValue(new Error('Invalid credentials'))
    const { router, wrapper } = await mountPage()

    await wrapper.find('#admin-username').setValue('archivist')
    await wrapper.find('#admin-password').setValue('wrong')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Invalid credentials',
    )
    expect(router.currentRoute.value.path).toBe('/login')
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })

  it('explains admin-required redirects and links to the user site', async () => {
    const { wrapper } = await mountPage('/login?reason=admin-required')

    expect(wrapper.text()).toContain('Administrator access is required')
    expect(wrapper.findAll('a').some((a) => a.text() === 'User site sign in')).toBe(true)
    expect(wrapper.findAll('a').some((a) => a.text() === 'Recover with a Recovery Key')).toBe(true)
  })
})
