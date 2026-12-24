import { useState, useEffect, useCallback } from 'react'
import { api, fmtDateShort, initials, avatarTone } from '../api'
import { Icon } from '../icons'

export default function Recipients({ notify, onChanged }) {
  const [list, setList] = useState([])
  const [email, setEmail] = useState('')
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [adding, setAdding] = useState(false)
  const [busyId, setBusyId] = useState(null)

  const load = useCallback(async () => {
    try {
      const r = await api.recipients()
      setList(Array.isArray(r) ? r : [])
    } catch (e) {
      setError(e.message || 'Could not load recipients.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  async function add(e) {
    e.preventDefault()
    const value = email.trim()
    if (!value) return
    setAdding(true)
    setError('')
    try {
      await api.addRecipient({ email: value, name: name.trim() })
      setEmail('')
      setName('')
      await load()
      notify(`Added ${value} to the alert list`)
      if (onChanged) onChanged()
    } catch (err) {
      setError(err.message || 'Could not add recipient.')
    } finally {
      setAdding(false)
    }
  }

  async function toggle(r) {
    setBusyId(r.id)
    setError('')
    try {
      await api.toggleRecipient(r.id, !r.active)
      await load()
      notify(r.active ? `Paused alerts for ${r.email}` : `Resumed alerts for ${r.email}`)
      if (onChanged) onChanged()
    } catch (err) {
      setError(err.message || 'Could not update recipient.')
    } finally {
      setBusyId(null)
    }
  }

  async function remove(r) {
    if (!window.confirm(`Remove ${r.email} from the alert list?`)) return
    setBusyId(r.id)
    setError('')
    try {
      await api.removeRecipient(r.id)
      await load()
      notify(`Removed ${r.email}`)
      if (onChanged) onChanged()
    } catch (err) {
      setError(err.message || 'Could not remove recipient.')
    } finally {
      setBusyId(null)
    }
  }

  const activeCount = list.filter((r) => r.active).length
  const pausedCount = list.length - activeCount

  return (
    <>
      <section className="card add-card">
        <div className="add-head">
          <h3>Add a recipient</h3>
          <p>
            Every active recipient receives the shutdown alert email whenever a power cut is listed
            on the TANGEDCO portal. Add as many email IDs as you need.
          </p>
        </div>
        <form className="add-form" onSubmit={add}>
          <label className="field">
            <span className="field-label">Email address</span>
            <input
              className="input"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
              autoComplete="off"
              required
            />
          </label>
          <label className="field field--name">
            <span className="field-label">Name <span className="field-optional">optional</span></span>
            <input
              className="input"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Sudhan"
              autoComplete="off"
            />
          </label>
          <button type="submit" className="btn btn--primary" disabled={adding || !email.trim()}>
            <Icon name={adding ? 'refresh' : 'plus'} size={15} className={adding ? 'spin' : ''} />
            {adding ? 'Adding…' : 'Add recipient'}
          </button>
        </form>
      </section>

      {error && (
        <div className="alert" role="alert">
          <Icon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      <section className="card">
        <div className="list-head">
          <h3>Mailing list</h3>
          <div className="list-summary">
            <span className="pill tone-ok">{activeCount} active</span>
            {pausedCount > 0 && <span className="pill tone-neutral">{pausedCount} paused</span>}
          </div>
        </div>

        {loading ? (
          <div className="empty">
            <span className="empty-icon"><Icon name="refresh" size={20} className="spin" /></span>
            <strong>Loading recipients…</strong>
          </div>
        ) : list.length === 0 ? (
          <div className="empty">
            <span className="empty-icon"><Icon name="users" size={20} /></span>
            <strong>No recipients yet</strong>
            <span>Add an email address above to start receiving shutdown alerts.</span>
          </div>
        ) : (
          <div className="member-list">
            {list.map((r) => (
              <div className="member" key={r.id}>
                <div className={`avatar avatar-${avatarTone(r.email)}`} aria-hidden="true">
                  {initials(r.email, r.name)}
                </div>
                <div className="member-identity">
                  <div className="member-email">{r.email}</div>
                  <div className="member-name">{r.name || 'No name set'}</div>
                </div>
                <div className="member-status">
                  <label
                    className="switch"
                    title={r.active ? 'Pause alerts for this recipient' : 'Resume alerts for this recipient'}
                  >
                    <input
                      type="checkbox"
                      checked={!!r.active}
                      disabled={busyId === r.id}
                      onChange={() => toggle(r)}
                      aria-label={`Alerts ${r.active ? 'enabled' : 'paused'} for ${r.email}`}
                    />
                    <span className="switch-track"><span className="switch-thumb" /></span>
                  </label>
                  <span className={`member-status-text ${r.active ? 'is-on' : ''}`}>
                    {r.active ? 'Active' : 'Paused'}
                  </span>
                </div>
                <div className="member-date" title="Added on">
                  {fmtDateShort(r.added_at)}
                </div>
                <button
                  type="button"
                  className="icon-btn"
                  onClick={() => remove(r)}
                  disabled={busyId === r.id}
                  title={`Remove ${r.email}`}
                  aria-label={`Remove ${r.email}`}
                >
                  <Icon name="trash" size={16} />
                </button>
              </div>
            ))}
          </div>
        )}
      </section>
    </>
  )
}
