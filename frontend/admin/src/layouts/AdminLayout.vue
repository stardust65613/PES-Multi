<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { roleStampClass, statusStampClass } from '@shared/status'
import { useAuthStore } from '@/stores/auth'
import { userAppUrl } from '@/utils/app-url'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const navOpen = ref(false)

const navigation = [
  { to: '/', label: 'Overview', icon: 'archive', name: 'overview' },
  { to: '/users', label: 'Accounts', icon: 'users', name: 'users' },
  { to: '/audit', label: 'Audit ledger', icon: 'activity', name: 'audit' },
  { to: '/account', label: 'Session', icon: 'shield', name: 'account' },
]

const sectionTitle = computed(() => {
  const match = navigation.find((item) => item.name === route.name)
  if (match) return match.label
  if (route.name === 'user-detail') return 'Account record'
  return 'PES Admin'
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
  <div class="admin-shell">
    <aside class="rail" :class="{ open: navOpen }" aria-label="Admin navigation">
      <div class="rail-brand">
        <span class="rail-mark" aria-hidden="true">P</span>
        <span class="rail-brand-text">
          <strong>PES</strong>
          <span>Admin ledger</span>
        </span>
        <button
          type="button"
          class="btn btn-icon btn-ghost rail-close"
          aria-label="Close navigation"
          @click="navOpen = false"
        >
          <ArchiveIcon name="close" :size="18" />
        </button>
      </div>

      <div class="rail-note">
        <span class="rail-note-label">Governance scope</span>
        <p>
          Accounts, invitations, and audit only. Files and Vault keys are never
          visible to the Admin.
        </p>
      </div>

      <nav class="rail-nav" aria-label="Admin sections">
        <RouterLink
          v-for="item in navigation"
          :key="item.name"
          :to="item.to"
          class="rail-link"
          active-class="active"
          :exact-active-class="item.to === '/' ? 'active' : undefined"
        >
          <ArchiveIcon :name="item.icon" :size="18" />
          <span>{{ item.label }}</span>
        </RouterLink>
      </nav>

      <div class="rail-foot">
        <a class="rail-user-link" :href="userAppUrl('/')">
          <ArchiveIcon name="archive" :size="16" />
          <span>Open user site</span>
          <ArchiveIcon name="arrow-right" :size="14" />
        </a>
        <div class="rail-session">
          <span class="rail-session-name">{{ authStore.user?.username ?? '—' }}</span>
          <span class="rail-session-role">Bootstrap Admin</span>
        </div>
      </div>
    </aside>

    <button
      v-if="navOpen"
      type="button"
      class="rail-scrim"
      aria-label="Close navigation"
      @click="navOpen = false"
    />

    <div class="admin-workspace">
      <header class="admin-topbar">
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
          <span :class="roleStampClass(authStore.user?.role ?? 'ADMIN')">
            {{ authStore.user?.role ?? 'ADMIN' }}
          </span>
          <span :class="statusStampClass(authStore.user?.status ?? 'ACTIVE')">
            {{ authStore.user?.status ?? 'ACTIVE' }}
          </span>
          <span class="topbar-user">{{ authStore.user?.username ?? '—' }}</span>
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

      <main class="admin-content">
        <slot>
          <RouterView />
        </slot>
      </main>
    </div>
  </div>
</template>

<style scoped>
.admin-shell {
  min-height: 100vh;
  display: grid;
  grid-template-columns: 248px minmax(0, 1fr);
  background: var(--paper);
}

.rail {
  position: sticky;
  top: 0;
  height: 100vh;
  display: flex;
  flex-direction: column;
  background:
    linear-gradient(180deg, rgba(243, 239, 228, 0.05), transparent 28%),
    var(--rail-bg);
  color: var(--rail-ink);
  border-right: 1px solid rgba(0, 0, 0, 0.22);
  z-index: 30;
}

.rail-brand {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 20px 18px 18px;
  border-bottom: 1px solid var(--rail-line);
}

.rail-mark {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  border: 1px solid rgba(243, 239, 228, 0.4);
  border-radius: 2px;
  background: rgba(243, 239, 228, 0.06);
  color: #f3efe4;
  font-family: var(--font-display);
  font-size: 1.08rem;
  font-weight: 700;
}

.rail-brand-text {
  display: flex;
  flex-direction: column;
  flex: 1;
  line-height: 1.18;
}

.rail-brand-text strong {
  font-family: var(--font-display);
  font-size: 1.06rem;
  letter-spacing: 0.01em;
  color: #fffdf7;
}

.rail-brand-text span {
  font-size: 0.75rem;
  letter-spacing: 0.1em;
  text-transform: uppercase;
  color: #c9a66b;
}

.rail-close {
  display: none;
  color: var(--rail-ink);
}

.rail-note {
  margin: 16px 14px 4px;
  padding: 11px 12px;
  border: 1px solid var(--rail-line);
  border-radius: 2px;
  background: rgba(0, 0, 0, 0.14);
}

.rail-note-label {
  display: block;
  font-size: 0.75rem;
  font-weight: 700;
  letter-spacing: 0.11em;
  text-transform: uppercase;
  color: #c9a66b;
  margin-bottom: 5px;
}

.rail-note p {
  font-size: 0.78rem;
  line-height: 1.45;
  color: var(--rail-muted);
}

.rail-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 14px 10px;
}

.rail-link {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 12px;
  border-radius: 2px;
  border: 1px solid transparent;
  color: var(--rail-muted);
  font-size: 0.88rem;
  font-weight: 500;
  text-decoration: none;
  transition:
    background-color 140ms ease,
    color 140ms ease,
    border-color 140ms ease;
}

.rail-link:hover {
  background: rgba(243, 239, 228, 0.08);
  color: #fffdf7;
}

.rail-link.active {
  background: rgba(243, 239, 228, 0.12);
  border-color: #c9a66b;
  color: #fffdf7;
  font-weight: 600;
}

.rail-link:focus-visible {
  box-shadow: 0 0 0 2px var(--rail-bg), 0 0 0 4px #c9a66b;
}

.rail-foot {
  margin-top: auto;
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  border-top: 1px solid var(--rail-line);
}

.rail-user-link {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 9px 10px;
  border: 1px solid var(--rail-line);
  border-radius: 2px;
  color: var(--rail-muted);
  font-size: 0.78rem;
  font-weight: 600;
  text-decoration: none;
}

.rail-user-link span {
  flex: 1;
}

.rail-user-link:hover {
  border-color: rgba(201, 166, 107, 0.55);
  color: #fffdf7;
  background: rgba(243, 239, 228, 0.06);
}

.rail-user-link:focus-visible {
  box-shadow: 0 0 0 2px var(--rail-bg), 0 0 0 4px #c9a66b;
}

.rail-session {
  display: flex;
  flex-direction: column;
  line-height: 1.25;
  padding: 0 2px;
}

.rail-session-name {
  font-size: 0.84rem;
  font-weight: 600;
  color: #fffdf7;
}

.rail-session-role {
  font-size: 0.75rem;
  letter-spacing: 0.07em;
  text-transform: uppercase;
  color: var(--rail-muted);
}

.admin-workspace {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.admin-topbar {
  position: sticky;
  top: 0;
  z-index: 20;
  min-height: var(--header-height);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 10px 28px;
  background: rgba(243, 239, 228, 0.94);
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
  font-size: 1.04rem;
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

.topbar-user {
  padding: 0 4px;
  font-size: 0.84rem;
  font-weight: 600;
  color: var(--ink-soft);
}

.mobile-menu {
  display: none;
}

.admin-content {
  width: 100%;
  max-width: 1220px;
  padding: 28px 28px 56px;
}

.rail-scrim {
  display: none;
}

@media (max-width: 900px) {
  .admin-shell {
    grid-template-columns: minmax(0, 1fr);
  }

  .rail {
    position: fixed;
    top: 0;
    left: 0;
    bottom: 0;
    width: 264px;
    transform: translateX(-100%);
    transition: transform 260ms var(--ease-out);
    box-shadow: 0 20px 60px rgba(0, 0, 0, 0.35);
  }

  .rail.open {
    transform: translateX(0);
  }

  .rail-close {
    display: inline-flex;
  }

  .rail-scrim {
    display: block;
    position: fixed;
    inset: 0;
    border: 0;
    background: rgba(29, 27, 22, 0.5);
    z-index: 25;
    cursor: pointer;
  }

  .mobile-menu {
    display: inline-flex;
  }

  .admin-topbar {
    padding: 10px 16px;
  }

  .admin-content {
    padding: 22px 16px 46px;
  }
}

@media (max-width: 560px) {
  .topbar-user {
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
