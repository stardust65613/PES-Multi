import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import AdminLayout from '@/layouts/AdminLayout.vue'
import { useAuthStore } from '@/stores/auth'
import { makeAdminTestRouter } from './helpers'

describe('AdminLayout', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.stubEnv('VITE_USER_APP_URL', 'https://pes.example')
  })

  afterEach(() => {
    vi.unstubAllEnvs()
  })

  async function mountLayout(path = '/users') {
    const authStore = useAuthStore()
    authStore.user = {
      user_id: 'admin-1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
      vault_unlocked: true,
    }
    const router = makeAdminTestRouter()
    await router.push(path)
    await router.isReady()
    const wrapper = mount(AdminLayout, {
      global: { plugins: [router] },
      slots: { default: '<p>Admin child view</p>' },
    })
    return { router, wrapper, authStore }
  }

  it('renders the dark rail, admin nav, scope note, and user-site link', async () => {
    const { wrapper } = await mountLayout('/users')

    expect(wrapper.find('.topbar-section').text()).toBe('Accounts')
    expect(wrapper.text()).toContain('Admin ledger')
    expect(wrapper.text()).toContain('Governance scope')
    expect(wrapper.text()).toContain('Files and Vault keys are never')
    expect(wrapper.text()).toContain('Admin child view')
    expect(wrapper.text()).toContain('archivist')
    const navLinks = wrapper
      .findAll('.rail-nav a')
      .map((link) => link.attributes('href'))
    expect(navLinks).toEqual(['/', '/users', '/audit', '/account'])
    expect(wrapper.find('a.rail-user-link').attributes('href')).toBe(
      'https://pes.example/',
    )
  })

  it('labels account detail routes and opens/closes the mobile rail', async () => {
    const { wrapper } = await mountLayout('/users/u2')
    expect(wrapper.find('.topbar-section').text()).toBe('Account record')
    const rail = wrapper.find('.rail')
    expect(rail.classes()).not.toContain('open')

    await wrapper.find('button[aria-label="Open navigation"]').trigger('click')
    expect(rail.classes()).toContain('open')
    expect(wrapper.find('.rail-scrim').exists()).toBe(true)

    await wrapper.find('button[aria-label="Close navigation"]').trigger('click')
    expect(rail.classes()).not.toContain('open')
    expect(wrapper.find('.rail-scrim').exists()).toBe(false)
  })

  it('signs out and returns to login even when the request fails', async () => {
    const { router, wrapper, authStore } = await mountLayout()
    const logout = vi.spyOn(authStore, 'logout').mockRejectedValue(new Error('offline'))

    await wrapper.find('.logout-btn').trigger('click')
    await flushPromises()

    expect(logout).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.path).toBe('/login')
  })
})
