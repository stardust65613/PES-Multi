import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import LoginPage from '@/pages/LoginPage.vue'
import { useAuthStore } from '@/stores/auth'
import { makeUserTestRouter } from './helpers'

describe('LoginPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  async function mountPage(initialPath = '/login') {
    const router = makeUserTestRouter()
    await router.push(initialPath)
    await router.isReady()
    const wrapper = mount(LoginPage, {
      global: { plugins: [router] },
    })
    const authStore = useAuthStore()
    return { router, wrapper, authStore }
  }

  it('submits trimmed credentials and redirects to a safe returnTo', async () => {
    const { router, wrapper, authStore } = await mountPage(
      '/login?returnTo=/files',
    )
    const login = vi.spyOn(authStore, 'login').mockResolvedValue(undefined)

    await wrapper.find('#username').setValue('  archivist  ')
    await wrapper.find('#password').setValue('ArchivePass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(login).toHaveBeenCalledWith({
      username: 'archivist',
      password: 'ArchivePass123!',
    })
    expect(router.currentRoute.value.fullPath).toBe('/files')
    expect(
      (wrapper.find('#password').element as HTMLInputElement).value,
    ).toBe('')
  })

  it.each(['//evil.example', 'https://evil.example', '/files'])(
    'rejects unsafe or uses default redirect target for %s',
    async (returnTo) => {
      const { router, wrapper, authStore } = await mountPage(
        `/login?returnTo=${encodeURIComponent(returnTo)}`,
      )
      vi.spyOn(authStore, 'login').mockResolvedValue(undefined)

      await wrapper.find('#username').setValue('archivist')
      await wrapper.find('#password').setValue('ArchivePass123!')
      await wrapper.find('form').trigger('submit')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe(
        returnTo === '/files' ? '/files' : '/',
      )
    },
  )

  it('shows server errors and re-enables the form', async () => {
    const { router, wrapper, authStore } = await mountPage()
    vi.spyOn(authStore, 'login').mockRejectedValue(
      new Error('Invalid username or password'),
    )

    await wrapper.find('#username').setValue('archivist')
    await wrapper.find('#password').setValue('wrong-password')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    const alert = wrapper.find('[role="alert"]')
    expect(alert.exists()).toBe(true)
    expect(alert.text()).toContain('Invalid username or password')
    expect(router.currentRoute.value.path).toBe('/login')
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.text()).toContain('Sign in')
  })

  it('links to recovery and invitation activation pages', async () => {
    const { wrapper } = await mountPage()
    const links = wrapper.findAll('a').map((link) => link.attributes('href'))

    expect(links).toContain('/recovery')
    expect(links).toContain('/activate')
  })
})
