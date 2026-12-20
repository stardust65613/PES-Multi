import { apiRequest } from '@/services/api'
import type {
  LoginRequest,
  LoginResponse,
  AuthUser,
  RecoveryRequest,
  RecoveryResponse,
} from '@/types/auth'

export function login(credentials: LoginRequest): Promise<LoginResponse> {
  return apiRequest<LoginResponse>('/auth/login', {
    method: 'POST',
    body: JSON.stringify(credentials),
  })
}

export function logout(): Promise<void> {
  return apiRequest<void>('/auth/logout', {
    method: 'POST',
  })
}

export function getCurrentUser(): Promise<AuthUser> {
  return apiRequest<AuthUser>('/auth/me')
}

export function recoverAccount(
  data: RecoveryRequest,
): Promise<RecoveryResponse> {
  return apiRequest<RecoveryResponse>('/auth/recovery', {
    method: 'POST',
    body: JSON.stringify(data),
  })
}
