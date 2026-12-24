<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import AdminLayout from '@/layouts/AdminLayout.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatDateTime } from '@shared/format'
import { formatActionLabel, statusStampClass } from '@shared/status'
import { checkHealth } from '@/services/api'
import { listUsers } from '@/services/admin.service'
import { listAudit } from '@/services/audit.service'
import { useAuthStore } from '@/stores/auth'
import type { AdminUser, AuditEvent } from '@/types/admin'

const authStore = useAuthStore()

const healthState = ref<'checking' | 'ok' | 'error'>('checking')
const healthDetail = ref('')

const users = ref<AdminUser[]>([])
const totalUsers = ref(0)
const usersLoading = ref(true)
const usersError = ref('')

const events = ref<AuditEvent[]>([])
const totalEvents = ref(0)
const auditLoading = ref(true)
const auditError = ref('')

const recentUsers = computed(() => users.value.slice(0, 6))
const recentEvents = computed(() => events.value.slice(0, 6))

async function refreshHealth() {
  healthState.value = 'checking'
  healthDetail.value = ''
  try {
    const res = await checkHealth()
    healthState.value = res.status === 'ok' ? 'ok' : 'error'
    if (res.status !== 'ok') healthDetail.value = 'Unexpected health response.'
  } catch (error) {
    healthState.value = 'error'
    healthDetail.value =
      error instanceof Error ? error.message : 'Unable to reach backend.'
  }
}

async function loadUsers() {
  usersLoading.value = true
  usersError.value = ''
  try {
    const page = await listUsers(6, 0)
    users.value = page.users
    totalUsers.value = page.total
  } catch (error) {
    usersError.value =
      error instanceof Error ? error.message : 'Could not load accounts.'
  } finally {
    usersLoading.value = false
  }
}

async function loadAudit() {
  auditLoading.value = true
  auditError.value = ''
  try {
    const page = await listAudit(6, 0)
    events.value = page.events
    totalEvents.value = page.total
  } catch (error) {
    auditError.value =
      error instanceof Error ? error.message : 'Could not load audit events.'
  } finally {
    auditLoading.value = false
  }
}

onMounted(() => {
  void Promise.all([refreshHealth(), loadUsers(), loadAudit()])
})
</script>

