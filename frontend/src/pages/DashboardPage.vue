<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import MainLayout from '@/layouts/MainLayout.vue'
import { checkHealth } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useFilesStore } from '@/stores/files'
import { useFoldersStore } from '@/stores/folders'
import { formatBytes, formatDateTime } from '@/utils/format'

const authStore = useAuthStore()
const filesStore = useFilesStore()
const foldersStore = useFoldersStore()

const healthState = ref<'checking' | 'ok' | 'error'>('checking')
const healthDetail = ref('')

const recentFiles = computed(() =>
  [...filesStore.files]
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
    .slice(0, 5),
)

async function refreshHealth() {
  healthState.value = 'checking'
  healthDetail.value = ''
  try {
    const res = await checkHealth()
    if (res.status === 'ok') {
      healthState.value = 'ok'
    } else {
      healthState.value = 'error'
      healthDetail.value = 'Unexpected health response'
    }
  } catch (err) {
    healthState.value = 'error'
    healthDetail.value =
      err instanceof Error ? err.message : 'Unable to reach backend'
  }
}

onMounted(async () => {
  await Promise.all([
    refreshHealth(),
    filesStore.fetchFiles(),
    foldersStore.fetchFolders(),
  ])
})
</script>

<template>
  <MainLayout>
    <div class="page-head">
      <div>
        <h1>Dashboard</h1>
        <p class="muted">Tổng quan trạng thái hệ thống và dữ liệu hiện tại.</p>
      </div>
      <RouterLink class="action-link" to="/files">Quản lý Files</RouterLink>
    </div>

    <section class="metrics-strip">
      <div class="metric-box">
        <span class="metric-label">Total Files</span>
        <strong class="metric-value">{{ filesStore.files.length }}</strong>
      </div>

      <div class="metric-box">
        <span class="metric-label">Total Folders</span>
        <strong class="metric-value">{{ foldersStore.folders.length }}</strong>
      </div>

      <div class="metric-box">
        <span class="metric-label">Vault Status</span>
        <strong
          class="metric-value"
          :class="authStore.isVaultUnlocked() ? 'ok' : 'err'"
        >
          {{ authStore.isVaultUnlocked() ? 'Unlocked' : 'Locked' }}
        </strong>
      </div>

      <div class="metric-box">
        <span class="metric-label">Backend Health</span>
        <strong
          class="metric-value"
          :class="healthState === 'ok' ? 'ok' : healthState === 'error' ? 'err' : ''"
        >
          {{ healthState }}
        </strong>
        <button type="button" class="mini-btn" @click="refreshHealth">
          Kiểm tra lại
        </button>
      </div>
    </section>

    <p v-if="healthDetail" class="error-text">{{ healthDetail }}</p>

    <section class="section-block">
      <div class="section-head">
        <h2>Files gần đây</h2>
        <RouterLink to="/files">Xem tất cả</RouterLink>
      </div>

      <p v-if="filesStore.loading" class="muted">Đang tải danh sách file...</p>
      <p v-else-if="filesStore.error" class="error-text">{{ filesStore.error }}</p>
      <p v-else-if="recentFiles.length === 0" class="muted">Chưa có file nào.</p>

      <table v-else class="table">
        <thead>
          <tr>
            <th>Tên file</th>
            <th>Loại</th>
            <th>Kích thước</th>
            <th>Ngày tạo</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in recentFiles" :key="item.file_id">
            <td>{{ item.original_name }}</td>
            <td>{{ item.mime_type }}</td>
            <td>{{ formatBytes(item.size_bytes) }}</td>
            <td>{{ formatDateTime(item.created_at) }}</td>
          </tr>
        </tbody>
      </table>
    </section>
  </MainLayout>
</template>

<style scoped>
.page-head,
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.page-head {
  margin-bottom: 20px;
}

h1 {
  margin: 0 0 4px;
  font-size: 22px;
}

h2 {
  margin: 0;
  font-size: 16px;
}

.muted {
  margin: 0;
  color: var(--text-muted);
  font-size: 14px;
}

.action-link {
  padding: 8px 14px;
  background: var(--accent);
  color: var(--button-text);
  font-size: 13px;
  font-weight: 600;
}

.action-link:hover {
  text-decoration: none;
  background: var(--accent-hover);
}

.metrics-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  background: var(--surface);
  border: 1px solid var(--border-color);
  margin-bottom: 24px;
}

.metric-box {
  padding: 16px;
  border-right: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.metric-box:last-child {
  border-right: 0;
}

.metric-label {
  font-size: 12px;
  color: var(--text-muted);
  text-transform: uppercase;
}

.metric-value {
  font-size: 20px;
}

.ok {
  color: var(--success);
}

.err {
  color: var(--danger);
}

.mini-btn {
  align-self: flex-start;
  padding: 4px 8px;
  font-size: 12px;
  background: var(--surface);
  border: 1px solid var(--border-color);
}

.section-block {
  background: var(--surface);
  border: 1px solid var(--border-color);
  padding: 18px;
}

.section-head {
  margin-bottom: 14px;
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

.table th {
  color: var(--text-muted);
  font-weight: 600;
}

.error-text {
  color: var(--danger);
  font-size: 13px;
}

@media (max-width: 900px) {
  .metrics-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .metric-box {
    border-bottom: 1px solid var(--border-subtle);
  }
}

@media (max-width: 520px) {
  .metrics-strip {
    grid-template-columns: 1fr;
  }
}
</style>
