import { useState, useEffect, useCallback } from 'react'
import { api, fmtDate, fmtOutageDate, outageTime, timeAgo, statusMeta, queueMeta } from '../api'
import { Icon } from '../icons'

export default function Dashboard({ notify, onNavigate, onChanged }) {
  const [stats, setStats] = useState(null)
  const [state, setState] = useState(null)
  const [queue, setQueue] = useState([])
  const [history, setHistory] = useState([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(null)
  const [error, setError] = useState('')

  const load = useCallback(async (quiet = false) => {
    try {
      const [s, st, q, h] = await Promise.all([api.stats(), api.state(), api.queue(), api.history()])
      setStats(s)
      setState(st || {})
      setQueue(Array.isArray(q) ? q : [])
      setHistory(Array.isArray(h) ? h : [])
      setError('')
    } catch (e) {
      if (!quiet) setError(e.message || 'Could not reach the notifier service.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
    const t = setInterval(() => load(true), 30000)
    return () => clearInterval(t)
  }, [load])

  async function run(kind, fn) {
    if (busy) return
    setBusy(kind)
    try {
      const r = await fn()
      if (kind === 'check') {
        const m = statusMeta(r.status)
        const sent = r.emails_sent ? ` · ${r.emails_sent} email${r.emails_sent === 1 ? '' : 's'} sent` : ''
        notify(`Check complete — ${m.label}${sent}`, r.status === 'error' ? 'err' : 'ok')
      } else if (kind === 'test') {
        const failed = r.emails_failed ? `, ${r.emails_failed} failed` : ''
        notify(`Test email — ${r.emails_sent} sent${failed}`, r.emails_failed ? 'err' : 'ok')
      } else {
        const failed = r.emails_failed ? `, ${r.emails_failed} failed` : ''
        notify(`Queue processed — ${r.emails_sent} sent${failed}`, r.emails_failed ? 'err' : 'ok')
      }
      await load(true)
      if (onChanged) onChanged()
    } catch (e) {
      notify(e.message || 'Request failed', 'err')
      await load(true)
    } finally {
      setBusy(null)
    }
  }

  if (loading && !stats) {
    return (
      <div className="card">
        <div className="empty">
          <span className="empty-icon"><Icon name="refresh" size={20} className="spin" /></span>
          <strong>Loading dashboard…</strong>
          <span>Fetching the latest status from the notifier.</span>
        </div>
      </div>
    )
  }

  const status = state?.last_status || stats?.last_status || ''
  const meta = statusMeta(status)
  const pending = queue.filter((q) => !q.done && q.status === 'pending')
  const failedQueue = queue.filter((q) => q.status === 'failed')
  const historySorted = [...history].sort((a, b) => (b.created_at || '').localeCompare(a.created_at || ''))
  const recent = historySorted.slice(0, 5)
  const queueSorted = [...queue]
    .sort((a, b) => (b.created_at || '').localeCompare(a.created_at || ''))
    .slice(0, 5)

  const lastMessage = state?.last_message || meta.blurb
  const nextCheck = state?.next_check || stats?.next_check
  const lastCheck = state?.last_check || stats?.last_check
  const results = Array.isArray(state?.last_results) ? state.last_results : []
  const portalURL = stats?.portal_url || 'https://www.tnebltd.gov.in/outages/viewshutdown.xhtml'

  return (
    <>
      {error && (
        <div className="alert" role="alert">
          <Icon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      <section className={`hero hero--${meta.tone}`} aria-label="Current shutdown status">
        <div className="hero-main">
          <div className="hero-eyebrow">
            <span className={`status-dot tone-${meta.tone}`} />
            Today&apos;s status
            {state?.notified_today && <span className="hero-chip">Alert sent today</span>}
          </div>
          <h2 className="hero-title">{meta.label}</h2>
          <p className="hero-text">{lastMessage}</p>
          <div className="hero-meta">
            <div>
              <span>Last checked</span>
              <strong>{lastCheck ? fmtDate(lastCheck) : 'Not yet'}</strong>
            </div>
            <div>
              <span>Next check</span>
              <strong>{nextCheck ? fmtDate(nextCheck) : '—'}</strong>
            </div>
          </div>
        </div>
        <div className="hero-badge" aria-hidden="true">
          <Icon name={meta.icon} size={34} strokeWidth={1.7} />
        </div>
      </section>

      <div className="actions">
        <button
          type="button"
          className="btn btn--primary"
          onClick={() => run('check', api.check)}
          disabled={!!busy}
        >
          <Icon name={busy === 'check' ? 'refresh' : 'play'} size={15} className={busy === 'check' ? 'spin' : ''} />
          {busy === 'check' ? 'Checking portal…' : 'Run check now'}
        </button>
        <button
          type="button"
          className="btn"
          onClick={() => run('test', api.testEmail)}
          disabled={!!busy}
        >
          <Icon name={busy === 'test' ? 'refresh' : 'mail'} size={15} className={busy === 'test' ? 'spin' : ''} />
          {busy === 'test' ? 'Sending…' : 'Send test email'}
        </button>
        <button
          type="button"
          className="btn"
          onClick={() => run('queue', api.processQueue)}
          disabled={!!busy}
        >
          <Icon name="send" size={15} />
          Process queue{pending.length > 0 ? ` (${pending.length})` : ''}
        </button>
        <button type="button" className="btn btn--ghost" onClick={() => load()} disabled={!!busy}>
          <Icon name="refresh" size={15} />
          Refresh
        </button>
      </div>

      {results.length > 0 && (
        <section className="loc-section" aria-label="Location check results">
          <div className="section-head">
            <div>
              <h3>Watched locations</h3>
              <p>
                Latest result per active location from the public outage feed. Always confirm on the
                official portal before making plans.
              </p>
            </div>
            <a
              className="btn btn--sm portal-link"
              href={portalURL}
              target="_blank"
              rel="noopener noreferrer"
            >
              <Icon name="external" size={14} />
              Official TNPDCL portal
            </a>
          </div>

          <div className="loc-result-grid">
            {results.map((r) => {
              const m = statusMeta(r.status)
              const label = [r.area, r.district, r.state].filter(Boolean).join(', ')
              const outages = Array.isArray(r.outages) ? r.outages : []
              return (
                <article className={`loc-result loc-result--${m.tone}`} key={r.location_id || `${r.area}-${r.district}`}>
                  <header className="loc-result-head">
                    <div className="loc-result-id">
                      <span className={`status-dot tone-${m.tone}`} />
                      <div>
                        <div className="loc-result-name">{r.name || r.area}</div>
                        <div className="loc-result-area">{label || '—'}</div>
                      </div>
                    </div>
                    <div className="loc-result-badges">
                      {(r.notified || r.already_notified) && (
                        <span className="pill tone-ok">
                          <Icon name="mail" size={11} /> Alerted today
                        </span>
                      )}
                      <span className={`pill tone-${m.tone}`}>{m.label}</span>
                    </div>
                  </header>

                  <p className="loc-result-msg">{r.message || m.blurb}</p>

                  {outages.length > 0 && (
                    <div className="outage-list">
                      {outages.map((o, i) => {
                        const place = [o.town, o.section ? `${o.section} section` : o.substation]
                          .filter(Boolean)
                          .join(' · ')
                        return (
                          <div className="outage-row" key={`${o.date}-${i}`}>
                            <div className="outage-when">
                              <strong>{fmtOutageDate(o.date)}</strong>
                              {outageTime(o) && <span>{outageTime(o)}</span>}
                            </div>
                            {place && <div className="outage-place">{place}</div>}
                            {o.location && (
                              <div className="outage-areas">
                                <span>Affected areas</span> {o.location}
                              </div>
                            )}
                            {o.work_type && <div className="outage-work">Work: {o.work_type}</div>}
                          </div>
                        )
                      })}
                    </div>
                  )}

                  {r.checked_at && (
                    <footer className="loc-result-foot">Checked {fmtDate(r.checked_at)}</footer>
                  )}
                </article>
              )
            })}
          </div>
        </section>
      )}

      <div className="stat-grid">
        <button type="button" className="stat" onClick={() => onNavigate('recipients')} title="Manage recipients">
          <div className="stat-top">
            <span className="stat-label">Active recipients</span>
            <span className="stat-icon"><Icon name="users" size={16} /></span>
          </div>
          <div className="stat-value">{stats?.recipients_active ?? '—'}</div>
          <div className="stat-hint">of {stats?.recipients_total ?? 0} configured</div>
        </button>

        <div className="stat">
          <div className="stat-top">
            <span className="stat-label">Emails delivered</span>
            <span className="stat-icon"><Icon name="mail" size={16} /></span>
          </div>
          <div className="stat-value">{stats?.emails_sent ?? 0}</div>
          <div className="stat-hint">
            {stats?.emails_failed ? `${stats.emails_failed} failed` : 'No failures recorded'}
          </div>
        </div>

        <div className="stat">
          <div className="stat-top">
            <span className="stat-label">Pending in queue</span>
            <span className="stat-icon"><Icon name="send" size={16} /></span>
          </div>
          <div className="stat-value">{pending.length}</div>
          <div className="stat-hint">
            {pending.length ? 'Retries run automatically' : 'Queue is clear'}
          </div>
        </div>

        <div className="stat">
          <div className="stat-top">
            <span className="stat-label">Daily check</span>
            <span className="stat-icon"><Icon name="clock" size={16} /></span>
          </div>
          <div className="stat-value">{stats?.check_time || '—'}</div>
          <div className="stat-hint">{stats?.timezone || 'Asia/Kolkata'}</div>
        </div>
      </div>

      <div className="panel-grid">
        <section className="card">
          <div className="panel-head">
            <h3>Recent activity</h3>
            <button type="button" className="btn btn--ghost btn--sm" onClick={() => onNavigate('history')}>
              View all <Icon name="arrowRight" size={13} />
            </button>
          </div>
          <div className="panel-body">
            {recent.length === 0 ? (
              <div className="empty">
                <span className="empty-icon"><Icon name="activity" size={20} /></span>
                <strong>No checks recorded yet</strong>
                <span>Run a check to see the portal status here.</span>
              </div>
            ) : (
              recent.map((h) => {
                const m = statusMeta(h.status)
                return (
                  <div className="activity-row" key={h.id}>
                    <span className={`status-dot tone-${m.tone}`} />
                    <div className="activity-body">
                      <div className="activity-title">
                        {m.label}
                        <span className="activity-area">· {h.area}</span>
                      </div>
                      <div className="activity-msg">{h.message || '—'}</div>
                    </div>
                    <div className="activity-side">
                      <span title={fmtDate(h.created_at)}>{timeAgo(h.created_at)}</span>
                      {(h.emails_sent > 0 || h.emails_failed > 0) && (
                        <span className={`activity-mails ${h.emails_failed ? 'is-bad' : ''}`}>
                          <Icon name="mail" size={12} />
                          {h.emails_sent} sent{h.emails_failed ? ` · ${h.emails_failed} failed` : ''}
                        </span>
                      )}
                    </div>
                  </div>
                )
              })
            )}
          </div>
        </section>

        <section className="card">
          <div className="panel-head">
            <h3>Delivery queue</h3>
            <span className="panel-count">
              {pending.length} pending{failedQueue.length ? ` · ${failedQueue.length} failed` : ''}
            </span>
          </div>
          <div className="panel-body">
            {queueSorted.length === 0 ? (
              <div className="empty">
                <span className="empty-icon"><Icon name="inbox" size={20} /></span>
                <strong>Nothing queued</strong>
                <span>Alert emails appear here before and after delivery.</span>
              </div>
            ) : (
              queueSorted.map((q) => {
                const qm = queueMeta(q.status)
                const to = (q.to || []).join(', ') || '—'
                return (
                  <div className="queue-row" key={q.id}>
                    <div className="queue-main">
                      <div className="queue-to" title={to}>{to}</div>
                      <div className="queue-meta">
                        {q.subject || 'Shutdown alert'}
                        {q.status !== 'delivered' && q.attempts > 0 ? ` · attempt ${q.attempts}/${q.max_attempts || '—'}` : ''}
                        {q.last_error ? ` · ${q.last_error}` : ''}
                      </div>
                    </div>
                    <span className={`pill tone-${qm.tone}`}>{qm.label}</span>
                  </div>
                )
              })
            )}
          </div>
        </section>
      </div>
    </>
  )
}
