import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  changePassword as changePasswordService,
  getCurrentUser,
  login as loginService,
  logout as logoutService,
  recoverAccount,
} from '@/services/auth.service'
import type {
  AuthUser,
  ChangePasswordRequest,
  ChangePasswordResponse,
  LoginRequest,
  RecoveryRequest,
  RecoveryResponse,
} from '@/types/auth'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<AuthUser | null>(null)
  const initialized = ref(false)
  const loading = ref(false)

  const isAuthenticated = () => user.value !== null
  const isVaultUnlocked = () => user.value?.vault_unlocked === true
  const isAdmin = () => user.value?.role === 'ADMIN'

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

  async function recover(data: RecoveryRequest): Promise<RecoveryResponse> {
    loading.value = true

    try {
      const response = await recoverAccount(data)
      user.value = null
      return response
    } finally {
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
    isVaultUnlocked,
    isAdmin,
    login,
    logout,
    fetchCurrentUser,
    recover,
    changePassword,
  }
})
