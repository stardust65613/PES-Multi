import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import DashboardPage from '@/pages/DashboardPage.vue'
import { checkHealth } from '@/services/api'
import { listFiles } from '@/services/file.service'
import { listFolders } from '@/services/folder.service'
import { useAuthStore } from '@/stores/auth'
import type { FileMetadata } from '@/types/file'
import { makeUserTestRouter } from './helpers'

vi.mock('@/services/api', () => ({
  checkHealth: vi.fn(),
}))

vi.mock('@/services/file.service', () => ({
  listFiles: vi.fn(),
  uploadFile: vi.fn(),
  downloadFileBlob: vi.fn(),
  previewFileBlob: vi.fn(),
  updateFile: vi.fn(),
  deleteFile: vi.fn(),
}))

vi.mock('@/services/folder.service', () => ({
  listFolders: vi.fn(),
  createFolder: vi.fn(),
  updateFolder: vi.fn(),
  deleteFolder: vi.fn(),
}))

const LayoutStub = {
  template: '<div><slot /></div>',
}

function makeFile(index: number, size: number): FileMetadata {
  return {
    file_id: `f${index}`,
    original_name: `note-${index}.txt`,
    mime_type: 'text/plain',
    size_bytes: size,
    folder_id: null,
    created_at: `2026-01-${String(index).padStart(2, '0')}T00:00:00Z`,
    updated_at: `2026-01-${String(index).padStart(2, '0')}T00:00:00Z`,
  }
}

describe('DashboardPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    useAuthStore().user = {
      user_id: 'u1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
      vault_unlocked: true,
    }
    vi.mocked(checkHealth).mockResolvedValue({ status: 'ok' })
    vi.mocked(listFiles).mockResolvedValue([
      makeFile(1, 1024),
      makeFile(2, 2048),
      makeFile(3, 4096),
      makeFile(4, 512),
      makeFile(5, 100),
      makeFile(6, 200),
      makeFile(7, 300),
    ])
    vi.mocked(listFolders).mockResolvedValue([
      {
        id: 1,
        name: 'Taxes',
        parent_folder_id: null,
        created_at: '2026-01-01T00:00:00Z',
      },
      {
        id: 2,
        name: '2026',
        parent_folder_id: 1,
        created_at: '2026-01-02T00:00:00Z',
      },
    ])
  })

  async function mountPage(unlocked = true) {
    useAuthStore().user!.vault_unlocked = unlocked
    const router = makeUserTestRouter()
    await router.push('/')
    await router.isReady()
    const wrapper = mount(DashboardPage, {
      global: {
        plugins: [router],
        stubs: { MainLayout: LayoutStub },
      },
    })
    await flushPromises()
    return { wrapper }
  }

  it('renders vault state, collection totals, health, and recent files', async () => {
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Unlocked')
    expect(wrapper.text()).toContain('Backend healthy')
    expect(wrapper.text()).toContain('archivist')
    expect(wrapper.text()).toContain('ADMIN')
    expect(wrapper.text()).toContain('7')
    expect(wrapper.text()).toContain('2')
    const recentRows = wrapper.findAll('.recent-panel tbody tr')
    expect(recentRows).toHaveLength(6)
    expect(recentRows[0]?.text()).toContain('note-7.txt')
    expect(recentRows[5]?.text()).toContain('note-2.txt')
    expect(wrapper.text()).not.toContain('note-1.txt')
    expect(wrapper.text()).toContain('8.1 KB')
  })

  it('shows a locked vault message', async () => {
    const { wrapper } = await mountPage(false)

    expect(wrapper.find('.vault-folio').text()).toContain('Locked')
    expect(wrapper.find('.vault-statement').text()).toContain(
      'Your Master Key is not in memory.',
    )
  })

  it('shows an empty archive state', async () => {
    vi.mocked(listFiles).mockResolvedValue([])
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Your archive is empty')
    expect(wrapper.findAll('.recent-panel tbody tr')).toHaveLength(0)
  })

  it('shows file loading failures independently of health', async () => {
    vi.mocked(listFiles).mockRejectedValue(new Error('Files unavailable'))
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Could not load files')
    expect(wrapper.text()).toContain('Files unavailable')
    expect(wrapper.text()).toContain('Backend healthy')
  })

  it('shows health failures and can recheck successfully', async () => {
    vi.mocked(checkHealth).mockRejectedValueOnce(new Error('connection refused'))
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Backend offline')
    expect(wrapper.find('.health-error').text()).toContain('connection refused')

    const recheck = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Recheck backend'))!
    vi.mocked(checkHealth).mockResolvedValueOnce({ status: 'ok' })
    await recheck.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Backend healthy')
    expect(wrapper.find('.health-error').exists()).toBe(false)
  })

  it('reports unexpected health responses', async () => {
    vi.mocked(checkHealth).mockResolvedValue({ status: 'degraded' })
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('Backend offline')
    expect(wrapper.text()).toContain('Unexpected health response')
  })
})
