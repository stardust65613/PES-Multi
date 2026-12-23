export interface AdminUser {
  id: string
  username: string
  role: string
  status: string
  disabled_at: string | null
  created_at: string
  updated_at: string
}

export interface AdminUserPage {
  users: AdminUser[]
  limit: number
  offset: number
  total: number
}

export interface AdminUserStatusResult extends AdminUser {
  revoked_sessions: number
}

export interface RevokeSessionsResult {
  user_id: string
  revoked_sessions: number
}

export interface Invitation {
  id: string
  user_id: string
  created_by: string
  expires_at: string
  redeemed_at: string | null
  revoked_at: string | null
  created_at: string
}

export interface CreatedInvitation extends Invitation {
  token: string
}

export interface AuditEvent {
  id: number
  action: string
  actor_user_id: string | null
  target_user_id: string | null
  resource_type: string
  resource_id: string
  details: Record<string, unknown>
  created_at: string
}

export interface AuditPage {
  events: AuditEvent[]
  limit: number
  offset: number
  total: number
}
