import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import SetupPage from '@/pages/SetupPage.vue'
import { ApiError } from '@/services/api'
import { getSetupStatus, setupAccount } from '@/services/setup.service'
import { resetSetupCache } from '@/router'
import { makeUserTestRouter } from './helpers'

vi.mock('@/services/setup.service', () => ({
  getSetupStatus: vi.fn(),
  setupAccount: vi.fn(),
}))

vi.mock('@/router', () => ({
  resetSetupCache: vi.fn(),
}))

describe('SetupPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(getSetupStatus).mockResolvedValue({ initialized: false })
    vi.mocked(setupAccount).mockResolvedValue({
      message: 'created',
      username: 'archivist',
      recovery_key: 'PES-RECOVERY-ONE-TIME-KEY',
    })
  })

  async function mountPage() {
    const router = makeUserTestRouter()
    await router.push('/setup')
    await router.isReady()
    const wrapper = mount(SetupPage, {
      global: { plugins: [router] },
    })
    await flushPromises()
    return { router, wrapper }
  }

  it('redirects to login when the instance is already initialized', async () => {
    vi.mocked(getSetupStatus).mockResolvedValue({ initialized: true })
    const { router, wrapper } = await mountPage()

    expect(router.currentRoute.value.path).toBe('/login')
    expect(resetSetupCache).toHaveBeenCalled()
    expect(wrapper.find('.recovery-step').exists()).toBe(false)
  })

  it('shows a connection error if setup status cannot be checked', async () => {
    vi.mocked(getSetupStatus).mockRejectedValue(new Error('network'))
    const { wrapper } = await mountPage()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Could not check system status',
    )
    expect(wrapper.find('form').exists()).toBe(true)
  })

  it('validates username, password length, and confirmation locally', async () => {
    const { wrapper } = await mountPage()
    const form = wrapper.find('form')

    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Enter an administrator username.',
    )
    expect(setupAccount).not.toHaveBeenCalled()

    await wrapper.find('#setup-username').setValue('archivist')
    await wrapper.find('#setup-password').setValue('short')
    await wrapper.find('#setup-confirm').setValue('short')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Password must be at least 8 characters.',
    )
    expect(setupAccount).not.toHaveBeenCalled()

    await wrapper.find('#setup-password').setValue('ArchivePass123!')
    await wrapper.find('#setup-confirm').setValue('DifferentPass123!')
    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Passwords do not match.',
    )
    expect(setupAccount).not.toHaveBeenCalled()
  })

  it('shows server errors from setup', async () => {
    vi.mocked(setupAccount).mockRejectedValue(
      new ApiError('Setup already completed', 409),
    )
    const { wrapper } = await mountPage()

    await wrapper.find('#setup-username').setValue('archivist')
    await wrapper.find('#setup-password').setValue('ArchivePass123!')
    await wrapper.find('#setup-confirm').setValue('ArchivePass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Setup already completed',
    )
    expect(wrapper.find('form').exists()).toBe(true)
  })

  it('creates the admin, shows the Recovery Key once, and clears it on continue', async () => {
    const { router, wrapper } = await mountPage()

    await wrapper.find('#setup-username').setValue(' archivist ')
    await wrapper.find('#setup-password').setValue('ArchivePass123!')
    await wrapper.find('#setup-confirm').setValue('ArchivePass123!')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(setupAccount).toHaveBeenCalledWith({
      username: 'archivist',
      password: 'ArchivePass123!',
    })
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.text()).toContain('PES-RECOVERY-ONE-TIME-KEY')
    expect(wrapper.text()).toContain('Shown once.')
    expect(resetSetupCache).toHaveBeenCalled()

    const continueButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Continue to sign in'))!
    expect(continueButton.attributes('disabled')).toBeDefined()

    await wrapper.find('input[type="checkbox"]').setValue(true)
    await continueButton.trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe('/login')
    expect(wrapper.text()).not.toContain('PES-RECOVERY-ONE-TIME-KEY')
  })
})
