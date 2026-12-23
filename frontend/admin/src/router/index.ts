import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

function isSafeInternalPath(path: unknown): path is string {
  return (
    typeof path === 'string' &&
    path.startsWith('/') &&
    !path.startsWith('//')
  )
}

export function createAdminRouter() {
  const router = createRouter({
    history: createWebHistory(import.meta.env.BASE_URL),

    routes: [
      {
        path: '/',
        name: 'overview',
        component: () => import('@/pages/AdminOverviewPage.vue'),
        meta: { requiresAdmin: true },
      },
      {
        path: '/users',
        name: 'users',
        component: () => import('@/pages/UsersPage.vue'),
        meta: { requiresAdmin: true },
      },
      {
        path: '/users/:id',
        name: 'user-detail',
        component: () => import('@/pages/UserDetailPage.vue'),
        meta: { requiresAdmin: true },
      },
      {
        path: '/audit',
        name: 'audit',
        component: () => import('@/pages/AuditPage.vue'),
        meta: { requiresAdmin: true },
      },
      {
        path: '/account',
        name: 'account',
        component: () => import('@/pages/AdminAccountPage.vue'),
        meta: { requiresAdmin: true },
      },
      {
        path: '/login',
        name: 'login',
        component: () => import('@/pages/AdminLoginPage.vue'),
        meta: { guestOnly: true },
      },
      {
        path: '/:pathMatch(.*)*',
        name: 'not-found',
        component: () => import('@/pages/AdminNotFoundPage.vue'),
      },
    ],
  })

  router.beforeEach(async (to) => {
    const authStore = useAuthStore()

    if (!authStore.initialized) {
      await authStore.fetchCurrentUser()
    }

    if (to.meta.requiresAdmin && !authStore.isAuthenticated()) {
      return {
        name: 'login',
        query: isSafeInternalPath(to.fullPath) ? { returnTo: to.fullPath } : {},
      }
    }

    if (to.meta.requiresAdmin && !authStore.isAdmin()) {
      await authStore.logout().catch(() => undefined)
      return { name: 'login', query: { reason: 'admin-required' } }
    }

    if (to.meta.guestOnly && authStore.isAuthenticated() && authStore.isAdmin()) {
      return { name: 'overview' }
    }

    return true
  })

  return router
}

const router = createAdminRouter()

export default router
