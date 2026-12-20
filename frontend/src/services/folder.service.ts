import { apiRequest } from '@/services/api'
import type {
  CreateFolderRequest,
  Folder,
  UpdateFolderRequest,
} from '@/types/folder'

export function listFolders(): Promise<Folder[]> {
  return apiRequest<Folder[]>('/folders')
}

export function getFolder(folderId: number): Promise<Folder> {
  return apiRequest<Folder>(`/folders/${folderId}`)
}

export function createFolder(data: CreateFolderRequest): Promise<Folder> {
  return apiRequest<Folder>('/folders', {
    method: 'POST',
    body: JSON.stringify(data),
  })
}

export function updateFolder(
  folderId: number,
  data: UpdateFolderRequest,
): Promise<Folder> {
  return apiRequest<Folder>(`/folders/${folderId}`, {
    method: 'PATCH',
    body: JSON.stringify(data),
  })
}

export function deleteFolder(folderId: number): Promise<void> {
  return apiRequest<void>(`/folders/${folderId}`, {
    method: 'DELETE',
  })
}
