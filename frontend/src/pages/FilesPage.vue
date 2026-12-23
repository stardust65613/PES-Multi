<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import MainLayout from '@/layouts/MainLayout.vue'
import FilePreviewModal from '@/components/files/FilePreviewModal.vue'
import FileImageThumbnail from '@/components/files/FileImageThumbnail.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatBytes, formatDateTime } from '@shared/format'
import { useAuthStore } from '@/stores/auth'
import { useFilesStore } from '@/stores/files'
import { useFoldersStore } from '@/stores/folders'
import type { FileMetadata } from '@/types/file'
import { resolvePreviewKind } from '@/utils/file-preview'

const authStore = useAuthStore()
const filesStore = useFilesStore()
const foldersStore = useFoldersStore()

const fileInputRef = ref<HTMLInputElement | null>(null)
const selectedFilesForUpload = ref<File[]>([])
const uploadFolderId = ref<string>('')
const uploadProgress = ref<number>(0)
const uploading = ref(false)
const uploadError = ref('')

const searchQuery = ref('')
const filterFolder = ref<string>('all')
const sortBy = ref<'name' | 'size' | 'date'>('date')
const viewMode = ref<'list' | 'grid'>('list')

const previewTarget = ref<FileMetadata | null>(null)
const actionError = ref('')
const actionSuccess = ref('')

const editingFileId = ref<string | null>(null)
const editName = ref('')
const editFolderId = ref<string>('root')
const savingEdit = ref(false)
const editError = ref('')

function getFolderName(folderId: number | null): string {
  if (folderId === null) return 'Root'
  return foldersStore.folderMap.get(folderId)?.name ?? `Folder #${folderId}`
}

function isImageFile(item: FileMetadata): boolean {
  return resolvePreviewKind(item.mime_type) === 'image'
}

const selectedBytes = computed(() =>
  selectedFilesForUpload.value.reduce((total, file) => total + file.size, 0),
)

const filteredFiles = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()

  const list = filesStore.files.filter((item) => {
    const matchesName = !q || item.original_name.toLowerCase().includes(q)
    if (!matchesName) return false

    if (filterFolder.value === 'all') return true
    if (filterFolder.value === 'root') return item.folder_id === null
    return String(item.folder_id) === filterFolder.value
  })

  return [...list].sort((a, b) => {
    if (sortBy.value === 'name') {
      return a.original_name.localeCompare(b.original_name)
    }
    if (sortBy.value === 'size') {
      return b.size_bytes - a.size_bytes
    }
    return b.created_at.localeCompare(a.created_at)
  })
})

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  selectedFilesForUpload.value = Array.from(input.files ?? [])
  uploadError.value = ''
  uploadProgress.value = 0
}

async function handleUpload() {
  uploadError.value = ''

  if (selectedFilesForUpload.value.length === 0) {
    uploadError.value = 'Select at least one file to upload.'
    return
  }

  uploading.value = true
  uploadProgress.value = 0

  const parsedFolderId =
    uploadFolderId.value === '' ? null : Number(uploadFolderId.value)

  const filesToUpload = [...selectedFilesForUpload.value]
  let completedFiles = 0

  try {
    for (const file of filesToUpload) {
      await filesStore.upload(file, parsedFolderId, (pct) => {
        uploadProgress.value = Math.round(
          ((completedFiles + pct / 100) / filesToUpload.length) * 100,
        )
      })

      completedFiles++
      uploadProgress.value = Math.round(
        (completedFiles / filesToUpload.length) * 100,
      )
    }

    selectedFilesForUpload.value = []

    if (fileInputRef.value) {
      fileInputRef.value.value = ''
    }

    await filesStore.fetchFiles()
    uploadProgress.value = 100
  } catch (err) {
    uploadError.value =
      err instanceof Error ? err.message : 'File upload failed.'

    await filesStore.fetchFiles()
  } finally {
    uploading.value = false
  }
}

async function handleDownload(item: FileMetadata) {
  actionError.value = ''
  actionSuccess.value = ''

  try {
    await filesStore.download(item)
  } catch (err) {
    actionError.value =
      err instanceof Error ? err.message : 'Download failed.'
  }
}

