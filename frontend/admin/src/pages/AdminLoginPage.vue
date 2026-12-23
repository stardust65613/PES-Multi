<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AdminAuthShell from '@/components/AdminAuthShell.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { getSetupStatus } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { userAppUrl } from '@/utils/app-url'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const username = ref('')
const password = ref('')
const loading = ref(false)
const errorMessage = ref('')
const setupState = ref<'checking' | 'ready' | 'uninitialized' | 'unknown'>(
  'checking',
)
const showAdminRequired = ref(route.query.reason === 'admin-required')

function resolveRedirectTarget(): string {
  const raw = route.query.returnTo
  if (typeof raw === 'string' && raw.startsWith('/') && !raw.startsWith('//')) {
    return raw
  }
  return '/'
}

async function refreshSetupStatus() {
  setupState.value = 'checking'
  try {
    const status = await getSetupStatus()
    setupState.value = status.initialized ? 'ready' : 'uninitialized'
  } catch {
    setupState.value = 'unknown'
    errorMessage.value =
      'Could not reach the PES backend. Confirm the service is running and try again.'
  }
}

async function handleLogin() {
  errorMessage.value = ''
  loading.value = true

  try {
    await authStore.login({
      username: username.value.trim(),
      password: password.value,
    })

    if (!authStore.isAdmin()) {
      await authStore.logout().catch(() => undefined)
      showAdminRequired.value = true
      errorMessage.value =
        'This site is for administrators only. Sign in on the user site instead.'
      return
    }

    password.value = ''
    await router.replace(resolveRedirectTarget())
  } catch (error) {
    errorMessage.value =
      error instanceof Error ? error.message : 'Sign-in failed.'
  } finally {
    loading.value = false
  }
}

onMounted(refreshSetupStatus)
</script>

<template>
  <AdminAuthShell
    heading="Sign in to the Admin ledger"
    lede="Use the Bootstrap Admin account to manage accounts, invitations, and the audit record."
    aside-title="The ledger side of PES."
    aside-text="Administrator access is limited to user accounts, one-time invitations, and safe audit metadata. It never opens another user's encrypted files."
  >
    <div v-if="setupState === 'checking'" class="alert alert-info setup-note">
      <ArchiveIcon name="clock" :size="18" />
      <div>Checking whether this PES instance has been initialized…</div>
    </div>

    <div v-else-if="setupState === 'uninitialized'" class="setup-block">
      <div class="alert alert-warning">
        <ArchiveIcon name="alert" :size="18" />
        <div>
          <strong>PES is not initialized yet.</strong>
          Complete initial setup on the user site to create the single Bootstrap
          Admin account, then return here to sign in.
        </div>
      </div>
      <a class="btn btn-primary btn-block" :href="userAppUrl('/setup')">
        <ArchiveIcon name="archive" :size="16" />
        Open initial setup
      </a>
      <button
        type="button"
        class="btn btn-ghost btn-block"
        @click="refreshSetupStatus"
      >
        <ArchiveIcon name="refresh" :size="15" />
        Check again
      </button>
    </div>

    <template v-else>
      <div v-if="setupState === 'unknown'" class="alert alert-warning setup-note">
        <ArchiveIcon name="alert" :size="18" />
        <div>Initialization status could not be confirmed. You can still try signing in.</div>
      </div>

      <div v-if="showAdminRequired" class="alert alert-warning setup-note" role="status">
        <ArchiveIcon name="shield" :size="18" />
        <div>
          Administrator access is required for this site. A non-admin session has
          been signed out here.
        </div>
      </div>

      <form @submit.prevent="handleLogin">
        <div class="field">
          <label class="label" for="admin-username">Admin username</label>
          <input
            id="admin-username"
            v-model="username"
            class="input"
            type="text"
            autocomplete="username"
            required
            :disabled="loading"
          />
        </div>

        <div class="field">
          <label class="label" for="admin-password">Password</label>
          <input
            id="admin-password"
            v-model="password"
            class="input"
            type="password"
            autocomplete="current-password"
            required
            :disabled="loading"
          />
        </div>

        <p v-if="errorMessage" class="form-error" role="alert">
          <ArchiveIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </p>

        <button
          type="submit"
          class="btn btn-primary btn-block"
          :disabled="loading"
        >
          {{ loading ? 'Signing in…' : 'Sign in to Admin' }}
          <ArchiveIcon v-if="!loading" name="arrow-right" :size="16" />
        </button>
      </form>

      <div class="auth-card-footer">
        <a :href="userAppUrl('/login')">User site sign in</a>
        <a :href="userAppUrl('/recovery')">Recover with a Recovery Key</a>
      </div>
    </template>
  </AdminAuthShell>
</template>

<style scoped>
.setup-note {
  margin-bottom: 18px;
}

.setup-block {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.setup-block .alert {
  margin-bottom: 4px;
}
</style>
