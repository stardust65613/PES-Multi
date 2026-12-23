import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import FilePreviewModal from '@/components/files/FilePreviewModal.vue'
import { useFilesStore } from '@/stores/files'
import type { FileMetadata } from '@/types/file'

function makeFile(overrides: Partial<FileMetadata> = {}): FileMetadata {
  return {
    file_id: 'file-1',
    original_name: 'ledger.txt',
    mime_type: 'text/plain',
    size_bytes: 128,
    folder_id: null,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

describe('FilePreviewModal', () => {
  const createObjectURL = vi.fn(() => 'blob:preview-object')
  const revokeObjectURL = vi.fn()

  beforeEach(() => {
    setActivePinia(createPinia())
    createObjectURL.mockClear()
    revokeObjectURL.mockClear()
    vi.stubGlobal('URL', {
      ...URL,
      createObjectURL,
      revokeObjectURL,
    })
    document.body.style.overflow = ''
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.style.overflow = ''
  })

  it('renders nothing and leaves scroll unlocked when there is no file', () => {
    const wrapper = mount(FilePreviewModal, { props: { file: null } })

    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(document.body.style.overflow).toBe('')
    wrapper.unmount()
  })

  it('loads and displays a text preview, locks scroll, and closes on Escape', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockResolvedValue({
      blob: new Blob(['Archive text body'], { type: 'text/plain' }),
      contentType: 'text/plain; charset=utf-8',
    })
    const file = makeFile()
    const wrapper = mount(FilePreviewModal, { props: { file } })

    await flushPromises()
    await nextTick()

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.attributes('aria-modal')).toBe('true')
    expect(wrapper.find('#preview-title').text()).toBe('ledger.txt')
    expect(wrapper.find('.preview-text').text()).toBe('Archive text body')
    expect(store.loadPreview).toHaveBeenCalledWith('file-1')
    expect(document.body.style.overflow).toBe('hidden')
    expect(createObjectURL).not.toHaveBeenCalled()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
    expect(document.body.style.overflow).toBe('')
  })

  it('creates and revokes an object URL for image previews', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockResolvedValue({
      blob: new Blob(['img'], { type: 'image/png' }),
      contentType: '',
    })
    const file = makeFile({
      original_name: 'scan.png',
      mime_type: 'image/png',
    })
    const wrapper = mount(FilePreviewModal, { props: { file } })

    await flushPromises()
    await nextTick()

    const img = wrapper.find('img.preview-image')
    expect(img.exists()).toBe(true)
    expect(img.attributes('src')).toBe('blob:preview-object')
    expect(img.attributes('alt')).toBe('scan.png')
    expect(createObjectURL).toHaveBeenCalledTimes(1)

    wrapper.unmount()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:preview-object')
  })

  it('shows an unsupported-format state with download and delete actions', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockResolvedValue({
      blob: new Blob(['zip']),
      contentType: 'application/zip',
    })
    const file = makeFile({
      original_name: 'bundle.zip',
      mime_type: 'application/zip',
    })
    const wrapper = mount(FilePreviewModal, { props: { file } })

    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain(
      'Preview is not available for this format.',
    )
    const actionButtons = wrapper.findAll('button')
    const downloadButton = actionButtons.find((button) =>
      button.text().includes('Download file'),
    )!
    const deleteButton = actionButtons.find((button) =>
      button.text().includes('Delete'),
    )!

    await downloadButton.trigger('click')
    await deleteButton.trigger('click')

    expect(wrapper.emitted('download')?.[0]).toEqual([file])
    expect(wrapper.emitted('delete')?.[0]).toEqual([file])
  })

  it('shows an alert when preview loading fails', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockRejectedValue(
      new Error('Vault is locked'),
    )
    const wrapper = mount(FilePreviewModal, {
      props: { file: makeFile() },
    })

    await flushPromises()
    await nextTick()

    const alert = wrapper.find('[role="alert"]')
    expect(alert.exists()).toBe(true)
    expect(alert.text()).toContain('Vault is locked')
    wrapper.unmount()
  })

  it('shows a loading state before the preview resolves', async () => {
    const store = useFilesStore()
    let resolvePreview:
      | ((value: { blob: Blob; contentType: string }) => void)
      | undefined
    vi.spyOn(store, 'loadPreview').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvePreview = resolve
        }),
    )
    const wrapper = mount(FilePreviewModal, {
      props: { file: makeFile() },
    })

    await nextTick()
    expect(wrapper.find('[role="status"]').text()).toContain(
      'Loading preview',
    )

    resolvePreview?.({
      blob: new Blob(['late'], { type: 'text/plain' }),
      contentType: 'text/plain',
    })
    await flushPromises()
    await nextTick()
    expect(wrapper.find('.preview-text').text()).toBe('late')
    wrapper.unmount()
  })
})
