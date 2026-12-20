export interface LoginRequest {
  username: string
  password: string
}

export interface LoginResponse {
  user_id: string
  username: string
  expires_at: string
}

export interface AuthUser {
  user_id: string
  username: string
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
