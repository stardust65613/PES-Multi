<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { roleStampClass, statusStampClass } from '@shared/status'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const navOpen = ref(false)

const navigation = [
  { to: '/', label: 'Overview', icon: 'archive', name: 'dashboard' },
  { to: '/files', label: 'Files', icon: 'files', name: 'files' },
  { to: '/folders', label: 'Folders', icon: 'folder', name: 'folders' },
  { to: '/activity', label: 'Activity', icon: 'activity', name: 'activity' },
  { to: '/account', label: 'Account', icon: 'user', name: 'account' },
]

const sectionTitle = computed(() => {
  const match = navigation.find((item) => item.name === route.name)
  return match?.label ?? 'PES'
})

const adminUrl = computed(() => {
  const configured = import.meta.env.VITE_ADMIN_URL
  if (configured) return configured

  const { protocol, hostname, port } = window.location
  if (hostname === 'localhost' || hostname === '127.0.0.1') {
    const adminPort = port === '5173' ? '5174' : port || '5174'
    return `${protocol}//${hostname}:${adminPort}`
  }
  return `${protocol}//admin.${hostname}`
})

watch(
  () => route.fullPath,
  () => {
    navOpen.value = false
  },
)

async function handleLogout() {
  try {
    await authStore.logout()
  } catch {
    // The auth store clears local session state; continue to sign-in.
  } finally {
    await router.replace('/login')
  }
}
</script>

<template>
  <div class="app-shell">
    <aside class="sidebar" :class="{ open: navOpen }">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">P</span>
        <span class="brand-text">
          <strong>PES</strong>
          <span>Private archive</span>
        </span>
        <button
          type="button"
          class="btn btn-icon btn-ghost nav-close"
          aria-label="Close navigation"
          @click="navOpen = false"
        >
          <ArchiveIcon name="close" :size="18" />
        </button>
      </div>

      <nav class="nav" aria-label="Primary navigation">
        <RouterLink
          v-for="item in navigation"
          :key="item.name"
          :to="item.to"
          class="nav-link"
          active-class="active"
          :exact-active-class="item.to === '/' ? 'active' : undefined"
        >
          <ArchiveIcon :name="item.icon" :size="18" />
          <span>{{ item.label }}</span>
        </RouterLink>
      </nav>

      <div class="sidebar-foot">
        <div class="vault-card">
          <div class="vault-card-head">
            <span class="label">Your Vault</span>
            <ArchiveIcon
              :name="authStore.isVaultUnlocked() ? 'unlock' : 'lock'"
              :size="15"
            />
          </div>
          <span
            class="stamp"
            :class="
              authStore.isVaultUnlocked()
                ? 'stamp stamp-active'
                : 'stamp stamp-disabled'
            "
          >
            {{ authStore.isVaultUnlocked() ? 'Unlocked' : 'Locked' }}
          </span>
          <p class="vault-copy">
            {{
              authStore.isVaultUnlocked()
                ? 'Uploads, downloads, and previews are available.'
                : 'Sign in again to unlock uploads and previews.'
            }}
          </p>
        </div>

        <a
          v-if="authStore.isAdmin()"
          class="admin-link"
          :href="adminUrl"
        >
          <ArchiveIcon name="shield" :size="17" />
          <span>Open Admin site</span>
          <ArchiveIcon name="arrow-right" :size="15" />
        </a>
      </div>
    </aside>

    <button
      v-if="navOpen"
      type="button"
      class="nav-scrim"
      aria-label="Close navigation"
      @click="navOpen = false"
    />

    <div class="workspace">
      <header class="topbar">
        <div class="topbar-left">
          <button
            type="button"
            class="btn btn-icon btn-ghost mobile-menu"
            aria-label="Open navigation"
            @click="navOpen = true"
          >
            <ArchiveIcon name="menu" :size="19" />
          </button>
          <span class="topbar-section">{{ sectionTitle }}</span>
        </div>

        <div class="topbar-right">
          <span :class="roleStampClass(authStore.user?.role ?? '')">
            {{ authStore.user?.role ?? 'USER' }}
          </span>
          <span :class="statusStampClass(authStore.user?.status ?? '')">
            {{ authStore.user?.status ?? 'ACTIVE' }}
          </span>
          <span class="user-name">{{ authStore.user?.username ?? '—' }}</span>
          <button
            type="button"
            class="btn btn-sm btn-ghost logout-btn"
            @click="handleLogout"
          >
            <ArchiveIcon name="logout" :size="16" />
            <span>Sign out</span>
          </button>
        </div>
      </header>

      <div v-if="!authStore.isVaultUnlocked()" class="vault-banner" role="status">
        <span class="vault-banner-text">
          <ArchiveIcon name="lock" :size="16" />
          Vault is locked. File uploads, downloads, and previews require an unlocked
          Vault.
        </span>
        <button type="button" class="btn btn-sm" @click="handleLogout">
          Sign in again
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
.app-shell {
  min-height: 100vh;
  display: grid;
  grid-template-columns: 252px minmax(0, 1fr);
}

