import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import FileImageThumbnail from '@/components/files/FileImageThumbnail.vue'
import { useFilesStore } from '@/stores/files'
import type { FileMetadata } from '@/types/file'

const imageFile: FileMetadata = {
  file_id: 'img-1',
  original_name: 'photo.png',
  mime_type: 'image/png',
  size_bytes: 2048,
  folder_id: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('FileImageThumbnail', () => {
  const createObjectURL = vi.fn(() => 'blob:thumb')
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
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('renders an image thumbnail and emits click when pressed', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockResolvedValue({
      blob: new Blob(['img'], { type: 'image/png' }),
      contentType: 'image/png',
    })
    const wrapper = mount(FileImageThumbnail, {
      props: { file: imageFile },
    })

    await flushPromises()

    const button = wrapper.find('button')
    expect(button.attributes('aria-label')).toBe('Preview image photo.png')
    expect(button.attributes('disabled')).toBeUndefined()
    expect(wrapper.find('img').attributes('src')).toBe('blob:thumb')

    await button.trigger('click')
    expect(wrapper.emitted('click')?.[0]).toEqual([imageFile])

    wrapper.unmount()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:thumb')
  })

  it('disables the thumbnail when the response is not an allowed image', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockResolvedValue({
      blob: new Blob(['not an image']),
      contentType: 'text/plain',
    })
    const wrapper = mount(FileImageThumbnail, {
      props: { file: imageFile },
    })

    await flushPromises()

    const button = wrapper.find('button')
    expect(button.attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('No preview')
    expect(createObjectURL).not.toHaveBeenCalled()
    await button.trigger('click')
    expect(wrapper.emitted('click')).toBeUndefined()
  })

  it('disables the thumbnail when preview loading fails', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockRejectedValue(
      new Error('Vault locked'),
    )
    const wrapper = mount(FileImageThumbnail, {
      props: { file: imageFile },
    })

    await flushPromises()

    expect(wrapper.find('button').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('No preview')
  })

  it('shows a placeholder while loading', async () => {
    const store = useFilesStore()
    vi.spyOn(store, 'loadPreview').mockImplementation(
      () => new Promise(() => undefined),
    )
    const wrapper = mount(FileImageThumbnail, {
      props: { file: imageFile },
    })

    await flushPromises()
    expect(wrapper.text()).toContain('…')
    expect(wrapper.find('button').attributes('disabled')).toBeDefined()
  })
})
