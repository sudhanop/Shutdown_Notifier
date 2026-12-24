import { useState, useEffect, useRef, useCallback } from 'react'
import { api, fmtClock, fmtDay, setUnauthorizedHandler } from './api'
import { Icon } from './icons'
import Dashboard from './components/Dashboard'
import Recipients from './components/Recipients'
import Config from './components/Config'
import History from './components/History'
import Login from './components/Login'

const NAV = [
  {
    id: 'dashboard',
    label: 'Dashboard',
    icon: 'dashboard',
    title: 'Dashboard',
    subtitle: 'Live monitoring overview across your watched locations',
  },
  {
    id: 'recipients',
    label: 'Recipients',
    icon: 'users',
    title: 'Recipients',
    subtitle: 'Manage who receives the shutdown alerts',
  },
  {
    id: 'config',
    label: 'Configuration',
    icon: 'sliders',
    title: 'Configuration',
    subtitle: 'Watched locations, schedule, data source and delivery',
  },
  {
    id: 'history',
    label: 'History',
    icon: 'clock',
    title: 'History',
    subtitle: 'Every outage check and alert delivery record',
  },
]

export default function App() {
  // undefined = checking session, null = signed out, object = signed in
  const [user, setUser] = useState(undefined)
  const [loginReason, setLoginReason] = useState('')
  const [view, setView] = useState('dashboard')
  const [toast, setToast] = useState(null)
  const [stats, setStats] = useState(null)
  const [now, setNow] = useState(() => new Date())
  const toastTimer = useRef(null)

  const notify = useCallback((msg, type = 'ok') => {
    setToast({ msg, type })
    clearTimeout(toastTimer.current)
    toastTimer.current = setTimeout(() => setToast(null), 4200)
  }, [])

  const refreshStats = useCallback(() => {
    api.stats().then(setStats).catch(() => {})
  }, [])

  useEffect(() => {
    let mounted = true
    api
      .me()
      .then((u) => {
        if (mounted) setUser(u && u.authenticated ? u : null)
      })
      .catch(() => {
        if (mounted) setUser(null)
      })
    setUnauthorizedHandler(() => {
      setLoginReason('Your session expired. Please sign in again.')
      setStats(null)
      setUser(null)
    })
    return () => {
      mounted = false
      setUnauthorizedHandler(null)
    }
  }, [])

  useEffect(() => {
    if (!user) return
    refreshStats()
  }, [user, refreshStats, view])

  useEffect(() => {
    const t = setInterval(() => setNow(new Date()), 20000)
    return () => {
      clearInterval(t)
      clearTimeout(toastTimer.current)
    }
  }, [])

  function handleSignedIn(u) {
    setLoginReason('')
    setView('dashboard')
    setUser(u)
  }

  async function signOut() {
    try {
      await api.logout()
    } catch (_) {}
    setLoginReason('')
    setStats(null)
    setView('dashboard')
    setUser(null)
  }

  if (user === undefined) {
    return (
      <div className="boot">
        <div className="brand-mark">
          <Icon name="bolt" size={20} strokeWidth={2.1} />
        </div>
        <span>Checking session…</span>
      </div>
    )
  }

  if (user === null) {
    return <Login onSuccess={handleSignedIn} reason={loginReason} />
  }

  const page = NAV.find((n) => n.id === view) || NAV[0]
  const area = stats?.areas?.[0] || stats?.area || 'Hasthampatti'
  const locationCount = stats?.locations_active ?? 1
  const areas = stats?.areas || []
  const checkTime = stats?.check_time || '06:00'
  const tz = stats?.timezone || 'Asia/Kolkata'
  const tzShort = tz === 'Asia/Kolkata' ? 'IST' : tz

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark">
            <Icon name="bolt" size={20} strokeWidth={2.1} />
          </div>
          <div className="brand-copy">
            <div className="brand-name">EB Shutdown Notifier</div>
            <div className="brand-sub">TANGEDCO Monitor</div>
          </div>
        </div>

        <nav className="nav" aria-label="Main navigation">
          <div className="nav-label">Workspace</div>
          {NAV.map((item) => (
            <button
              key={item.id}
              type="button"
              className={`nav-item ${view === item.id ? 'is-active' : ''}`}
              aria-current={view === item.id ? 'page' : undefined}
              onClick={() => setView(item.id)}
            >
              <Icon name={item.icon} size={17} />
              <span>{item.label}</span>
            </button>
          ))}
        </nav>

        <div className="sidebar-foot">
          <div className="sidebar-stack">
            <div className="area-card">
              <div className="area-card-label">Watching</div>
              <div className="area-card-value">
                {areas.length > 1 ? `${area} +${areas.length - 1} more` : area}
              </div>
              <div className="area-card-meta">
                <span className="live-dot" />
                {locationCount} location{locationCount === 1 ? '' : 's'} · Daily {checkTime} {tzShort}
              </div>
            </div>

            <div className="user-card">
              <div className="user-avatar">
                <Icon name="shield" size={15} />
              </div>
              <div className="user-info">
                <div className="user-label">Signed in</div>
                <div className="user-email" title={user.email}>{user.email}</div>
              </div>
              <button
                type="button"
                className="icon-btn user-logout"
                onClick={signOut}
                title="Sign out"
                aria-label="Sign out"
              >
                <Icon name="logout" size={16} />
              </button>
            </div>
          </div>
        </div>
      </aside>

      <main className="main">
        <header className="topbar">
          <div className="topbar-title">
            <h1>{page.title}</h1>
            <p>{page.subtitle}</p>
          </div>
          <div className="topbar-right">
            <span className="live-pill">
              <span className="live-dot" />
              Monitoring active
            </span>
            <div className="clock" aria-label="Current time in IST">
              <div className="clock-time">{fmtClock(now)}</div>
              <div className="clock-date">{fmtDay(now)} · {tzShort}</div>
            </div>
            <button
              type="button"
              className="icon-btn topbar-signout"
              onClick={signOut}
              title="Sign out"
              aria-label="Sign out"
            >
              <Icon name="logout" size={16} />
            </button>
          </div>
        </header>

        <div className="content">
          {view === 'dashboard' && <Dashboard notify={notify} onNavigate={setView} onChanged={refreshStats} />}
          {view === 'recipients' && <Recipients notify={notify} onChanged={refreshStats} />}
          {view === 'config' && <Config notify={notify} onChanged={refreshStats} />}
          {view === 'history' && <History notify={notify} onChanged={refreshStats} />}
        </div>
      </main>

      <div className={`toast ${toast ? 'is-visible' : ''} ${toast?.type || ''}`} role="status" aria-live="polite">
        {toast && (
          <>
            <span className="toast-icon">
              <Icon name={toast.type === 'err' ? 'alert' : 'check'} size={15} strokeWidth={2.2} />
            </span>
            <span>{toast.msg}</span>
          </>
        )}
      </div>
    </div>
  )
}
