import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import MainLayout from '@/layouts/MainLayout.vue'
import { useAuthStore } from '@/stores/auth'
import { makeUserTestRouter } from './helpers'

describe('MainLayout', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.stubEnv('VITE_ADMIN_URL', 'https://admin.example.test')
  })

  afterEach(() => {
    vi.unstubAllEnvs()
  })

  async function mountLayout(role: 'ADMIN' | 'USER', unlocked = true) {
    const authStore = useAuthStore()
    authStore.user = {
      user_id: 'u1',
      username: role === 'ADMIN' ? 'archivist' : 'reader',
      role,
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
      vault_unlocked: unlocked,
    }
    const router = makeUserTestRouter()
    await router.push('/')
    await router.isReady()
    const wrapper = mount(MainLayout, {
      global: { plugins: [router] },
      slots: { default: '<p>Child view</p>' },
    })
    return { router, wrapper, authStore }
  }

  it('shows user details, navigation, and Admin link for unlocked admins', async () => {
    const { wrapper } = await mountLayout('ADMIN', true)

    expect(wrapper.text()).toContain('archivist')
    expect(wrapper.text()).toContain('ADMIN')
    expect(wrapper.text()).toContain('ACTIVE')
    expect(wrapper.text()).toContain('Child view')
    expect(wrapper.find('.vault-banner').exists()).toBe(false)
    expect(wrapper.find('.admin-link').attributes('href')).toBe(
      'https://admin.example.test',
    )
    expect(wrapper.findAll('nav a')).toHaveLength(5)
  })

  it('hides the Admin link for users and warns when the Vault is locked', async () => {
    const { wrapper } = await mountLayout('USER', false)

    expect(wrapper.find('.admin-link').exists()).toBe(false)
    expect(wrapper.find('.vault-banner').text()).toContain('Vault is locked')
    expect(wrapper.text()).toContain('Locked')
    expect(wrapper.text()).toContain('reader')
  })

  it('opens and closes the mobile navigation drawer', async () => {
    const { wrapper } = await mountLayout('USER', true)
    const sidebar = wrapper.find('.sidebar')

    expect(sidebar.classes()).not.toContain('open')
    await wrapper.find('button[aria-label="Open navigation"]').trigger('click')
    expect(sidebar.classes()).toContain('open')
    expect(wrapper.find('.nav-scrim').exists()).toBe(true)

    await wrapper.find('button[aria-label="Close navigation"]').trigger('click')
    expect(sidebar.classes()).not.toContain('open')
    expect(wrapper.find('.nav-scrim').exists()).toBe(false)
  })

  it('signs out and redirects to login even if the logout request fails', async () => {
    const { router, wrapper, authStore } = await mountLayout('ADMIN', true)
    const logout = vi
      .spyOn(authStore, 'logout')
      .mockRejectedValue(new Error('network'))

    const signOutButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Sign out'))!
    await signOutButton.trigger('click')
    await flushPromises()

    expect(logout).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.path).toBe('/login')
  })
})
