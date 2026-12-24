<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import AdminLayout from '@/layouts/AdminLayout.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatDateTime } from '@shared/format'
import { roleStampClass, statusStampClass } from '@shared/status'
import {
  createInvitation,
  getUser,
  listUserInvitations,
  revokeInvitation,
  revokeUserSessions,
  updateUserStatus,
} from '@/services/admin.service'
import { ApiError } from '@/services/api'
import type {
  AdminUser,
  CreatedInvitation,
  Invitation,
} from '@/types/admin'

const route = useRoute()
const userId = computed(() => String(route.params.id ?? ''))

const user = ref<AdminUser | null>(null)
const invitations = ref<Invitation[]>([])
const loading = ref(true)
const loadError = ref('')
const notFound = ref(false)
const loadedAt = ref(Date.now())

const busyAction = ref('')
const actionError = ref('')
const actionSuccess = ref('')

const createdInvitation = ref<CreatedInvitation | null>(null)
const copied = ref(false)

const isAdminTarget = computed(() => user.value?.role === 'ADMIN')

const hasOutstandingInvitation = computed(() =>
  invitations.value.some(
    (invitation) => !invitation.redeemed_at && !invitation.revoked_at,
  ),
)

const canCreateInvitation = computed(
  () =>
    user.value?.status === 'PENDING' && !hasOutstandingInvitation.value,
)

const invitationHint = computed(() => {
  if (!user.value) return ''
  if (isAdminTarget.value) {
    return 'The Bootstrap Admin account does not use invitations.'
  }
  if (user.value.status !== 'PENDING') {
    return 'Invitations can only be issued to PENDING accounts.'
  }
  if (hasOutstandingInvitation.value) {
    return 'An outstanding invitation already exists. Revoke it before issuing a replacement, even if it has expired.'
  }
  return 'Creates a one-time token valid for 24 hours. The token is shown once.'
})

type InvitationState = 'redeemed' | 'revoked' | 'expired' | 'outstanding'

function invitationState(invitation: Invitation): InvitationState {
  if (invitation.redeemed_at) return 'redeemed'
  if (invitation.revoked_at) return 'revoked'
  const expires = new Date(
    invitation.expires_at.includes('T')
      ? invitation.expires_at
      : `${invitation.expires_at.replace(' ', 'T')}Z`,
  )
  if (!Number.isNaN(expires.getTime()) && expires.getTime() <= loadedAt.value) {
    return 'expired'
  }
  return 'outstanding'
}

function invitationStampClass(state: InvitationState): string {
  switch (state) {
    case 'redeemed':
      return 'stamp stamp-active'
    case 'revoked':
      return 'stamp stamp-disabled'
    case 'expired':
      return 'stamp stamp-pending'
    default:
      return 'stamp stamp-admin'
  }
}

function invitationStateLabel(state: InvitationState): string {
  switch (state) {
    case 'redeemed':
      return 'Redeemed'
    case 'revoked':
      return 'Revoked'
    case 'expired':
      return 'Expired'
    default:
      return 'Outstanding'
  }
}

async function loadPage() {
  loading.value = true
  loadError.value = ''
  notFound.value = false
  loadedAt.value = Date.now()

  try {
    const [account, invitationList] = await Promise.all([
      getUser(userId.value),
      listUserInvitations(userId.value),
    ])
    user.value = account
    invitations.value = invitationList
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      notFound.value = true
      user.value = null
    } else {
      loadError.value =
        error instanceof Error ? error.message : 'Could not load account.'
    }
  } finally {
    loading.value = false
  }
}

async function refreshInvitations() {
  invitations.value = await listUserInvitations(userId.value)
}

async function handleDisable() {
  if (!user.value) return
  const target = user.value
  const confirmed = window.confirm(
    `Disable account "${target.username}"?\n\nEvery active session is revoked and the user's Vault is locked. Files and data are preserved.`,
  )
  if (!confirmed) return

  busyAction.value = 'disable'
  actionError.value = ''
  actionSuccess.value = ''
  try {
    const result = await updateUserStatus(target.id, 'DISABLED')
    user.value = result
    actionSuccess.value = `Account disabled. ${result.revoked_sessions} session(s) revoked.`
    await refreshInvitations().catch(() => undefined)
  } catch (error) {
    actionError.value =
      error instanceof Error ? error.message : 'Could not disable account.'
  } finally {
    busyAction.value = ''
  }
}

