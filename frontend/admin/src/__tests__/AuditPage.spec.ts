import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import AuditPage from '@/pages/AuditPage.vue'
import { listAudit } from '@/services/audit.service'
import type { AuditEvent, AuditPage as AuditPageData } from '@/types/admin'
import { makeAdminTestRouter } from './helpers'

vi.mock('@/services/audit.service', () => ({
  listAudit: vi.fn(),
}))

const LayoutStub = {
  template: '<div><slot /></div>',
}

function makeEvent(id: number, overrides: Partial<AuditEvent> = {}): AuditEvent {
  return {
    id,
    action: 'account.status_changed',
    actor_user_id: 'admin-1',
    target_user_id: 'user-1',
    resource_type: 'user',
    resource_id: 'user-1',
    details: { status: 'DISABLED', previous_status: 'ACTIVE' },
    created_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

function makePage(
  events: AuditEvent[],
  offset = 0,
  total = events.length,
): AuditPageData {
  return { events, limit: 20, offset, total }
}

describe('AuditPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(listAudit).mockResolvedValue(makePage([makeEvent(1)]))
  })

  async function mountPage() {
    const router = makeAdminTestRouter()
    await router.push('/audit')
    await router.isReady()
    const wrapper = mount(AuditPage, {
      global: {
        plugins: [router],
        stubs: { AdminLayout: LayoutStub },
      },
    })
    await flushPromises()
    return { wrapper }
  }

  it('loads and renders audit events with readable labels', async () => {
    const { wrapper } = await mountPage()

    expect(listAudit).toHaveBeenCalledWith(20, 0)
    expect(wrapper.text()).toContain('Account Status Changed')
    expect(wrapper.text()).toContain('account.status_changed')
    expect(wrapper.text()).toContain('admin-1')
    expect(wrapper.text()).toContain('user-1')
    expect(wrapper.text()).toContain('DISABLED')
    expect(wrapper.text()).toContain('Page 1 of 1 · 1 total')
  })

  it('renders only scalar detail values and ignores nested or null metadata', async () => {
    vi.mocked(listAudit).mockResolvedValue(
      makePage([
        makeEvent(2, {
          details: {
            status: 'PENDING',
            revoked_sessions: 4,
            flag: true,
            nested_field: { leak: 'LEAK-ME' },
            list_field: ['LEAK-ME'],
            null_field: null,
          },
        }),
      ]),
    )
    const { wrapper } = await mountPage()
    const detail = wrapper.find('.detail-list')

    expect(detail.text()).toContain('status')
    expect(detail.text()).toContain('PENDING')
    expect(detail.text()).toContain('revoked sessions')
    expect(detail.text()).toContain('4')
    expect(detail.text()).toContain('flag')
    expect(detail.text()).toContain('true')
    expect(detail.text()).not.toContain('nested_field')
    expect(detail.text()).not.toContain('list_field')
    expect(detail.text()).not.toContain('null_field')
    expect(wrapper.text()).not.toContain('LEAK-ME')
  })

  it('renders an em dash for events with no scalar details or actor', async () => {
    vi.mocked(listAudit).mockResolvedValue(
      makePage([
        makeEvent(3, {
          actor_user_id: null,
          target_user_id: null,
          resource_type: '',
          resource_id: '',
          details: { nested: { a: 1 } },
        }),
      ]),
    )
    const { wrapper } = await mountPage()

    const cells = wrapper.findAll('tbody tr td')
    expect(cells[2]?.text()).toBe('—')
    expect(cells[3]?.text()).toBe('—')
    expect(cells[5]?.text()).toBe('—')
  })

  it('paginates with bounded Previous and Next controls', async () => {
    vi.mocked(listAudit).mockImplementation(async (_limit, offset = 0) =>
      makePage(
        [makeEvent(offset + 1), makeEvent(offset + 2)],
        offset,
        45,
      ),
    )
    const { wrapper } = await mountPage()
    const buttons = () => wrapper.findAll('.pagination button')
    const prev = () => buttons()[0]!
    const next = () => buttons()[1]!

    expect(wrapper.text()).toContain('Page 1 of 3 · 45 total')
    expect(prev().attributes('disabled')).toBeDefined()
    expect(next().attributes('disabled')).toBeUndefined()

    await next().trigger('click')
    await flushPromises()
    expect(listAudit).toHaveBeenLastCalledWith(20, 20)
    expect(wrapper.text()).toContain('Page 2 of 3')

    await next().trigger('click')
    await flushPromises()
    expect(listAudit).toHaveBeenLastCalledWith(20, 40)
    expect(wrapper.text()).toContain('Page 3 of 3')
    expect(next().attributes('disabled')).toBeDefined()

    await prev().trigger('click')
    await flushPromises()
    expect(listAudit).toHaveBeenLastCalledWith(20, 20)
    expect(wrapper.text()).toContain('Page 2 of 3')
  })

  it('shows empty and error states and can refresh', async () => {
    vi.mocked(listAudit).mockResolvedValueOnce(makePage([]))
    const { wrapper } = await mountPage()
    expect(wrapper.text()).toContain('No audit entries yet')

    vi.mocked(listAudit).mockRejectedValueOnce(new Error('Audit offline'))
    const refresh = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Refresh'))!
    await refresh.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Could not load audit events')
    expect(wrapper.text()).toContain('Audit offline')
  })

  it('keeps existing events visible while showing the loading state during refresh', async () => {
    let resolvePage: ((value: AuditPageData) => void) | undefined
    vi.mocked(listAudit)
      .mockResolvedValueOnce(makePage([makeEvent(1)]))
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolvePage = resolve
          }),
      )
    const { wrapper } = await mountPage()

    const refresh = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Refresh'))!
    await refresh.trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('account.status_changed')
    expect(refresh.attributes('disabled')).toBeDefined()

    resolvePage?.(
      makePage(
        [
          makeEvent(2, {
            action: 'user.created',
            details: { role: 'USER' },
          }),
        ],
        0,
        2,
      ),
    )
    await flushPromises()
    expect(wrapper.text()).toContain('Page 1 of 1 · 2 total')
    expect(wrapper.text()).not.toContain('account.status_changed')
    expect(wrapper.text()).toContain('User Created')
  })
})
