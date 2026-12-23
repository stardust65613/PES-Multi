import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import AdminOverviewPage from '@/pages/AdminOverviewPage.vue'
import { checkHealth } from '@/services/api'
import { listUsers } from '@/services/admin.service'
import { listAudit } from '@/services/audit.service'
import { useAuthStore } from '@/stores/auth'
import type { AdminUser } from '@/types/admin'
import type { AuditPage } from '@/types/admin'
import { makeAdminTestRouter } from './helpers'

vi.mock('@/services/api', () => ({
  checkHealth: vi.fn(),
}))

vi.mock('@/services/admin.service', () => ({
  listUsers: vi.fn(),
}))

vi.mock('@/services/audit.service', () => ({
  listAudit: vi.fn(),
}))

const LayoutStub = {
  template: '<div><slot /></div>',
}

const user: AdminUser = {
  id: 'u2',
  username: 'reader',
  role: 'USER',
  status: 'PENDING',
  disabled_at: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const auditPage: AuditPage = {
  events: [
    {
      id: 1,
      action: 'user.created',
      actor_user_id: 'admin-1',
      target_user_id: 'u2',
      resource_type: 'user',
      resource_id: 'u2',
      details: { status: 'PENDING' },
      created_at: '2026-01-01T00:00:00Z',
    },
  ],
  limit: 6,
  offset: 0,
  total: 12,
}

describe('AdminOverviewPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    useAuthStore().user = {
      user_id: 'admin-1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
      vault_unlocked: true,
    }
    vi.mocked(checkHealth).mockResolvedValue({ status: 'ok' })
    vi.mocked(listUsers).mockResolvedValue({
      users: [user],
      limit: 6,
      offset: 0,
      total: 4,
    })
    vi.mocked(listAudit).mockResolvedValue(auditPage)
  })

  async function mountPage() {
    const router = makeAdminTestRouter()
    await router.push('/')
    await router.isReady()
    const wrapper = mount(AdminOverviewPage, {
      global: {
        plugins: [router],
        stubs: { AdminLayout: LayoutStub },
      },
    })
    await flushPromises()
    return { wrapper }
  }

  it('loads health, latest accounts, and latest audit entries', async () => {
    const { wrapper } = await mountPage()

    expect(checkHealth).toHaveBeenCalledTimes(1)
    expect(listUsers).toHaveBeenCalledWith(6, 0)
    expect(listAudit).toHaveBeenCalledWith(6, 0)
    expect(wrapper.text()).toContain('Signed in as archivist')
    expect(wrapper.text()).toContain('Healthy')
    expect(wrapper.text()).toContain('reader')
    expect(wrapper.text()).toContain('PENDING')
    expect(wrapper.text()).toContain('User Created')
    expect(wrapper.find('a[href="/users/u2"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('4')
    expect(wrapper.text()).toContain('12')
  })

  it('shows an unreachable backend and account/audit failures independently', async () => {
    vi.mocked(checkHealth).mockRejectedValue(new Error('connection refused'))
    vi.mocked(listUsers).mockRejectedValue(new Error('Users table locked'))
    vi.mocked(listAudit).mockRejectedValue(new Error('Audit table locked'))
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Unreachable')
    expect(wrapper.text()).toContain('connection refused')
    expect(wrapper.text()).toContain('Could not load accounts')
    expect(wrapper.text()).toContain('Users table locked')
    expect(wrapper.text()).toContain('Could not load audit')
    expect(wrapper.text()).toContain('Audit table locked')
  })

  it('handles non-ok health responses and empty ledgers', async () => {
    vi.mocked(checkHealth).mockResolvedValue({ status: 'degraded' })
    vi.mocked(listUsers).mockResolvedValue({
      users: [],
      limit: 6,
      offset: 0,
      total: 0,
    })
    vi.mocked(listAudit).mockResolvedValue({
      events: [],
      limit: 6,
      offset: 0,
      total: 0,
    })
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Unreachable')
    expect(wrapper.text()).toContain('Unexpected health response.')
    expect(wrapper.text()).toContain('No accounts found')
    expect(wrapper.text()).toContain('No audit entries yet')
  })
})
