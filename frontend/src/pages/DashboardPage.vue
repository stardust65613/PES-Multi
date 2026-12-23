<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import MainLayout from '@/layouts/MainLayout.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatBytes, formatDateTime } from '@shared/format'
import { checkHealth } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useFilesStore } from '@/stores/files'
import { useFoldersStore } from '@/stores/folders'

const authStore = useAuthStore()
const filesStore = useFilesStore()
const foldersStore = useFoldersStore()

const healthState = ref<'checking' | 'ok' | 'error'>('checking')
const healthDetail = ref('')

const recentFiles = computed(() =>
  [...filesStore.files]
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
    .slice(0, 6),
)

const totalBytes = computed(() =>
  filesStore.files.reduce((total, file) => total + file.size_bytes, 0),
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
    <div class="view-enter">
      <div class="page-head">
        <div>
          <h1 class="page-title">Overview</h1>
          <p class="page-lede">
            The state of your private archive at a glance.
          </p>
        </div>
        <div class="page-head-actions">
          <RouterLink class="btn btn-primary" to="/files">
            <ArchiveIcon name="upload" :size="16" />
            Manage files
          </RouterLink>
        </div>
      </div>

      <div class="overview-grid">
        <section class="panel vault-folio">
          <div class="panel-head">
            <h2 class="panel-title">Vault folio</h2>
            <span
              class="stamp"
              :class="
                authStore.isVaultUnlocked()
                  ? 'stamp stamp-active'
                  : 'stamp stamp-disabled'
              "
            >
              {{ authStore.isVaultUnlocked() ? 'Unlocked' : 'Locked' }}
            </span>
          </div>
          <div class="panel-body">
            <p class="vault-statement">
              {{
                authStore.isVaultUnlocked()
                  ? 'Your Master Key is held in memory for this session.'
                  : 'Your Master Key is not in memory. Sign in again to unlock encrypted actions.'
              }}
            </p>
            <dl class="folio-meta">
              <div>
                <dt>Account</dt>
                <dd>{{ authStore.user?.username ?? '—' }}</dd>
              </div>
              <div>
                <dt>Role</dt>
                <dd>{{ authStore.user?.role ?? 'USER' }}</dd>
              </div>
              <div>
                <dt>Session ends</dt>
                <dd>{{ formatDateTime(authStore.user?.expires_at) }}</dd>
              </div>
            </dl>
            <div class="folio-actions">
              <RouterLink class="btn btn-sm" to="/account">
                <ArchiveIcon name="user" :size="15" />
                Account &amp; password
              </RouterLink>
              <RouterLink class="btn btn-sm" to="/activity">
                <ArchiveIcon name="activity" :size="15" />
                View activity
              </RouterLink>
            </div>
          </div>
        </section>

        <section class="panel totals-panel">
          <div class="panel-head">
            <h2 class="panel-title">Collection ledger</h2>
            <span
              class="stamp"
              :class="
                healthState === 'ok'
                  ? 'stamp stamp-active'
                  : healthState === 'error'
                    ? 'stamp stamp-disabled'
                    : 'stamp stamp-pending'
              "
            >
              {{
                healthState === 'ok'
                  ? 'Backend healthy'
                  : healthState === 'error'
                    ? 'Backend offline'
                    : 'Checking backend'
              }}
            </span>
          </div>
          <div class="ledger-rows">
            <div class="ledger-row">
              <span class="ledger-label">Files</span>
              <span class="ledger-value">{{ filesStore.files.length }}</span>
            </div>
            <div class="ledger-row">
              <span class="ledger-label">Folders</span>
              <span class="ledger-value">{{ foldersStore.folders.length }}</span>
            </div>
            <div class="ledger-row">
              <span class="ledger-label">Total file size</span>
              <span class="ledger-value">{{ formatBytes(totalBytes) }}</span>
            </div>
          </div>
          <div v-if="healthDetail" class="panel-body health-error">
            <p class="form-error">
              <ArchiveIcon name="alert" :size="16" />
              <span>{{ healthDetail }}</span>
            </p>
          </div>
          <div class="panel-body totals-foot">
            <button
              type="button"
              class="btn btn-sm"
              :disabled="healthState === 'checking'"
              @click="refreshHealth"
            >
              <ArchiveIcon name="refresh" :size="15" />
              Recheck backend
            </button>
            <RouterLink class="btn btn-sm btn-ghost" to="/folders">
              Organize folders
              <ArchiveIcon name="arrow-right" :size="15" />
            </RouterLink>
          </div>
        </section>
      </div>

      <section class="panel recent-panel">
        <div class="panel-head">
          <h2 class="panel-title">Recent files</h2>
          <RouterLink class="btn btn-sm btn-ghost" to="/files">
            View all files
            <ArchiveIcon name="arrow-right" :size="15" />
          </RouterLink>
        </div>

        <div v-if="filesStore.loading" class="empty-state" role="status">
          Loading file records…
        </div>
        <div v-else-if="filesStore.error" class="empty-state">
          <strong>Could not load files</strong>
          {{ filesStore.error }}
        </div>
        <div v-else-if="recentFiles.length === 0" class="empty-state">
          <strong>Your archive is empty</strong>
          Upload your first encrypted file from the Files page.
        </div>
        <div v-else class="table-wrap">
          <table class="ledger">
            <thead>
              <tr>
                <th>File</th>
                <th>Type</th>
                <th>Size</th>
                <th>Uploaded</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in recentFiles" :key="item.file_id">
                <td class="cell-primary">{{ item.original_name }}</td>
                <td class="cell-muted">{{ item.mime_type }}</td>
                <td class="cell-mono">{{ formatBytes(item.size_bytes) }}</td>
                <td class="cell-muted">{{ formatDateTime(item.created_at) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </MainLayout>
</template>

<style scoped>
.overview-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr);
  gap: 20px;
  margin-bottom: 20px;
}

.vault-folio {
  background:
    linear-gradient(135deg, rgba(47, 74, 59, 0.07), transparent 55%),
    var(--surface);
}

.vault-statement {
  font-family: var(--font-display);
  font-size: 1.2rem;
  line-height: 1.38;
  color: var(--ink);
  margin-bottom: 18px;
  max-width: 38ch;
}

.folio-meta {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin: 0 0 18px;
  padding: 14px 0;
  border-top: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
}

.folio-meta dt {
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--ink-muted);
  margin-bottom: 4px;
}

.folio-meta dd {
  margin: 0;
  font-size: 0.86rem;
  font-weight: 500;
  color: var(--ink-soft);
  overflow-wrap: anywhere;
}

.folio-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.totals-panel {
  display: flex;
  flex-direction: column;
}

.ledger-rows {
  padding: 8px 20px;
  flex: 1;
}

.ledger-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 16px;
  padding: 13px 0;
  border-bottom: 1px solid var(--line);
}

.ledger-row:last-child {
  border-bottom: 0;
}

.ledger-label {
  font-size: 0.82rem;
  color: var(--ink-muted);
}

.ledger-value {
  font-family: var(--font-display);
  font-size: 1.18rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.totals-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  border-top: 1px solid var(--line);
  padding-top: 14px;
}

.health-error {
  padding-top: 0;
  padding-bottom: 0;
}

.recent-panel {
  overflow: hidden;
}

@media (max-width: 860px) {
  .overview-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 520px) {
  .folio-meta {
    grid-template-columns: 1fr;
    gap: 10px;
  }
}
</style>
