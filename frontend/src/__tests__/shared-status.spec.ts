import { describe, expect, it } from 'vitest'
import {
  formatActionLabel,
  roleStampClass,
  statusStampClass,
} from '@shared/status'

describe('statusStampClass', () => {
  it('maps known account states to state-specific stamps', () => {
    expect(statusStampClass('ACTIVE')).toBe('stamp stamp-active')
    expect(statusStampClass('PENDING')).toBe('stamp stamp-pending')
    expect(statusStampClass('DISABLED')).toBe('stamp stamp-disabled')
  })

  it('falls back to a neutral stamp for unknown values', () => {
    expect(statusStampClass('UNKNOWN')).toBe('stamp stamp-neutral')
    expect(statusStampClass('')).toBe('stamp stamp-neutral')
  })
})

describe('roleStampClass', () => {
  it('distinguishes admin from user roles', () => {
    expect(roleStampClass('ADMIN')).toBe('stamp stamp-admin')
    expect(roleStampClass('USER')).toBe('stamp stamp-neutral')
    expect(roleStampClass('')).toBe('stamp stamp-neutral')
  })
})

describe('formatActionLabel', () => {
  it('turns action keys into readable labels', () => {
    expect(formatActionLabel('account.disabled')).toBe('Account Disabled')
    expect(formatActionLabel('auth.password_changed')).toBe(
      'Auth Password Changed',
    )
    expect(formatActionLabel('user.status_changed')).toBe(
      'User Status Changed',
    )
    expect(formatActionLabel('invitation.redeemed')).toBe(
      'Invitation Redeemed',
    )
  })

  it('ignores empty segments and handles empty input', () => {
    expect(formatActionLabel('a..b__c')).toBe('A B C')
    expect(formatActionLabel('')).toBe('')
  })
})
