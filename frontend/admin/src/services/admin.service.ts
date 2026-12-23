import { apiRequest } from '@/services/api'
import type {
  AdminUser,
  AdminUserPage,
  AdminUserStatusResult,
  CreatedInvitation,
  Invitation,
  RevokeSessionsResult,
} from '@/types/admin'

export function createUser(username: string): Promise<AdminUser> {
  return apiRequest<AdminUser>('/admin/users', {
    method: 'POST',
    body: JSON.stringify({ username }),
  })
}

export function listUsers(
  limit = 20,
  offset = 0,
): Promise<AdminUserPage> {
  const params = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  })
  return apiRequest<AdminUserPage>(`/admin/users?${params.toString()}`)
}

export function getUser(userId: string): Promise<AdminUser> {
  return apiRequest<AdminUser>(
    `/admin/users/${encodeURIComponent(userId)}`,
  )
}

export function updateUserStatus(
  userId: string,
  status: 'ACTIVE' | 'DISABLED',
): Promise<AdminUserStatusResult> {
  return apiRequest<AdminUserStatusResult>(
    `/admin/users/${encodeURIComponent(userId)}/status`,
    {
      method: 'PATCH',
      body: JSON.stringify({ status }),
    },
  )
}

export function revokeUserSessions(
  userId: string,
): Promise<RevokeSessionsResult> {
  return apiRequest<RevokeSessionsResult>(
    `/admin/users/${encodeURIComponent(userId)}/revoke-sessions`,
    { method: 'POST' },
  )
}

export function listUserInvitations(
  userId: string,
): Promise<Invitation[]> {
  return apiRequest<Invitation[]>(
    `/admin/users/${encodeURIComponent(userId)}/invitations`,
  )
}

export function createInvitation(
  userId: string,
): Promise<CreatedInvitation> {
  return apiRequest<CreatedInvitation>(
    `/admin/users/${encodeURIComponent(userId)}/invitations`,
    { method: 'POST' },
  )
}

export function revokeInvitation(
  invitationId: string,
): Promise<Invitation> {
  return apiRequest<Invitation>(
    `/admin/invitations/${encodeURIComponent(invitationId)}/revoke`,
    { method: 'POST' },
  )
}
