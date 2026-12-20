<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ApiError } from '@/services/api'
import { getSetupStatus, setupAccount } from '@/services/setup.service'
import { resetSetupCache } from '@/router'

const router = useRouter()

const username = ref('')
const password = ref('')
const confirmPassword = ref('')

const recoveryKey = ref('')
const recoveryKeySaved = ref(false)

const loading = ref(false)
const checkingStatus = ref(true)
const errorMessage = ref('')
const copied = ref(false)
const setupCompleted = ref(false)

onMounted(async () => {
  try {
    const status = await getSetupStatus()
    if (status.initialized) {
      resetSetupCache()
      await router.replace('/login')
      return
    }
  } catch {
    errorMessage.value =
      'Không thể kiểm tra trạng thái hệ thống. Vui lòng thử lại.'
  } finally {
    checkingStatus.value = false
  }
})

async function handleSetup() {
  errorMessage.value = ''

  if (!username.value.trim()) {
    errorMessage.value = 'Vui lòng nhập username.'
    return
  }

  if (!password.value) {
    errorMessage.value = 'Vui lòng nhập password.'
    return
  }

  if (password.value !== confirmPassword.value) {
    errorMessage.value = 'Password xác nhận không khớp.'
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
        : 'Không thể khởi tạo tài khoản. Vui lòng thử lại.'
  } finally {
    loading.value = false
  }
}

async function copyRecoveryKey() {
  try {
    await navigator.clipboard.writeText(recoveryKey.value)
    copied.value = true
  } catch {
    errorMessage.value =
      'Không thể tự động sao chép. Hãy chọn và sao chép Recovery Key thủ công.'
  }
}

function continueToLogin() {
  if (!recoveryKeySaved.value) {
    errorMessage.value = 'Vui lòng xác nhận đã lưu Recovery Key.'
    return
  }

  recoveryKey.value = ''
  router.replace('/login')
}
</script>

<template>
  <main class="auth-wrap">
    <section class="panel">
      <template v-if="checkingStatus">
        <p class="muted">Đang kiểm tra hệ thống...</p>
      </template>

      <template v-else-if="setupCompleted">
        <h1>Lưu Recovery Key</h1>
        <p class="muted">
          Tài khoản quản trị đã được tạo. Recovery Key chỉ hiển thị một lần tại đây.
        </p>

        <div class="notice">
          <strong>Lưu ý quan trọng:</strong> Không lưu Recovery Key trong trình duyệt.
          Nếu mất cả mật khẩu và Recovery Key, dữ liệu mã hóa có thể không khôi phục được.
        </div>

        <label class="label" for="recovery-key">Recovery Key</label>
        <textarea
          id="recovery-key"
          class="key-box"
          :value="recoveryKey"
          readonly
          rows="4"
          spellcheck="false"
        />

        <button type="button" class="btn-secondary" @click="copyRecoveryKey">
          {{ copied ? 'Đã sao chép' : 'Sao chép Recovery Key' }}
        </button>

        <label class="checkbox">
          <input v-model="recoveryKeySaved" type="checkbox" />
          <span>Tôi đã lưu Recovery Key ở nơi an toàn.</span>
        </label>

        <p v-if="errorMessage" class="error">{{ errorMessage }}</p>

        <button
          type="button"
          class="btn-primary"
          :disabled="!recoveryKeySaved"
          @click="continueToLogin"
        >
          Tiếp tục đến Login
        </button>
      </template>

      <template v-else>
        <h1>Khởi tạo PES</h1>
        <p class="muted">Tạo tài khoản quản trị đầu tiên cho hệ thống.</p>

        <form @submit.prevent="handleSetup">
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
              autocomplete="new-password"
              required
              :disabled="loading"
            />
          </div>

          <div class="field">
            <label for="confirm-password">Confirm password</label>
            <input
              id="confirm-password"
              v-model="confirmPassword"
              type="password"
              autocomplete="new-password"
              required
              :disabled="loading"
            />
          </div>

          <p v-if="errorMessage" class="error">{{ errorMessage }}</p>

          <button type="submit" class="btn-primary" :disabled="loading">
            {{ loading ? 'Đang khởi tạo...' : 'Khởi tạo tài khoản' }}
          </button>
        </form>
      </template>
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
  max-width: 440px;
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

.notice {
  padding: 12px;
  margin-bottom: 16px;
  background: #fffbeb;
  border-left: 3px solid #d97706;
  color: #78350f;
  font-size: 13px;
  line-height: 1.5;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 14px;
}

label,
.label {
  font-size: 13px;
  font-weight: 600;
}

input,
.key-box {
  width: 100%;
  padding: 10px;
  border: 1px solid var(--border-color);
  background: var(--surface);
  color: var(--text-color);
}

.key-box {
  margin-top: 6px;
  background: var(--surface-muted);
  font-family: monospace;
  resize: vertical;
}

.btn-primary,
.btn-secondary {
  width: 100%;
  padding: 10px 14px;
  margin-top: 10px;
  font-weight: 600;
}

.btn-primary {
  background: var(--accent);
  color: var(--button-text);
  border: 1px solid var(--accent);
}

.btn-primary:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-primary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-secondary {
  background: var(--surface);
  color: var(--text-color);
  border: 1px solid var(--border-color);
}

.checkbox {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 16px;
  font-weight: 400;
}

.checkbox input {
  width: auto;
  margin-top: 3px;
}

.error {
  margin: 10px 0 0;
  color: var(--danger);
  font-size: 13px;
}
</style>
