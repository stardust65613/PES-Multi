<script setup lang="ts">
import { useRouter, RouterLink, RouterView } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const authStore = useAuthStore()

async function handleLogout() {
  try {
    await authStore.logout()
  } finally {
    await router.replace('/login')
  }
}
</script>

<template>
  <div class="shell">
    <aside class="sidebar">
      <div class="brand">
        <strong>PES</strong>
        <span>Personal Encrypted Storage</span>
      </div>

      <nav class="nav">
        <RouterLink to="/" exact-active-class="active">Dashboard</RouterLink>
        <RouterLink to="/files" active-class="active">Files</RouterLink>
        <RouterLink to="/folders" active-class="active">Folders</RouterLink>
        <RouterLink to="/account" active-class="active">Account</RouterLink>
      </nav>
    </aside>

    <div class="main-area">
      <header class="topbar">
        <div class="session-info">
          <span class="user-label">
            User: <strong>{{ authStore.user?.username ?? '-' }}</strong>
          </span>
          <span
            class="vault-tag"
            :class="authStore.isVaultUnlocked() ? 'unlocked' : 'locked'"
          >
            Vault: {{ authStore.isVaultUnlocked() ? 'Unlocked' : 'Locked' }}
          </span>
        </div>

        <button type="button" class="logout-btn" @click="handleLogout">
          Logout
        </button>
      </header>

      <div v-if="!authStore.isVaultUnlocked()" class="vault-alert">
        <span>
          Vault đang ở trạng thái khóa. Các thao tác yêu cầu Vault có thể trả về HTTP 423.
        </span>
        <button type="button" class="link-btn" @click="handleLogout">
          Đăng nhập lại
        </button>
      </div>

      <main class="content">
        <slot>
          <RouterView />
        </slot>
      </main>
    </div>
  </div>
</template>

<style scoped>
.shell {
  min-height: 100vh;
  display: grid;
  grid-template-columns: 220px 1fr;
}

.sidebar {
  background: var(--surface);
  border-right: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
}

.brand {
  padding: 20px;
  border-bottom: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.brand strong {
  font-size: 18px;
}

.brand span {
  font-size: 12px;
  color: var(--text-muted);
}

.nav {
  display: flex;
  flex-direction: column;
}

.nav a {
  padding: 12px 20px;
  color: var(--text-color);
  border-bottom: 1px solid var(--border-subtle);
  text-decoration: none;
  font-size: 14px;
}

.nav a:hover {
  background: var(--surface-muted);
}

.nav a.active {
  background: var(--surface-muted);
  border-left: 3px solid var(--accent);
  font-weight: 600;
}

.main-area {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.topbar {
  background: var(--surface);
  border-bottom: 1px solid var(--border-color);
  padding: 12px 24px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.session-info {
  display: flex;
  align-items: center;
  gap: 16px;
  font-size: 14px;
  flex-wrap: wrap;
}

.vault-tag {
  padding: 3px 8px;
  border: 1px solid var(--border-color);
  font-size: 12px;
  font-weight: 600;
}

.vault-tag.unlocked {
  color: var(--success);
  border-color: var(--success);
}

.vault-tag.locked {
  color: var(--danger);
  border-color: var(--danger);
}

.logout-btn {
  padding: 7px 14px;
  background: var(--surface);
  color: var(--text-color);
  border: 1px solid var(--border-color);
}

.logout-btn:hover {
  background: var(--surface-muted);
}

.vault-alert {
  background: #fffbeb;
  border-bottom: 1px solid #f59e0b;
  color: #78350f;
  padding: 10px 24px;
  font-size: 13px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.link-btn {
  background: none;
  border: 0;
  color: var(--accent);
  text-decoration: underline;
  padding: 0;
}

.content {
  padding: 24px;
  max-width: 1120px;
  width: 100%;
}

@media (max-width: 768px) {
  .shell {
    grid-template-columns: 1fr;
  }

  .sidebar {
    border-right: 0;
    border-bottom: 1px solid var(--border-color);
  }

  .nav {
    flex-direction: row;
    overflow-x: auto;
  }

  .nav a {
    border-bottom: 0;
    border-right: 1px solid var(--border-subtle);
    white-space: nowrap;
  }

  .nav a.active {
    border-left: 0;
    border-bottom: 3px solid var(--accent);
  }

  .content {
    padding: 16px;
  }
}
</style>
