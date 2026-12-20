<script setup lang="ts">
import { ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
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

  if (newPassword.value !== confirmPassword.value) {
    errorMessage.value = 'Mật khẩu mới xác nhận không khớp.'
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
      res.message || 'Khôi phục thành công. Vui lòng đăng nhập lại.'

    setTimeout(() => {
      router.replace('/login')
    }, 900)
  } catch (error) {
    errorMessage.value =
      error instanceof Error ? error.message : 'Khôi phục tài khoản thất bại.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="auth-wrap">
    <section class="panel">
      <h1>Khôi phục tài khoản</h1>
      <p class="muted">
        Đặt lại mật khẩu bằng Recovery Key. Sau khi thành công, hãy đăng nhập với mật khẩu mới.
      </p>

      <form @submit.prevent="handleRecover">
        <div class="field">
          <label for="rec-username">Username</label>
          <input
            id="rec-username"
            v-model="username"
            type="text"
            autocomplete="username"
            required
            :disabled="loading"
          />
        </div>

        <div class="field">
          <label for="rec-key">Recovery Key</label>
          <textarea
            id="rec-key"
            v-model="recoveryKey"
            rows="3"
            spellcheck="false"
            required
            :disabled="loading"
          />
        </div>

        <div class="field">
          <label for="rec-password">New password</label>
          <input
            id="rec-password"
            v-model="newPassword"
            type="password"
            autocomplete="new-password"
            required
            :disabled="loading"
          />
        </div>

        <div class="field">
          <label for="rec-confirm">Confirm new password</label>
          <input
            id="rec-confirm"
            v-model="confirmPassword"
            type="password"
            autocomplete="new-password"
            required
            :disabled="loading"
          />
        </div>

        <p v-if="errorMessage" class="error">{{ errorMessage }}</p>
        <p v-if="successMessage" class="success">{{ successMessage }}</p>

        <button type="submit" class="btn-primary" :disabled="loading">
          {{ loading ? 'Đang khôi phục...' : 'Xác nhận khôi phục' }}
        </button>
      </form>

      <div class="footer-link">
        <RouterLink to="/login">Quay lại trang đăng nhập</RouterLink>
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
  max-width: 420px;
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
  line-height: 1.5;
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

input,
textarea {
  padding: 10px;
  border: 1px solid var(--border-color);
  background: var(--surface);
  color: var(--text-color);
  font-family: inherit;
}

textarea {
  font-family: monospace;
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

.success {
  margin: 8px 0 0;
  color: var(--success);
  font-size: 13px;
}

.footer-link {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border-subtle);
  font-size: 13px;
}
</style>
