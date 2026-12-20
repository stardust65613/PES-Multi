
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import MainLayout from '@/layouts/MainLayout.vue'
import FilePreviewModal from '@/components/files/FilePreviewModal.vue'
import FileImageThumbnail from '@/components/files/FileImageThumbnail.vue'
import { useFilesStore } from '@/stores/files'
import { useFoldersStore } from '@/stores/folders'
import type { FileMetadata } from '@/types/file'
import { formatBytes, formatDateTime } from '@/utils/format'
import { resolvePreviewKind } from '@/utils/file-preview'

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

function getFolderName(folderId: number | null): string {
  if (folderId === null) return 'Root'
  return foldersStore.folderMap.get(folderId)?.name ?? `Folder #${folderId}`
}

function isImageFile(item: FileMetadata): boolean {
  return resolvePreviewKind(item.mime_type) === 'image'
}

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
    uploadError.value = 'Vui lòng chọn ít nhất một file.'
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
      await filesStore.upload(
        file,
        parsedFolderId,
        (pct) => {
          uploadProgress.value = Math.round(
            ((completedFiles + pct / 100) / filesToUpload.length) * 100,
          )
        },
      )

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
      err instanceof Error ? err.message : 'Upload file thất bại.'

    // Refresh danh sách để hiển thị các file đã upload thành công
    // trước khi gặp lỗi.
    await filesStore.fetchFiles()
  } finally {
    uploading.value = false
  }
}

async function handleDownload(item: FileMetadata) {
  actionError.value = ''

  try {
    await filesStore.download(item)
  } catch (err) {
    actionError.value =
      err instanceof Error ? err.message : 'Tải file xuống thất bại.'
  }
}

async function handleDelete(item: FileMetadata): Promise<boolean> {
  actionError.value = ''

  const confirmed = window.confirm(
    `Bạn có chắc chắn muốn xóa file "${item.original_name}" không?`,
  )

  if (!confirmed) return false

  try {
    await filesStore.remove(item.file_id)
    return true
  } catch (err) {
    actionError.value =
      err instanceof Error ? err.message : 'Xóa file thất bại.'
    return false
  }
}

async function handlePreviewDelete(item: FileMetadata) {
  const deleted = await handleDelete(item)

  if (deleted) {
    previewTarget.value = null
  }
}

onMounted(async () => {
  await Promise.all([
    filesStore.fetchFiles(),
    foldersStore.fetchFolders(),
  ])
})
</script>

