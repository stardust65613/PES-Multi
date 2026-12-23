<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import AuthShell from '@/components/AuthShell.vue'
import RecoveryKeyPanel from '@/components/RecoveryKeyPanel.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { formatDateTime } from '@shared/format'
import {
  activateAccount,
  validateInvitation,
} from '@/services/auth.service'
import { resetSetupCache } from '@/router'
import type { ActivationResponse, InvitationValidationResponse } from '@/types/auth'

const route = useRoute()
const router = useRouter()

const token = ref(
  typeof route.query.token === 'string' ? route.query.token : '',
)
const validation = ref<InvitationValidationResponse | null>(null)
const validatedToken = ref('')
const checking = ref(false)
const password = ref('')
const confirmPassword = ref('')
const activating = ref(false)
const errorMessage = ref('')
const activationResult = ref<ActivationResponse | null>(null)

async function checkToken() {
  errorMessage.value = ''
  validation.value = null

  const trimmed = token.value.trim()
  if (!trimmed) {
    errorMessage.value = 'Enter your invitation token.'
    return
  }

  checking.value = true
  try {
    const result = await validateInvitation(trimmed)
    validation.value = result
    validatedToken.value = trimmed
  } catch (error) {
    errorMessage.value =
      error instanceof Error
        ? error.message
        : 'Invitation could not be validated.'
  } finally {
    checking.value = false
  }
}

async function handleActivate() {
  errorMessage.value = ''

  if (password.value.length < 8) {
    errorMessage.value = 'Password must be at least 8 characters.'
    return
  }
  if (password.value !== confirmPassword.value) {
    errorMessage.value = 'Passwords do not match.'
    return
  }

  activating.value = true
  try {
    const result = await activateAccount({
      token: validatedToken.value,
      password: password.value,
    })
    password.value = ''
    confirmPassword.value = ''
    activationResult.value = result
    resetSetupCache()
  } catch (error) {
    errorMessage.value =
      error instanceof Error ? error.message : 'Account activation failed.'
  } finally {
    activating.value = false
  }
}

function resetToken() {
  validation.value = null
  activationResult.value = null
  errorMessage.value = ''
  password.value = ''
  confirmPassword.value = ''
}

function continueToLogin() {
  activationResult.value = null
  router.replace('/login')
}

onMounted(() => {
  if (token.value.trim()) {
    void checkToken()
  }
})
</script>

<template>
  <AuthShell
    heading="Activate your account"
    :lede="
      activationResult
        ? 'Your account is active. Save the Recovery Key before signing in.'
        : 'Redeem your one-time invitation and choose a password for your private Vault.'
    "
    aside-title="One invitation opens one account."
    aside-text="Activation initializes your own Vault and Master Key. Your Recovery Key is displayed once, and no session is created until you sign in."
  >
    <RecoveryKeyPanel
      v-if="activationResult"
      :recovery-key="activationResult.recovery_key"
      :message="`Welcome, ${activationResult.username}.`"
      @continue="continueToLogin"
    />

    <template v-else-if="validation">
      <div class="alert alert-info token-ok">
        <ArchiveIcon name="check" :size="18" />
        <div>
          <strong>Invitation valid.</strong>
          Expires {{ formatDateTime(validation.expires_at) }}.
        </div>
      </div>

      <form @submit.prevent="handleActivate">
        <div class="field">
          <label class="label" for="activate-password">Choose a password</label>
          <input
            id="activate-password"
            v-model="password"
            class="input"
            type="password"
            autocomplete="new-password"
            minlength="8"
            required
            :disabled="activating"
          />
          <span class="hint">8–1024 characters.</span>
        </div>

        <div class="field">
          <label class="label" for="activate-confirm">Confirm password</label>
          <input
            id="activate-confirm"
            v-model="confirmPassword"
            class="input"
            type="password"
            autocomplete="new-password"
            minlength="8"
            required
            :disabled="activating"
          />
        </div>

        <p v-if="errorMessage" class="form-error" role="alert">
          <ArchiveIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </p>

        <button
          type="submit"
          class="btn btn-primary btn-block"
          :disabled="activating"
        >
          {{ activating ? 'Activating…' : 'Activate account' }}
          <ArchiveIcon v-if="!activating" name="arrow-right" :size="16" />
        </button>
      </form>

      <div class="auth-card-footer">
        <button type="button" class="btn btn-ghost btn-sm" @click="resetToken">
          Use a different token
        </button>
      </div>
    </template>

    <template v-else>
      <form @submit.prevent="checkToken">
        <div class="field">
          <label class="label" for="activate-token">Invitation token</label>
          <textarea
            id="activate-token"
            v-model="token"
            class="textarea mono"
            rows="3"
            spellcheck="false"
            required
            :disabled="checking"
          />
          <span class="hint">
            Paste the one-time token provided by your PES administrator.
          </span>
        </div>

        <p v-if="errorMessage" class="form-error" role="alert">
          <ArchiveIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </p>

        <button
          type="submit"
          class="btn btn-primary btn-block"
          :disabled="checking"
        >
          {{ checking ? 'Checking token…' : 'Continue' }}
          <ArchiveIcon v-if="!checking" name="arrow-right" :size="16" />
        </button>
      </form>

      <div class="auth-card-footer">
        <RouterLink to="/login">Back to sign in</RouterLink>
      </div>
    </template>
  </AuthShell>
</template>

<style scoped>
.token-ok {
  margin-bottom: 20px;
}
</style>
