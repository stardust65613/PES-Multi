export interface SetupStatusResponse {
  initialized: boolean
}

export interface SetupRequest {
  username: string
  password: string
}

export interface SetupResponse {
  message: string
  username: string
  recovery_key: string
}