<template>
  <AdminLayout>
    <div class="view-enter">
      <div class="page-head">
        <div>
          <h1 class="page-title">Account ledger</h1>
          <p class="page-lede">
            Signed in as {{ authStore.user?.username }}. Manage user accounts and
            one-time invitations, and review the safe audit record.
          </p>
        </div>
        <div class="page-head-actions">
          <RouterLink class="btn btn-primary" to="/users">
            <ArchiveIcon name="users" :size="16" />
            Manage accounts
          </RouterLink>
          <RouterLink class="btn" to="/audit">
            <ArchiveIcon name="activity" :size="16" />
            Audit ledger
          </RouterLink>
        </div>
      </div>

      <section class="stats-strip" aria-label="Ledger summary">
        <RouterLink class="stat-cell" to="/users">
          <span class="stat-label">User accounts</span>
          <span class="stat-value">{{ usersLoading ? '—' : totalUsers }}</span>
          <span class="stat-hint">One Bootstrap Admin plus invited users</span>
        </RouterLink>
        <div class="stat-cell">
          <span class="stat-label">Audit events</span>
          <span class="stat-value">{{ auditLoading ? '—' : totalEvents }}</span>
          <span class="stat-hint">Safe account and invitation metadata only</span>
        </div>
        <div class="stat-cell">
          <span class="stat-label">Backend</span>
          <span class="stat-value stat-value-sm">
            {{
              healthState === 'ok'
                ? 'Healthy'
                : healthState === 'error'
                  ? 'Unreachable'
                  : 'Checking'
            }}
          </span>
          <span class="stat-hint">
            {{ healthDetail || 'Same-origin API connection' }}
          </span>
        </div>
      </section>

      <div class="overview-grid">
        <section class="panel">
          <div class="panel-head">
            <h2 class="panel-title">Newest accounts</h2>
            <RouterLink class="btn btn-sm btn-ghost" to="/users">
              Full ledger
              <ArchiveIcon name="arrow-right" :size="15" />
            </RouterLink>
          </div>

          <div v-if="usersLoading" class="empty-state" role="status">
            Loading accounts…
          </div>
          <div v-else-if="usersError" class="empty-state">
            <strong>Could not load accounts</strong>
            {{ usersError }}
          </div>
          <div v-else-if="recentUsers.length === 0" class="empty-state">
            <strong>No accounts found</strong>
            Open the accounts ledger to create the first invited user.
          </div>
          <div v-else class="table-wrap">
            <table class="ledger">
              <thead>
                <tr>
                  <th>Username</th>
                  <th>Role</th>
                  <th>Status</th>
                  <th>Created</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="account in recentUsers" :key="account.id">
                  <td>
                    <RouterLink
                      class="cell-primary"
                      :to="`/users/${encodeURIComponent(account.id)}`"
                    >
                      {{ account.username }}
                    </RouterLink>
                  </td>
                  <td class="cell-muted">{{ account.role }}</td>
                  <td>
                    <span :class="statusStampClass(account.status)">
                      {{ account.status }}
                    </span>
                  </td>
                  <td class="cell-muted nowrap">
                    {{ formatDateTime(account.created_at) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <section class="panel">
          <div class="panel-head">
            <h2 class="panel-title">Latest audit entries</h2>
            <RouterLink class="btn btn-sm btn-ghost" to="/audit">
              Full audit
              <ArchiveIcon name="arrow-right" :size="15" />
            </RouterLink>
          </div>

          <div v-if="auditLoading" class="empty-state" role="status">
            Loading audit entries…
          </div>
          <div v-else-if="auditError" class="empty-state">
            <strong>Could not load audit</strong>
            {{ auditError }}
          </div>
          <div v-else-if="recentEvents.length === 0" class="empty-state">
            <strong>No audit entries yet</strong>
            Account and invitation actions will be recorded here.
          </div>
          <div v-else class="event-list">
            <div v-for="event in recentEvents" :key="event.id" class="event-row">
              <div class="event-top">
                <span class="cell-primary">{{ formatActionLabel(event.action) }}</span>
                <span class="cell-muted nowrap">{{ formatDateTime(event.created_at) }}</span>
              </div>
              <div class="cell-mono">{{ event.action }}</div>
            </div>
          </div>
        </section>
      </div>

      <p class="hint overview-foot">
        Need to change your own password or inspect your session? Open the
        <RouterLink to="/account">session page</RouterLink>. Password changes
        revoke every session for your account.
      </p>
    </div>
  </AdminLayout>
</template>

<style scoped>
.stats-strip {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0;
  margin-bottom: 20px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  box-shadow: var(--shadow-paper);
  overflow: hidden;
}

.stat-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 18px 20px;
  border-right: 1px solid var(--line);
  text-decoration: none;
  color: inherit;
}

.stat-cell:last-child {
  border-right: 0;
}

a.stat-cell:hover {
  background: var(--surface-muted);
}

.stat-label {
  font-size: 0.75rem;
  font-weight: 700;
  letter-spacing: 0.1em;
  text-transform: uppercase;
  color: var(--ink-muted);
}

.stat-value {
  font-family: var(--font-display);
  font-size: 2rem;
  font-weight: 600;
  line-height: 1.1;
  color: var(--ink);
  font-variant-numeric: tabular-nums;
}

.stat-value-sm {
  font-size: 1.5rem;
  padding-top: 5px;
}

.stat-hint {
  font-size: 0.76rem;
  color: var(--ink-muted);
  line-height: 1.4;
}

.overview-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr);
  gap: 20px;
}

.nowrap {
  white-space: nowrap;
}

.event-list {
  display: flex;
  flex-direction: column;
}

.event-row {
  padding: 12px 18px;
  border-bottom: 1px solid var(--line);
}

.event-row:last-child {
  border-bottom: 0;
}

.event-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 2px;
}

.overview-foot {
  margin-top: 16px;
}

@media (max-width: 900px) {
  .stats-strip {
    grid-template-columns: 1fr;
  }

  .stat-cell {
    border-right: 0;
    border-bottom: 1px solid var(--line);
  }

  .stat-cell:last-child {
    border-bottom: 0;
  }

  .overview-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
