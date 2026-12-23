<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'
import AdminLayout from '@/layouts/AdminLayout.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatDateTime } from '@shared/format'
import { roleStampClass, statusStampClass } from '@shared/status'
import { useAuthStore } from '@/stores/auth'
import { userAppUrl } from '@/utils/app-url'

const router = useRouter()
const authStore = useAuthStore()

const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const submitting = ref(false)
const errorMessage = ref('')
const successMessage = ref('')
let redirectTimer: ReturnType<typeof setTimeout> | undefined

async function handleChangePassword() {
  errorMessage.value = ''
  successMessage.value = ''

  if (!currentPassword.value) {
    errorMessage.value = 'Enter your current password.'
    return
  }
  if (newPassword.value.length < 8) {
    errorMessage.value = 'New password must be at least 8 characters.'
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    errorMessage.value = 'New password confirmation does not match.'
    return
  }
  if (newPassword.value === currentPassword.value) {
    errorMessage.value = 'Choose a password different from your current password.'
    return
  }

  submitting.value = true
  try {
    const response = await authStore.changePassword({
      current_password: currentPassword.value,
      new_password: newPassword.value,
    })
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    successMessage.value =
      response.message ||
      'Password changed. All sessions were revoked; sign in again.'
    redirectTimer = setTimeout(() => {
      void router.replace('/login')
    }, 1800)
  } catch (error) {
    errorMessage.value =
      error instanceof Error ? error.message : 'Password change failed.'
  } finally {
    submitting.value = false
  }
}

onBeforeUnmount(() => {
  if (redirectTimer) clearTimeout(redirectTimer)
})
</script>

<template>
  <AdminLayout>
    <div class="view-enter">
      <div class="page-head">
        <div>
          <h1 class="page-title">Session &amp; credentials</h1>
          <p class="page-lede">
            The current administrator session on this Admin hostname, plus
            password controls for your Bootstrap Admin account.
          </p>
        </div>
        <div class="page-head-actions">
          <span :class="roleStampClass(authStore.user?.role ?? '')">
            {{ authStore.user?.role ?? 'ADMIN' }}
          </span>
          <span :class="statusStampClass(authStore.user?.status ?? '')">
            {{ authStore.user?.status ?? 'ACTIVE' }}
          </span>
        </div>
      </div>

      <div class="account-grid">
        <section class="panel">
          <div class="panel-head">
            <h2 class="panel-title">Admin session record</h2>
          </div>
          <dl class="record-list">
            <div class="record-row">
              <dt>Username</dt>
              <dd>{{ authStore.user?.username ?? '—' }}</dd>
            </div>
            <div class="record-row">
              <dt>User ID</dt>
              <dd class="cell-mono">{{ authStore.user?.user_id ?? '—' }}</dd>
            </div>
            <div class="record-row">
              <dt>Role</dt>
              <dd>
                <span :class="roleStampClass(authStore.user?.role ?? '')">
                  {{ authStore.user?.role ?? '—' }}
                </span>
              </dd>
            </div>
            <div class="record-row">
              <dt>Session expires</dt>
              <dd>{{ formatDateTime(authStore.user?.expires_at) }}</dd>
            </div>
          </dl>
          <div class="panel-body record-note">
            <p class="hint">
              This Admin site keeps its own session cookie scoped to the Admin
              hostname. Lost access? Use your Recovery Key on the
              <a :href="userAppUrl('/recovery')">user site recovery page</a>.
              Recovery preserves the same Recovery Key and revokes all sessions.
            </p>
          </div>
        </section>

        <section class="panel">
          <div class="panel-head">
            <h2 class="panel-title">Change admin password</h2>
            <ArchiveIcon name="key" :size="18" />
          </div>
          <div class="panel-body">
            <p class="hint password-note">
              Your Master Key is re-wrapped under the new password and stays the
              same, so your files remain readable. Every session for your account,
              including this one, is revoked and you will sign in again on both
              sites.
            </p>

            <form @submit.prevent="handleChangePassword">
              <div class="field">
                <label class="label" for="admin-current-password">
                  Current password
                </label>
                <input
                  id="admin-current-password"
                  v-model="currentPassword"
                  class="input"
                  type="password"
                  autocomplete="current-password"
                  required
                  :disabled="submitting"
                />
              </div>

              <div class="field">
                <label class="label" for="admin-new-password">New password</label>
                <input
                  id="admin-new-password"
                  v-model="newPassword"
                  class="input"
                  type="password"
                  autocomplete="new-password"
                  minlength="8"
                  required
                  :disabled="submitting"
                />
                <span class="hint">8–1024 characters.</span>
              </div>

              <div class="field">
                <label class="label" for="admin-confirm-password">
                  Confirm new password
                </label>
                <input
                  id="admin-confirm-password"
                  v-model="confirmPassword"
                  class="input"
                  type="password"
                  autocomplete="new-password"
                  minlength="8"
                  required
                  :disabled="submitting"
                />
              </div>

              <p v-if="errorMessage" class="form-error" role="alert">
                <ArchiveIcon name="alert" :size="16" />
                <span>{{ errorMessage }}</span>
              </p>
              <p v-if="successMessage" class="form-success" role="status">
                <ArchiveIcon name="check" :size="16" />
                <span>{{ successMessage }}</span>
              </p>

              <div class="notice-row">
                <span class="hint">
                  Your Recovery Key is preserved and remains valid.
                </span>
                <button
                  type="submit"
                  class="btn btn-primary"
                  :disabled="submitting"
                >
                  <ArchiveIcon name="shield" :size="16" />
                  {{ submitting ? 'Changing…' : 'Change password' }}
                </button>
              </div>
            </form>
          </div>
        </section>
      </div>
    </div>
  </AdminLayout>
</template>

<style scoped>
.account-grid {
  display: grid;
  grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr);
  gap: 20px;
  align-items: start;
}

.record-list {
  margin: 0;
  padding: 6px 20px;
}

.record-row {
  display: grid;
  grid-template-columns: 150px minmax(0, 1fr);
  gap: 12px;
  align-items: center;
  padding: 12px 0;
  border-bottom: 1px solid var(--line);
  font-size: 0.88rem;
}

.record-row:last-child {
  border-bottom: 0;
}

.record-row dt {
  color: var(--ink-muted);
  font-size: 0.8rem;
}

.record-row dd {
  margin: 0;
  overflow-wrap: anywhere;
}

.record-note {
  border-top: 1px solid var(--line);
  line-height: 1.5;
}

.password-note {
  margin-bottom: 18px;
  max-width: 58ch;
  line-height: 1.5;
}

.notice-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
  margin-top: 16px;
}

@media (max-width: 820px) {
  .account-grid {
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
