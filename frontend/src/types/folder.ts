export interface Folder {
  id: number
  name: string
  parent_folder_id: number | null
  created_at: string
}

export interface CreateFolderRequest {
  name: string
  parent_folder_id?: number
}

export interface UpdateFolderRequest {
  name?: string
  parent_folder_id?: number | null
}
