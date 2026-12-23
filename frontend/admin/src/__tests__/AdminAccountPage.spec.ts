import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import AdminAccountPage from '@/pages/AdminAccountPage.vue'
import { useAuthStore } from '@/stores/auth'
import { makeAdminTestRouter } from './helpers'

const LayoutStub = {
  template: '<div><slot /></div>',
}

describe('AdminAccountPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.stubEnv('VITE_USER_APP_URL', 'https://pes.example')
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllEnvs()
  })

  async function mountPage() {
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
    await router.push('/account')
    await router.isReady()
    const wrapper = mount(AdminAccountPage, {
      global: {
        plugins: [router],
        stubs: { AdminLayout: LayoutStub },
      },
    })
    return { router, wrapper, authStore }
  }

  it('shows the admin session record and links recovery to the user site', async () => {
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Session & credentials')
    expect(wrapper.text()).toContain('archivist')
    expect(wrapper.text()).toContain('admin-1')
    expect(wrapper.text()).toContain('ADMIN')
    expect(wrapper.text()).toContain('ACTIVE')
    expect(wrapper.find('a').attributes('href')).toBe(
      'https://pes.example/recovery',
    )
  })

  it('validates the admin password form', async () => {
    const { wrapper, authStore } = await mountPage()
    const changePassword = vi
      .spyOn(authStore, 'changePassword')
      .mockResolvedValue({ message: 'Changed.' })
    const form = wrapper.find('form')

    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Enter your current password.',
    )

    await wrapper.find('#admin-current-password').setValue('OldPass123!')
    await wrapper.find('#admin-new-password').setValue('short')
    await wrapper.find('#admin-confirm-password').setValue('short')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'New password must be at least 8 characters.',
    )

    await wrapper.find('#admin-new-password').setValue('NewPass123!')
    await wrapper.find('#admin-confirm-password').setValue('OtherPass123!')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'New password confirmation does not match.',
    )

    await wrapper.find('#admin-new-password').setValue('OldPass123!')
    await wrapper.find('#admin-confirm-password').setValue('OldPass123!')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Choose a password different from your current password.',
    )
    expect(changePassword).not.toHaveBeenCalled()
  })

  it('changes the admin password and signs out to login', async () => {
    vi.useFakeTimers()
    const { router, wrapper, authStore } = await mountPage()
    vi.spyOn(authStore, 'changePassword').mockResolvedValue({
      message: 'Password changed. All sessions revoked.',
    })

    await wrapper.find('#admin-current-password').setValue('OldPass123!')
    await wrapper.find('#admin-new-password').setValue('NewPass123!')
    await wrapper.find('#admin-confirm-password').setValue('NewPass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(authStore.changePassword).toHaveBeenCalledWith({
      current_password: 'OldPass123!',
      new_password: 'NewPass123!',
    })
    expect(wrapper.find('[role="status"]').text()).toContain(
      'Password changed. All sessions revoked.',
    )
    expect(
      (wrapper.find('#admin-new-password').element as HTMLInputElement).value,
    ).toBe('')

    await vi.advanceTimersByTimeAsync(1800)
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/login')
  })

  it('shows failures and preserves the form state', async () => {
    const { wrapper, authStore } = await mountPage()
    vi.spyOn(authStore, 'changePassword').mockRejectedValue(
      new Error('Current password is incorrect'),
    )

    await wrapper.find('#admin-current-password').setValue('WrongPass123!')
    await wrapper.find('#admin-new-password').setValue('NewPass123!')
    await wrapper.find('#admin-confirm-password').setValue('NewPass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Current password is incorrect',
    )
    expect(
      (wrapper.find('#admin-new-password').element as HTMLInputElement).value,
    ).toBe('NewPass123!')
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
})
