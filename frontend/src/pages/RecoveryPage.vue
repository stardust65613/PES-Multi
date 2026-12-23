<script setup lang="ts">
import { ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import AuthShell from '@/components/AuthShell.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const authStore = useAuthStore()

const username = ref('')
const recoveryKey = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const loading = ref(false)
const errorMessage = ref('')
const successMessage = ref('')

async function handleRecover() {
  errorMessage.value = ''
  successMessage.value = ''

  if (newPassword.value.length < 8) {
    errorMessage.value = 'New password must be at least 8 characters.'
    return
  }

  if (newPassword.value !== confirmPassword.value) {
    errorMessage.value = 'New password confirmation does not match.'
    return
  }

  loading.value = true

  try {
    const res = await authStore.recover({
      username: username.value.trim(),
      recovery_key: recoveryKey.value.trim(),
      new_password: newPassword.value,
    })

    recoveryKey.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    successMessage.value =
      res.message || 'Account recovered. Sign in with your new password.'

    setTimeout(() => {
      router.replace('/login')
    }, 1400)
  } catch (error) {
    errorMessage.value =
      error instanceof Error ? error.message : 'Account recovery failed.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthShell
    heading="Recover your account"
    lede="Reset your password with your Recovery Key. All active sessions will be revoked."
    aside-title="Recovery reopens the same Vault."
    aside-text="Your files stay intact because recovery re-wraps the existing Master Key. Your current Recovery Key remains valid after recovery."
  >
    <div class="alert alert-info recovery-note">
      <ArchiveIcon name="key" :size="18" />
      <div>
        After recovery, the same Recovery Key stays valid. Only share it with
        someone you trust.
      </div>
    </div>

    <form @submit.prevent="handleRecover">
      <div class="field">
        <label class="label" for="rec-username">Username</label>
        <input
          id="rec-username"
          v-model="username"
          class="input"
          type="text"
          autocomplete="username"
          required
          :disabled="loading"
        />
      </div>

      <div class="field">
        <label class="label" for="rec-key">Recovery Key</label>
        <textarea
          id="rec-key"
          v-model="recoveryKey"
          class="textarea mono"
          rows="3"
          spellcheck="false"
          required
          :disabled="loading"
        />
      </div>

      <div class="field">
        <label class="label" for="rec-password">New password</label>
        <input
          id="rec-password"
          v-model="newPassword"
          class="input"
          type="password"
          autocomplete="new-password"
          minlength="8"
          required
          :disabled="loading"
        />
      </div>

      <div class="field">
        <label class="label" for="rec-confirm">Confirm new password</label>
        <input
          id="rec-confirm"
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
      <p v-if="successMessage" class="form-success" role="status">
        <ArchiveIcon name="check" :size="16" />
        <span>{{ successMessage }}</span>
      </p>

      <button type="submit" class="btn btn-primary btn-block" :disabled="loading">
        {{ loading ? 'Recovering…' : 'Recover account' }}
        <ArchiveIcon v-if="!loading" name="arrow-right" :size="16" />
      </button>
    </form>

    <div class="auth-card-footer">
      <RouterLink to="/login">Back to sign in</RouterLink>
    </div>
  </AuthShell>
</template>

<style scoped>
.recovery-note {
  margin-bottom: 20px;
}
</style>
