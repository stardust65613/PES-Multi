export interface FileMetadata {
  file_id: string
  original_name: string
  mime_type: string
  size_bytes: number
  folder_id: number | null
  created_at: string
  updated_at: string
}

export interface UploadResponse {
  file_id: string
  message: string
}

export interface UpdateFileRequest {
  name?: string
  folder_id?: number | null
}
