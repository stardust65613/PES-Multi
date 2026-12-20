import { apiRequest } from './api'
import type {
  SetupRequest,
  SetupResponse,
  SetupStatusResponse,
} from '@/types/setup'

export function getSetupStatus(): Promise<SetupStatusResponse> {
  return apiRequest<SetupStatusResponse>('/setup/status')
}

export function setupAccount(data: SetupRequest): Promise<SetupResponse> {
  return apiRequest<SetupResponse>('/setup', {
    method: 'POST',
    body: JSON.stringify(data),
  })
}
