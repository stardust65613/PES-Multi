import { apiRequest } from '@/services/api'
import type { AuditPage } from '@/types/audit'

export function listAudit(limit = 20, offset = 0): Promise<AuditPage> {
  const params = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  })
  return apiRequest<AuditPage>(`/audit?${params.toString()}`)
}
