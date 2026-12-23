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

export interface ChangePasswordRequest {
  current_password: string
  new_password: string
}

export interface ChangePasswordResponse {
  message: string
}
