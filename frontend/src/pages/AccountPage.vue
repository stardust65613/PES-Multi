<script setup lang="ts">
import { RouterLink } from 'vue-router'
import MainLayout from '@/layouts/MainLayout.vue'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'

const authStore = useAuthStore()
</script>

<template>
  <MainLayout>
    <div class="page-head">
      <h1>Account & Session</h1>
      <p class="muted">Thông tin phiên làm việc hiện tại của tài khoản.</p>
    </div>

    <section class="box">
      <dl class="meta-list">
        <dt>Username</dt>
        <dd>{{ authStore.user?.username ?? '-' }}</dd>

        <dt>User ID</dt>
        <dd>{{ authStore.user?.user_id ?? '-' }}</dd>

        <dt>Vault State</dt>
        <dd>{{ authStore.isVaultUnlocked() ? 'Unlocked' : 'Locked' }}</dd>

        <dt>Session Expires At</dt>
        <dd>
          {{
            authStore.user?.expires_at
              ? formatDateTime(authStore.user.expires_at)
              : '-'
          }}
        </dd>
      </dl>

      <div class="note">
        Chức năng đổi mật khẩu khi đang đăng nhập chưa có endpoint xác nhận ở backend.
        Nếu cần đặt lại mật khẩu, hãy dùng <RouterLink to="/recovery">Recovery</RouterLink>.
      </div>
    </section>
  </MainLayout>
</template>

<style scoped>
.page-head {
  margin-bottom: 16px;
}

h1 {
  margin: 0 0 4px;
  font-size: 22px;
}

.muted {
  margin: 0;
  color: var(--text-muted);
  font-size: 13px;
}

.box {
  background: var(--surface);
  border: 1px solid var(--border-color);
  padding: 20px;
}

.meta-list {
  margin: 0;
  display: grid;
  grid-template-columns: 180px 1fr;
  gap: 10px 16px;
  font-size: 14px;
}

dt {
  color: var(--text-muted);
  font-weight: 600;
}

dd {
  margin: 0;
}

.note {
  margin-top: 20px;
  padding-top: 14px;
  border-top: 1px solid var(--border-subtle);
  color: var(--text-muted);
  font-size: 13px;
}
</style>
