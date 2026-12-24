import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import FoldersPage from '@/pages/FoldersPage.vue'
import {
  createFolder,
  deleteFolder,
  listFolders,
  updateFolder,
} from '@/services/folder.service'
import type { Folder } from '@/types/folder'
import { makeUserTestRouter } from './helpers'

vi.mock('@/services/folder.service', () => ({
  listFolders: vi.fn(),
  createFolder: vi.fn(),
  updateFolder: vi.fn(),
  deleteFolder: vi.fn(),
}))

const LayoutStub = {
  template: '<div><slot /></div>',
}

const folders: Folder[] = [
  {
    id: 1,
    name: 'Taxes',
    parent_folder_id: null,
    created_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 2,
    name: '2026',
    parent_folder_id: 1,
    created_at: '2026-01-02T00:00:00Z',
  },
  {
    id: 3,
    name: 'Archive',
    parent_folder_id: null,
    created_at: '2026-01-03T00:00:00Z',
  },
]

describe('FoldersPage', () => {
  const confirm = vi.fn()

  beforeEach(() => {
    setActivePinia(createPinia())
    confirm.mockReset()
    vi.spyOn(window, 'confirm').mockImplementation(() => confirm())
    vi.mocked(listFolders).mockResolvedValue(folders)
    vi.mocked(createFolder).mockResolvedValue({
      id: 4,
      name: 'Contracts',
      parent_folder_id: 1,
      created_at: '2026-02-01T00:00:00Z',
    })
    vi.mocked(updateFolder).mockImplementation(
      async (id, payload): Promise<Folder> => {
        const folder = folders.find((item) => item.id === id)!
        return {
          ...folder,
          ...payload,
        }
      },
    )
    vi.mocked(deleteFolder).mockResolvedValue()
  })

  async function mountPage() {
    const router = makeUserTestRouter()
    await router.push('/folders')
    await router.isReady()
    const wrapper = mount(FoldersPage, {
      global: {
        plugins: [router],
        stubs: { MainLayout: LayoutStub },
      },
    })
    await flushPromises()
    return { wrapper }
  }

  function rowFor(
    wrapper: Awaited<ReturnType<typeof mountPage>>['wrapper'],
    name: string,
  ) {
    const row = wrapper.findAll('tbody tr').find(
      (candidate) => candidate.find('.cell-primary').text() === name,
    )
    if (!row) throw new Error(`No folder row for ${name}`)
    return row
  }

  function editRow(
    wrapper: Awaited<ReturnType<typeof mountPage>>['wrapper'],
    folderId: number,
  ) {
    const row = wrapper
      .findAll('tbody tr')
      .find((candidate) =>
        candidate.find(`#edit-name-${folderId}`).exists(),
      )
    if (!row) throw new Error(`No folder edit row for ${folderId}`)
    return row
  }

  function buttonIn(
    container:
      | Awaited<ReturnType<typeof mountPage>>['wrapper']
      | ReturnType<typeof rowFor>,
    label: string,
  ) {
    return container
      .findAll('button')
      .find((button) => button.text().includes(label))!
  }

  it('loads the folder ledger with breadcrumb paths', async () => {
    const { wrapper } = await mountPage()

    expect(listFolders).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Taxes')
    expect(wrapper.text()).toContain('2026')
    expect(wrapper.text()).toContain('Archive')
    expect(rowFor(wrapper, '2026').text().replace(/\s+/g, ' ')).toContain(
      'Root / Taxes',
    )
    expect(wrapper.text()).toContain('3 folders')
    const parentOptions = wrapper
      .find('#new-folder-parent')
      .findAll('option')
      .map((option) => option.text())
    expect(parentOptions).toEqual(['Root', 'Taxes', '2026', 'Archive'])
  })

  it('shows empty and error states', async () => {
    vi.mocked(listFolders).mockResolvedValueOnce([])
    const { wrapper } = await mountPage()
    expect(wrapper.text()).toContain('No folders yet')

    const store = (await import('@/stores/folders')).useFoldersStore()
    vi.mocked(listFolders).mockRejectedValueOnce(new Error('Ledger offline'))
    await store.fetchFolders()
    await flushPromises()
    expect(wrapper.text()).toContain('Could not load folders')
    expect(wrapper.text()).toContain('Ledger offline')
  })

  it('validates and creates a folder under a parent', async () => {
    const { wrapper } = await mountPage()
    const form = wrapper.find('.create-form')

    await form.trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Enter a folder name.',
    )
    expect(createFolder).not.toHaveBeenCalled()

    await wrapper.find('#new-folder-name').setValue('  Contracts  ')
    await wrapper.find('#new-folder-parent').setValue('1')
    await form.trigger('submit')
    await flushPromises()

    expect(createFolder).toHaveBeenCalledWith({
      name: 'Contracts',
      parent_folder_id: 1,
    })
    expect(wrapper.find('[role="status"]').text()).toContain('Folder created.')
    expect(
      (wrapper.find('#new-folder-name').element as HTMLInputElement).value,
    ).toBe('')
    expect(
      (wrapper.find('#new-folder-parent').element as HTMLSelectElement).value,
    ).toBe('')
    expect(listFolders).toHaveBeenCalledTimes(2)
  })

  it('shows create failures and re-enables the form', async () => {
    vi.mocked(createFolder).mockRejectedValue(new Error('Folder limit reached'))
    const { wrapper } = await mountPage()

    await wrapper.find('#new-folder-name').setValue('Contracts')
    await wrapper.find('.create-form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Folder limit reached',
    )
    expect(
      wrapper.find('.create-submit').attributes('disabled'),
    ).toBeUndefined()
  })

  it('renames and moves a folder while preventing cycles', async () => {
    const { wrapper } = await mountPage()
    const taxesRow = rowFor(wrapper, 'Taxes')
    await buttonIn(taxesRow, 'Edit / Move').trigger('click')

    const taxesEditRow = editRow(wrapper, 1)
    const moveParent = taxesEditRow.find('#edit-parent-1')
    const descendantOption = moveParent
      .findAll('option')
      .find((option) => option.text() === '2026')!
    expect(descendantOption.attributes('disabled')).toBeDefined()

    await taxesEditRow.find('#edit-name-1').setValue('   ')
    await buttonIn(taxesEditRow, 'Save').trigger('click')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Folder name cannot be empty.',
    )
    expect(updateFolder).not.toHaveBeenCalled()

    await taxesEditRow.find('#edit-name-1').setValue('Renamed Taxes')
    await moveParent.setValue('2')
    await buttonIn(editRow(wrapper, 1), 'Save').trigger('click')
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'A folder cannot be moved into itself or one of its descendants.',
    )
    expect(updateFolder).not.toHaveBeenCalled()

    await buttonIn(editRow(wrapper, 1), 'Cancel').trigger('click')
    expect(updateFolder).not.toHaveBeenCalled()

    await buttonIn(rowFor(wrapper, '2026'), 'Edit / Move').trigger('click')
    const childEditRow = editRow(wrapper, 2)
    await childEditRow.find('#edit-name-2').setValue('2027')
    await childEditRow.find('#edit-parent-2').setValue('root')
    await buttonIn(editRow(wrapper, 2), 'Save').trigger('click')
    await flushPromises()

    expect(updateFolder).toHaveBeenCalledWith(2, {
      name: '2027',
      parent_folder_id: null,
    })
    expect(wrapper.find('[role="status"]').text()).toContain('Folder updated.')
    expect(listFolders).toHaveBeenCalledTimes(2)
    expect(wrapper.find('#edit-name-2').exists()).toBe(false)
  })

  it('requires confirmation and deletes a folder', async () => {
    const { wrapper } = await mountPage()

    confirm.mockReturnValue(false)
    await buttonIn(rowFor(wrapper, 'Archive'), 'Delete').trigger('click')
    expect(deleteFolder).not.toHaveBeenCalled()

    confirm.mockReturnValue(true)
    await buttonIn(rowFor(wrapper, 'Archive'), 'Delete').trigger('click')
    await flushPromises()
    expect(deleteFolder).toHaveBeenCalledWith(3)
    expect(wrapper.find('[role="status"]').text()).toContain('Folder deleted.')
    expect(wrapper.text()).not.toContain('Archive')
  })

  it('surfaces update and delete failures', async () => {
    vi.mocked(updateFolder).mockRejectedValue(new Error('Folder not empty'))
    vi.mocked(deleteFolder).mockRejectedValue(new Error('Folder still in use'))
    confirm.mockReturnValue(true)
    const { wrapper } = await mountPage()

    await buttonIn(rowFor(wrapper, 'Taxes'), 'Edit / Move').trigger('click')
    await editRow(wrapper, 1).find('#edit-name-1').setValue('Renamed')
    await buttonIn(editRow(wrapper, 1), 'Save').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain('Folder not empty')
    expect(wrapper.find('#edit-name-1').exists()).toBe(true)

    await buttonIn(editRow(wrapper, 1), 'Cancel').trigger('click')
    await buttonIn(rowFor(wrapper, 'Taxes'), 'Delete').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain(
      'Folder still in use',
    )
  })
})
