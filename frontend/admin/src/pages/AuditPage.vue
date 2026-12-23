<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import AdminLayout from '@/layouts/AdminLayout.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatDateTime } from '@shared/format'
import { formatActionLabel } from '@shared/status'
import { listAudit } from '@/services/audit.service'
import type { AuditEvent } from '@/types/admin'

const limit = 20
const offset = ref(0)
const events = ref<AuditEvent[]>([])
const total = ref(0)
const loading = ref(false)
const errorMessage = ref('')

const pageNumber = computed(() => Math.floor(offset.value / limit) + 1)
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / limit)))
const hasPrev = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + limit < total.value)

const detailOrder = [
  'status',
  'previous_status',
  'revoked_sessions',
  'reason',
  'role',
  'username',
  'expires_at',
]

function detailEntries(event: AuditEvent): Array<[string, string]> {
  const details = event.details ?? {}
  const keys = Object.keys(details).sort((a, b) => {
    const ai = detailOrder.indexOf(a)
    const bi = detailOrder.indexOf(b)
    if (ai === -1 && bi === -1) return a.localeCompare(b)
    if (ai === -1) return 1
    if (bi === -1) return -1
    return ai - bi
  })
  return keys
    .filter((key) => {
      const value = details[key]
      return (
        typeof value === 'string' ||
        typeof value === 'number' ||
        typeof value === 'boolean'
      )
    })
    .map((key) => [key, String(details[key])])
}

async function loadPage() {
  loading.value = true
  errorMessage.value = ''
  try {
    const page = await listAudit(limit, offset.value)
    events.value = page.events
    total.value = page.total
    if (page.events.length === 0 && offset.value > 0 && page.total > 0) {
      offset.value = Math.max(0, Math.floor((page.total - 1) / limit) * limit)
      await loadPage()
    }
  } catch (error) {
    errorMessage.value =
      error instanceof Error ? error.message : 'Could not load audit events.'
  } finally {
    loading.value = false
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
          <h1 class="page-title">Audit ledger</h1>
          <p class="page-lede">
            Every safe account and invitation event visible to an administrator.
            Details are restricted to an allowlist of scalar metadata; file
            content, names, paths, hashes, tokens, and keys are never included.
          </p>
        </div>
        <div class="page-head-actions">
          <span class="stamp stamp-neutral">{{ total }} events</span>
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

      <section class="panel">
        <div class="panel-head">
          <h2 class="panel-title">Event record</h2>
          <span class="hint">Newest events first</span>
        </div>

        <div v-if="loading && events.length === 0" class="empty-state" role="status">
          Loading audit entries…
        </div>
        <div v-else-if="errorMessage" class="empty-state">
          <strong>Could not load audit events</strong>
          {{ errorMessage }}
        </div>
        <div v-else-if="events.length === 0" class="empty-state">
          <strong>No audit entries yet</strong>
          Account creation, invitations, activation, status changes, session
          revocations, and password changes will be recorded here.
        </div>
        <div v-else class="table-wrap">
          <table class="ledger">
            <thead>
              <tr>
                <th>When</th>
                <th>Action</th>
                <th>Actor</th>
                <th>Target</th>
                <th>Resource</th>
                <th>Details</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="event in events" :key="event.id">
                <td class="cell-muted nowrap">
                  {{ formatDateTime(event.created_at) }}
                  <div class="cell-mono">#{{ event.id }}</div>
                </td>
                <td>
                  <div class="cell-primary">{{ formatActionLabel(event.action) }}</div>
                  <div class="cell-mono">{{ event.action }}</div>
                </td>
                <td>
                  <span v-if="event.actor_user_id" class="cell-mono">
                    {{ event.actor_user_id }}
                  </span>
                  <span v-else class="cell-muted">—</span>
                </td>
                <td>
                  <span v-if="event.target_user_id" class="cell-mono">
                    {{ event.target_user_id }}
                  </span>
                  <span v-else class="cell-muted">—</span>
                </td>
                <td>
                  <div class="cell-muted">{{ event.resource_type || 'event' }}</div>
                  <div v-if="event.resource_id" class="cell-mono">
                    {{ event.resource_id }}
                  </div>
                </td>
                <td>
                  <span v-if="detailEntries(event).length === 0" class="cell-muted">
                    —
                  </span>
                  <dl v-else class="detail-list">
                    <div v-for="[key, value] in detailEntries(event)" :key="key">
                      <dt>{{ key.replaceAll('_', ' ') }}</dt>
                      <dd>{{ value }}</dd>
                    </div>
                  </dl>
                </td>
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
.nowrap {
  white-space: nowrap;
}

.detail-list {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.detail-list > div {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 0.78rem;
}

.detail-list dt {
  color: var(--ink-muted);
  text-transform: capitalize;
}

.detail-list dt::after {
  content: ':';
}

.detail-list dd {
  margin: 0;
  font-family: var(--font-mono);
  font-size: 0.76rem;
  color: var(--ink-soft);
  overflow-wrap: anywhere;
}
</style>
