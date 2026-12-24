import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  changePassword as changePasswordService,
  getCurrentUser,
  login as loginService,
  logout as logoutService,
} from '@/services/auth.service'
import type {
  AuthUser,
  ChangePasswordRequest,
  ChangePasswordResponse,
  LoginRequest,
} from '@/types/auth'

export const useAuthStore = defineStore('admin-auth', () => {
  const user = ref<AuthUser | null>(null)
  const initialized = ref(false)
  const loading = ref(false)

  const isAuthenticated = () => user.value !== null
  const isAdmin = () =>
    user.value !== null &&
    user.value.role === 'ADMIN' &&
    (user.value.status === 'ACTIVE' || user.value.status === '')

  async function login(credentials: LoginRequest): Promise<void> {
    loading.value = true
    try {
      await loginService(credentials)
      user.value = await getCurrentUser()
    } finally {
      loading.value = false
    }
  }

  async function logout(): Promise<void> {
    loading.value = true
    try {
      await logoutService()
    } finally {
      user.value = null
      loading.value = false
    }
  }

  async function fetchCurrentUser(): Promise<void> {
    loading.value = true
    try {
      user.value = await getCurrentUser()
    } catch {
      user.value = null
    } finally {
      initialized.value = true
      loading.value = false
    }
  }

  async function changePassword(
    data: ChangePasswordRequest,
  ): Promise<ChangePasswordResponse> {
    loading.value = true
    try {
      const response = await changePasswordService(data)
      user.value = null
      initialized.value = true
      return response
    } finally {
      loading.value = false
    }
  }

  return {
    user,
    initialized,
    loading,
    isAuthenticated,
    isAdmin,
    login,
    logout,
    fetchCurrentUser,
    changePassword,
  }
})
