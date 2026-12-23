import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import ActivityPage from '@/pages/ActivityPage.vue'
import { listAudit } from '@/services/audit.service'
import { useAuthStore } from '@/stores/auth'
import type { AuditEvent, AuditPage } from '@/types/audit'
import { makeUserTestRouter } from './helpers'

vi.mock('@/services/audit.service', () => ({
  listAudit: vi.fn(),
}))

const LayoutStub = {
  template: '<div><slot /></div>',
}

function makeEvent(id: number, overrides: Partial<AuditEvent> = {}): AuditEvent {
  return {
    id,
    action: 'account.password_changed',
    actor_user_id: 'u1',
    target_user_id: 'u1',
    resource_type: 'user',
    resource_id: 'u1',
    details: { revoked_sessions: 2, status: 'ACTIVE' },
    created_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

function makePage(
  events: AuditEvent[],
  offset = 0,
  total = events.length,
): AuditPage {
  return { events, limit: 15, offset, total }
}

describe('ActivityPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    useAuthStore().user = {
      user_id: 'u1',
      username: 'reader',
      role: 'USER',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
      vault_unlocked: true,
    }
    vi.mocked(listAudit).mockResolvedValue(makePage([makeEvent(1)]))
  })

  async function mountPage() {
    const router = makeUserTestRouter()
    await router.push('/activity')
    await router.isReady()
    const wrapper = mount(ActivityPage, {
      global: {
        plugins: [router],
        stubs: { MainLayout: LayoutStub },
      },
    })
    await flushPromises()
    return { wrapper }
  }

  it('loads visible activity and shows the signed-in footer', async () => {
    const { wrapper } = await mountPage()

    expect(listAudit).toHaveBeenCalledWith(15, 0)
    expect(wrapper.text()).toContain('Account Password Changed')
    expect(wrapper.text()).toContain('account.password_changed')
    expect(wrapper.text()).toContain('user')
    expect(wrapper.text()).toContain('u1')
    expect(wrapper.find('.activity-foot').text()).toContain(
      'Signed in as reader (USER).',
    )
  })

  it('renders only scalar details in stable order', async () => {
    vi.mocked(listAudit).mockResolvedValue(
      makePage([
        makeEvent(2, {
          details: {
            username: 'reader',
            reason: 'rotation',
            status: 'PENDING',
            previous_status: 'ACTIVE',
            revoked_sessions: 3,
            enabled: true,
            nested: { secret: 'LEAK-ME' },
            items: ['LEAK-ME'],
            empty: null,
          },
        }),
      ]),
    )
    const { wrapper } = await mountPage()
    const detail = wrapper.find('.detail-list')

    expect(detail.text()).not.toContain('LEAK-ME')
    expect(detail.text()).not.toContain('nested')
    expect(detail.text()).not.toContain('items')
    expect(detail.text()).not.toContain('empty')
    const labels = detail.findAll('dt').map((term) => term.text())
    expect(labels).toEqual([
      'status',
      'previous status',
      'revoked sessions',
      'reason',
      'username',
      'enabled',
    ])
    expect(detail.text()).toContain('true')
    expect(detail.text()).toContain('3')
  })

  it('shows an em dash when there are no scalar details', async () => {
    vi.mocked(listAudit).mockResolvedValue(
      makePage([
        makeEvent(3, {
          resource_type: '',
          resource_id: '',
          details: { nested: { a: 1 } },
        }),
      ]),
    )
    const { wrapper } = await mountPage()
    const cells = wrapper.findAll('tbody tr td')

    expect(cells[2]?.text()).toBe('event')
    expect(cells[3]?.text()).toBe('—')
    expect(wrapper.find('.detail-list').exists()).toBe(false)
  })

  it('paginates through the 15-row ledger bounds', async () => {
    vi.mocked(listAudit).mockImplementation(async (_limit, offset = 0) =>
      makePage([makeEvent(offset + 1)], offset, 40),
    )
    const { wrapper } = await mountPage()
    const controls = () => wrapper.findAll('.pagination-controls button')
    const prev = () => controls()[0]!
    const next = () => controls()[1]!

    expect(wrapper.text()).toContain('Page 1 of 3 · 40 total')
    expect(prev().attributes('disabled')).toBeDefined()
    expect(next().attributes('disabled')).toBeUndefined()

    await next().trigger('click')
    await flushPromises()
    expect(listAudit).toHaveBeenLastCalledWith(15, 15)
    expect(wrapper.text()).toContain('Page 2 of 3')

    await next().trigger('click')
    await flushPromises()
    expect(listAudit).toHaveBeenLastCalledWith(15, 30)
    expect(wrapper.text()).toContain('Page 3 of 3')
    expect(next().attributes('disabled')).toBeDefined()

    await prev().trigger('click')
    await flushPromises()
    expect(listAudit).toHaveBeenLastCalledWith(15, 15)
    expect(wrapper.text()).toContain('Page 2 of 3')
  })

  it('shows empty, error, and refresh behaviors', async () => {
    vi.mocked(listAudit).mockResolvedValueOnce(makePage([]))
    const { wrapper } = await mountPage()
    expect(wrapper.text()).toContain('No events yet')

    vi.mocked(listAudit).mockRejectedValueOnce(new Error('Audit offline'))
    const refresh = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Refresh'))!
    await refresh.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Could not load activity')
    expect(wrapper.text()).toContain('Audit offline')

    vi.mocked(listAudit).mockResolvedValueOnce(makePage([makeEvent(9)]))
    await refresh.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('1 events')
    expect(wrapper.text()).toContain('account.password_changed')
  })
})
