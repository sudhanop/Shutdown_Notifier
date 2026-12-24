import { useState, useEffect, useCallback } from 'react'
import { api, fmtDate, statusMeta } from '../api'
import { Icon } from '../icons'

const FILTERS = [
  { id: 'all', label: 'All' },
  { id: 'scheduled', label: 'Shutdown listed' },
  { id: 'none', label: 'No shutdown' },
  { id: 'unknown', label: 'Needs review' },
  { id: 'error', label: 'Failed' },
]

export default function History({ notify, onChanged }) {
  const [list, setList] = useState([])
  const [filter, setFilter] = useState('all')
  const [loading, setLoading] = useState(true)
  const [clearing, setClearing] = useState(false)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    try {
      const r = await api.history()
      setList(Array.isArray(r) ? r : [])
      setError('')
    } catch (e) {
      setError(e.message || 'Could not load history.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  async function clear() {
    if (!window.confirm('Clear the entire notification history? This cannot be undone.')) return
    setClearing(true)
    setError('')
    try {
      await api.clearHistory()
      setList([])
      notify('History cleared')
      if (onChanged) onChanged()
    } catch (err) {
      setError(err.message || 'Could not clear history.')
    } finally {
      setClearing(false)
    }
  }

  const sorted = [...list].sort((a, b) => (b.created_at || '').localeCompare(a.created_at || ''))
  const counts = { all: sorted.length }
  for (const f of FILTERS) {
    if (f.id !== 'all') counts[f.id] = sorted.filter((h) => h.status === f.id).length
  }
  const visible = filter === 'all' ? sorted : sorted.filter((h) => h.status === filter)

  return (
    <>
      <div className="filter-bar">
        <div className="filters" role="tablist" aria-label="Filter history by status">
          {FILTERS.map((f) => (
            <button
              key={f.id}
              type="button"
              role="tab"
              aria-selected={filter === f.id}
              className={`filter-chip ${filter === f.id ? 'is-active' : ''}`}
              onClick={() => setFilter(f.id)}
            >
              {f.label}
              <span className="filter-count">{counts[f.id] || 0}</span>
            </button>
          ))}
        </div>
        <div className="filter-actions">
          <button type="button" className="btn btn--sm" onClick={() => load()}>
            <Icon name="refresh" size={14} /> Refresh
          </button>
          <button type="button" className="btn btn--danger btn--sm" onClick={clear} disabled={clearing || list.length === 0}>
            <Icon name="trash" size={14} /> {clearing ? 'Clearing…' : 'Clear history'}
          </button>
        </div>
      </div>

      {error && (
        <div className="alert" role="alert">
          <Icon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      <section className="card">
        {loading ? (
          <div className="empty">
            <span className="empty-icon"><Icon name="refresh" size={20} className="spin" /></span>
            <strong>Loading history…</strong>
          </div>
        ) : sorted.length === 0 ? (
          <div className="empty">
            <span className="empty-icon"><Icon name="clock" size={20} /></span>
            <strong>No history yet</strong>
            <span>Every portal check and alert delivery will be recorded here.</span>
          </div>
        ) : visible.length === 0 ? (
          <div className="empty">
            <span className="empty-icon"><Icon name="search" size={20} /></span>
            <strong>No matching checks</strong>
            <span>Nothing in history has this status. Try another filter.</span>
          </div>
        ) : (
          <div className="table-wrap">
            <table className="data">
              <thead>
                <tr>
                  <th>When</th>
                  <th>Status</th>
                  <th>Area</th>
                  <th>Message</th>
                  <th>Emails</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((h) => {
                  const m = statusMeta(h.status)
                  return (
                    <tr key={h.id}>
                      <td className="cell-when">{fmtDate(h.created_at)}</td>
                      <td>
                        <span className={`pill tone-${m.tone}`}>{m.label}</span>
                      </td>
                      <td>{h.area}</td>
                      <td className="cell-msg" title={h.message}>{h.message || '—'}</td>
                      <td>
                        <div className="mail-counts">
                          {h.emails_sent > 0 || h.emails_failed > 0 ? (
                            <>
                              <span className="cell-num cell-num--ok">{h.emails_sent} sent</span>
                              {h.emails_failed > 0 && (
                                <span className="cell-num cell-num--bad">{h.emails_failed} failed</span>
                              )}
                            </>
                          ) : (
                            <span className="muted">—</span>
                          )}
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  )
}
