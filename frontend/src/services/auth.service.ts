import { apiRequest } from '@/services/api'
import type {
  ActivationRequest,
  ActivationResponse,
  AuthUser,
  ChangePasswordRequest,
  ChangePasswordResponse,
  InvitationValidationResponse,
  LoginRequest,
  LoginResponse,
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

export function changePassword(
  data: ChangePasswordRequest,
): Promise<ChangePasswordResponse> {
  return apiRequest<ChangePasswordResponse>('/auth/change-password', {
    method: 'POST',
    body: JSON.stringify(data),
  })
}

export function validateInvitation(
  token: string,
): Promise<InvitationValidationResponse> {
  return apiRequest<InvitationValidationResponse>('/auth/invitations/validate', {
    method: 'POST',
    body: JSON.stringify({ token }),
  })
}

export function activateAccount(
  data: ActivationRequest,
): Promise<ActivationResponse> {
  return apiRequest<ActivationResponse>('/auth/activate', {
    method: 'POST',
    body: JSON.stringify(data),
  })
}