async function handleEnable() {
  if (!user.value) return
  const target = user.value
  const confirmed = window.confirm(
    `Re-enable account "${target.username}"?\n\nPreviously revoked sessions are not restored. If the account never completed activation, it returns to PENDING.`,
  )
  if (!confirmed) return

  busyAction.value = 'enable'
  actionError.value = ''
  actionSuccess.value = ''
  try {
    const result = await updateUserStatus(target.id, 'ACTIVE')
    user.value = result
    actionSuccess.value = `Account enabled as ${result.status}. ${result.revoked_sessions} session(s) revoked.`
    await refreshInvitations().catch(() => undefined)
  } catch (error) {
    actionError.value =
      error instanceof Error ? error.message : 'Could not enable account.'
  } finally {
    busyAction.value = ''
  }
}

async function handleRevokeSessions() {
  if (!user.value) return
  const target = user.value
  const confirmed = window.confirm(
    `Revoke all sessions for "${target.username}"?\n\nThe user's Vault is locked and they must sign in again. Account status does not change.`,
  )
  if (!confirmed) return

  busyAction.value = 'revoke-sessions'
  actionError.value = ''
  actionSuccess.value = ''
  try {
    const result = await revokeUserSessions(target.id)
    actionSuccess.value = `${result.revoked_sessions} session(s) revoked for ${target.username}.`
    const refreshed = await getUser(target.id).catch(() => null)
    if (refreshed) user.value = refreshed
  } catch (error) {
    actionError.value =
      error instanceof Error ? error.message : 'Could not revoke sessions.'
  } finally {
    busyAction.value = ''
  }
}

async function handleCreateInvitation() {
  if (!user.value) return
  const target = user.value
  busyAction.value = 'create-invitation'
  actionError.value = ''
  actionSuccess.value = ''
  copied.value = false
  try {
    const result = await createInvitation(target.id)
    createdInvitation.value = result
    actionSuccess.value =
      'Invitation issued. Copy the token below now — it will not be shown again.'
    await refreshInvitations()
  } catch (error) {
    actionError.value =
      error instanceof Error ? error.message : 'Could not issue invitation.'
  } finally {
    busyAction.value = ''
  }
}

async function handleRevokeInvitation(invitation: Invitation) {
  const confirmed = window.confirm(
    'Revoke this invitation? Any token issued from it stops working immediately.',
  )
  if (!confirmed) return

  busyAction.value = `revoke:${invitation.id}`
  actionError.value = ''
  actionSuccess.value = ''
  try {
    const updated = await revokeInvitation(invitation.id)
    invitations.value = invitations.value.map((item) =>
      item.id === updated.id ? updated : item,
    )
    if (createdInvitation.value?.id === updated.id) {
      createdInvitation.value = null
      copied.value = false
    }
    actionSuccess.value = 'Invitation revoked.'
  } catch (error) {
    actionError.value =
      error instanceof Error ? error.message : 'Could not revoke invitation.'
  } finally {
    busyAction.value = ''
  }
}

async function copyToken() {
  if (!createdInvitation.value) return
  actionError.value = ''
  try {
    await navigator.clipboard.writeText(createdInvitation.value.token)
    copied.value = true
  } catch {
    actionError.value =
      'Copy failed. Select the token above and copy it manually.'
  }
}

function dismissToken() {
  createdInvitation.value = null
  copied.value = false
}

onMounted(loadPage)
</script>

