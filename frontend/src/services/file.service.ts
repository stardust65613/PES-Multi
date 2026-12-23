import {
  apiBlobRequest,
  apiRequest,
  uploadWithProgress,
} from '@/services/api'
import type {
  FileMetadata,
  UpdateFileRequest,
  UploadResponse,
} from '@/types/file'

export function listFiles(): Promise<FileMetadata[]> {
  return apiRequest<FileMetadata[]>('/files')
}

export function getFileMetadata(fileId: string): Promise<FileMetadata> {
  return apiRequest<FileMetadata>(`/files/${encodeURIComponent(fileId)}`)
}

export function uploadFile(
  file: File,
  folderId?: number | null,
  onProgress?: (percent: number) => void,
  signal?: AbortSignal,
): Promise<UploadResponse> {
  const formData = new FormData()
  formData.append('file', file)

  if (folderId !== undefined && folderId !== null) {
    formData.append('folder_id', String(folderId))
  }

  return uploadWithProgress<UploadResponse>(
    '/files',
    formData,
    onProgress,
    signal,
  )
}

export function updateFile(
  fileId: string,
  data: UpdateFileRequest,
): Promise<FileMetadata> {
  return apiRequest<FileMetadata>(
    `/files/${encodeURIComponent(fileId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(data),
    },
  )
}

export function downloadFileBlob(
  fileId: string,
): Promise<{ blob: Blob; contentType: string }> {
  return apiBlobRequest(`/files/${encodeURIComponent(fileId)}/download`)
}

export function previewFileBlob(
  fileId: string,
): Promise<{ blob: Blob; contentType: string }> {
  return apiBlobRequest(`/files/${encodeURIComponent(fileId)}/preview`)
}

export function deleteFile(fileId: string): Promise<void> {
  return apiRequest<void>(`/files/${encodeURIComponent(fileId)}`, {
    method: 'DELETE',
  })
}
