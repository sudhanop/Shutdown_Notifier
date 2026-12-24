import { useState, useEffect, useCallback } from 'react'
import { api } from '../api'
import { Icon } from '../icons'

const EMPTY_LOCATION = {
  id: '',
  name: '',
  area: '',
  aliases: '',
  district: 'Salem',
  state: 'Tamil Nadu',
  circle: 'SALEM',
  latitude: '',
  longitude: '',
  maps_url: '',
  active: true,
}

const EXAMPLE_LOCATION = `{
  "name": "Office",
  "area": "Fairlands",
  "keywords": ["Fairlands", "Five Roads"],
  "district": "Salem",
  "state": "Tamil Nadu",
  "circle": "SALEM",
  "latitude": 11.6665,
  "longitude": 78.1482,
  "maps_url": "https://maps.app.goo.gl/...",
  "active": true
}`

/** Convert the server's location shape into editable form state. */
function toDraft(c) {
  return {
    ...c,
    locations: (c.locations || []).map((l) => ({
      ...l,
      name: l.name || '',
      area: l.area || '',
      aliases: (l.keywords || []).join(', '),
      district: l.district || '',
      state: l.state || 'Tamil Nadu',
      circle: l.circle || '',
      latitude: l.latitude ?? '',
      longitude: l.longitude ?? '',
      maps_url: l.maps_url || '',
      active: !!l.active,
    })),
  }
}

