<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import AuthShell from '@/components/AuthShell.vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const username = ref('')
const password = ref('')
const loading = ref(false)
const errorMessage = ref('')

function resolveRedirectTarget(): string {
  const raw = route.query.returnTo
  if (typeof raw === 'string' && raw.startsWith('/') && !raw.startsWith('//')) {
    return raw
  }
  return '/'
}

async function handleLogin() {
  errorMessage.value = ''
  loading.value = true

  try {
    await authStore.login({
      username: username.value.trim(),
      password: password.value,
    })

    password.value = ''
    await router.replace(resolveRedirectTarget())
  } catch (error) {
    errorMessage.value =
      error instanceof Error ? error.message : 'Sign-in failed.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthShell
    heading="Sign in to your archive"
    lede="Unlock your private Vault and continue to your files."
    aside-title="Your files, sealed to your account."
    aside-text="PES encrypts file contents before they reach storage. Each account keeps an independent Vault; signing in unlocks only yours."
  >
    <form @submit.prevent="handleLogin">
      <div class="field">
        <label class="label" for="username">Username</label>
        <input
          id="username"
          v-model="username"
          class="input"
          type="text"
          autocomplete="username"
          required
          :disabled="loading"
        />
      </div>

      <div class="field">
        <label class="label" for="password">Password</label>
        <input
          id="password"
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

      <button type="submit" class="btn btn-primary btn-block" :disabled="loading">
        {{ loading ? 'Signing in…' : 'Sign in' }}
        <ArchiveIcon v-if="!loading" name="arrow-right" :size="16" />
      </button>
    </form>

    <div class="auth-card-footer">
      <RouterLink to="/recovery">Recover with a Recovery Key</RouterLink>
      <RouterLink to="/activate">Activate an invitation</RouterLink>
    </div>
  </AuthShell>
</template>
