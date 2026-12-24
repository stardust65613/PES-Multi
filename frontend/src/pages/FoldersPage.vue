<script setup lang="ts">
import { onMounted, ref } from 'vue'
import MainLayout from '@/layouts/MainLayout.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatDateTime } from '@shared/format'
import { useFoldersStore } from '@/stores/folders'
import type { Folder } from '@/types/folder'

const foldersStore = useFoldersStore()

const newFolderName = ref('')
const newParentId = ref<string>('')
const creating = ref(false)
const feedbackError = ref('')
const feedbackSuccess = ref('')

const editingFolderId = ref<number | null>(null)
const editName = ref('')
const moveTargetParent = ref<string>('')
const savingEdit = ref(false)

async function handleCreate() {
  feedbackError.value = ''
  feedbackSuccess.value = ''

  if (!newFolderName.value.trim()) {
    feedbackError.value = 'Enter a folder name.'
    return
  }

  creating.value = true
  try {
    await foldersStore.create({
      name: newFolderName.value.trim(),
      parent_folder_id:
        newParentId.value === '' ? undefined : Number(newParentId.value),
    })
    newFolderName.value = ''
    newParentId.value = ''
    feedbackSuccess.value = 'Folder created.'
  } catch (err) {
    feedbackError.value =
      err instanceof Error ? err.message : 'Could not create folder.'
  } finally {
    creating.value = false
  }
}

function startEdit(folder: Folder) {
  feedbackError.value = ''
  feedbackSuccess.value = ''
  editingFolderId.value = folder.id
  editName.value = folder.name
  moveTargetParent.value =
    folder.parent_folder_id === null ? 'root' : String(folder.parent_folder_id)
}

function cancelEdit() {
  editingFolderId.value = null
  editName.value = ''
  moveTargetParent.value = ''
}

async function handleSaveEdit(folder: Folder) {
  feedbackError.value = ''
  feedbackSuccess.value = ''

  const nextName = editName.value.trim()
  if (!nextName) {
    feedbackError.value = 'Folder name cannot be empty.'
    return
  }

  const nextParent: number | null =
    moveTargetParent.value === 'root' ? null : Number(moveTargetParent.value)

  if (nextParent !== null && foldersStore.isDescendant(nextParent, folder.id)) {
    feedbackError.value =
      'A folder cannot be moved into itself or one of its descendants.'
    return
  }

  savingEdit.value = true
  try {
    await foldersStore.update(folder.id, {
      name: nextName,
      parent_folder_id: nextParent,
    })
    cancelEdit()
    feedbackSuccess.value = 'Folder updated.'
  } catch (err) {
    feedbackError.value =
      err instanceof Error ? err.message : 'Could not update folder.'
  } finally {
    savingEdit.value = false
  }
}

async function handleDelete(folder: Folder) {
  feedbackError.value = ''
  feedbackSuccess.value = ''

  const ok = window.confirm(
    `Delete folder "${folder.name}"? It must be empty; files are never cascade-deleted.`,
  )
  if (!ok) return

  try {
    await foldersStore.remove(folder.id)
    feedbackSuccess.value = 'Folder deleted.'
  } catch (err) {
    feedbackError.value =
      err instanceof Error ? err.message : 'Could not delete folder.'
  }
}

onMounted(() => {
  foldersStore.fetchFolders()
})
</script>