<template>
  <AdminLayout>
    <div class="view-enter">
      <div class="breadcrumb">
        <RouterLink to="/users" class="crumb-link">
          <ArchiveIcon name="chevron-left" :size="15" />
          Accounts
        </RouterLink>
      </div>

      <div v-if="loading" class="panel empty-state" role="status">
        Loading account record…
      </div>

      <section v-else-if="notFound" class="panel empty-state">
        <strong>Account not found</strong>
        <p class="hint">This account ID does not exist or is no longer available.</p>
        <RouterLink class="btn btn-primary not-found-action" to="/users">
          Back to accounts
        </RouterLink>
      </section>

      <section v-else-if="loadError" class="panel empty-state">
        <strong>Could not load account</strong>
        <p class="hint">{{ loadError }}</p>
        <button type="button" class="btn not-found-action" @click="loadPage">
          <ArchiveIcon name="refresh" :size="15" />
          Try again
        </button>
      </section>

      <template v-else-if="user">
        <div class="page-head">
          <div>
            <div class="record-title-row">
              <h1 class="page-title">{{ user.username }}</h1>
              <span :class="roleStampClass(user.role)">{{ user.role }}</span>
              <span :class="statusStampClass(user.status)">{{ user.status }}</span>
            </div>
            <p class="page-lede mono-id">{{ user.id }}</p>
          </div>
          <div class="page-head-actions">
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

        <p v-if="actionError" class="form-error action-banner" role="alert">
          <ArchiveIcon name="alert" :size="16" />
          <span>{{ actionError }}</span>
        </p>
        <p v-if="actionSuccess" class="form-success action-banner" role="status">
          <ArchiveIcon name="check" :size="16" />
          <span>{{ actionSuccess }}</span>
        </p>

        <div v-if="createdInvitation" class="panel token-panel">
          <div class="panel-head">
            <h2 class="panel-title">One-time invitation token</h2>
            <span class="stamp stamp-pending">Shown once</span>
          </div>
          <div class="panel-body">
            <div class="alert alert-warning token-warning">
              <ArchiveIcon name="key" :size="18" />
              <div>
                <strong>Copy this token now.</strong>
                It will disappear when you dismiss it or leave this page. Only a
                hash is stored on the server, so it cannot be shown again. If it is
                lost, revoke this invitation and issue a new one.
              </div>
            </div>

            <label class="label" for="invitation-token-output">Invitation token</label>
            <div
              id="invitation-token-output"
              class="secret-box"
              role="textbox"
              readonly
            >
              {{ createdInvitation.token }}
            </div>

            <div class="token-meta">
              <span class="hint">
                Expires {{ formatDateTime(createdInvitation.expires_at) }}
              </span>
              <span class="cell-mono">{{ createdInvitation.id }}</span>
            </div>

            <div class="token-actions">
              <button type="button" class="btn btn-primary" @click="copyToken">
                <ArchiveIcon :name="copied ? 'check' : 'copy'" :size="16" />
                {{ copied ? 'Copied' : 'Copy token' }}
              </button>
              <button type="button" class="btn" @click="dismissToken">
                I have saved this token — dismiss
              </button>
            </div>

            <p class="hint token-guidance">
              The user redeems this token on the PES activation page
              (<code>/activate</code>) to choose a password and receive their own
              Recovery Key. Share the token through a trusted channel.
            </p>
          </div>
        </div>

        <div class="detail-grid">
          <section class="panel">
            <div class="panel-head">
              <h2 class="panel-title">Account record</h2>
            </div>
            <dl class="record-list">
              <div class="record-row">
                <dt>Username</dt>
                <dd>{{ user.username }}</dd>
              </div>
              <div class="record-row">
                <dt>Account ID</dt>
                <dd class="cell-mono">{{ user.id }}</dd>
              </div>
              <div class="record-row">
                <dt>Role</dt>
                <dd><span :class="roleStampClass(user.role)">{{ user.role }}</span></dd>
              </div>
              <div class="record-row">
                <dt>Status</dt>
                <dd><span :class="statusStampClass(user.status)">{{ user.status }}</span></dd>
              </div>
              <div class="record-row">
                <dt>Disabled at</dt>
                <dd>{{ formatDateTime(user.disabled_at) }}</dd>
              </div>
              <div class="record-row">
                <dt>Created</dt>
                <dd>{{ formatDateTime(user.created_at) }}</dd>
              </div>
              <div class="record-row">
                <dt>Updated</dt>
                <dd>{{ formatDateTime(user.updated_at) }}</dd>
              </div>
            </dl>
            <div class="record-note">
              <p class="hint">
                Account governance never exposes files, folders, Vault keys, or
                private metadata. Disabling or revoking sessions locks the user's
                Vault without deleting data.
              </p>
            </div>
          </section>

          <section class="panel">
            <div class="panel-head">
              <h2 class="panel-title">Account controls</h2>
              <ArchiveIcon name="shield" :size="18" />
            </div>
            <div class="panel-body">
              <div v-if="isAdminTarget" class="alert alert-info">
                <ArchiveIcon name="shield" :size="18" />
                <div>
                  <strong>Bootstrap Admin account.</strong>
                  This account cannot be disabled, re-enabled, or have its sessions
                  revoked through the Admin API. There is no endpoint to create or
                  promote another Admin.
                </div>
              </div>

              <template v-else>
                <div class="control-block">
                  <div>
                    <h3 class="control-title">Account status</h3>
                    <p class="hint control-hint">
                      {{
                        user.status === 'DISABLED'
                          ? 'Re-enabling returns an activated account to ACTIVE, or a never-activated account to PENDING. Revoked sessions stay revoked.'
                          : 'Disabling revokes all sessions, locks the Vault, and preserves every file. The user cannot sign in while disabled.'
                      }}
                    </p>
                  </div>
                  <button
                    v-if="user.status === 'DISABLED'"
                    type="button"
                    class="btn btn-primary"
                    :disabled="busyAction !== ''"
                    @click="handleEnable"
                  >
                    <ArchiveIcon name="unlock" :size="16" />
                    {{ busyAction === 'enable' ? 'Enabling…' : 'Enable account' }}
                  </button>
                  <button
                    v-else
                    type="button"
                    class="btn btn-outline-danger"
                    :disabled="busyAction !== ''"
                    @click="handleDisable"
                  >
                    <ArchiveIcon name="ban" :size="16" />
                    {{ busyAction === 'disable' ? 'Disabling…' : 'Disable account' }}
                  </button>
                </div>

                <div class="control-block">
                  <div>
                    <h3 class="control-title">Active sessions</h3>
                    <p class="hint control-hint">
                      Revoke every session for this user and lock their Vault. The
                      user must sign in again. Account status is unchanged.
                    </p>
                  </div>
                  <button
                    type="button"
                    class="btn"
                    :disabled="busyAction !== ''"
                    @click="handleRevokeSessions"
                  >
                    <ArchiveIcon name="clock" :size="16" />
                    {{
                      busyAction === 'revoke-sessions'
                        ? 'Revoking…'
                        : 'Revoke all sessions'
                    }}
                  </button>
                </div>
              </template>
            </div>
          </section>
        </div>

        <section v-if="!isAdminTarget" class="panel invitations-panel">
          <div class="panel-head">
            <div>
              <h2 class="panel-title">Invitations</h2>
              <p class="hint">{{ invitationHint }}</p>
            </div>
            <button
              type="button"
              class="btn btn-primary"
              :disabled="!canCreateInvitation || busyAction !== ''"
              @click="handleCreateInvitation"
            >
              <ArchiveIcon name="send" :size="16" />
              {{
                busyAction === 'create-invitation'
                  ? 'Issuing…'
                  : 'Issue invitation'
              }}
            </button>
          </div>

          <div v-if="invitations.length === 0" class="empty-state">
            <strong>No invitations for this account</strong>
            {{
              user.status === 'PENDING'
                ? 'Issue a one-time invitation so the user can activate their account.'
                : 'Invitations are only used while an account is PENDING.'
            }}
          </div>

          <div v-else class="table-wrap">
            <table class="ledger">
              <thead>
                <tr>
                  <th>Status</th>
                  <th>Token ID</th>
                  <th>Created</th>
                  <th>Expires</th>
                  <th>Redeemed / Revoked</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="invitation in invitations" :key="invitation.id">
                  <td>
                    <span :class="invitationStampClass(invitationState(invitation))">
                      {{ invitationStateLabel(invitationState(invitation)) }}
                    </span>
                  </td>
                  <td class="cell-mono">{{ invitation.id }}</td>
                  <td class="cell-muted nowrap">
                    {{ formatDateTime(invitation.created_at) }}
                  </td>
                  <td class="cell-muted nowrap">
                    {{ formatDateTime(invitation.expires_at) }}
                  </td>
                  <td class="cell-muted nowrap">
                    {{
                      invitation.redeemed_at
                        ? `Redeemed ${formatDateTime(invitation.redeemed_at)}`
                        : invitation.revoked_at
                          ? `Revoked ${formatDateTime(invitation.revoked_at)}`
                          : '—'
                    }}
                  </td>
                  <td>
                    <button
                      v-if="!invitation.redeemed_at && !invitation.revoked_at"
                      type="button"
                      class="btn btn-sm btn-outline-danger"
                      :disabled="busyAction !== ''"
                      @click="handleRevokeInvitation(invitation)"
                    >
                      <ArchiveIcon name="ban" :size="14" />
                      {{
                        busyAction === `revoke:${invitation.id}`
                          ? 'Revoking…'
                          : 'Revoke'
                      }}
                    </button>
                    <span v-else class="cell-muted">Closed</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
    </div>
  </AdminLayout>
