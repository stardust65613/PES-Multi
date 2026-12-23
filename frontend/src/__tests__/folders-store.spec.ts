import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useFoldersStore } from '@/stores/folders'
import {
  createFolder,
  deleteFolder,
  listFolders,
  updateFolder,
} from '@/services/folder.service'
import type { Folder } from '@/types/folder'

vi.mock('@/services/folder.service', () => ({
  listFolders: vi.fn(),
  createFolder: vi.fn(),
  updateFolder: vi.fn(),
  deleteFolder: vi.fn(),
}))

const folders: Folder[] = [
  {
    id: 1,
    name: 'Root A',
    parent_folder_id: null,
    created_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 2,
    name: 'Child A1',
    parent_folder_id: 1,
    created_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 3,
    name: 'Grandchild',
    parent_folder_id: 2,
    created_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 4,
    name: 'Root B',
    parent_folder_id: null,
    created_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 5,
    name: 'Orphan',
    parent_folder_id: 999,
    created_at: '2026-01-01T00:00:00Z',
  },
]

describe('useFoldersStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(listFolders).mockResolvedValue(folders)
    vi.mocked(createFolder).mockResolvedValue({
      id: 10,
      name: 'New',
      parent_folder_id: null,
      created_at: '2026-01-01T00:00:00Z',
    })
    vi.mocked(updateFolder).mockResolvedValue({
      id: 2,
      name: 'Renamed',
      parent_folder_id: 1,
      created_at: '2026-01-01T00:00:00Z',
    })
    vi.mocked(deleteFolder).mockResolvedValue()
  })

  it('loads folders and derives the map and hierarchy tree', async () => {
    const store = useFoldersStore()

    await store.fetchFolders()

    expect(store.folders).toEqual(folders)
    expect(store.folderMap.get(2)?.name).toBe('Child A1')
    expect(store.tree.map((node) => node.name)).toEqual([
      'Root A',
      'Root B',
      'Orphan',
    ])
    const rootA = store.tree[0]!
    expect(rootA.children[0]?.name).toBe('Child A1')
    expect(rootA.children[0]?.children[0]?.name).toBe('Grandchild')
    expect(store.loading).toBe(false)
    expect(store.error).toBe('')
  })

  it('handles non-array results and fetch failures', async () => {
    const store = useFoldersStore()
    vi.mocked(listFolders).mockResolvedValueOnce(
      null as unknown as Folder[],
    )
    await store.fetchFolders()
    expect(store.folders).toEqual([])

    vi.mocked(listFolders).mockRejectedValueOnce(new Error('DB offline'))
    await store.fetchFolders()
    expect(store.error).toBe('DB offline')
    expect(store.loading).toBe(false)
  })

  it('returns breadcrumbs from root to the requested folder', async () => {
    const store = useFoldersStore()
    await store.fetchFolders()

    expect(store.getBreadcrumbs(3).map((folder) => folder.name)).toEqual([
      'Root A',
      'Child A1',
      'Grandchild',
    ])
    expect(store.getBreadcrumbs(1).map((folder) => folder.id)).toEqual([1])
    expect(store.getBreadcrumbs(null)).toEqual([])
    expect(store.getBreadcrumbs(999)).toEqual([])
  })

  it('stops breadcrumb traversal if a parent cycle exists', async () => {
    const store = useFoldersStore()
    store.folders = [
      {
        id: 1,
        name: 'A',
        parent_folder_id: 2,
        created_at: '2026-01-01T00:00:00Z',
      },
      {
        id: 2,
        name: 'B',
        parent_folder_id: 1,
        created_at: '2026-01-01T00:00:00Z',
      },
    ]

    expect(store.getBreadcrumbs(1).map((folder) => folder.id)).toEqual([2, 1])
  })

  it('detects self, descendants, and unrelated folders', async () => {
    const store = useFoldersStore()
    await store.fetchFolders()

    expect(store.isDescendant(2, 2)).toBe(true)
    expect(store.isDescendant(3, 1)).toBe(true)
    expect(store.isDescendant(1, 3)).toBe(false)
    expect(store.isDescendant(4, 1)).toBe(false)
    expect(store.isDescendant(999, 1)).toBe(false)
  })

  it('creates and updates folders then refreshes the list', async () => {
    const store = useFoldersStore()

    await store.create({ name: 'New', parent_folder_id: 1 })
    expect(createFolder).toHaveBeenCalledWith({
      name: 'New',
      parent_folder_id: 1,
    })
    expect(listFolders).toHaveBeenCalledTimes(1)

    await store.update(2, { name: 'Renamed', parent_folder_id: null })
    expect(updateFolder).toHaveBeenCalledWith(2, {
      name: 'Renamed',
      parent_folder_id: null,
    })
    expect(listFolders).toHaveBeenCalledTimes(2)
  })

  it('removes a deleted folder from state and propagates delete errors', async () => {
    const store = useFoldersStore()
    await store.fetchFolders()

    await store.remove(2)
    expect(deleteFolder).toHaveBeenCalledWith(2)
    expect(store.folders.some((folder) => folder.id === 2)).toBe(false)

    vi.mocked(deleteFolder).mockRejectedValueOnce(
      new Error('Folder is not empty'),
    )
    await expect(store.remove(1)).rejects.toThrow('Folder is not empty')
    expect(store.folders.some((folder) => folder.id === 1)).toBe(true)
  })
})
