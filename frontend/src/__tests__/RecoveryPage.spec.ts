import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import RecoveryPage from '@/pages/RecoveryPage.vue'
import { useAuthStore } from '@/stores/auth'
import { makeUserTestRouter } from './helpers'

describe('RecoveryPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  async function mountPage() {
    const router = makeUserTestRouter()
    await router.push('/recovery')
    await router.isReady()
    const wrapper = mount(RecoveryPage, {
      global: { plugins: [router] },
    })
    const authStore = useAuthStore()
    return { router, wrapper, authStore }
  }

  async function fillForm(
    wrapper: Awaited<ReturnType<typeof mountPage>>['wrapper'],
  ) {
    await wrapper.find('#rec-username').setValue(' reader ')
    await wrapper.find('#rec-key').setValue(' PES-RECOVERY-KEY ')
    await wrapper.find('#rec-password').setValue('ReaderPass789!')
    await wrapper.find('#rec-confirm').setValue('ReaderPass789!')
  }

  it('validates password length and confirmation before calling the API', async () => {
    const { wrapper, authStore } = await mountPage()
    const recover = vi.spyOn(authStore, 'recover').mockResolvedValue({
      message: 'Recovered',
    })

    await wrapper.find('#rec-username').setValue('reader')
    await wrapper.find('#rec-key').setValue('KEY')
    await wrapper.find('#rec-password').setValue('short')
    await wrapper.find('#rec-confirm').setValue('short')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'New password must be at least 8 characters.',
    )

    await wrapper.find('#rec-password').setValue('ReaderPass789!')
    await wrapper.find('#rec-confirm').setValue('DifferentPass789!')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'New password confirmation does not match.',
    )
    expect(recover).not.toHaveBeenCalled()
  })

  it('recovers the account, clears secret inputs, and redirects to login', async () => {
    vi.useFakeTimers()
    const { router, wrapper, authStore } = await mountPage()
    const recover = vi.spyOn(authStore, 'recover').mockResolvedValue({
      message: 'Account recovered. Sign in with your new password.',
    })
    await fillForm(wrapper)

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(recover).toHaveBeenCalledWith({
      username: 'reader',
      recovery_key: 'PES-RECOVERY-KEY',
      new_password: 'ReaderPass789!',
    })
    expect(wrapper.find('[role="status"]').text()).toContain(
      'Account recovered. Sign in with your new password.',
    )
    expect(
      (wrapper.find('#rec-key').element as HTMLTextAreaElement).value,
    ).toBe('')
    expect(
      (wrapper.find('#rec-password').element as HTMLInputElement).value,
    ).toBe('')
    expect(router.currentRoute.value.path).toBe('/recovery')

    await vi.advanceTimersByTimeAsync(1400)
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/login')
  })

  it('shows recovery failures without clearing the entered key', async () => {
    const { router, wrapper, authStore } = await mountPage()
    vi.spyOn(authStore, 'recover').mockRejectedValue(
      new Error('Invalid recovery credentials'),
    )
    await fillForm(wrapper)

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Invalid recovery credentials',
    )
    expect(
      (wrapper.find('#rec-key').element as HTMLTextAreaElement).value,
    ).toBe(' PES-RECOVERY-KEY ')
    expect(router.currentRoute.value.path).toBe('/recovery')
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
})
