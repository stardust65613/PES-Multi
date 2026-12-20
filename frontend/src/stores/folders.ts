import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  createFolder as createFolderService,
  deleteFolder as deleteFolderService,
  listFolders as listFoldersService,
  updateFolder as updateFolderService,
} from '@/services/folder.service'
import type {
  CreateFolderRequest,
  Folder,
  UpdateFolderRequest,
} from '@/types/folder'

export interface FolderNode extends Folder {
  children: FolderNode[]
}

export const useFoldersStore = defineStore('folders', () => {
  const folders = ref<Folder[]>([])
  const loading = ref(false)
  const error = ref('')

  const folderMap = computed(() => {
    const map = new Map<number, Folder>()
    for (const folder of folders.value) {
      map.set(folder.id, folder)
    }
    return map
  })

  const tree = computed<FolderNode[]>(() => {
    const nodes = new Map<number, FolderNode>()
    for (const folder of folders.value) {
      nodes.set(folder.id, { ...folder, children: [] })
    }

    const roots: FolderNode[] = []
    for (const node of nodes.values()) {
      if (node.parent_folder_id === null) {
        roots.push(node)
      } else {
        const parent = nodes.get(node.parent_folder_id)
        if (parent) {
          parent.children.push(node)
        } else {
          roots.push(node)
        }
      }
    }
    return roots
  })

  function getBreadcrumbs(folderId: number | null): Folder[] {
    if (folderId === null) return []
    const path: Folder[] = []
    const visited = new Set<number>()
    let currentId: number | null = folderId

    while (currentId !== null && !visited.has(currentId)) {
      visited.add(currentId)
      const current = folderMap.value.get(currentId)
      if (!current) break
      path.unshift(current)
      currentId = current.parent_folder_id
    }

    return path
  }

  function isDescendant(candidateParentId: number, folderId: number): boolean {
    if (candidateParentId === folderId) return true
    const visited = new Set<number>()
    let currentId: number | null = candidateParentId

    while (currentId !== null && !visited.has(currentId)) {
      if (currentId === folderId) return true
      visited.add(currentId)
      const folder = folderMap.value.get(currentId)
      currentId = folder ? folder.parent_folder_id : null
    }

    return false
  }

  async function fetchFolders(): Promise<void> {
    loading.value = true
    error.value = ''

    try {
      const data = await listFoldersService()
      folders.value = Array.isArray(data) ? data : []
    } catch (err) {
      error.value =
        err instanceof Error ? err.message : 'Không thể tải danh sách folder.'
    } finally {
      loading.value = false
    }
  }

  async function create(payload: CreateFolderRequest): Promise<Folder> {
    const created = await createFolderService(payload)
    await fetchFolders()
    return created
  }

  async function update(
    folderId: number,
    payload: UpdateFolderRequest,
  ): Promise<Folder> {
    const updated = await updateFolderService(folderId, payload)
    await fetchFolders()
    return updated
  }

  async function remove(folderId: number): Promise<void> {
    await deleteFolderService(folderId)
    folders.value = folders.value.filter((f) => f.id !== folderId)
  }

  return {
    folders,
    folderMap,
    tree,
    loading,
    error,
    getBreadcrumbs,
    isDescendant,
    fetchFolders,
    create,
    update,
    remove,
  }
})
