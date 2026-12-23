function normalizedBase(): string {
  const configured = import.meta.env.VITE_USER_APP_URL
  if (configured) return configured.replace(/\/+$/, '')

  const { protocol, hostname, port } = window.location

  if (hostname === 'localhost' || hostname === '127.0.0.1') {
    const userPort = port === '5174' ? '5173' : port || '5173'
    return `${protocol}//${hostname}:${userPort}`
  }

  if (hostname.startsWith('admin.')) {
    return `${protocol}//${hostname.slice('admin.'.length)}`
  }

  return `${protocol}//${hostname}`
}

export function userAppUrl(path = ''): string {
  const base = normalizedBase()
  if (!path) return base
  return `${base}${path.startsWith('/') ? path : `/${path}`}`
}
