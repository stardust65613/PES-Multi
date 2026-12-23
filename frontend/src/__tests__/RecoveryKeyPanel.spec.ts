import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import RecoveryKeyPanel from '@/components/RecoveryKeyPanel.vue'

const RECOVERY_KEY = 'PES-RECOVERY-SECRET-KEY-1234'

describe('RecoveryKeyPanel', () => {
  const writeText = vi.fn()

  beforeEach(() => {
    writeText.mockReset()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
  })

  function mountPanel() {
    return mount(RecoveryKeyPanel, {
      props: {
        recoveryKey: RECOVERY_KEY,
        message: 'Administrator account created.',
      },
    })
  }

  it('shows the one-time key and warns that it is displayed once', () => {
    const wrapper = mountPanel()

    expect(wrapper.text()).toContain('Shown once.')
    expect(wrapper.text()).toContain(RECOVERY_KEY)
    expect(wrapper.find('#recovery-key-output').attributes('role')).toBe(
      'textbox',
    )
  })

  it('keeps continue disabled until the saved confirmation is checked', async () => {
    const wrapper = mountPanel()
    const continueButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Continue to sign in'))!

    expect(continueButton.attributes('disabled')).toBeDefined()

    await wrapper.find('input[type="checkbox"]').setValue(true)

    expect(continueButton.attributes('disabled')).toBeUndefined()
    await continueButton.trigger('click')
    expect(wrapper.emitted('continue')).toHaveLength(1)
  })

  it('copies the key and shows confirmation feedback', async () => {
    writeText.mockResolvedValue(undefined)
    const wrapper = mountPanel()
    const copyButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Copy Recovery Key'))!

    await copyButton.trigger('click')

    expect(writeText).toHaveBeenCalledWith(RECOVERY_KEY)
    expect(wrapper.text()).toContain('Copied')
  })

  it('reports clipboard failures and emits an error', async () => {
    writeText.mockRejectedValue(new Error('clipboard denied'))
    const wrapper = mountPanel()
    const copyButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Copy Recovery Key'))!

    await copyButton.trigger('click')

    expect(wrapper.text()).toContain(
      'Copy failed. Select the Recovery Key above and copy it manually.',
    )
    expect(wrapper.emitted('error')?.[0]).toEqual([
      'Copy failed. Select the Recovery Key above and copy it manually.',
    ])
    expect(wrapper.text()).not.toContain('Copied')
  })
})