<template>
  <MainLayout>
    <div class="page-head">
      <div>
        <h1>Files</h1>
        <p class="muted">
          Upload nhiều file, xem trước, tải xuống và xóa file mã hóa.
        </p>
      </div>
    </div>

    <section class="upload-bar">
      <form class="upload-form" @submit.prevent="handleUpload">
        <input
          ref="fileInputRef"
          type="file"
          multiple
          :disabled="uploading"
          @change="onFileChange"
        />

        <select v-model="uploadFolderId" :disabled="uploading">
          <option value="">Root (không chọn folder)</option>
          <option
            v-for="folder in foldersStore.folders"
            :key="folder.id"
            :value="String(folder.id)"
          >
            {{ folder.name }}
          </option>
        </select>

        <button
          type="submit"
          class="btn-primary"
          :disabled="uploading || selectedFilesForUpload.length === 0"
        >
          {{
            uploading
              ? `Đang tải (${uploadProgress}%)`
              : `Upload ${selectedFilesForUpload.length} file`
          }}
        </button>
      </form>

      <p v-if="selectedFilesForUpload.length > 0" class="muted selected-info">
        Đã chọn {{ selectedFilesForUpload.length }} file
        ({{
          formatBytes(
            selectedFilesForUpload.reduce(
              (total, file) => total + file.size,
              0,
            ),
          )
        }})
      </p>

      <div v-if="uploading" class="progress-track">
        <div
          class="progress-fill"
          :style="{ width: `${uploadProgress}%` }"
        />
      </div>

      <p v-if="uploading" class="muted">
        Đang upload {{ uploadProgress }}% tổng tiến trình.
      </p>

      <p v-if="uploadError" class="err">{{ uploadError }}</p>
    </section>

    <section class="toolbar">
      <input
        v-model="searchQuery"
        type="search"
        placeholder="Tìm theo tên file..."
        class="search-input"
      />

      <select v-model="filterFolder">
        <option value="all">Tất cả folder</option>
        <option value="root">Root</option>
        <option
          v-for="folder in foldersStore.folders"
          :key="folder.id"
          :value="String(folder.id)"
        >
          {{ folder.name }}
        </option>
      </select>

      <select v-model="sortBy">
        <option value="date">Sắp xếp: Mới nhất</option>
        <option value="name">Sắp xếp: Tên (A-Z)</option>
        <option value="size">Sắp xếp: Dung lượng</option>
      </select>

      <div class="view-toggle">
        <button
          type="button"
          :class="{ active: viewMode === 'list' }"
          @click="viewMode = 'list'"
        >
          List
        </button>

        <button
          type="button"
          :class="{ active: viewMode === 'grid' }"
          @click="viewMode = 'grid'"
        >
          Grid
        </button>
      </div>
    </section>

    <p v-if="actionError" class="err">{{ actionError }}</p>

    <section class="content-box">
      <p v-if="filesStore.loading" class="muted">
        Đang tải danh sách file...
      </p>

      <p v-else-if="filesStore.error" class="err">
        {{ filesStore.error }}
      </p>

      <p v-else-if="filteredFiles.length === 0" class="muted">
        Không có file nào khớp điều kiện.
      </p>

      <!-- List view -->
      <table v-else-if="viewMode === 'list'" class="table">
        <thead>
          <tr>
            <th>Tên file</th>
            <th>Folder</th>
            <th>Loại</th>
            <th>Dung lượng</th>
            <th>Cập nhật</th>
            <th>Thao tác</th>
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

                <span class="file-name">
                  {{ item.original_name }}
                </span>
              </div>
            </td>

            <td>{{ getFolderName(item.folder_id) }}</td>
            <td>{{ item.mime_type }}</td>
            <td>{{ formatBytes(item.size_bytes) }}</td>
            <td>{{ formatDateTime(item.updated_at) }}</td>

            <td class="actions">
              <button
                v-if="!isImageFile(item)"
                type="button"
                class="btn"
                @click="previewTarget = item"
              >
                Preview
              </button>

              <button
                type="button"
                class="btn"
                @click="handleDownload(item)"
              >
                Download
              </button>

              <button
                type="button"
                class="btn-danger"
                @click="handleDelete(item)"
              >
                Delete
              </button>
            </td>
          </tr>
        </tbody>
      </table>

      <!-- Grid view -->
      <div v-else class="grid">
        <div
          v-for="item in filteredFiles"
          :key="item.file_id"
          class="grid-item"
        >
          <FileImageThumbnail
            v-if="isImageFile(item)"
            :file="item"
            class="grid-thumbnail"
            @click="previewTarget = $event"
          />

          <strong class="file-title">
            {{ item.original_name }}
          </strong>

          <span class="muted">
            {{ getFolderName(item.folder_id) }}
          </span>

          <span class="muted">
            {{ formatBytes(item.size_bytes) }} ·
            {{ formatDateTime(item.updated_at) }}
          </span>

          <div class="actions">
            <button
              v-if="!isImageFile(item)"
              type="button"
              class="btn"
              @click="previewTarget = item"
            >
              Preview
            </button>

            <button
              type="button"
              class="btn"
              @click="handleDownload(item)"
            >
              Download
            </button>

            <button
              type="button"
              class="btn-danger"
              @click="handleDelete(item)"
            >
              Delete
            </button>
          </div>
        </div>
      </div>
    </section>

    <FilePreviewModal
      :file="previewTarget"
      @close="previewTarget = null"
      @download="handleDownload"
      @delete="handlePreviewDelete"
    />
  </MainLayout>
</template>

<style scoped>
.page-head {
  margin-bottom: 16px;
}

h1 {
  margin: 0 0 4px;
  font-size: 22px;
}

.muted {
  margin: 0;
  color: var(--text-muted);
  font-size: 13px;
}

.upload-bar,
.toolbar,
.content-box {
  background: var(--surface);
  border: 1px solid var(--border-color);
  padding: 16px;
  margin-bottom: 16px;
}

.upload-form,
.toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.selected-info {
  margin-top: 10px;
}

.search-input {
  flex: 1;
  min-width: 180px;
  padding: 7px 10px;
  border: 1px solid var(--border-color);
}

select {
  padding: 7px 10px;
  border: 1px solid var(--border-color);
  background: var(--surface);
}

.view-toggle {
  display: flex;
}

.view-toggle button {
  padding: 7px 12px;
  background: var(--surface);
  border: 1px solid var(--border-color);
}

.view-toggle button.active {
  background: var(--surface-muted);
  font-weight: 600;
}

.btn-primary {
  padding: 8px 14px;
  background: var(--accent);
  color: var(--button-text);
  border: 1px solid var(--accent);
  font-weight: 600;
}

.btn-primary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn {
  padding: 5px 10px;
  background: var(--surface);
  border: 1px solid var(--border-color);
  font-size: 12px;
}

.btn-danger {
  padding: 5px 10px;
  background: var(--surface);
  color: var(--danger);
  border: 1px solid var(--danger);
  font-size: 12px;
}

.progress-track {
  margin-top: 10px;
  height: 6px;
  background: var(--surface-muted);
  border: 1px solid var(--border-subtle);
}

.progress-fill {
  height: 100%;
  background: var(--accent);
  transition: width 0.2s ease;
}

.table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.table th,
.table td {
  padding: 10px 8px;
  border-top: 1px solid var(--border-subtle);
  text-align: left;
}

.file-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 180px;
}

.file-name {
  overflow-wrap: anywhere;
}

.actions {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 12px;
}

.grid-item {
  border: 1px solid var(--border-color);
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.grid-thumbnail {
  width: 100%;
  height: 160px;
}

.grid-thumbnail :deep(.thumbnail) {
  width: 100%;
  height: 160px;
}

.file-title {
  word-break: break-word;
  font-size: 14px;
}

.err {
  color: var(--danger);
  font-size: 13px;
  margin: 8px 0 0;
}
</style>
