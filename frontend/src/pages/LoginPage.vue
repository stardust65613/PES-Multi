<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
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
      error instanceof Error ? error.message : 'Đăng nhập thất bại.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="auth-wrap">
    <section class="panel">
      <h1>Đăng nhập PES</h1>
      <p class="muted">Đăng nhập để truy cập Personal Encrypted Storage.</p>

      <form @submit.prevent="handleLogin">
        <div class="field">
          <label for="username">Username</label>
          <input
            id="username"
            v-model="username"
            type="text"
            autocomplete="username"
            required
            :disabled="loading"
          />
        </div>

        <div class="field">
          <label for="password">Password</label>
          <input
            id="password"
            v-model="password"
            type="password"
            autocomplete="current-password"
            required
            :disabled="loading"
          />
        </div>

        <p v-if="errorMessage" class="error">{{ errorMessage }}</p>

        <button type="submit" class="btn-primary" :disabled="loading">
          {{ loading ? 'Đang đăng nhập...' : 'Đăng nhập' }}
        </button>
      </form>

      <div class="footer-link">
        <RouterLink to="/recovery">Khôi phục tài khoản bằng Recovery Key</RouterLink>
      </div>
    </section>
  </main>
</template>

<style scoped>
.auth-wrap {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.panel {
  width: 100%;
  max-width: 400px;
  background: var(--surface);
  border: 1px solid var(--border-color);
  padding: 28px;
}

h1 {
  margin: 0 0 8px;
  font-size: 22px;
}

.muted {
  margin: 0 0 20px;
  color: var(--text-muted);
  font-size: 14px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 14px;
}

label {
  font-size: 13px;
  font-weight: 600;
}

input {
  padding: 10px;
  border: 1px solid var(--border-color);
  background: var(--surface);
  color: var(--text-color);
}

.btn-primary {
  width: 100%;
  padding: 10px 14px;
  margin-top: 6px;
  background: var(--accent);
  color: var(--button-text);
  border: 1px solid var(--accent);
  font-weight: 600;
}

.btn-primary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.error {
  margin: 8px 0 0;
  color: var(--danger);
  font-size: 13px;
}

.footer-link {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border-subtle);
  font-size: 13px;
}
</style>
