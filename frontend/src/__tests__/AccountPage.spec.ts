import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import AccountPage from '@/pages/AccountPage.vue'
import { useAuthStore } from '@/stores/auth'
import { makeUserTestRouter } from './helpers'

const MainLayoutStub = {
  template: '<div><slot /></div>',
}

describe('AccountPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  async function mountPage(unlocked = true) {
    const authStore = useAuthStore()
    authStore.user = {
      user_id: 'u1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
      vault_unlocked: unlocked,
    }
    const router = makeUserTestRouter()
    await router.push('/account')
    await router.isReady()
    const wrapper = mount(AccountPage, {
      global: {
        plugins: [router],
        stubs: { MainLayout: MainLayoutStub },
      },
    })
    return { router, wrapper, authStore }
  }

  it('shows the current session record and Vault state', async () => {
    const { wrapper } = await mountPage(false)

    expect(wrapper.text()).toContain('Account & session')
    expect(wrapper.text()).toContain('archivist')
    expect(wrapper.text()).toContain('u1')
    expect(wrapper.text()).toContain('Locked')
    expect(wrapper.text()).toContain('ADMIN')
    expect(wrapper.text()).toContain('ACTIVE')
    expect(wrapper.find('a[href="/recovery"]').exists()).toBe(true)
  })

  it('validates the password change form before calling the store', async () => {
    const { wrapper, authStore } = await mountPage()
    const changePassword = vi
      .spyOn(authStore, 'changePassword')
      .mockResolvedValue({ message: 'Password changed.' })
    const form = wrapper.find('form')

    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Enter your current password.',
    )

    await wrapper.find('#current-password').setValue('OldPass123!')
    await wrapper.find('#new-password').setValue('short')
    await wrapper.find('#confirm-new-password').setValue('short')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'New password must be at least 8 characters.',
    )

    await wrapper.find('#new-password').setValue('NewPass123!')
    await wrapper.find('#confirm-new-password').setValue('Different123!')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'New password confirmation does not match.',
    )

    await wrapper.find('#new-password').setValue('OldPass123!')
    await wrapper.find('#confirm-new-password').setValue('OldPass123!')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Choose a password different from your current password.',
    )
    expect(changePassword).not.toHaveBeenCalled()
  })

  it('changes the password, clears the form, and redirects to login', async () => {
    vi.useFakeTimers()
    const { router, wrapper, authStore } = await mountPage()
    vi.spyOn(authStore, 'changePassword').mockResolvedValue({
      message: 'Password changed. Sign in again.',
    })

    await wrapper.find('#current-password').setValue('OldPass123!')
    await wrapper.find('#new-password').setValue('NewPass123!')
    await wrapper.find('#confirm-new-password').setValue('NewPass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(authStore.changePassword).toHaveBeenCalledWith({
      current_password: 'OldPass123!',
      new_password: 'NewPass123!',
    })
    expect(wrapper.find('[role="status"]').text()).toContain(
      'Password changed. Sign in again.',
    )
    expect(
      (wrapper.find('#current-password').element as HTMLInputElement).value,
    ).toBe('')
    expect(
      (wrapper.find('#new-password').element as HTMLInputElement).value,
    ).toBe('')

    await vi.advanceTimersByTimeAsync(1800)
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/login')
  })

  it('shows password change failures and keeps the entered passwords', async () => {
    const { wrapper, authStore } = await mountPage()
    vi.spyOn(authStore, 'changePassword').mockRejectedValue(
      new Error('Current password is incorrect'),
    )

    await wrapper.find('#current-password').setValue('WrongPass123!')
    await wrapper.find('#new-password').setValue('NewPass123!')
    await wrapper.find('#confirm-new-password').setValue('NewPass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Current password is incorrect',
    )
    expect(
      (wrapper.find('#new-password').element as HTMLInputElement).value,
    ).toBe('NewPass123!')
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
})