</template>

<style scoped>
.breadcrumb {
  margin-bottom: 14px;
}

.crumb-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 0.8rem;
  font-weight: 600;
  text-decoration: none;
  color: var(--ink-muted);
}

.crumb-link:hover {
  color: var(--moss-deep);
}

.record-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.mono-id {
  font-family: var(--font-mono);
  font-size: 0.78rem;
  overflow-wrap: anywhere;
}

.not-found-action {
  margin-top: 14px;
}

.action-banner {
  margin: 0 0 16px;
}

.token-panel {
  margin-bottom: 20px;
  border-color: var(--brass);
  background:
    linear-gradient(180deg, rgba(242, 232, 211, 0.55), transparent 45%),
    var(--surface);
}

.token-warning {
  margin-bottom: 16px;
}

.token-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 10px;
}

.token-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 14px;
}

.token-guidance {
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px solid var(--line);
  line-height: 1.5;
}

.detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 0.95fr) minmax(0, 1.05fr);
  gap: 20px;
  margin-bottom: 20px;
  align-items: start;
}

.record-list {
  margin: 0;
  padding: 6px 20px;
}

.record-row {
  display: grid;
  grid-template-columns: 130px minmax(0, 1fr);
  gap: 12px;
  align-items: center;
  padding: 11px 0;
  border-bottom: 1px solid var(--line);
  font-size: 0.86rem;
}

