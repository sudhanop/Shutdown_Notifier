const BASE = ''
const TZ = 'Asia/Kolkata'

let unauthorizedHandler = null

/** Register a callback invoked when an authenticated API call returns 401. */
export function setUnauthorizedHandler(fn) {
  unauthorizedHandler = fn
}

async function request(path, opts = {}) {
  const { skipAuth = false, headers, ...rest } = opts
  let res
  try {
    res = await fetch(`${BASE}${path}`, {
      credentials: 'same-origin',
      ...rest,
      headers: { 'Content-Type': 'application/json', ...(headers || {}) },
    })
  } catch (_) {
    throw new Error('Network error — could not reach the notifier service.')
  }
  if (res.status === 401 && !skipAuth) {
    if (unauthorizedHandler) unauthorizedHandler()
    throw new Error('Session expired. Please sign in again.')
  }
  if (!res.ok) {
    let msg = res.statusText || `Request failed (${res.status})`
    try {
      const body = await res.json()
      msg = body.error || body.message || msg
    } catch (_) {}
    throw new Error(msg)
  }
  if (res.status === 204) return null
  return res.json()
}

export const api = {
  // Auth
  me: () => request('/api/auth/me', { skipAuth: true }),
  login: (email, password) =>
    request('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
      skipAuth: true,
    }),
  logout: () => request('/api/auth/logout', { method: 'POST', body: '{}', skipAuth: true }),

  // App
  health: () => request('/api/health'),
  stats: () => request('/api/stats'),
  config: () => request('/api/config'),
  updateConfig: (c) => request('/api/config', { method: 'PUT', body: JSON.stringify(c) }),
  recipients: () => request('/api/recipients'),
  addRecipient: (r) => request('/api/recipients', { method: 'POST', body: JSON.stringify(r) }),
  removeRecipient: (id) => request(`/api/recipients/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  toggleRecipient: (id, active) =>
    request(`/api/recipients/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ active }) }),
  state: () => request('/api/state'),
  history: () => request('/api/history'),
  clearHistory: () => request('/api/history', { method: 'DELETE' }),
  queue: () => request('/api/queue'),
  check: () => request('/api/check', { method: 'POST' }),
  testEmail: () => request('/api/test-email', { method: 'POST' }),
  processQueue: () => request('/api/process-queue', { method: 'POST' }),
}

function toDate(iso) {
  if (!iso) return null
  const d = new Date(iso)
  return isNaN(d.getTime()) ? null : d
}

/** Full date + time in IST, e.g. "23 Dec 2026, 06:00 am". */
export function fmtDate(iso) {
  const d = toDate(iso)
  if (!d) return '—'
  return d.toLocaleString('en-IN', {
    timeZone: TZ,
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: true,
  })
}

/** Compact date + time in IST, e.g. "23 Dec, 06:00 am". */
export function fmtDateShort(iso) {
  const d = toDate(iso)
  if (!d) return '—'
  return d.toLocaleString('en-IN', {
    timeZone: TZ,
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
    hour12: true,
  })
}

/** Calendar date for an outage ISO day (YYYY-MM-DD), e.g. "23 Dec 2026". */
export function fmtOutageDate(iso) {
  if (!iso) return '—'
  const d = new Date(`${iso}T00:00:00+05:30`)
  if (isNaN(d.getTime())) return iso
  return d.toLocaleDateString('en-IN', {
    timeZone: TZ,
    day: '2-digit',
    month: 'short',
    year: 'numeric',
  })
}

/** Human-readable outage time range, e.g. "10:00 – 15:00". */
export function outageTime(o) {
  if (!o) return ''
  if (o.from_time && o.to_time) return `${o.from_time} – ${o.to_time}`
  if (o.from_time) return `from ${o.from_time}`
  if (o.to_time) return `until ${o.to_time}`
  return ''
}

/** Clock in IST, e.g. "02:21 pm". */
export function fmtClock(date = new Date()) {
  return date.toLocaleTimeString('en-IN', {
    timeZone: TZ,
    hour: '2-digit',
    minute: '2-digit',
    hour12: true,
  })
}

/** Calendar day in IST, e.g. "Tue, 23 Dec". */
export function fmtDay(date = new Date()) {
  return date.toLocaleDateString('en-IN', {
    timeZone: TZ,
    weekday: 'short',
    day: '2-digit',
    month: 'short',
  })
}

function relSpan(ms) {
  const s = Math.abs(ms) / 1000
  if (s < 45) return 'just now'
  const m = Math.round(s / 60)
  if (m < 60) return `${m} min`
  const h = Math.floor(m / 60)
  const rm = m % 60
  if (h < 24) return rm ? `${h}h ${rm}m` : `${h}h`
  const days = Math.floor(h / 24)
  const rh = h % 24
  return rh ? `${days}d ${rh}h` : `${days}d`
}

/** Human relative time, e.g. "5 min ago" or "in 6h 20m". */
export function timeAgo(iso) {
  const d = toDate(iso)
  if (!d) return '—'
  const diff = Date.now() - d.getTime()
  if (Math.abs(diff) < 45000) return 'just now'
  return diff > 0 ? `${relSpan(diff)} ago` : `in ${relSpan(diff)}`
}

/** Visual metadata for a portal check status. */
export function statusMeta(status) {
  switch (status) {
    case 'scheduled':
      return {
        label: 'Shutdown listed',
        tone: 'warn',
        icon: 'alert',
        blurb: 'A shutdown notice is listed for at least one watched location.',
      }
    case 'none':
      return {
        label: 'No shutdown listed',
        tone: 'ok',
        icon: 'shield',
        blurb: 'No planned shutdown is listed for your watched locations.',
      }
    case 'unknown':
      return {
        label: 'Needs a manual review',
        tone: 'review',
        icon: 'search',
        blurb: 'The source mentions a shutdown, but not clearly for a watched location.',
      }
    case 'error':
      return {
        label: 'Check failed',
        tone: 'bad',
        icon: 'alert',
        blurb: 'The outage feed could not be read on the last attempt.',
      }
    default:
      return {
        label: 'Awaiting first check',
        tone: 'neutral',
        icon: 'clock',
        blurb: 'The first outage check has not run yet.',
      }
  }
}

/** Visual metadata for a queued email entry. */
export function queueMeta(status) {
  switch (status) {
    case 'delivered':
      return { label: 'Delivered', tone: 'ok' }
    case 'failed':
      return { label: 'Failed', tone: 'bad' }
    case 'pending':
      return { label: 'Pending', tone: 'warn' }
    default:
      return { label: status || 'Unknown', tone: 'neutral' }
  }
}

export function initials(email = '', name = '') {
  const source = (name || email || '?').trim()
  const first = source[0] || '?'
  return first.toUpperCase()
}

export function avatarTone(seed = '') {
  let h = 0
  for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) >>> 0
  return h % 5
}