<template>
  <MainLayout>
    <div class="view-enter">
      <div class="page-head">
        <div>
          <h1 class="page-title">Folders</h1>
          <p class="page-lede">
            Create, rename, move, and remove empty folders. The directory is shared
            across your archive for organization only.
          </p>
        </div>
        <div class="page-head-actions">
          <span class="stamp stamp-neutral">
            {{ foldersStore.folders.length }} folders
          </span>
        </div>
      </div>

      <section class="panel create-panel">
        <div class="panel-head">
          <h2 class="panel-title">New folder</h2>
          <ArchiveIcon name="folder" :size="18" />
        </div>
        <div class="panel-body">
          <form class="create-form" @submit.prevent="handleCreate">
            <div class="field create-name">
              <label class="label" for="new-folder-name">Folder name</label>
              <input
                id="new-folder-name"
                v-model="newFolderName"
                class="input"
                type="text"
                placeholder="e.g. Contracts 2026"
                required
                :disabled="creating"
              />
            </div>

            <div class="field create-parent">
              <label class="label" for="new-folder-parent">Parent folder</label>
              <select
                id="new-folder-parent"
                v-model="newParentId"
                class="select"
                :disabled="creating"
              >
                <option value="">Root</option>
                <option
                  v-for="folder in foldersStore.folders"
                  :key="folder.id"
                  :value="String(folder.id)"
                >
                  {{ folder.name }}
                </option>
              </select>
            </div>

            <button
              type="submit"
              class="btn btn-primary create-submit"
              :disabled="creating"
            >
              <ArchiveIcon name="plus" :size="16" />
              {{ creating ? 'Creating…' : 'Create folder' }}
            </button>
          </form>

          <p v-if="feedbackError" class="form-error" role="alert">
            <ArchiveIcon name="alert" :size="16" />
            <span>{{ feedbackError }}</span>
          </p>
          <p v-if="feedbackSuccess" class="form-success" role="status">
            <ArchiveIcon name="check" :size="16" />
            <span>{{ feedbackSuccess }}</span>
          </p>
        </div>
      </section>

      <section class="panel folders-panel">
        <div class="panel-head">
          <h2 class="panel-title">Folder ledger</h2>
        </div>

        <div v-if="foldersStore.loading" class="empty-state" role="status">
          Loading folders…
        </div>
        <div v-else-if="foldersStore.error" class="empty-state">
          <strong>Could not load folders</strong>
          {{ foldersStore.error }}
        </div>
        <div v-else-if="foldersStore.folders.length === 0" class="empty-state">
          <strong>No folders yet</strong>
          Create a folder above to organize files by subject or project.
        </div>
        <div v-else class="table-wrap">
          <table class="ledger">
            <thead>
              <tr>
                <th>Name</th>
                <th>Path</th>
                <th>Created</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="folder in foldersStore.folders" :key="folder.id">
                <td>
                  <template v-if="editingFolderId === folder.id">
                    <label class="sr-only" :for="`edit-name-${folder.id}`">
                      Folder name
                    </label>
                    <input
                      :id="`edit-name-${folder.id}`"
                      v-model="editName"
                      class="input input-sm"
                      type="text"
                    />
                  </template>
                  <span v-else class="cell-primary">{{ folder.name }}</span>
                </td>
                <td>
                  <template v-if="editingFolderId === folder.id">
                    <label class="sr-only" :for="`edit-parent-${folder.id}`">
                      Parent folder
                    </label>
                    <select
                      :id="`edit-parent-${folder.id}`"
                      v-model="moveTargetParent"
                      class="select input-sm"
                    >
                      <option value="root">Root</option>
                      <option
                        v-for="candidate in foldersStore.folders"
                        :key="candidate.id"
                        :value="String(candidate.id)"
                        :disabled="foldersStore.isDescendant(candidate.id, folder.id)"
                      >
                        {{ candidate.name }}
                      </option>
                    </select>
                  </template>
                  <template v-else>
                    <span class="cell-muted">
                      Root
                      <template
                        v-for="crumb in foldersStore.getBreadcrumbs(
                          folder.parent_folder_id,
                        )"
                        :key="crumb.id"
                      >
                        / {{ crumb.name }}
                      </template>
                    </span>
                  </template>
                </td>
                <td class="cell-muted nowrap">
                  {{ formatDateTime(folder.created_at) }}
                </td>
                <td>
                  <div class="cell-actions">
                    <template v-if="editingFolderId === folder.id">
                      <button
                        type="button"
                        class="btn btn-sm btn-primary"
                        :disabled="savingEdit"
                        @click="handleSaveEdit(folder)"
                      >
                        <ArchiveIcon name="check" :size="14" />
                        Save
                      </button>
                      <button
                        type="button"
                        class="btn btn-sm"
                        :disabled="savingEdit"
                        @click="cancelEdit"
                      >
                        Cancel
                      </button>
                    </template>
                    <template v-else>
                      <button
                        type="button"
                        class="btn btn-sm"
                        @click="startEdit(folder)"
                      >
                        <ArchiveIcon name="edit" :size="14" />
                        Edit / Move
                      </button>
                      <button
                        type="button"
                        class="btn btn-sm btn-outline-danger"
                        @click="handleDelete(folder)"
                      >
                        <ArchiveIcon name="trash" :size="14" />
                        Delete
                      </button>
                    </template>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </MainLayout>
</template>

<style scoped>
.create-panel {
  margin-bottom: 20px;
}

.create-form {
  display: grid;
  grid-template-columns: minmax(220px, 1.3fr) minmax(180px, 0.9fr) auto;
  gap: 14px;
  align-items: end;
}

.create-form .field {
  margin-bottom: 0;
}

.create-submit {
  min-height: 42px;
}

.folders-panel {
  overflow: hidden;
}

.input-sm {
  min-height: 34px;
  padding: 5px 9px;
  font-size: 0.82rem;
  min-width: 130px;
}

.nowrap {
  white-space: nowrap;
}

@media (max-width: 800px) {
  .create-form {
    grid-template-columns: 1fr;
  }

  .create-submit {
    width: 100%;
  }
}
</style>