async function handleDelete(item: FileMetadata): Promise<boolean> {
  actionError.value = ''
  actionSuccess.value = ''

  const confirmed = window.confirm(
    `Delete "${item.original_name}"? This cannot be undone.`,
  )
  if (!confirmed) return false

  try {
    await filesStore.remove(item.file_id)
    if (editingFileId.value === item.file_id) {
      cancelEditFile()
    }
    return true
  } catch (err) {
    actionError.value =
      err instanceof Error ? err.message : 'Delete failed.'
    return false
  }
}

function startEditFile(item: FileMetadata) {
  actionError.value = ''
  actionSuccess.value = ''
  editError.value = ''
  editingFileId.value = item.file_id
  editName.value = item.original_name
  editFolderId.value =
    item.folder_id === null ? 'root' : String(item.folder_id)
  previewTarget.value = null
}

function cancelEditFile() {
  editingFileId.value = null
  editName.value = ''
  editFolderId.value = 'root'
  editError.value = ''
}

async function handleSaveEdit() {
  actionError.value = ''
  actionSuccess.value = ''
  editError.value = ''

  const activeId = editingFileId.value
  if (!activeId) return

  const nextName = editName.value.trim()
  if (!nextName) {
    editError.value = 'File name cannot be empty.'
    return
  }

  const nextFolderId =
    editFolderId.value === 'root' ? null : Number(editFolderId.value)

  savingEdit.value = true
  try {
    await filesStore.updateMetadata(activeId, {
      name: nextName,
      folder_id: nextFolderId,
    })
    cancelEditFile()
    actionSuccess.value = 'File details updated.'
  } catch (err) {
    editError.value =
      err instanceof Error ? err.message : 'Could not update file details.'
  } finally {
    savingEdit.value = false
  }
}

async function handlePreviewDelete(item: FileMetadata) {
  const deleted = await handleDelete(item)
  if (deleted) {
    previewTarget.value = null
  }
}

onMounted(async () => {
  await Promise.all([filesStore.fetchFiles(), foldersStore.fetchFolders()])
})
</script>