.sidebar {
  position: sticky;
  top: 0;
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border-right: 1px solid var(--line);
  z-index: 30;
}

.brand {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 20px 18px;
  border-bottom: 1px solid var(--line);
}

.brand-mark {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  background: var(--moss-deep);
  color: #f3efe4;
  font-family: var(--font-display);
  font-weight: 700;
  font-size: 1.05rem;
  border-radius: 2px;
}

.brand-text {
  display: flex;
  flex-direction: column;
  line-height: 1.18;
  flex: 1;
}

.brand-text strong {
  font-family: var(--font-display);
  font-size: 1.06rem;
}

.brand-text span {
  font-size: 0.75rem;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--ink-muted);
}

.nav-close {
  display: none;
}

.nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 14px 10px;
}

.nav-link {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 12px;
  border-radius: 2px;
  color: var(--ink-soft);
  font-size: 0.9rem;
  font-weight: 500;
  text-decoration: none;
  transition:
    background-color 140ms ease,
    color 140ms ease;
}

.nav-link:hover {
  background: var(--surface-muted);
  color: var(--ink);
}

.nav-link.active {
  background: var(--moss-soft);
  color: var(--moss-deep);
  font-weight: 600;
}

.sidebar-foot {
  margin-top: auto;
  padding: 16px 14px 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.vault-card {
  border: 1px solid var(--line);
  background: var(--paper);
  padding: 13px;
  border-radius: 2px;
}

.vault-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: var(--ink-muted);
  margin-bottom: 8px;
}

.vault-copy {
  margin-top: 8px;
  font-size: 0.76rem;
  line-height: 1.45;
  color: var(--ink-muted);
}

.admin-link {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: 2px;
  color: var(--ink-soft);
  font-size: 0.82rem;
  font-weight: 600;
  text-decoration: none;
  background: var(--surface-raised);
}

.admin-link span {
  flex: 1;
}

.admin-link:hover {
  border-color: var(--moss);
  color: var(--moss-deep);
  background: var(--moss-soft);
}

.workspace {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.topbar {
  position: sticky;
  top: 0;
  z-index: 20;
  min-height: var(--header-height);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 10px 26px;
  background: rgba(251, 248, 240, 0.94);
  backdrop-filter: blur(8px);
  border-bottom: 1px solid var(--line);
}

.topbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.topbar-section {
  font-family: var(--font-display);
  font-size: 1.02rem;
  font-weight: 600;
  color: var(--ink-soft);
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.user-name {
  padding: 0 4px;
  font-size: 0.85rem;
  font-weight: 600;
  color: var(--ink-soft);
}

.mobile-menu {
  display: none;
}

.vault-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 9px 26px;
  background: var(--amber-soft);
  border-bottom: 1px solid rgba(133, 85, 21, 0.35);
  color: #5e3a0b;
  font-size: 0.82rem;
}

.vault-banner-text {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.content {
  width: 100%;
  max-width: 1180px;
  padding: 28px 26px 54px;
}

.nav-scrim {
  display: none;
}

@media (max-width: 900px) {
  .app-shell {
    grid-template-columns: minmax(0, 1fr);
  }

  .sidebar {
    position: fixed;
    top: 0;
    left: 0;
    bottom: 0;
    width: 264px;
    transform: translateX(-100%);
    transition: transform 260ms var(--ease-out);
    box-shadow: var(--shadow-paper);
  }

  .sidebar.open {
    transform: translateX(0);
  }

  .nav-close {
    display: inline-flex;
  }

  .nav-scrim {
    display: block;
    position: fixed;
    inset: 0;
    border: 0;
    background: rgba(29, 27, 22, 0.48);
    z-index: 25;
    cursor: pointer;
  }

  .mobile-menu {
    display: inline-flex;
  }

  .topbar {
    padding: 10px 16px;
  }

  .vault-banner {
    padding: 9px 16px;
  }

  .content {
    padding: 22px 16px 44px;
  }
}

@media (max-width: 560px) {
  .user-name {
    display: none;
  }

  .logout-btn span {
    display: none;
  }

  .logout-btn {
    width: 36px;
    height: 36px;
    min-height: 36px;
    padding: 0;
  }
}
</style>
