import { useState } from 'react'
import { api } from '../api'
import { Icon } from '../icons'

export default function Login({ onSuccess, reason }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [show, setShow] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(e) {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    setError('')
    try {
      const user = await api.login(email.trim(), password)
      onSuccess(user)
    } catch (err) {
      setError(err.message || 'Sign in failed.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="login-shell">
      <section className="login-brand" aria-label="About EB Shutdown Notifier">
        <div className="login-brand-top">
          <div className="brand-mark">
            <Icon name="bolt" size={20} strokeWidth={2.1} />
          </div>
          <div>
            <div className="login-brand-name">EB Shutdown Notifier</div>
            <div className="login-brand-sub">TANGEDCO monitor · Salem</div>
          </div>
        </div>

        <div className="login-brand-copy">
          <div className="login-kicker">Private operations console</div>
          <h1>Know about a planned power cut before the lights go out.</h1>
          <p>
            Checks the public TNPDCL planned-outage feed every morning and emails every active
            recipient when a shutdown is listed for your watched locations.
          </p>
          <ul className="login-points">
            <li>
              <span><Icon name="mapPin" size={16} /></span>
              Multiple saved locations with coordinates, maps links and spelling aliases
            </li>
            <li>
              <span><Icon name="mail" size={16} /></span>
              Premium HTML alerts with a plain-text fallback for every inbox
            </li>
            <li>
              <span><Icon name="shield" size={16} /></span>
              Persistent retry queue with per-location, per-day duplicate protection
            </li>
          </ul>
        </div>

        <div className="login-brand-foot">
          Authorised administrator access only · Session stored in a secure HttpOnly cookie
        </div>
      </section>

      <section className="login-panel">
        <form className="login-card" onSubmit={submit}>
          <div className="login-card-head">
            <span className="login-lock"><Icon name="lock" size={19} /></span>
            <div>
              <h2>Sign in</h2>
              <p>Enter the administrator account to open the dashboard.</p>
            </div>
          </div>

          {reason && !error && (
            <div className="alert alert--info" role="status">
              <Icon name="info" size={16} />
              <span>{reason}</span>
            </div>
          )}
          {error && (
            <div className="alert" role="alert">
              <Icon name="alert" size={16} />
              <span>{error}</span>
            </div>
          )}

          <label className="field">
            <span className="field-label">Email address</span>
            <input
              className="input"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
              autoComplete="username"
              autoFocus
              required
            />
          </label>

          <label className="field">
            <span className="field-label">Password</span>
            <div className="password-wrap">
              <input
                className="input"
                type={show ? 'text' : 'password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Enter your password"
                autoComplete="current-password"
                required
              />
              <button
                type="button"
                className="icon-btn password-toggle"
                onClick={() => setShow((s) => !s)}
                title={show ? 'Hide password' : 'Show password'}
                aria-label={show ? 'Hide password' : 'Show password'}
              >
                <Icon name={show ? 'eyeOff' : 'eye'} size={16} />
              </button>
            </div>
          </label>

          <button
            type="submit"
            className="btn btn--primary login-submit"
            disabled={busy || !email.trim() || !password}
          >
            <Icon name={busy ? 'refresh' : 'lock'} size={15} className={busy ? 'spin' : ''} />
            {busy ? 'Signing in…' : 'Sign in to dashboard'}
          </button>

          <p className="login-hint">
            This console has a single fixed administrator account. There is no self-registration
            or password reset.
          </p>
        </form>
      </section>
    </div>
  )
}