<template>
  <MainLayout>
    <div class="view-enter">
      <div class="page-head">
        <div>
          <h1 class="page-title">Files</h1>
          <p class="page-lede">
            Upload encrypted files, rename or move them between folders, preview
            supported formats, download, and remove items from your archive.
          </p>
        </div>
        <div class="page-head-actions">
          <span class="stamp stamp-neutral">{{ filesStore.files.length }} files</span>
        </div>
      </div>

      <div v-if="!authStore.isVaultUnlocked()" class="alert alert-warning vault-note">
        <ArchiveIcon name="lock" :size="18" />
        <div>
          <strong>Vault locked.</strong>
          Uploads, previews, and downloads will return 423 until you sign in again.
        </div>
      </div>

      <section class="panel upload-panel">
        <div class="panel-head">
          <h2 class="panel-title">Upload files</h2>
          <span class="hint">Maximum 100 MiB per request</span>
        </div>
        <div class="panel-body">
          <form class="upload-form" @submit.prevent="handleUpload">
            <div class="upload-fields">
              <div class="field upload-file-field">
                <label class="label" for="file-picker">Choose files</label>
                <input
                  id="file-picker"
                  ref="fileInputRef"
                  class="file-input"
                  type="file"
                  multiple
                  :disabled="uploading"
                  @change="onFileChange"
                />
              </div>

              <div class="field upload-folder-field">
                <label class="label" for="upload-folder">Destination folder</label>
                <select
                  id="upload-folder"
                  v-model="uploadFolderId"
                  class="select"
                  :disabled="uploading"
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
                class="btn btn-primary upload-submit"
                :disabled="uploading || selectedFilesForUpload.length === 0"
              >
                <ArchiveIcon name="upload" :size="16" />
                {{
                  uploading
                    ? `Uploading (${uploadProgress}%)`
                    : `Upload ${selectedFilesForUpload.length || ''} file${selectedFilesForUpload.length === 1 ? '' : 's'}`
                }}
              </button>
            </div>

            <p v-if="selectedFilesForUpload.length > 0" class="hint selected-info">
              Selected {{ selectedFilesForUpload.length }} file{{
                selectedFilesForUpload.length === 1 ? '' : 's'
              }}
              ({{ formatBytes(selectedBytes) }})
            </p>

            <div
              v-if="uploading"
              class="progress-track"
              role="progressbar"
              :aria-valuenow="uploadProgress"
              aria-valuemin="0"
              aria-valuemax="100"
            >
              <div class="progress-fill" :style="{ width: `${uploadProgress}%` }" />
            </div>

            <p v-if="uploadError" class="form-error" role="alert">
              <ArchiveIcon name="alert" :size="16" />
              <span>{{ uploadError }}</span>
            </p>
          </form>
        </div>
      </section>

      <section class="toolbar-panel">
        <div class="search-field">
          <ArchiveIcon name="search" :size="17" />
          <label class="sr-only" for="file-search">Search files</label>
          <input
            id="file-search"
            v-model="searchQuery"
            type="search"
            class="input"
            placeholder="Search by file name…"
          />
        </div>

        <div class="toolbar-controls">
          <label class="sr-only" for="filter-folder">Filter by folder</label>
          <select id="filter-folder" v-model="filterFolder" class="select toolbar-select">
            <option value="all">All folders</option>
            <option value="root">Root only</option>
            <option
              v-for="folder in foldersStore.folders"
              :key="folder.id"
              :value="String(folder.id)"
            >
              {{ folder.name }}
            </option>
          </select>

          <label class="sr-only" for="sort-files">Sort files</label>
          <select id="sort-files" v-model="sortBy" class="select toolbar-select">
            <option value="date">Newest first</option>
            <option value="name">Name A–Z</option>
            <option value="size">Largest first</option>
          </select>

          <div class="view-toggle" role="group" aria-label="View mode">
            <button
              type="button"
              :class="{ active: viewMode === 'list' }"
              :aria-pressed="viewMode === 'list'"
              @click="viewMode = 'list'"
            >
              List
            </button>
            <button
              type="button"
              :class="{ active: viewMode === 'grid' }"
              :aria-pressed="viewMode === 'grid'"
              @click="viewMode = 'grid'"
            >
              Grid
            </button>
          </div>
        </div>
      </section>

      <section v-if="editingFileId" class="panel edit-panel">
        <div class="panel-head">
          <h2 class="panel-title">Edit file details</h2>
          <span class="cell-mono">{{ editingFileId }}</span>
        </div>
        <div class="panel-body">
          <form class="edit-form" @submit.prevent="handleSaveEdit">
            <div class="field edit-name-field">
              <label class="label" for="edit-file-name">File name</label>
              <input
                id="edit-file-name"
                v-model="editName"
                class="input"
                type="text"
                required
                :disabled="savingEdit"
              />
            </div>

            <div class="field edit-folder-field">
              <label class="label" for="edit-file-folder">Folder</label>
              <select
                id="edit-file-folder"
                v-model="editFolderId"
                class="select"
                :disabled="savingEdit"
              >
                <option value="root">Root</option>
                <option
                  v-for="folder in foldersStore.folders"
                  :key="folder.id"
                  :value="String(folder.id)"
                >
                  {{ folder.name }}
                </option>
              </select>
            </div>

            <div class="edit-actions">
              <button
                type="submit"
                class="btn btn-primary"
                :disabled="savingEdit"
              >
                <ArchiveIcon name="check" :size="16" />
                {{ savingEdit ? 'Saving…' : 'Save changes' }}
              </button>
              <button
                type="button"
                class="btn"
                :disabled="savingEdit"
                @click="cancelEditFile"
              >
                Cancel
              </button>
            </div>
          </form>

          <p v-if="editError" class="form-error edit-error" role="alert">
            <ArchiveIcon name="alert" :size="16" />
            <span>{{ editError }}</span>
          </p>
          <p class="hint edit-hint">
            Renaming or moving a file updates encrypted metadata only; file
            contents and ownership stay unchanged.
          </p>
        </div>
      </section>

      <p v-if="actionError" class="form-error action-error" role="alert">
        <ArchiveIcon name="alert" :size="16" />
        <span>{{ actionError }}</span>
      </p>
      <p v-if="actionSuccess" class="form-success action-success" role="status">
        <ArchiveIcon name="check" :size="16" />
        <span>{{ actionSuccess }}</span>
      </p>

      <section
        class="panel files-panel"
        :class="{ 'files-panel--list': viewMode === 'list' }"
      >
        <div v-if="filesStore.loading" class="empty-state" role="status">
          Loading file records…
        </div>
        <div v-else-if="filesStore.error" class="empty-state">
          <strong>Could not load files</strong>
          {{ filesStore.error }}
        </div>
        <div v-else-if="filteredFiles.length === 0" class="empty-state">
          <strong>{{ filesStore.files.length === 0 ? 'No files yet' : 'No matches' }}</strong>
          {{
            filesStore.files.length === 0
              ? 'Upload a file above to begin your private archive.'
              : 'Adjust the search or folder filter to see more files.'
          }}
        </div>

        <div v-else-if="viewMode === 'list'" class="table-wrap">
          <table class="ledger">
            <thead>
              <tr>
                <th>File</th>
                <th>Folder</th>
                <th>Type</th>
                <th>Size</th>
                <th>Updated</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in filteredFiles" :key="item.file_id">
                <td>
                  <div class="file-cell">
                    <FileImageThumbnail
                      v-if="isImageFile(item)"
                      :file="item"
                      @click="previewTarget = $event"
                    />
                    <span class="cell-primary">{{ item.original_name }}</span>
                  </div>
                </td>
                <td class="cell-muted">{{ getFolderName(item.folder_id) }}</td>
                <td class="cell-muted">{{ item.mime_type }}</td>
                <td class="cell-mono">{{ formatBytes(item.size_bytes) }}</td>
                <td class="cell-muted nowrap">{{ formatDateTime(item.updated_at) }}</td>
                <td>
                  <div class="cell-actions">
                    <button
                      v-if="!isImageFile(item)"
                      type="button"
                      class="btn btn-sm"
                      @click="previewTarget = item"
                    >
                      <ArchiveIcon name="eye" :size="14" />
                      Preview
                    </button>
                    <button
                      type="button"
                      class="btn btn-sm"
                      @click="startEditFile(item)"
                    >
                      <ArchiveIcon name="edit" :size="14" />
                      Edit
                    </button>
                    <button
                      type="button"
                      class="btn btn-sm"
                      @click="handleDownload(item)"
                    >
                      <ArchiveIcon name="download" :size="14" />
                      Download
                    </button>
                    <button
                      type="button"
                      class="btn btn-sm btn-outline-danger"
                      @click="handleDelete(item)"
                    >
                      <ArchiveIcon name="trash" :size="14" />
                      Delete
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-else class="file-grid">
          <article
            v-for="item in filteredFiles"
            :key="item.file_id"
            class="file-card"
          >
            <FileImageThumbnail
              v-if="isImageFile(item)"
              :file="item"
              class="card-thumb"
              @click="previewTarget = $event"
            />
            <div v-else class="card-file-mark">
              <ArchiveIcon name="files" :size="26" />
            </div>

            <div class="card-body">
              <h3 class="card-title">{{ item.original_name }}</h3>
              <p class="cell-muted">{{ getFolderName(item.folder_id) }}</p>
              <p class="card-meta">
                {{ formatBytes(item.size_bytes) }} · {{ formatDateTime(item.updated_at) }}
              </p>
              <div class="cell-actions">
                <button
                  v-if="!isImageFile(item)"
                  type="button"
                  class="btn btn-sm"
                  @click="previewTarget = item"
                >
                  <ArchiveIcon name="eye" :size="14" />
                  Preview
                </button>
                <button
                  type="button"
                  class="btn btn-sm"
                  :aria-label="`Edit ${item.original_name}`"
                  @click="startEditFile(item)"
                >
                  <ArchiveIcon name="edit" :size="14" />
                </button>
                <button
                  type="button"
                  class="btn btn-sm"
                  :aria-label="`Download ${item.original_name}`"
                  @click="handleDownload(item)"
                >
                  <ArchiveIcon name="download" :size="14" />
                </button>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-danger"
                  :aria-label="`Delete ${item.original_name}`"
                  @click="handleDelete(item)"
                >
                  <ArchiveIcon name="trash" :size="14" />
                </button>
              </div>
            </div>
          </article>
        </div>
      </section>
    </div>

    <FilePreviewModal
      :file="previewTarget"
      @close="previewTarget = null"
      @download="handleDownload"
      @delete="handlePreviewDelete"
    />
  </MainLayout>
