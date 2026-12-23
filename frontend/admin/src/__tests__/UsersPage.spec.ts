import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import UsersPage from '@/pages/UsersPage.vue'
import { createUser, listUsers } from '@/services/admin.service'
import type { AdminUser } from '@/types/admin'
import { makeAdminTestRouter } from './helpers'

vi.mock('@/services/admin.service', () => ({
  createUser: vi.fn(),
  listUsers: vi.fn(),
}))

const LayoutStub = {
  template: '<div><slot /></div>',
}

function makeUser(index: number): AdminUser {
  return {
    id: `user-${index}`,
    username: `reader-${index}`,
    role: 'USER',
    status: 'PENDING',
    disabled_at: null,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

describe('UsersPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(listUsers).mockResolvedValue({
      users: [makeUser(1), makeUser(2)],
      limit: 20,
      offset: 0,
      total: 2,
    })
    vi.mocked(createUser).mockResolvedValue({
      id: 'user-new',
      username: 'new-reader',
      role: 'USER',
      status: 'PENDING',
      disabled_at: null,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })
  })

  async function mountPage() {
    const router = makeAdminTestRouter()
    await router.push('/users')
    await router.isReady()
    const wrapper = mount(UsersPage, {
      global: {
        plugins: [router],
        stubs: { AdminLayout: LayoutStub },
      },
    })
    await flushPromises()
    return { router, wrapper }
  }

  it('loads and displays the account ledger', async () => {
    const { wrapper } = await mountPage()

    expect(listUsers).toHaveBeenCalledWith(20, 0)
    expect(wrapper.text()).toContain('reader-1')
    expect(wrapper.text()).toContain('reader-2')
    expect(wrapper.text()).toContain('user-1')
    expect(wrapper.text()).toContain('Page 1 of 1 · 2 total')
    const links = wrapper.findAll('tbody a').map((link) => link.attributes('href'))
    expect(links).toEqual(['/users/user-1', '/users/user-2'])
  })

  it('paginates through bounded offsets', async () => {
    vi.mocked(listUsers).mockImplementation(async (_limit, offset = 0) => {
      const start = offset
      const users = Array.from({ length: offset >= 40 ? 5 : 20 }, (_, i) =>
        makeUser(start + i + 1),
      )
      return { users, limit: 20, offset, total: 45 }
    })
    const { wrapper } = await mountPage()
    const buttons = () => wrapper.findAll('.pagination button')
    const prev = () => buttons()[0]!
    const next = () => buttons()[1]!

    expect(wrapper.text()).toContain('Page 1 of 3 · 45 total')
    expect(prev().attributes('disabled')).toBeDefined()
    expect(next().attributes('disabled')).toBeUndefined()

    await next().trigger('click')
    await flushPromises()
    expect(listUsers).toHaveBeenLastCalledWith(20, 20)
    expect(wrapper.text()).toContain('Page 2 of 3 · 45 total')
    expect(prev().attributes('disabled')).toBeUndefined()

    await next().trigger('click')
    await flushPromises()
    expect(listUsers).toHaveBeenLastCalledWith(20, 40)
    expect(wrapper.text()).toContain('Page 3 of 3 · 45 total')
    expect(next().attributes('disabled')).toBeDefined()

    await prev().trigger('click')
    await flushPromises()
    expect(listUsers).toHaveBeenLastCalledWith(20, 20)
    expect(wrapper.text()).toContain('Page 2 of 3')
  })

  it('shows empty and error states', async () => {
    vi.mocked(listUsers).mockResolvedValueOnce({
      users: [],
      limit: 20,
      offset: 0,
      total: 0,
    })
    const { wrapper } = await mountPage()
    expect(wrapper.text()).toContain('No user accounts yet')

    vi.mocked(listUsers).mockRejectedValueOnce(new Error('Ledger unavailable'))
    const reload = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Refresh'))!
    await reload.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Could not load accounts')
    expect(wrapper.text()).toContain('Ledger unavailable')
  })

  it('validates and creates a pending account', async () => {
    const { wrapper } = await mountPage()

    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Enter a username for the new account.',
    )
    expect(createUser).not.toHaveBeenCalled()

    await wrapper.find('#new-username').setValue('  new-reader  ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(createUser).toHaveBeenCalledWith('new-reader')
    expect(wrapper.find('[role="status"]').text()).toContain('new-reader')
    expect(wrapper.find('[role="status"] a').attributes('href')).toBe(
      '/users/user-new',
    )
    expect(
      (wrapper.find('#new-username').element as HTMLInputElement).value,
    ).toBe('')
    expect(listUsers).toHaveBeenCalledTimes(2)
  })

  it('shows account creation failures', async () => {
    vi.mocked(createUser).mockRejectedValue(new Error('Username already exists'))
    const { wrapper } = await mountPage()

    await wrapper.find('#new-username').setValue('reader')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Username already exists',
    )
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
})