function splitAliases(raw) {
  return (raw || '')
    .split(/[,\n]/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function numOrZero(v) {
  const n = typeof v === 'number' ? v : parseFloat(String(v).trim())
  return Number.isFinite(n) ? n : 0
}

/** Convert editable form state back into the API's location payload. */
function fromDraft(c) {
  return {
    ...c,
    locations: (c.locations || []).map((l) => ({
      id: l.id || '',
      name: (l.name || '').trim(),
      area: (l.area || '').trim(),
      keywords: splitAliases(l.aliases),
      district: (l.district || '').trim(),
      state: (l.state || '').trim() || 'Tamil Nadu',
      circle: (l.circle || '').trim(),
      latitude: numOrZero(l.latitude),
      longitude: numOrZero(l.longitude),
      maps_url: (l.maps_url || '').trim(),
      active: !!l.active,
    })),
  }
}

export default function Config({ notify, onChanged }) {
  const [cfg, setCfg] = useState(null)
  const [saving, setSaving] = useState(false)
  const [dirty, setDirty] = useState(false)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    try {
      const c = await api.config()
      setCfg(toDraft(c))
      setDirty(false)
      setError('')
    } catch (e) {
      setError(e.message || 'Could not load configuration.')
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  function patch(key, value) {
    setCfg((c) => ({ ...c, [key]: value }))
    setDirty(true)
  }

  function patchLocations(updater) {
    setCfg((c) => ({ ...c, locations: updater(c.locations || []) }))
    setDirty(true)
  }

  function patchLocation(index, key, value) {
    patchLocations((locs) => locs.map((l, i) => (i === index ? { ...l, [key]: value } : l)))
  }

  function addLocation() {
    patchLocations((locs) => [...locs, { ...EMPTY_LOCATION }])
    notify('New location added — fill in the area and district, then save')
  }

  function removeLocation(index) {
    const loc = cfg.locations[index]
    const label = loc?.name || loc?.area || 'this location'
    if (!window.confirm(`Remove ${label} from the watched locations?`)) return
    patchLocations((locs) => locs.filter((_, i) => i !== index))
  }

  async function save(e) {
    e.preventDefault()
    if (!cfg) return
    setSaving(true)
    setError('')
    try {
      const saved = await api.updateConfig(fromDraft(cfg))
      setCfg(toDraft(saved))
      setDirty(false)
      notify('Configuration saved')
      if (onChanged) onChanged()
    } catch (err) {
      setError(err.message || 'Could not save configuration.')
    } finally {
      setSaving(false)
    }
  }

  if (!cfg) {
    return (
      <div className="card">
        {error ? (
          <div className="alert" role="alert" style={{ margin: 20 }}>
            <Icon name="alert" size={16} />
            <span>{error}</span>
          </div>
        ) : (
          <div className="empty">
            <span className="empty-icon"><Icon name="refresh" size={20} className="spin" /></span>
            <strong>Loading configuration…</strong>
          </div>
        )}
      </div>
    )
  }

  const locations = cfg.locations || []
  const activeCount = locations.filter((l) => l.active).length

  return (
    <form className="config-form" onSubmit={save}>
      {error && (
        <div className="alert" role="alert">
          <Icon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      <section className="card config-card">
        <div className="card-head card-head--row">
          <div>
            <h3>Watched locations</h3>
            <p>
              Every active location is matched against the outage feed. A shutdown alert lists
              each matched location with its date, time range and affected areas.
            </p>
          </div>
          <button type="button" className="btn btn--sm" onClick={addLocation}>
            <Icon name="plus" size={14} /> Add location
          </button>
        </div>

        <div className="location-list">
          {locations.length === 0 && (
            <div className="empty empty--inline">
              <span className="empty-icon"><Icon name="mapPin" size={20} /></span>
              <strong>No locations yet</strong>
              <span>Click “Add location” to start watching an area.</span>
            </div>
          )}

          {locations.map((loc, i) => {
            const title = loc.name || loc.area || `Location ${i + 1}`
            return (
              <section className={`location-card ${loc.active ? '' : 'is-paused'}`} key={loc.id || `new-${i}`}>
                <header className="location-head">
                  <div className="location-head-main">
                    <span className="location-index">{String(i + 1).padStart(2, '0')}</span>
                    <div>
                      <div className="location-title">{title}</div>
                      <div className="location-sub">
                        {[loc.area, loc.district, loc.state].filter(Boolean).join(', ') || 'Not filled in yet'}
                        {!loc.active ? ' · Paused (not checked)' : ''}
                      </div>
                    </div>
                  </div>
                  <div className="location-head-actions">
                    <label className="switch-label">
                      <span>{loc.active ? 'Active' : 'Paused'}</span>
                      <span className="switch">
                        <input
                          type="checkbox"
                          checked={!!loc.active}
                          onChange={(e) => patchLocation(i, 'active', e.target.checked)}
                          aria-label={`${title} active`}
                        />
                        <span className="switch-track"><span className="switch-thumb" /></span>
                      </span>
                    </label>
                    <button
                      type="button"
                      className="icon-btn icon-btn--danger"
                      onClick={() => removeLocation(i)}
                      title="Remove location"
                      aria-label={`Remove ${title}`}
                      disabled={locations.length <= 1}
                    >
                      <Icon name="trash" size={15} />
                    </button>
                  </div>
                </header>

                <div className="form-grid form-grid--3">
                  <label className="field">
                    <span className="field-label">Label / name</span>
                    <input
                      className="input"
                      value={loc.name}
                      onChange={(e) => patchLocation(i, 'name', e.target.value)}
                      placeholder="Home, Office, Parents…"
                    />
                    <span className="field-hint">Short name shown in alerts and on cards.</span>
                  </label>
                  <label className="field">
                    <span className="field-label">Area / locality</span>
                    <input
                      className="input"
                      value={loc.area}
                      onChange={(e) => patchLocation(i, 'area', e.target.value)}
                      placeholder="Hasthampatti"
                      required
                    />
                    <span className="field-hint">Primary spelling to match in outage notices.</span>
                  </label>
                  <label className="field">
                    <span className="field-label">Aliases / keywords</span>
                    <input
                      className="input"
                      value={loc.aliases}
                      onChange={(e) => patchLocation(i, 'aliases', e.target.value)}
                      placeholder="Hasthambatti, Mahendrapuri"
                    />
                    <span className="field-hint">Comma-separated alternate spellings or nearby landmarks.</span>
                  </label>
                  <label className="field">
                    <span className="field-label">District</span>
                    <input
                      className="input"
                      value={loc.district}
                      onChange={(e) => patchLocation(i, 'district', e.target.value)}
                      placeholder="Salem"
                      required
                    />
                    <span className="field-hint">Used to filter the outage feed by district.</span>
                  </label>
                  <label className="field">
                    <span className="field-label">State</span>
                    <input
                      className="input"
                      value={loc.state}
                      onChange={(e) => patchLocation(i, 'state', e.target.value)}
                      placeholder="Tamil Nadu"
                    />
                  </label>
                  <label className="field">
                    <span className="field-label">EB circle / section</span>
                    <input
                      className="input"
                      value={loc.circle}
                      onChange={(e) => patchLocation(i, 'circle', e.target.value)}
                      placeholder="SALEM"
                    />
                    <span className="field-hint">Optional reference for the TNPDCL circle.</span>
                  </label>
                  <label className="field">
                    <span className="field-label">Latitude</span>
                    <input
                      className="input"
                      type="number"
                      step="any"
                      min="-90"
                      max="90"
                      value={loc.latitude}
                      onChange={(e) => patchLocation(i, 'latitude', e.target.value)}
                      placeholder="11.682098"
                    />
                  </label>
                  <label className="field">
                    <span className="field-label">Longitude</span>
                    <input
                      className="input"
                      type="number"
                      step="any"
                      min="-180"
                      max="180"
                      value={loc.longitude}
                      onChange={(e) => patchLocation(i, 'longitude', e.target.value)}
                      placeholder="78.163099"
                    />
                  </label>
                  <label className="field">
                    <span className="field-label">Google Maps link</span>
                    <input
                      className="input"
                      type="url"
                      value={loc.maps_url}
                      onChange={(e) => patchLocation(i, 'maps_url', e.target.value)}
                      placeholder="https://maps.app.goo.gl/..."
                    />
                    <span className="field-hint">Paste any shared Google Maps pin or short link.</span>
                  </label>
                </div>
              </section>
            )
          })}
        </div>

        <div className="format-box">
          <div className="format-head">
            <span className="format-badge">Format</span>
            <strong>How to add another location</strong>
          </div>
          <ol className="format-steps">
            <li>
              In Google Maps, search for the locality, tap <strong>Share → Copy link</strong> and paste
              the link into <strong>Google Maps link</strong> (short <code>maps.app.goo.gl</code> links
              are fine).
            </li>
            <li>
              Click <strong>Add location</strong> and fill <strong>Area / locality</strong> with the
              spelling used in outage notices (e.g. <code>Hasthampatti</code>) and{' '}
              <strong>Aliases / keywords</strong> with common alternate spellings, comma-separated
              (e.g. <code>Hasthambatti, Mahendrapuri</code>).
            </li>
            <li>
              Fill <strong>District</strong> (e.g. <code>Salem</code>) and keep the location{' '}
              <strong>Active</strong>, then click <strong>Save changes</strong>. Leave coordinates
              blank if you do not have them.
            </li>
          </ol>
          <p className="format-note">
            Each location is stored in <code>config.json</code> in this exact shape:
          </p>
          <pre className="format-code"><code>{EXAMPLE_LOCATION}</code></pre>
          <p className="format-note">
            <code>area</code> and <code>district</code> are required; <code>keywords</code> is an
            optional list of aliases; <code>active</code> controls whether it is watched. The first
            active location is used as the primary location on the sidebar and in test emails.
          </p>
        </div>
      </section>

      <section className="card config-card">
        <div className="card-head">
          <h3>Data source</h3>
          <p>
            How the notifier finds planned shutdowns when the official portal asks for a CAPTCHA.
          </p>
        </div>

        <div className="source-explain">
          <div className="source-item">
            <span className="source-tag tone-warn"><Icon name="lock" size={13} /> Official portal</span>
            <p>
              The TNPDCL planned-outage lookup page asks for an image CAPTCHA. This app{' '}
              <strong>never solves or bypasses CAPTCHAs</strong>. The official page is linked from the
              dashboard and every alert so you can open it and verify manually.
            </p>
          </div>
          <div className="source-item">
            <span className="source-tag tone-ok"><Icon name="server" size={13} /> Automatic feed</span>
            <p>
              Each check reads a public, robots-allowed JSON outage feed and filters it by each
              location&apos;s <code>district</code>. Entries are matched by <code>area</code> and{' '}
              <code>keywords</code> against the town, affected location, section and subdivision
              fields, then past dates are ignored.
            </p>
          </div>
        </div>

        <div className="form-grid">
          <label className="field">
            <span className="field-label">Official TNPDCL portal URL (linked for manual verification)</span>
            <input
              className="input"
              type="url"
              value={cfg.eb_portal_url || ''}
              onChange={(e) => patch('eb_portal_url', e.target.value)}
              placeholder="https://www.tnebltd.gov.in/outages/viewshutdown.xhtml"
              required
            />
            <span className="field-hint">Never fetched automatically when CAPTCHA-protected.</span>
          </label>
          <label className="field">
            <span className="field-label">Outage JSON feed URL</span>
            <input
              className="input"
              type="url"
              value={cfg.outage_feed_url || ''}
              onChange={(e) => patch('outage_feed_url', e.target.value)}
              placeholder="https://outage.nammamap.in/api/v2/outages"
              required
            />
            <span className="field-hint">
              Checked as <code>?district=&lt;District&gt;</code>; returns <code>{'{ "data": [...] }'}</code>.
            </span>
          </label>
        </div>
      </section>

      <section className="card config-card">
        <div className="card-head">
          <h3>Schedule</h3>
          <p>When the notifier checks the outage feed, and how duplicates are handled.</p>
        </div>
        <div className="form-grid">
          <label className="field">
            <span className="field-label">Daily check time</span>
            <input
              className="input"
              type="time"
              value={cfg.check_time || '06:00'}
              onChange={(e) => patch('check_time', e.target.value)}
              required
            />
            <span className="field-hint">24-hour format, in the timezone below.</span>
          </label>
          <label className="field">
            <span className="field-label">Timezone</span>
            <input
              className="input"
              value={cfg.timezone || ''}
              onChange={(e) => patch('timezone', e.target.value)}
              placeholder="Asia/Kolkata"
            />
            <span className="field-hint">IANA name, e.g. Asia/Kolkata.</span>
          </label>
        </div>
        <div className="toggle-list">
          <div className="toggle-row">
            <div>
              <div className="toggle-title">Run a check when the service starts</div>
              <div className="toggle-hint">Keeps the status fresh after a restart or redeploy.</div>
            </div>
            <label className="switch">
              <input
                type="checkbox"
                checked={!!cfg.run_on_start}
                onChange={(e) => patch('run_on_start', e.target.checked)}
              />
              <span className="switch-track"><span className="switch-thumb" /></span>
            </label>
          </div>
          <div className="toggle-row">
            <div>
              <div className="toggle-title">Skip duplicate emails for the same day</div>
              <div className="toggle-hint">
                Each location is alerted at most once per IST day, so repeated checks never resend the
                same shutdown notice.
              </div>
            </div>
            <label className="switch">
              <input
                type="checkbox"
                checked={!!cfg.dedup}
                onChange={(e) => patch('dedup', e.target.checked)}
              />
              <span className="switch-track"><span className="switch-thumb" /></span>
            </label>
          </div>
        </div>
      </section>

      <section className="card config-card">
        <div className="card-head">
          <h3>Email delivery</h3>
          <p>SMTP and retry settings are managed in <code>config.json</code> and <code>.env</code>. Secrets are never shown here.</p>
        </div>
        <div className="kv-grid">
          <div className="kv-item">
            <span>SMTP server</span>
            <strong>{cfg.smtp?.host || '—'}:{cfg.smtp?.port || '—'}</strong>
          </div>
          <div className="kv-item">
            <span>Sender</span>
            <strong>{cfg.smtp?.from_name ? `${cfg.smtp.from_name} · ` : ''}{cfg.smtp?.from || '—'}</strong>
          </div>
          <div className="kv-item">
            <span>SMTP username</span>
            <strong>{cfg.smtp?.username || '—'}</strong>
          </div>
          <div className="kv-item">
            <span>Password source</span>
            <strong>Environment variable {cfg.smtp?.password_env || 'SMTP_PASS'}</strong>
          </div>
          <div className="kv-item">
            <span>Retry policy</span>
            <strong>
              {cfg.retry?.max_attempts ?? '—'} attempts · {cfg.retry?.delay_seconds ?? '—'}s base delay
            </strong>
          </div>
          <div className="kv-item">
            <span>Recipients</span>
            <strong>Managed in the Recipients tab</strong>
          </div>
        </div>
      </section>

      <div className={`save-bar ${dirty ? 'is-dirty' : ''}`}>
        <div className="save-state">
          {dirty ? (
            <>
              <span className="dot-amber" /> You have unsaved changes
              <span className="save-count">
                · {locations.length} location{locations.length === 1 ? '' : 's'} ({activeCount} active)
              </span>
            </>
          ) : (
            <>
              <Icon name="check" size={15} /> All changes saved
              <span className="save-count">
                · {locations.length} location{locations.length === 1 ? '' : 's'} ({activeCount} active)
              </span>
            </>
          )}
        </div>
        <div className="save-actions">
          <button type="button" className="btn btn--ghost" onClick={load} disabled={saving || !dirty}>
            Discard
          </button>
          <button type="submit" className="btn btn--primary" disabled={saving || !dirty}>
            <Icon name={saving ? 'refresh' : 'check'} size={15} className={saving ? 'spin' : ''} />
            {saving ? 'Saving…' : 'Save changes'}
          </button>
        </div>
      </div>
    </form>
  )
}