</template>

<style scoped>
.vault-note {
  margin-bottom: 18px;
}

.upload-panel {
  margin-bottom: 18px;
}

.edit-panel {
  margin-bottom: 18px;
  border-color: var(--line-strong);
  background:
    linear-gradient(180deg, rgba(242, 232, 211, 0.45), transparent 55%),
    var(--surface);
}

.edit-form {
  display: grid;
  grid-template-columns: minmax(220px, 1.3fr) minmax(180px, 0.9fr) auto;
  gap: 14px;
  align-items: end;
}

.edit-form .field {
  margin-bottom: 0;
}

.edit-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.edit-error {
  margin-top: 12px;
}

.edit-hint {
  margin-top: 12px;
}

.action-success {
  margin: 0 0 14px;
}

.upload-fields {
  display: grid;
  grid-template-columns: minmax(220px, 1.2fr) minmax(180px, 0.8fr) auto;
  gap: 14px;
  align-items: end;
}

.upload-fields .field {
  margin-bottom: 0;
}

.file-input {
  width: 100%;
  padding: 8px;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-sm);
  background: var(--surface-raised);
  font-size: 0.82rem;
}

.file-input::file-selector-button {
  margin-right: 12px;
  padding: 6px 10px;
  border: 1px solid var(--line-strong);
  border-radius: 2px;
  background: var(--surface-muted);
  color: var(--ink);
  font: inherit;
  font-weight: 600;
  cursor: pointer;
}

