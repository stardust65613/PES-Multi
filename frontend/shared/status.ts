export function statusStampClass(status: string): string {
  switch (status) {
    case 'ACTIVE':
      return 'stamp stamp-active'
    case 'PENDING':
      return 'stamp stamp-pending'
    case 'DISABLED':
      return 'stamp stamp-disabled'
    default:
      return 'stamp stamp-neutral'
  }
}

export function roleStampClass(role: string): string {
  return role === 'ADMIN'
    ? 'stamp stamp-admin'
    : 'stamp stamp-neutral'
}

export function formatActionLabel(action: string): string {
  return action
    .split(/[._]/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}
