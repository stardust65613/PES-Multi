export interface LoginRequest {
  username: string
  password: string
}

export interface LoginResponse {
  user_id: string
  username: string
  role: string
  status: string
  expires_at: string
}

export interface AuthUser {
  user_id: string
  username: string
  role: string
  status: string
  expires_at: string
  vault_unlocked: boolean
}

export interface RecoveryRequest {
  username: string
  recovery_key: string
  new_password: string
}

export interface RecoveryResponse {
  message: string
}

export interface ChangePasswordRequest {
  current_password: string
  new_password: string
}

export interface ChangePasswordResponse {
  message: string
}

export interface InvitationValidationResponse {
  valid: boolean
  expires_at: string
}

export interface ActivationRequest {
  token: string
  password: string
}

export interface ActivationResponse {
  user_id: string
  username: string
  role: string
  status: string
  created_at: string
  recovery_key: string
}
