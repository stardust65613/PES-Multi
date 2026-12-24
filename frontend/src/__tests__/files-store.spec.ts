import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useFilesStore } from '@/stores/files'
import { useAuthStore } from '@/stores/auth'
import { ApiError } from '@/services/api'
import type { FileMetadata } from '@/types/file'
import {
  deleteFile,
  downloadFileBlob,
  listFiles,
  previewFileBlob,
  updateFile,
  uploadFile,
} from '@/services/file.service'

vi.mock('@/services/file.service', () => ({
  listFiles: vi.fn(),
  uploadFile: vi.fn(),
  downloadFileBlob: vi.fn(),
  previewFileBlob: vi.fn(),
  updateFile: vi.fn(),
  deleteFile: vi.fn(),
}))

const fileA: FileMetadata = {
  file_id: 'f1',
  original_name: 'ledger.txt',
  mime_type: 'text/plain',
  size_bytes: 120,
  folder_id: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const fileB: FileMetadata = {
  file_id: 'f2',
  original_name: 'scan.png',
  mime_type: 'image/png',
  size_bytes: 500,
  folder_id: 3,
  created_at: '2026-01-02T00:00:00Z',
  updated_at: '2026-01-02T00:00:00Z',
}

describe('useFilesStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(listFiles).mockResolvedValue([fileA, fileB])
    vi.mocked(uploadFile).mockResolvedValue({
      file_id: 'f3',
      message: 'uploaded',
    })
    vi.mocked(downloadFileBlob).mockResolvedValue({
      blob: new Blob(['content']),
      contentType: 'text/plain',
    })
    vi.mocked(previewFileBlob).mockResolvedValue({
      blob: new Blob(['preview']),
      contentType: 'text/plain',
    })
    vi.mocked(updateFile).mockImplementation(async (fileId, payload) => ({
      ...fileA,
      file_id: fileId,
      ...(payload.name !== undefined ? { original_name: payload.name } : {}),
      ...(payload.folder_id !== undefined
        ? { folder_id: payload.folder_id }
        : {}),
    }))
    vi.mocked(deleteFile).mockResolvedValue()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('loads files and tracks loading state', async () => {
    const store = useFilesStore()

    await store.fetchFiles()

    expect(listFiles).toHaveBeenCalledTimes(1)
    expect(store.files).toEqual([fileA, fileB])
    expect(store.loading).toBe(false)
    expect(store.error).toBe('')
  })

  it('normalizes non-array list responses and records errors', async () => {
    const store = useFilesStore()
    vi.mocked(listFiles).mockResolvedValueOnce(
      null as unknown as FileMetadata[],
    )

    await store.fetchFiles()
    expect(store.files).toEqual([])

    vi.mocked(listFiles).mockRejectedValueOnce(new Error('Network down'))
    await store.fetchFiles()
    expect(store.error).toBe('Network down')
    expect(store.loading).toBe(false)
  })

  it('uploads a file with options and refreshes the list', async () => {
    const store = useFilesStore()
    const file = new File(['hello'], 'note.txt', { type: 'text/plain' })
    const onProgress = vi.fn()
    const controller = new AbortController()

    await store.upload(file, 4, onProgress, controller.signal)

    expect(uploadFile).toHaveBeenCalledWith(
      file,
      4,
      onProgress,
      controller.signal,
    )
    expect(listFiles).toHaveBeenCalledTimes(1)
    expect(store.files).toHaveLength(2)
  })

  it('re-hydrates the session when uploads fail with a locked Vault', async () => {
    const store = useFilesStore()
    const authStore = useAuthStore()
    const fetchCurrentUser = vi
      .spyOn(authStore, 'fetchCurrentUser')
      .mockResolvedValue()
    vi.mocked(uploadFile).mockRejectedValue(new ApiError('Vault locked', 423))

    await expect(
      store.upload(new File(['x'], 'x.txt')),
    ).rejects.toMatchObject({ status: 423 })
    expect(fetchCurrentUser).toHaveBeenCalledTimes(1)
  })

  it('does not re-hydrate for other upload failures', async () => {
    const store = useFilesStore()
    const authStore = useAuthStore()
    const fetchCurrentUser = vi
      .spyOn(authStore, 'fetchCurrentUser')
      .mockResolvedValue()
    vi.mocked(uploadFile).mockRejectedValue(new ApiError('Too large', 413))

    await expect(
      store.upload(new File(['x'], 'x.txt')),
    ).rejects.toMatchObject({ status: 413 })
    expect(fetchCurrentUser).not.toHaveBeenCalled()
  })

  it('downloads a file through an object URL anchor and revokes it', async () => {
    vi.useFakeTimers()
    const store = useFilesStore()
    const createObjectURL = vi.fn().mockReturnValue('blob:file-1')
    const revokeObjectURL = vi.fn()
    vi.stubGlobal('URL', {
      ...URL,
      createObjectURL,
      revokeObjectURL,
    })
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(() => undefined)

    await store.download(fileA)

    expect(downloadFileBlob).toHaveBeenCalledWith('f1')
    expect(createObjectURL).toHaveBeenCalledTimes(1)
    expect(click).toHaveBeenCalledTimes(1)
    expect(document.querySelector('a')).toBeNull()

    vi.advanceTimersByTime(1000)
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:file-1')
    vi.unstubAllGlobals()
  })

  it('re-hydrates the session when a download reports a locked Vault', async () => {
    const store = useFilesStore()
    const authStore = useAuthStore()
    const fetchCurrentUser = vi
      .spyOn(authStore, 'fetchCurrentUser')
      .mockResolvedValue()
    vi.mocked(downloadFileBlob).mockRejectedValue(
      new ApiError('Vault locked', 423),
    )

    await expect(store.download(fileA)).rejects.toMatchObject({ status: 423 })
    expect(fetchCurrentUser).toHaveBeenCalledTimes(1)
  })

  it('loads previews and syncs the session when locked', async () => {
    const store = useFilesStore()
    const authStore = useAuthStore()
    const fetchCurrentUser = vi
      .spyOn(authStore, 'fetchCurrentUser')
      .mockResolvedValue()

    const preview = await store.loadPreview('f1')
    expect(preview.contentType).toBe('text/plain')
    expect(await preview.blob.text()).toBe('preview')

    vi.mocked(previewFileBlob).mockRejectedValue(
      new ApiError('Vault locked', 423),
    )
    await expect(store.loadPreview('f1')).rejects.toMatchObject({ status: 423 })
    expect(fetchCurrentUser).toHaveBeenCalledTimes(1)
  })

  it('updates a single file in the loaded list', async () => {
    const store = useFilesStore()
    await store.fetchFiles()

    const updated = await store.updateMetadata('f1', {
      name: 'renamed.txt',
      folder_id: 3,
    })

    expect(updateFile).toHaveBeenCalledWith('f1', {
      name: 'renamed.txt',
      folder_id: 3,
    })
    expect(updated.original_name).toBe('renamed.txt')
    expect(store.files.find((item) => item.file_id === 'f1')?.original_name).toBe(
      'renamed.txt',
    )
    expect(store.files.find((item) => item.file_id === 'f2')).toEqual(fileB)
  })

  it('removes a deleted file from the list', async () => {
    const store = useFilesStore()
    await store.fetchFiles()

    await store.remove('f1')

    expect(deleteFile).toHaveBeenCalledWith('f1')
    expect(store.files).toEqual([fileB])
  })

  it('syncs the session when deletion fails with a locked Vault', async () => {
    const store = useFilesStore()
    const authStore = useAuthStore()
    const fetchCurrentUser = vi
      .spyOn(authStore, 'fetchCurrentUser')
      .mockResolvedValue()
    vi.mocked(deleteFile).mockRejectedValue(new ApiError('Vault locked', 423))

    await expect(store.remove('f1')).rejects.toMatchObject({ status: 423 })
    expect(fetchCurrentUser).toHaveBeenCalledTimes(1)
  })
})
