import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import UserDetailPage from '@/pages/UserDetailPage.vue'
import { ApiError } from '@/services/api'
import {
  createInvitation,
  getUser,
  listUserInvitations,
  revokeInvitation,
  revokeUserSessions,
  updateUserStatus,
} from '@/services/admin.service'
import type {
  AdminUser,
  AdminUserStatusResult,
  Invitation,
} from '@/types/admin'
import { makeAdminTestRouter } from './helpers'

vi.mock('@/services/admin.service', () => ({
  createInvitation: vi.fn(),
  getUser: vi.fn(),
  listUserInvitations: vi.fn(),
  revokeInvitation: vi.fn(),
  revokeUserSessions: vi.fn(),
  updateUserStatus: vi.fn(),
}))

const LayoutStub = {
  template: '<div><slot /></div>',
}

const pendingUser: AdminUser = {
  id: 'u1',
  username: 'reader',
  role: 'USER',
  status: 'PENDING',
  disabled_at: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const activeUser: AdminUser = {
  ...pendingUser,
  status: 'ACTIVE',
}

const disabledUser: AdminUser = {
  ...pendingUser,
  status: 'DISABLED',
  disabled_at: '2026-02-01T00:00:00Z',
}

const adminTarget: AdminUser = {
  ...activeUser,
  id: 'admin-1',
  username: 'archivist',
  role: 'ADMIN',
}

function makeInvitation(
  id: string,
  overrides: Partial<Invitation> = {},
): Invitation {
  return {
    id,
    user_id: 'u1',
    created_by: 'admin-1',
    expires_at: '2099-01-01T00:00:00Z',
    redeemed_at: null,
    revoked_at: null,
    created_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

const createdToken = 'PES-INVITATION-TOKEN-SECRET-123'

describe('UserDetailPage', () => {
  const writeText = vi.fn()
  const confirm = vi.fn()

  beforeEach(() => {
    setActivePinia(createPinia())
    writeText.mockReset()
    confirm.mockReset()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
    vi.spyOn(window, 'confirm').mockImplementation(() => confirm())
    vi.mocked(getUser).mockResolvedValue(pendingUser)
    vi.mocked(listUserInvitations).mockResolvedValue([])
    vi.mocked(createInvitation).mockImplementation(async () => ({
      ...makeInvitation('inv-new'),
      token: createdToken,
    }))
    vi.mocked(revokeInvitation).mockImplementation(async (id) =>
      makeInvitation(id, { revoked_at: '2026-02-01T00:00:00Z' }),
    )
    vi.mocked(updateUserStatus).mockImplementation(
      async (_id, status): Promise<AdminUserStatusResult> => ({
        ...pendingUser,
        status,
        revoked_sessions: 2,
      }),
    )
    vi.mocked(revokeUserSessions).mockResolvedValue({
      user_id: 'u1',
      revoked_sessions: 3,
    })
  })

  async function mountPage() {
    const router = makeAdminTestRouter()
    await router.push('/users/u1')
    await router.isReady()
    const wrapper = mount(UserDetailPage, {
      global: {
        plugins: [router],
        stubs: { AdminLayout: LayoutStub },
      },
    })
    await flushPromises()
    return { router, wrapper }
  }

  function findButton(
    wrapper: Awaited<ReturnType<typeof mountPage>>['wrapper'],
    label: string,
  ) {
    return wrapper.findAll('button').find((button) =>
      button.text().includes(label),
    )
  }

  function findExactButton(
    wrapper: Awaited<ReturnType<typeof mountPage>>['wrapper'],
    label: string,
  ) {
    return wrapper
      .findAll('button')
      .find((button) => button.text().trim() === label)
  }

  it('loads and displays the account record', async () => {
    const { wrapper } = await mountPage()

    expect(getUser).toHaveBeenCalledWith('u1')
    expect(listUserInvitations).toHaveBeenCalledWith('u1')
    expect(wrapper.find('h1').text()).toBe('reader')
    expect(wrapper.text()).toContain('u1')
    expect(wrapper.text()).toContain('PENDING')
    expect(wrapper.find('form').exists()).toBe(false)
  })

  it('shows a not-found state for missing accounts', async () => {
    vi.mocked(getUser).mockRejectedValue(new ApiError('missing', 404))
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Account not found')
    expect(wrapper.find('a[href="/users"]').exists()).toBe(true)
  })

  it('shows load errors and retries', async () => {
    vi.mocked(getUser).mockRejectedValueOnce(new Error('Database offline'))
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Could not load account')
    expect(wrapper.text()).toContain('Database offline')

    const retry = findButton(wrapper, 'Try again')!
    vi.mocked(getUser).mockResolvedValueOnce(activeUser)
    await retry.trigger('click')
    await flushPromises()

    expect(wrapper.find('h1').text()).toBe('reader')
    expect(wrapper.text()).toContain('ACTIVE')
  })

  it('issues one invitation token, copies it, dismisses it, and revokes it', async () => {
    const outstanding = makeInvitation('inv-new')
    vi.mocked(listUserInvitations)
      .mockResolvedValueOnce([])
      .mockResolvedValue([outstanding])
    writeText.mockResolvedValue(undefined)
    confirm.mockReturnValue(true)
    const { wrapper } = await mountPage()

    const issueButton = findButton(wrapper, 'Issue invitation')!
    expect(issueButton.attributes('disabled')).toBeUndefined()
    await issueButton.trigger('click')
    await flushPromises()

    expect(createInvitation).toHaveBeenCalledWith('u1')
    expect(wrapper.text()).toContain(createdToken)
    expect(wrapper.find('#invitation-token-output').text()).toBe(createdToken)
    expect(wrapper.text()).toContain('Shown once')
    expect(wrapper.text()).toContain('Copy this token now.')
    expect(
      findButton(wrapper, 'Issue invitation')!.attributes('disabled'),
    ).toBeDefined()

    await findButton(wrapper, 'Copy token')!.trigger('click')
    expect(writeText).toHaveBeenCalledWith(createdToken)
    expect(wrapper.text()).toContain('Copied')

    await findButton(wrapper, 'I have saved this token')!.trigger('click')
    expect(wrapper.find('#invitation-token-output').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(createdToken)

    const revokeButton = findExactButton(wrapper, 'Revoke')!
    await revokeButton.trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalled()
    expect(revokeInvitation).toHaveBeenCalledWith('inv-new')
    expect(wrapper.text()).toContain('Revoked')
    expect(wrapper.text()).toContain('Invitation revoked.')
    expect(
      findButton(wrapper, 'Issue invitation')!.attributes('disabled'),
    ).toBeUndefined()
  })

  it('keeps the token visible when clipboard copying fails', async () => {
    writeText.mockRejectedValue(new Error('denied'))
    const { wrapper } = await mountPage()

    await findButton(wrapper, 'Issue invitation')!.trigger('click')
    await flushPromises()
    await findButton(wrapper, 'Copy token')!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Copy failed. Select the token above and copy it manually.',
    )
    expect(wrapper.find('#invitation-token-output').text()).toBe(createdToken)
  })

  it('renders each invitation state and only offers revoke on open invitations', async () => {
    vi.mocked(listUserInvitations).mockResolvedValue([
      makeInvitation('inv-open'),
      makeInvitation('inv-redeemed', {
        redeemed_at: '2026-02-01T00:00:00Z',
      }),
      makeInvitation('inv-revoked', {
        revoked_at: '2026-02-02T00:00:00Z',
      }),
      makeInvitation('inv-expired', {
        expires_at: '2020-01-01T00:00:00Z',
      }),
    ])
    const { wrapper } = await mountPage()

    for (const label of ['Outstanding', 'Redeemed', 'Revoked', 'Expired']) {
      expect(wrapper.text()).toContain(label)
    }
    const revokeButtons = wrapper
      .findAll('button')
      .filter((button) => button.text().trim() === 'Revoke')
    expect(revokeButtons).toHaveLength(2)
    expect(
      findButton(wrapper, 'Issue invitation')!.attributes('disabled'),
    ).toBeDefined()
    expect(wrapper.text()).toContain('An outstanding invitation already exists.')
  })

  it('does not revoke an invitation or change status when confirmation is cancelled', async () => {
    confirm.mockReturnValue(false)
    vi.mocked(listUserInvitations).mockResolvedValue([
      makeInvitation('inv-open'),
    ])
    const { wrapper } = await mountPage()

    await findExactButton(wrapper, 'Revoke')!.trigger('click')
    await findButton(wrapper, 'Disable account')!.trigger('click')

    expect(confirm).toHaveBeenCalledTimes(2)
    expect(revokeInvitation).not.toHaveBeenCalled()
    expect(updateUserStatus).not.toHaveBeenCalled()
  })

  it('disables an account, revokes its sessions, and shows success feedback', async () => {
    confirm.mockReturnValue(true)
    vi.mocked(listUserInvitations).mockResolvedValue([
      makeInvitation('inv-open'),
    ])
    vi.mocked(updateUserStatus).mockResolvedValue({
      ...disabledUser,
      revoked_sessions: 2,
    })
    const { wrapper } = await mountPage()

    const disableButton = findButton(wrapper, 'Disable account')!
    expect(disableButton.classes()).toContain('btn-outline-danger')
    await disableButton.trigger('click')
    await flushPromises()

    expect(updateUserStatus).toHaveBeenCalledWith('u1', 'DISABLED')
    expect(wrapper.find('[role="status"]').text()).toContain(
      'Account disabled. 2 session(s) revoked.',
    )
    expect(wrapper.text()).toContain('DISABLED')
    expect(findButton(wrapper, 'Enable account')).toBeDefined()
  })

  it('re-enables a disabled account and reports the restored status', async () => {
    confirm.mockReturnValue(true)
    vi.mocked(getUser).mockResolvedValue(disabledUser)
    vi.mocked(updateUserStatus).mockResolvedValue({
      ...pendingUser,
      revoked_sessions: 0,
    })
    const { wrapper } = await mountPage()

    const enableButton = findButton(wrapper, 'Enable account')!
    await enableButton.trigger('click')
    await flushPromises()

    expect(updateUserStatus).toHaveBeenCalledWith('u1', 'ACTIVE')
    expect(wrapper.find('[role="status"]').text()).toContain(
      'Account enabled as PENDING. 0 session(s) revoked.',
    )
  })

  it('revokes all sessions for a user and refreshes the account', async () => {
    confirm.mockReturnValue(true)
    vi.mocked(getUser)
      .mockResolvedValueOnce(activeUser)
      .mockResolvedValueOnce(activeUser)
    const { wrapper } = await mountPage()

    await findButton(wrapper, 'Revoke all sessions')!.trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalled()
    expect(revokeUserSessions).toHaveBeenCalledWith('u1')
    expect(wrapper.find('[role="status"]').text()).toContain(
      '3 session(s) revoked for reader.',
    )
    expect(getUser).toHaveBeenCalledTimes(2)
  })

  it('locks hidden fields away from the Bootstrap Admin account', async () => {
    vi.mocked(getUser).mockResolvedValue(adminTarget)
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Bootstrap Admin account.')
    expect(wrapper.text()).toContain('ADMIN')
    expect(wrapper.text()).not.toContain('Issue invitation')
    expect(wrapper.text()).not.toContain('Disable account')
    expect(wrapper.text()).not.toContain('Revoke all sessions')
    expect(wrapper.find('.invitations-panel').exists()).toBe(false)
  })

  it('surfaces status-change and invitation errors', async () => {
    confirm.mockReturnValue(true)
    vi.mocked(updateUserStatus).mockRejectedValue(
      new Error('Account cannot be disabled'),
    )
    vi.mocked(createInvitation).mockRejectedValue(
      new Error('Invitation limit reached'),
    )
    const { wrapper } = await mountPage()

    await findButton(wrapper, 'Disable account')!.trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Account cannot be disabled',
    )

    await findButton(wrapper, 'Issue invitation')!.trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Invitation limit reached',
    )
  })
})