.record-row:last-child {
  border-bottom: 0;
}

.record-row dt {
  color: var(--ink-muted);
  font-size: 0.78rem;
}

.record-row dd {
  margin: 0;
  overflow-wrap: anywhere;
}

.record-note {
  padding: 14px 20px;
  border-top: 1px solid var(--line);
  line-height: 1.5;
}

.control-block {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding-bottom: 18px;
  margin-bottom: 18px;
  border-bottom: 1px solid var(--line);
}

.control-block:last-child {
  padding-bottom: 0;
  margin-bottom: 0;
  border-bottom: 0;
}

.control-block > div {
  flex: 1;
  min-width: 220px;
}

.control-title {
  font-size: 1rem;
  margin-bottom: 4px;
}

.control-hint {
  line-height: 1.5;
  max-width: 52ch;
}

.invitations-panel {
  overflow: hidden;
}

.invitations-panel .panel-head {
  align-items: flex-start;
}

.invitations-panel .panel-head .hint {
  margin-top: 4px;
  max-width: 62ch;
  line-height: 1.45;
}

.nowrap {
  white-space: nowrap;
}

@media (max-width: 900px) {
  .detail-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 480px) {
  .record-row {
    grid-template-columns: 1fr;
    gap: 2px;
  }
}
</style>
