import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ApiError } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import {
  deleteFile as deleteFileService,
  downloadFileBlob,
  listFiles as listFilesService,
  previewFileBlob,
  updateFile as updateFileService,
  uploadFile as uploadFileService,
} from '@/services/file.service'
import type { FileMetadata, UpdateFileRequest } from '@/types/file'

export const useFilesStore = defineStore('files', () => {
  const files = ref<FileMetadata[]>([])
  const loading = ref(false)
  const error = ref('')

  async function syncVaultIfLocked(err: unknown): Promise<void> {
    if (err instanceof ApiError && err.status === 423) {
      const authStore = useAuthStore()
      await authStore.fetchCurrentUser()
    }
  }

  async function fetchFiles(): Promise<void> {
    loading.value = true
    error.value = ''

    try {
      const data = await listFilesService()
      files.value = Array.isArray(data) ? data : []
    } catch (err) {
      error.value =
        err instanceof Error ? err.message : 'Could not load files.'
    } finally {
      loading.value = false
    }
  }

  async function upload(
    file: File,
    folderId?: number | null,
    onProgress?: (percent: number) => void,
    signal?: AbortSignal,
  ): Promise<void> {
    try {
      await uploadFileService(file, folderId, onProgress, signal)
      await fetchFiles()
    } catch (err) {
      await syncVaultIfLocked(err)
      throw err
    }
  }

  async function download(file: FileMetadata): Promise<void> {
    try {
      const { blob } = await downloadFileBlob(file.file_id)
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = file.original_name
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    } catch (err) {
      await syncVaultIfLocked(err)
      throw err
    }
  }

  async function loadPreview(
    fileId: string,
  ): Promise<{ blob: Blob; contentType: string }> {
    try {
      return await previewFileBlob(fileId)
    } catch (err) {
      await syncVaultIfLocked(err)
      throw err
    }
  }

  async function updateMetadata(
    fileId: string,
    payload: UpdateFileRequest,
  ): Promise<FileMetadata> {
    const updated = await updateFileService(fileId, payload)
    files.value = files.value.map((item) =>
      item.file_id === updated.file_id ? updated : item,
    )
    return updated
  }

  async function remove(fileId: string): Promise<void> {
    try {
      await deleteFileService(fileId)
      files.value = files.value.filter((item) => item.file_id !== fileId)
    } catch (err) {
      await syncVaultIfLocked(err)
      throw err
    }
  }

  return {
    files,
    loading,
    error,
    fetchFiles,
    upload,
    download,
    loadPreview,
    updateMetadata,
    remove,
  }
})
