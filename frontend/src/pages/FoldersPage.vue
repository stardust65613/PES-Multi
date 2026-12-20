<script setup lang="ts">
import { onMounted, ref } from 'vue'
import MainLayout from '@/layouts/MainLayout.vue'
import { useFoldersStore } from '@/stores/folders'
import type { Folder } from '@/types/folder'
import { formatDateTime } from '@/utils/format'

const foldersStore = useFoldersStore()

const newFolderName = ref('')
const newParentId = ref<string>('')
const feedbackError = ref('')
const feedbackSuccess = ref('')

const editingFolderId = ref<number | null>(null)
const editName = ref('')
const moveTargetParent = ref<string>('')

async function handleCreate() {
  feedbackError.value = ''
  feedbackSuccess.value = ''

  if (!newFolderName.value.trim()) {
    feedbackError.value = 'Vui lòng nhập tên folder.'
    return
  }

  try {
    await foldersStore.create({
      name: newFolderName.value.trim(),
      parent_folder_id:
        newParentId.value === '' ? undefined : Number(newParentId.value),
    })
    newFolderName.value = ''
    feedbackSuccess.value = 'Đã tạo folder.'
  } catch (err) {
    feedbackError.value =
      err instanceof Error ? err.message : 'Tạo folder thất bại.'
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

async function handleSaveEdit(folder: Folder) {
  feedbackError.value = ''
  feedbackSuccess.value = ''

  const nextParent: number | null =
    moveTargetParent.value === 'root' ? null : Number(moveTargetParent.value)

  if (nextParent !== null && foldersStore.isDescendant(nextParent, folder.id)) {
    feedbackError.value =
      'Không thể di chuyển folder vào chính nó hoặc thư mục con.'
    return
  }

  try {
    await foldersStore.update(folder.id, {
      name: editName.value.trim() || folder.name,
      parent_folder_id: nextParent,
    })
    editingFolderId.value = null
    feedbackSuccess.value = 'Đã cập nhật folder.'
  } catch (err) {
    feedbackError.value =
      err instanceof Error ? err.message : 'Cập nhật folder thất bại.'
  }
}

async function handleDelete(folder: Folder) {
  feedbackError.value = ''
  feedbackSuccess.value = ''

  const ok = window.confirm(`Xóa folder "${folder.name}"?`)
  if (!ok) return

  try {
    await foldersStore.remove(folder.id)
    feedbackSuccess.value = 'Đã xóa folder.'
  } catch (err) {
    feedbackError.value =
      err instanceof Error ? err.message : 'Xóa folder thất bại.'
  }
}

onMounted(() => {
  foldersStore.fetchFolders()
})
</script>

<template>
  <MainLayout>
    <div class="page-head">
      <div>
        <h1>Folders</h1>
        <p class="muted">Tạo, đổi tên, di chuyển (hoặc đưa về root) và xóa folder.</p>
      </div>
    </div>

    <section class="box">
      <h2>Tạo folder mới</h2>
      <form class="create-row" @submit.prevent="handleCreate">
        <input
          v-model="newFolderName"
          type="text"
          placeholder="Tên folder"
          required
        />
        <select v-model="newParentId">
          <option value="">Root folder</option>
          <option v-for="f in foldersStore.folders" :key="f.id" :value="String(f.id)">
            Thuộc: {{ f.name }}
          </option>
        </select>
        <button type="submit" class="btn-primary">Tạo folder</button>
      </form>

      <p v-if="feedbackError" class="err">{{ feedbackError }}</p>
      <p v-if="feedbackSuccess" class="ok">{{ feedbackSuccess }}</p>
    </section>

    <section class="box">
      <h2>Danh sách folder</h2>
      <p v-if="foldersStore.loading" class="muted">Đang tải folder...</p>
      <p v-else-if="foldersStore.error" class="err">{{ foldersStore.error }}</p>
      <p v-else-if="foldersStore.folders.length === 0" class="muted">
        Chưa có folder nào.
      </p>

      <table v-else class="table">
        <thead>
          <tr>
            <th>Tên</th>
            <th>Đường dẫn</th>
            <th>Ngày tạo</th>
            <th>Thao tác</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="folder in foldersStore.folders" :key="folder.id">
            <td>
              <template v-if="editingFolderId === folder.id">
                <input v-model="editName" type="text" />
              </template>
              <template v-else>{{ folder.name }}</template>
            </td>
            <td>
              <template v-if="editingFolderId === folder.id">
                <select v-model="moveTargetParent">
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
                Root
                <span
                  v-for="crumb in foldersStore.getBreadcrumbs(folder.parent_folder_id)"
                  :key="crumb.id"
                >
                  / {{ crumb.name }}
                </span>
              </template>
            </td>
            <td>{{ formatDateTime(folder.created_at) }}</td>
            <td class="actions">
              <template v-if="editingFolderId === folder.id">
                <button type="button" class="btn-primary" @click="handleSaveEdit(folder)">
                  Lưu
                </button>
                <button type="button" class="btn" @click="editingFolderId = null">
                  Hủy
                </button>
              </template>
              <template v-else>
                <button type="button" class="btn" @click="startEdit(folder)">
                  Sửa / Di chuyển
                </button>
                <button type="button" class="btn-danger" @click="handleDelete(folder)">
                  Xóa
                </button>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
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

h2 {
  margin: 0 0 12px;
  font-size: 16px;
}

.muted {
  margin: 0;
  color: var(--text-muted);
  font-size: 13px;
}

.box {
  background: var(--surface);
  border: 1px solid var(--border-color);
  padding: 16px;
  margin-bottom: 16px;
}

.create-row {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}

input,
select {
  padding: 8px 10px;
  border: 1px solid var(--border-color);
  background: var(--surface);
}

.btn-primary {
  padding: 8px 14px;
  background: var(--accent);
  color: var(--button-text);
  border: 1px solid var(--accent);
  font-weight: 600;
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

.actions {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.err {
  color: var(--danger);
  font-size: 13px;
  margin: 10px 0 0;
}

.ok {
  color: var(--success);
  font-size: 13px;
  margin: 10px 0 0;
}
</style>
