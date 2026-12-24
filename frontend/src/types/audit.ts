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
