<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import AuthShell from '@/components/AuthShell.vue'
import RecoveryKeyPanel from '@/components/RecoveryKeyPanel.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { ApiError } from '@/services/api'
import { getSetupStatus, setupAccount } from '@/services/setup.service'
import { resetSetupCache } from '@/router'

const router = useRouter()

const username = ref('')
const password = ref('')
const confirmPassword = ref('')

const recoveryKey = ref('')
const loading = ref(false)
const checkingStatus = ref(true)
const errorMessage = ref('')
const setupCompleted = ref(false)

onMounted(async () => {
  try {
    const status = await getSetupStatus()
    if (status.initialized) {
      resetSetupCache()
      await router.replace('/login')
      return
    }
    resetSetupCache()
  } catch {
    errorMessage.value =
      'Could not check system status. Confirm the backend is reachable and try again.'
  } finally {
    checkingStatus.value = false
  }
})

async function handleSetup() {
  errorMessage.value = ''

  if (!username.value.trim()) {
    errorMessage.value = 'Enter an administrator username.'
    return
  }

  if (password.value.length < 8) {
    errorMessage.value = 'Password must be at least 8 characters.'
    return
  }

  if (password.value !== confirmPassword.value) {
    errorMessage.value = 'Passwords do not match.'
    return
  }

  loading.value = true

  try {
    const result = await setupAccount({
      username: username.value.trim(),
      password: password.value,
    })

    recoveryKey.value = result.recovery_key
    setupCompleted.value = true
    resetSetupCache()

    password.value = ''
    confirmPassword.value = ''
  } catch (error) {
    errorMessage.value =
      error instanceof ApiError
        ? error.message
        : 'Could not initialize the administrator account. Try again.'
  } finally {
    loading.value = false
  }
}

function continueToLogin() {
  recoveryKey.value = ''
  router.replace('/login')
}
</script>

<template>
  <AuthShell
    heading="Initialize PES"
    :lede="
      setupCompleted
        ? 'Your Bootstrap Admin account is ready. Save the Recovery Key before continuing.'
        : 'Create the single Bootstrap Admin account for this PES instance.'
    "
    aside-title="First run creates the Bootstrap Admin."
    aside-text="This account owns its own Vault and manages user accounts from a separate Admin site. Setup happens once."
  >
    <p v-if="checkingStatus" class="hint">Checking system status…</p>

    <RecoveryKeyPanel
      v-else-if="setupCompleted"
      :recovery-key="recoveryKey"
      message="Administrator account created."
      @continue="continueToLogin"
    />

    <template v-else>
      <form @submit.prevent="handleSetup">
        <div class="field">
          <label class="label" for="setup-username">Admin username</label>
          <input
            id="setup-username"
            v-model="username"
            class="input"
            type="text"
            autocomplete="username"
            required
            :disabled="loading"
          />
        </div>

        <div class="field">
          <label class="label" for="setup-password">Password</label>
          <input
            id="setup-password"
            v-model="password"
            class="input"
            type="password"
            autocomplete="new-password"
            minlength="8"
            required
            :disabled="loading"
          />
          <span class="hint">8–1024 characters. Used to derive this account's Vault key.</span>
        </div>

        <div class="field">
          <label class="label" for="setup-confirm">Confirm password</label>
          <input
            id="setup-confirm"
            v-model="confirmPassword"
            class="input"
            type="password"
            autocomplete="new-password"
            minlength="8"
            required
            :disabled="loading"
          />
        </div>

        <p v-if="errorMessage" class="form-error" role="alert">
          <ArchiveIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </p>

        <button type="submit" class="btn btn-primary btn-block" :disabled="loading">
          {{ loading ? 'Initializing…' : 'Initialize PES' }}
          <ArchiveIcon v-if="!loading" name="arrow-right" :size="16" />
        </button>
      </form>
    </template>
  </AuthShell>
</template>
