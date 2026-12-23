import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { getSetupStatus } from '@/services/setup.service'

let cachedSetupInitialized: boolean | null = null

export function resetSetupCache(): void {
  cachedSetupInitialized = null
}

function isSafeInternalPath(path: unknown): path is string {
  return (
    typeof path === 'string' &&
    path.startsWith('/') &&
    !path.startsWith('//')
  )
}

export function createAppRouter() {
  const router = createRouter({
    history: createWebHistory(import.meta.env.BASE_URL),

    routes: [
      {
        path: '/',
        name: 'dashboard',
        component: () => import('@/pages/DashboardPage.vue'),
        meta: { requiresAuth: true },
      },
      {
        path: '/files',
        name: 'files',
        component: () => import('@/pages/FilesPage.vue'),
        meta: { requiresAuth: true },
      },
      {
        path: '/folders',
        name: 'folders',
        component: () => import('@/pages/FoldersPage.vue'),
        meta: { requiresAuth: true },
      },
      {
        path: '/activity',
        name: 'activity',
        component: () => import('@/pages/ActivityPage.vue'),
        meta: { requiresAuth: true },
      },
      {
        path: '/account',
        name: 'account',
        component: () => import('@/pages/AccountPage.vue'),
        meta: { requiresAuth: true },
      },
      {
        path: '/setup',
        name: 'setup',
        component: () => import('@/pages/SetupPage.vue'),
      },
      {
        path: '/login',
        name: 'login',
        component: () => import('@/pages/LoginPage.vue'),
        meta: { guestOnly: true },
      },
      {
        path: '/recovery',
        name: 'recovery',
        component: () => import('@/pages/RecoveryPage.vue'),
        meta: { guestOnly: true },
      },
      {
        path: '/activate',
        name: 'activate',
        component: () => import('@/pages/ActivatePage.vue'),
      },
      {
        path: '/:pathMatch(.*)*',
        name: 'not-found',
        component: () => import('@/pages/NotFoundPage.vue'),
      },
    ],
  })

  router.beforeEach(async (to) => {
    if (cachedSetupInitialized === null) {
      try {
        const status = await getSetupStatus()
        cachedSetupInitialized = status.initialized
      } catch {
        // Let the destination page present the connection error.
      }
    }

    if (cachedSetupInitialized === false && to.name !== 'setup') {
      return { name: 'setup' }
    }

    if (cachedSetupInitialized === true && to.name === 'setup') {
      return { name: 'login' }
    }

    const authStore = useAuthStore()

    if (!authStore.initialized) {
      await authStore.fetchCurrentUser()
    }

    if (to.meta.requiresAuth && !authStore.isAuthenticated()) {
      return {
        name: 'login',
        query: isSafeInternalPath(to.fullPath) ? { returnTo: to.fullPath } : {},
      }
    }

    if (to.meta.guestOnly && authStore.isAuthenticated()) {
      return { name: 'dashboard' }
    }

    return true
  })

  return router
}

const router = createAppRouter()

export default router