.upload-submit {
  min-height: 42px;
}

.selected-info {
  margin-top: 12px;
}

.progress-track {
  height: 6px;
  margin-top: 12px;
  background: var(--surface-muted);
  border: 1px solid var(--line);
  overflow: hidden;
}

.progress-fill {
  height: 100%;
  background: var(--moss);
  transition: width 180ms linear;
}

.toolbar-panel {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.search-field {
  position: relative;
  flex: 1;
  min-width: 220px;
  color: var(--ink-muted);
}

.search-field :deep(svg) {
  position: absolute;
  left: 11px;
  top: 50%;
  transform: translateY(-50%);
  pointer-events: none;
}

.search-field .input {
  padding-left: 36px;
}

.toolbar-controls {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
}

.toolbar-select {
  width: auto;
  min-width: 140px;
  min-height: 42px;
}

.view-toggle {
  display: inline-flex;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--surface-raised);
}

.view-toggle button {
  padding: 9px 12px;
  border: 0;
  background: transparent;
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--ink-muted);
}

.view-toggle button + button {
  border-left: 1px solid var(--line-strong);
}

.view-toggle button.active {
  background: var(--moss-soft);
  color: var(--moss-deep);
}

.action-error {
  margin: 0 0 14px;
}

.files-panel {
  overflow: hidden;
}

.file-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 160px;
}

.nowrap {
  white-space: nowrap;
}

.file-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 0;
}

.file-card {
  display: flex;
  flex-direction: column;
  border-right: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
  background: var(--surface);
  min-width: 0;
}

.card-thumb {
  width: 100% !important;
  height: 140px !important;
}

.card-file-mark {
  display: grid;
  place-items: center;
  height: 140px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  border-bottom: 1px solid var(--line);
}

.card-body {
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 5px;
  flex: 1;
}

.card-title {
  font-family: var(--font-display);
  font-size: 1rem;
  overflow-wrap: anywhere;
}

.card-meta {
  font-size: 0.76rem;
  color: var(--ink-muted);
  margin-bottom: 8px;
}

.card-body .cell-actions {
  margin-top: auto;
}

@media (max-width: 900px) {
  .upload-fields,
  .edit-form {
    grid-template-columns: 1fr;
  }

  .upload-submit {
    width: 100%;
  }

  .edit-actions .btn {
    flex: 1;
  }
}

@media (max-width: 720px) {
  .files-panel--list {
    padding: 12px;
  }
}
</style>
