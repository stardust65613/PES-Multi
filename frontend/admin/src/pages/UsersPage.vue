<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import AdminLayout from '@/layouts/AdminLayout.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatDateTime } from '@shared/format'
import { statusStampClass } from '@shared/status'
import { createUser, listUsers } from '@/services/admin.service'
import type { AdminUser } from '@/types/admin'

const limit = 20
const offset = ref(0)
const users = ref<AdminUser[]>([])
const total = ref(0)
const loading = ref(false)
const loadError = ref('')

const newUsername = ref('')
const creating = ref(false)
const createError = ref('')
const createdUser = ref<AdminUser | null>(null)

const pageNumber = computed(() => Math.floor(offset.value / limit) + 1)
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / limit)))
const hasPrev = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + limit < total.value)

async function loadPage() {
  loading.value = true
  loadError.value = ''
  try {
    const page = await listUsers(limit, offset.value)
    users.value = page.users
    total.value = page.total
    if (page.users.length === 0 && offset.value > 0 && page.total > 0) {
      offset.value = Math.max(0, Math.floor((page.total - 1) / limit) * limit)
      await loadPage()
    }
  } catch (error) {
    loadError.value =
      error instanceof Error ? error.message : 'Could not load accounts.'
  } finally {
    loading.value = false
  }
}

async function handleCreate() {
  createError.value = ''
  createdUser.value = null

  const username = newUsername.value.trim()
  if (!username) {
    createError.value = 'Enter a username for the new account.'
    return
  }

  creating.value = true
  try {
    const user = await createUser(username)
    createdUser.value = user
    newUsername.value = ''
    offset.value = 0
    await loadPage()
  } catch (error) {
    createError.value =
      error instanceof Error ? error.message : 'Could not create account.'
  } finally {
    creating.value = false
  }
}

function goPrev() {
  offset.value = Math.max(0, offset.value - limit)
  void loadPage()
}

function goNext() {
  offset.value += limit
  void loadPage()
}

onMounted(loadPage)
</script>

<template>
  <AdminLayout>
    <div class="view-enter">
      <div class="page-head">
        <div>
          <h1 class="page-title">Accounts</h1>
          <p class="page-lede">
            Create PENDING user accounts, open an account record to issue or
            revoke invitations, disable or re-enable access, or revoke sessions.
          </p>
        </div>
        <div class="page-head-actions">
          <span class="stamp stamp-neutral">{{ total }} accounts</span>
          <button
            type="button"
            class="btn btn-sm"
            :disabled="loading"
            @click="loadPage"
          >
            <ArchiveIcon name="refresh" :size="15" />
            Refresh
          </button>
        </div>
      </div>

      <section class="panel create-panel">
        <div class="panel-head">
          <h2 class="panel-title">Create user account</h2>
          <span class="hint">Creates a PENDING account; issue an invitation next</span>
        </div>
        <div class="panel-body">
          <form class="create-form" @submit.prevent="handleCreate">
            <div class="field create-field">
              <label class="label" for="new-username">Username</label>
              <input
                id="new-username"
                v-model="newUsername"
                class="input"
                type="text"
                autocomplete="off"
                maxlength="64"
                placeholder="e.g. archive-owner"
                required
                :disabled="creating"
              />
            </div>
            <button
              type="submit"
              class="btn btn-primary create-submit"
              :disabled="creating"
            >
              <ArchiveIcon name="plus" :size="16" />
              {{ creating ? 'Creating…' : 'Create account' }}
            </button>
          </form>

          <p v-if="createError" class="form-error" role="alert">
            <ArchiveIcon name="alert" :size="16" />
            <span>{{ createError }}</span>
          </p>

          <div v-if="createdUser" class="form-success" role="status">
            <ArchiveIcon name="check" :size="16" />
            <span>
              Account <strong>{{ createdUser.username }}</strong> created as
              PENDING.
              <RouterLink
                class="inline-link"
                :to="`/users/${encodeURIComponent(createdUser.id)}`"
              >
                Open account record to issue an invitation
              </RouterLink>
            </span>
          </div>
        </div>
      </section>

      <section class="panel users-panel">
        <div class="panel-head">
          <h2 class="panel-title">Account ledger</h2>
          <span class="hint">Newest accounts first</span>
        </div>

        <div v-if="loading && users.length === 0" class="empty-state" role="status">
          Loading accounts…
        </div>
        <div v-else-if="loadError" class="empty-state">
          <strong>Could not load accounts</strong>
          {{ loadError }}
        </div>
        <div v-else-if="users.length === 0" class="empty-state">
          <strong>No user accounts yet</strong>
          Create a PENDING user account above, then issue a one-time invitation.
        </div>
        <div v-else class="table-wrap">
          <table class="ledger">
            <thead>
              <tr>
                <th>Username</th>
                <th>Role</th>
                <th>Status</th>
                <th>Created</th>
                <th>Updated</th>
                <th>Account ID</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="account in users" :key="account.id">
                <td>
                  <RouterLink
                    class="cell-primary"
                    :to="`/users/${encodeURIComponent(account.id)}`"
                  >
                    {{ account.username }}
                  </RouterLink>
                </td>
                <td>
                  <span
                    class="stamp"
                    :class="
                      account.role === 'ADMIN' ? 'stamp stamp-admin' : 'stamp stamp-neutral'
                    "
                  >
                    {{ account.role }}
                  </span>
                </td>
                <td>
                  <span :class="statusStampClass(account.status)">
                    {{ account.status }}
                  </span>
                </td>
                <td class="cell-muted nowrap">
                  {{ formatDateTime(account.created_at) }}
                </td>
                <td class="cell-muted nowrap">
                  {{ formatDateTime(account.updated_at) }}
                </td>
                <td class="cell-mono">{{ account.id }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="pagination">
          <span>
            Page {{ pageNumber }} of {{ pageCount }} · {{ total }} total
          </span>
          <div class="pagination-controls">
            <button
              type="button"
              class="btn btn-sm"
              :disabled="!hasPrev || loading"
              @click="goPrev"
            >
              <ArchiveIcon name="chevron-left" :size="15" />
              Previous
            </button>
            <button
              type="button"
              class="btn btn-sm"
              :disabled="!hasNext || loading"
              @click="goNext"
            >
              Next
              <ArchiveIcon name="chevron-right" :size="15" />
            </button>
          </div>
        </div>
      </section>
    </div>
  </AdminLayout>
</template>

<style scoped>
.create-panel {
  margin-bottom: 20px;
}

.create-form {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) auto;
  gap: 14px;
  align-items: end;
}

.create-form .field {
  margin-bottom: 0;
}

.create-submit {
  min-height: 42px;
}

.inline-link {
  margin-left: 6px;
  font-weight: 600;
}

.users-panel {
  overflow: hidden;
}

.nowrap {
  white-space: nowrap;
}

@media (max-width: 720px) {
  .create-form {
    grid-template-columns: 1fr;
  }

  .create-submit {
    width: 100%;
  }
}
</style>
