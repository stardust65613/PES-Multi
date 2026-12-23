import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import FilesPage from '@/pages/FilesPage.vue'
import { useAuthStore } from '@/stores/auth'
import type { FileMetadata } from '@/types/file'
import {
  deleteFile,
  downloadFileBlob,
  listFiles,
  updateFile,
  uploadFile,
} from '@/services/file.service'
import { listFolders } from '@/services/folder.service'
import { makeUserTestRouter } from './helpers'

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

const PreviewStub = {
  props: ['file'],
  template:
    '<div v-if="file" class="preview-stub">{{ file.original_name }}</div>',
}

const ThumbnailStub = {
  props: ['file'],
  emits: ['click'],
  template:
    '<button type="button" class="thumb-stub" @click="$emit(\'click\', file)">{{ file.original_name }}</button>',
}

const ledger: FileMetadata = {
  file_id: 'f1',
  original_name: 'ledger.txt',
  mime_type: 'text/plain',
  size_bytes: 128,
  folder_id: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const scan: FileMetadata = {
  file_id: 'f2',
  original_name: 'scan.png',
  mime_type: 'image/png',
  size_bytes: 2048,
  folder_id: 1,
  created_at: '2026-01-03T00:00:00Z',
  updated_at: '2026-01-03T00:00:00Z',
}

const notes: FileMetadata = {
  file_id: 'f3',
  original_name: 'notes.txt',
  mime_type: 'text/plain',
  size_bytes: 512,
  folder_id: 1,
  created_at: '2026-01-02T00:00:00Z',
  updated_at: '2026-01-02T00:00:00Z',
}

describe('FilesPage', () => {
  const confirm = vi.fn()

  beforeEach(() => {
    setActivePinia(createPinia())
    confirm.mockReset()
    vi.spyOn(window, 'confirm').mockImplementation(() => confirm())
    useAuthStore().user = {
      user_id: 'u1',
      username: 'archivist',
      role: 'ADMIN',
      status: 'ACTIVE',
      expires_at: '2026-12-31T00:00:00Z',
      vault_unlocked: true,
    }
    vi.mocked(listFiles).mockResolvedValue([scan, notes, ledger])
    vi.mocked(listFolders).mockResolvedValue([
      {
        id: 1,
        name: 'Taxes',
        parent_folder_id: null,
        created_at: '2026-01-01T00:00:00Z',
      },
    ])
    vi.mocked(uploadFile).mockResolvedValue({
      file_id: 'f4',
      message: 'uploaded',
    })
    vi.mocked(updateFile).mockImplementation(async (fileId, payload) => {
      const base = [ledger, scan, notes].find((item) => item.file_id === fileId)!
      return {
        ...base,
        ...(payload.name !== undefined ? { original_name: payload.name } : {}),
        ...(payload.folder_id !== undefined
          ? { folder_id: payload.folder_id }
          : {}),
      }
    })
    vi.mocked(deleteFile).mockResolvedValue()
    vi.mocked(downloadFileBlob).mockResolvedValue({
      blob: new Blob(['data']),
      contentType: 'text/plain',
    })
  })

  async function mountPage(unlocked = true) {
    useAuthStore().user!.vault_unlocked = unlocked
    const router = makeUserTestRouter()
    await router.push('/files')
    await router.isReady()
    const wrapper = mount(FilesPage, {
      global: {
        plugins: [router],
        stubs: {
          MainLayout: LayoutStub,
          FilePreviewModal: PreviewStub,
          FileImageThumbnail: ThumbnailStub,
        },
      },
    })
    await flushPromises()
    return { wrapper }
  }

  function rowFor(
    wrapper: Awaited<ReturnType<typeof mountPage>>['wrapper'],
    name: string,
  ) {
    return wrapper
      .findAll('tbody tr')
      .find((row) => row.text().includes(name))!
  }

  function buttonIn(
    container: Awaited<ReturnType<typeof mountPage>>['wrapper'] | ReturnType<typeof rowFor>,
    label: string,
  ) {
    return container
      .findAll('button')
      .find((button) => button.text().includes(label))!
  }

  it('loads files, shows folder names, and filters/sorts client-side', async () => {
    const { wrapper } = await mountPage()

    expect(wrapper.text()).toContain('3 files')
    expect(wrapper.text()).toContain('ledger.txt')
    expect(wrapper.text()).toContain('scan.png')
    expect(wrapper.text()).toContain('Taxes')
    expect(wrapper.findAll('tbody tr')[0]?.text()).toContain('scan.png')

    await wrapper.find('#sort-files').setValue('name')
    const names = wrapper
      .findAll('tbody tr')
      .map((row) => row.find('.cell-primary').text())
    expect(names).toEqual(['ledger.txt', 'notes.txt', 'scan.png'])

    await wrapper.find('#filter-folder').setValue('1')
    expect(wrapper.text()).toContain('scan.png')
    expect(wrapper.text()).not.toContain('ledger.txt')

    await wrapper.find('#file-search').setValue('zzz')
    expect(wrapper.text()).toContain('No matches')
  })

  it('shows a locked Vault warning and toggles between list and grid views', async () => {
    const { wrapper } = await mountPage(false)

    expect(wrapper.find('.vault-note').text()).toContain('Vault locked.')
    expect(wrapper.find('table.ledger').exists()).toBe(true)

    const gridButton = wrapper
      .findAll('.view-toggle button')
      .find((button) => button.text() === 'Grid')!
    await gridButton.trigger('click')

    expect(wrapper.find('.file-grid').exists()).toBe(true)
    expect(gridButton.attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('.file-card')).toHaveLength(3)
    expect(
      wrapper.find('button[aria-label="Delete ledger.txt"]').exists(),
    ).toBe(true)

    const listButton = wrapper
      .findAll('.view-toggle button')
      .find((button) => button.text() === 'List')!
    await listButton.trigger('click')
    expect(wrapper.find('table.ledger').exists()).toBe(true)
  })

  it('opens the preview modal for text files and wireable image thumbnails', async () => {
    const { wrapper } = await mountPage()

    const ledgerRow = rowFor(wrapper, 'ledger.txt')
    await buttonIn(ledgerRow, 'Preview').trigger('click')
    expect(wrapper.find('.preview-stub').text()).toBe('ledger.txt')

    const scanRow = rowFor(wrapper, 'scan.png')
    expect(scanRow.find('.thumb-stub').exists()).toBe(true)
    await scanRow.find('.thumb-stub').trigger('click')
    expect(wrapper.find('.preview-stub').text()).toBe('scan.png')
  })

  it('uploads selected files to the chosen folder and refreshes the list', async () => {
    const { wrapper } = await mountPage()
    const file = new File(['hello'], 'hello.txt', { type: 'text/plain' })
    const fileInput = wrapper.find('#file-picker')
    Object.defineProperty(fileInput.element, 'files', {
      value: [file],
      configurable: true,
    })

    await fileInput.trigger('change')
    expect(wrapper.text()).toContain('Selected 1 file (5 B)')
    await wrapper.find('#upload-folder').setValue('1')
    await wrapper.find('form.upload-form').trigger('submit')
    await flushPromises()

    expect(uploadFile).toHaveBeenCalledWith(
      file,
      1,
      expect.any(Function),
      undefined,
    )
    expect(listFiles).toHaveBeenCalledTimes(3)
    expect(wrapper.find('.selected-info').exists()).toBe(false)
  })

  it('shows upload validation and server failures', async () => {
    const { wrapper } = await mountPage()
    const fileInput = wrapper.find('#file-picker')
    Object.defineProperty(fileInput.element, 'files', {
      value: [new File(['x'], 'x.bin')],
      configurable: true,
    })
    await fileInput.trigger('change')
    vi.mocked(uploadFile).mockRejectedValue(new Error('File too large'))

    await wrapper.find('form.upload-form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('File too large')
    expect(wrapper.find('.selected-info').exists()).toBe(true)
    expect(wrapper.find('button.upload-submit').attributes('disabled')).toBeUndefined()
  })

  it('edits and moves a file with validation', async () => {
    const { wrapper } = await mountPage()
    const ledgerRow = rowFor(wrapper, 'ledger.txt')
    await buttonIn(ledgerRow, 'Edit').trigger('click')

    const editPanel = wrapper.find('.edit-panel')
    expect(editPanel.exists()).toBe(true)
    expect(
      (editPanel.find('#edit-file-name').element as HTMLInputElement).value,
    ).toBe('ledger.txt')

    await editPanel.find('#edit-file-name').setValue('   ')
    await editPanel.find('form.edit-form').trigger('submit')
    await flushPromises()
    expect(editPanel.find('[role="alert"]').text()).toContain(
      'File name cannot be empty.',
    )
    expect(updateFile).not.toHaveBeenCalled()

    await editPanel.find('#edit-file-name').setValue('renamed.txt')
    await editPanel.find('#edit-file-folder').setValue('1')
    await editPanel.find('form.edit-form').trigger('submit')
    await flushPromises()

    expect(updateFile).toHaveBeenCalledWith('f1', {
      name: 'renamed.txt',
      folder_id: 1,
    })
    expect(wrapper.find('.edit-panel').exists()).toBe(false)
    expect(wrapper.find('[role="status"]').text()).toContain(
      'File details updated.',
    )
    expect(wrapper.text()).toContain('renamed.txt')
  })

  it('requires confirmation and removes deleted files', async () => {
    const { wrapper } = await mountPage()

    confirm.mockReturnValue(false)
    await buttonIn(rowFor(wrapper, 'ledger.txt'), 'Delete').trigger('click')
    expect(deleteFile).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('ledger.txt')

    confirm.mockReturnValue(true)
    await buttonIn(rowFor(wrapper, 'ledger.txt'), 'Delete').trigger('click')
    await flushPromises()
    expect(deleteFile).toHaveBeenCalledWith('f1')
    expect(wrapper.text()).not.toContain('ledger.txt')

    vi.mocked(deleteFile).mockRejectedValueOnce(new Error('Delete denied'))
    await buttonIn(rowFor(wrapper, 'notes.txt'), 'Delete').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain('Delete denied')
    expect(wrapper.text()).toContain('notes.txt')
  })

  it('surfaces download failures without navigating', async () => {
    vi.mocked(downloadFileBlob).mockRejectedValue(new Error('Download denied'))
    const { wrapper } = await mountPage()

    await buttonIn(rowFor(wrapper, 'notes.txt'), 'Download').trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('Download denied')
  })
})
