import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import ActivatePage from '@/pages/ActivatePage.vue'
import {
  activateAccount,
  validateInvitation,
} from '@/services/auth.service'
import { resetSetupCache } from '@/router'
import { makeUserTestRouter } from './helpers'

vi.mock('@/services/auth.service', () => ({
  validateInvitation: vi.fn(),
  activateAccount: vi.fn(),
}))

vi.mock('@/router', () => ({
  resetSetupCache: vi.fn(),
}))

describe('ActivatePage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(validateInvitation).mockResolvedValue({
      valid: true,
      expires_at: '2026-12-31T00:00:00Z',
    })
    vi.mocked(activateAccount).mockResolvedValue({
      user_id: 'u2',
      username: 'reader',
      role: 'USER',
      status: 'ACTIVE',
      created_at: '2026-01-01T00:00:00Z',
      recovery_key: 'PES-NEW-RECOVERY-KEY',
    })
  })

  async function mountPage(path = '/activate') {
    const router = makeUserTestRouter()
    await router.push(path)
    await router.isReady()
    const wrapper = mount(ActivatePage, {
      global: { plugins: [router] },
    })
    await flushPromises()
    return { router, wrapper }
  }

  it('requires a token and validates it before showing the password form', async () => {
    const { wrapper } = await mountPage()

    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Enter your invitation token.',
    )
    expect(validateInvitation).not.toHaveBeenCalled()

    await wrapper.find('#activate-token').setValue('  invite-token-123  ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(validateInvitation).toHaveBeenCalledWith('invite-token-123')
    expect(wrapper.text()).toContain('Invitation valid.')
    expect(wrapper.find('#activate-password').exists()).toBe(true)
  })

  it('auto-validates a token passed in the query string', async () => {
    const { wrapper } = await mountPage('/activate?token=query-token')

    expect(validateInvitation).toHaveBeenCalledWith('query-token')
    expect(wrapper.find('#activate-password').exists()).toBe(true)
  })

  it('shows an error when the invitation token is invalid', async () => {
    vi.mocked(validateInvitation).mockRejectedValue(
      new Error('Invitation is not valid'),
    )
    const { wrapper } = await mountPage('/activate?token=bad-token')

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Invitation is not valid',
    )
    expect(wrapper.find('#activate-token').exists()).toBe(true)
  })

  it('validates the chosen password before activating', async () => {
    const { wrapper } = await mountPage('/activate?token=query-token')

    await wrapper.find('#activate-password').setValue('short')
    await wrapper.find('#activate-confirm').setValue('short')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Password must be at least 8 characters.',
    )

    await wrapper.find('#activate-password').setValue('ReaderPass789!')
    await wrapper.find('#activate-confirm').setValue('OtherPass789!')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Passwords do not match.',
    )
    expect(activateAccount).not.toHaveBeenCalled()
  })

  it('activates, shows the Recovery Key once, and clears it on continue', async () => {
    const { router, wrapper } = await mountPage('/activate?token=query-token')

    await wrapper.find('#activate-password').setValue('ReaderPass789!')
    await wrapper.find('#activate-confirm').setValue('ReaderPass789!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(activateAccount).toHaveBeenCalledWith({
      token: 'query-token',
      password: 'ReaderPass789!',
    })
    expect(resetSetupCache).toHaveBeenCalled()
    expect(wrapper.text()).toContain('PES-NEW-RECOVERY-KEY')
    expect(wrapper.text()).toContain('Shown once.')

    const continueButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Continue to sign in'))!
    await wrapper.find('input[type="checkbox"]').setValue(true)
    await continueButton.trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe('/login')
    expect(wrapper.text()).not.toContain('PES-NEW-RECOVERY-KEY')
  })

  it('surfaces activation failures', async () => {
    vi.mocked(activateAccount).mockRejectedValue(
      new Error('Invitation already redeemed'),
    )
    const { wrapper } = await mountPage('/activate?token=query-token')

    await wrapper.find('#activate-password').setValue('ReaderPass789!')
    await wrapper.find('#activate-confirm').setValue('ReaderPass789!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Invitation already redeemed',
    )
    expect(wrapper.find('#activate-password').exists()).toBe(true)
  })

  it('lets the user switch to a different token', async () => {
    const { wrapper } = await mountPage('/activate?token=query-token')

    const switchButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Use a different token'))!
    await switchButton.trigger('click')

    expect(wrapper.find('#activate-token').exists()).toBe(true)
    expect(
      (wrapper.find('#activate-token').element as HTMLTextAreaElement).value,
    ).toBe('query-token')
    expect(wrapper.find('#activate-password').exists()).toBe(false)
  })
})
