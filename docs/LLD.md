# EB Shutdown Notifier — Low-Level Design (LLD)

**Project:** EB Shutdown Notifier — ravi sir Office, Hasthampatti, Salem, Tamil Nadu  
**Version:** 3.0.0  
**Date:** 2026-12-23  
**Status:** Production-ready

---

## 1. Package Structure

```
shutdownnotifier/
├── cmd/server/               # Application entrypoint
│   └── main.go               # Wiring, env loading, startup validation, scheduler loop, HTTP server
├── internal/
│   ├── api/
│   │   ├── app.go            # App struct, RunCheck, dedup, state/history recording, aggregation
│   │   └── handlers.go       # Routes, auth middleware, login/logout/me, config, recipients, history, queue
│   ├── auth/
│   │   ├── auth.go           # PBKDF2-HMAC-SHA256 verification, sessions, cookies, rate limit
│   │   └── auth_test.go      # Vector, login, rejection, throttling tests
│   ├── email/
│   │   ├── sender.go         # SendShutdownAlerts (batched), SendTest, ProcessQueue, deliver, MIME builder
│   │   ├── template.go       # Premium HTML + plain-text alert/test templates
│   │   └── sender_test.go    # MIME/HTML/multi-location/formatting tests
│   ├── reliability/          # Circuit breaker + startup probes
│   │   ├── circuitbreaker.go
│   │   └── probe.go
│   ├── scheduler/
│   │   └── scheduler.go      # NextRun, DurationUntil
│   ├── scraper/
│   │   ├── scraper.go        # Public JSON outage feed + multi-location matching + HTML fallback
│   │   └── scraper_test.go   # Matching, district isolation, dedup cache, HTML fallback tests
│   └── storage/
│       ├── store.go          # Generic atomic read/write JSON with mutex
│       ├── types.go          # Config, Location, Outage, LocationResult, State, HistoryEntry, QueueEntry
│       └── manager.go        # Defaults, migration/normalization, typed CRUD helpers
├── ui/                       # React + Vite frontend
│   ├── src/
│   │   ├── main.jsx
│   │   ├── App.jsx           # Session gate, login/logout, shell, nav, clock, toast
│   │   ├── api.js            # Fetch client (401 handler), auth + app endpoints, IST formatters
│   │   ├── icons.jsx         # Inline SVG icon set
│   │   ├── index.css         # Design system + login + multi-location + dashboard styles
│   │   └── components/
│   │       ├── Login.jsx     # Fixed-credential sign-in page
│   │       ├── Dashboard.jsx # Status hero, per-location results, actions, stats, activity, queue
│   │       ├── Recipients.jsx
│   │       ├── Config.jsx    # Locations editor, data-source explanation, schedule, SMTP info
│   │       └── History.jsx
│   ├── dist/                 # Built static assets (served by Go)
│   ├── package.json
│   └── vite.config.js
├── config.json               # Runtime configuration (seeds Docker data volume on first boot)
├── .env                      # Secrets (SMTP_PASS, NOTIFY_RECIPIENTS, TZ) — never committed
├── data/                     # Native runtime JSON state — never committed
├── shutdown-manager.sh       # Master CLI + TUI
├── scripts/                  # Build + test helpers
├── Dockerfile                # Multi-stage UI + Go build, Alpine runtime
├── docker-entrypoint.sh      # Seed data volume, fix ownership, drop to notifier user
├── docker-compose.yml        # Port 1212, .env, named volume eb-notifier-data
└── systemd/eb-notifier.service
```

---

## 2. Core Data Models

### Config (`storage.Config`)
| Field | Type | Default | Description |
|-------|------|---------|-------------|
| location | string | "Hasthampatti, Salem, Tamil Nadu" | Primary label, synced from primary location |
| area | string | "Hasthampatti" | Legacy mirrored primary area |
| district | string | "Salem" | Legacy mirrored primary district |
| state | string | "Tamil Nadu" | Legacy mirrored primary state |
| locations | []Location | ravi sir Office (Hasthampatti) | Watched locations |
| eb_portal_url | string | `https://www.tnebltd.gov.in/outages/viewshutdown.xhtml` | Official TNPDCL lookup page (linked, not auto-fetched) |
| outage_feed_url | string | `https://outage.nammamap.in/api/v2/outages` | Public JSON feed queried with `?district=` |
| check_time | string | "06:00" | HH:MM 24h in configured timezone |
| timezone | string | "Asia/Kolkata" | IANA timezone |
| run_on_start | bool | true | Run one check on startup |
| data_dir | string | "./data" | Data directory override |
| recipients | []string | [] | Unused legacy field; recipients live in `recipients.json` |
| dedup | bool | true | Skip duplicate same-day alerts per location |
| smtp | SMTPConf | | SMTP configuration |
| retry | RetryConf | | Retry policy |
| updated_at | string | RFC3339 | Last save time |

### Location (`storage.Location`)
| Field | Type | Description |
|-------|------|-------------|
| id | string | Slug from `area + district`; generated when omitted, unique |
| name | string | Optional short label (`Home`, `Office`, …) |
| area | string | Required primary locality name |
| keywords | []string | Optional aliases / alternate spellings |
| district | string | Required; used to query feed by district |
| state | string | Defaults to "Tamil Nadu" |
| circle | string | Optional EB circle (e.g. `SALEM`) |
| latitude, longitude | float64 | Optional coordinates, range validated |
| maps_url | string | Optional Google Maps share link (valid http/https) |
| active | bool | Paused locations are skipped; at least one must be active |

`Terms()` returns `area` + de-duplicated `keywords`. `Normalize()` validates fields, generates unique IDs, trims/dedups aliases, rejects duplicate area+district pairs, and syncs legacy top-level fields from the primary (first active) location. `EnsureLocations()` performs backward-compatible migration of old single-area configs on load.

### SMTPConf
| Field | Type | Default |
|-------|------|---------|
| host | string | smtp.gmail.com |
| port | int | 587 |
| username | string | sudhanop9944@gmail.com |
| password_env | string | SMTP_PASS |
| from | string | sudhanop9944@gmail.com |
| from_name | string | EB Shutdown Notifier |

### RetryConf
| Field | Type | Default |
|-------|------|---------|
| max_attempts | int | 5 (repo config: 3) |
| delay_seconds | int | 30 |

### Outage (`storage.Outage`)
`date` (ISO `YYYY-MM-DD`), `town`, `substation`, `feeder`, `location` (affected areas), `work_type`, `from_time`, `to_time`, `circle`, `district`, `section`.

### LocationResult (`storage.LocationResult`)
| Field | Type | Description |
|-------|------|-------------|
| location_id, name, area, district, state | string | Location identity |
| status | string | `scheduled` \| `none` \| `unknown` \| `error` |
| message | string | Human-readable summary |
| date | string | Check date (IST, YYYY-MM-DD) |
| snippet | string | Short excerpt (matched areas / HTML fallback) |
| outages | []Outage | Matched scheduled outages |
| notified | bool | Alert sent for this location in this run |
| already_notified | bool | Dedup suppressed a duplicate alert |
| emails_sent, emails_failed | int | Batch delivery counts attached once per batch |
| checked_at | string | RFC3339 timestamp |

### State (`storage.State`)
`last_check`, `next_check`, `last_status`, `last_message`, `last_notified` (legacy), `notified_today`, `notified_locations` (map location ID → IST date), `last_results` ([]LocationResult), `updated_at`.

### HistoryEntry (`storage.HistoryEntry`)
`id`, `location_id`, `date` (IST), `area`, `status`, `message`, `notified`, `emails_sent`, `emails_failed`, `created_at`. One entry per checked location per run; batch email counts are stored on the first entry so sums never double-count.

### QueueEntry (`storage.QueueEntry`)
`id`, `date`, `area` (summary such as location name or "Test"), `to`, `subject`, `body` (HTML), `text_body`, `attempts`, `max_attempts`, `last_error`, `created_at`, `next_retry`, `done`, `status` (`pending` \| `delivered` \| `failed`).

### Recipient (`storage.Recipient`)
`id`, `email`, `name`, `active`, `added_at`.

---

## 3. Auth Internals (`internal/auth`)

- Constants: `AdminEmail = "sudhanop05@gmail.com"`, PBKDF2 iterations 120000, 32-byte key, 16-byte salt, 32-byte derived hash.
- `pbkdf2SHA256` implements RFC 2898 PBKDF2 with HMAC-SHA256 using stdlib only.
- `Login(ip, email, password)`:
  - Prunes failures older than 5 minutes; if ≥ 8 recorded for the IP returns `ErrTooManyAttempts`.
  - Email comparison is case-insensitive after trim; password check recomputes PBKDF2 with random per-install salt and compares in constant time.
  - On failure records a failure timestamp for the IP and returns `ErrInvalidCredentials`.
  - On success clears failures, prunes expired sessions, stores a 32-byte random hex token with 7-day expiry.
- `Valid(token)` checks presence and expiry under mutex; `Logout(token)` deletes it.
- Cookie: `eb_session`, Path `/`, HttpOnly, SameSite=Lax, MaxAge 7 days, Secure when TLS or `X-Forwarded-Proto: https`.

---

## 4. Scraper (`internal/scraper`)

- Fixed IST zone (`UTC+05:30`) for "today" and display.
- `Check(ctx, cfg)` iterates active locations. For each district it fetches once per run (cache keyed by lowercased district) and reuses the result across locations in that district.
- Request: `GET <outage_feed_url>?district=<district>`, 35s client timeout, `Accept: application/json`.
- If the response body starts with `{` or `[`, it parses `{"data":[...]}` (or a bare array); invalid JSON becomes a per-location `error`.
- Non-JSON bodies are treated as HTML and scanned with shutdown keywords + location terms:
  - location mentioned + shutdown keyword → `scheduled`
  - location mentioned only → `none`
  - shutdown keyword only → `unknown` (manual review)
  - neither → `none`
- JSON entries:
  - Feed date formats accepted: `DD-MM-YYYY` (primary), `YYYY-MM-DD`, `DD/MM/YYYY`, `D-M-YYYY`, `D/M/YYYY`; normalized to ISO.
  - Past ISO dates (`< today` IST) are skipped.
  - Match: any term in `area`/`keywords` is a case-insensitive substring of the joined `location`, `town`, `section`, `substation`, `feeder`, `division`, `subdivision`, `workType`.
- Aggregated message: single match gives "Power shutdown listed for X on D (time)", multiple give count + next date.

---

## 5. RunCheck Flow (`internal/api/app.go`)

```
RunCheck(ctx):
  lock checkMu
  cfg := snapshot()
  nowIST := now in IST; today = YYYY-MM-DD; dateLabel = "02 Jan 2006"
  results := scraper.Check(ctx, cfg)
  if global error:
      record last_status = error in state, return error
  state := store.LoadState()
  for each scheduled result:
      if cfg.Dedup and state.notified_locations[id] == today:
          result.already_notified = true; skip
      (legacy single-location fallback: last_notified == today)
      append to alerts batch
  if alerts non-empty:
      sent, failed := sender.SendShutdownAlerts(today, dateLabel, alerts)
      if sent > 0:
          mark every alerted result notified=true, notified_locations[id]=today, last_notified=today
          attach sent/failed to first alerted result
  aggregate overall status/message across results
  state.LastCheck/LastStatus/LastMessage/Results/NextCheck/NotifiedToday saved
  append one HistoryEntry per result (batch email counts on first alerted entry only)
  return CheckOutcome
```

- `SendShutdownAlerts` loads active recipients, builds one subject/HTML/text for all alerts, then calls `deliverToAll`: each recipient gets its own queue entry persisted before direct delivery; success → `markDelivered` (status `delivered`, attempts 1, done), failure → `markFailed` (attempts 1, next retry after base delay; marked failed when max attempts ≤ 1).
- `ProcessQueue` locks `queueMu`, loads queue, skips done/non-pending/future `next_retry`, attempts delivery, advances attempts, schedules exponential backoff, marks `failed` when attempts reach max, and saves once if anything changed.
- `UpdateConfig` in the sender refreshes SMTP identity, portal URL, location/areas, check time, retry policy. `PUT /api/config` normalizes, saves, swaps config and scheduler under `a.mu`, calls `sender.UpdateConfig`, and refreshes `state.next_check`.

---

## 6. State Machines

### QueueEntry Lifecycle
```
pending ──deliver success──> delivered
  │
  ├──deliver fail (attempt < max)──> pending (next_retry = now + delay * 2^(attempts-1))
  │
  └──deliver fail (attempt >= max)──> failed
```

### Per-Location Dedup
```
result.status != scheduled ──> skip (record result only)
result.status == scheduled
  dedup disabled ──> include in alert batch
  dedup enabled and notified_locations[id] == today ──> already_notified, skip
  otherwise ──> include in alert batch; if sent > 0 mark notified_locations[id] = today
```

### Sensor/District Error Isolation
```
fetch district ok, JSON   ──> match entries ──> scheduled | none
fetch district ok, HTML   ──> keyword fallback ──> scheduled | none | unknown
fetch district failed/non-200/invalid JSON ──> error (per location); other districts unaffected
```

---

## 7. API Contracts

All endpoints under `/api/`. Responses are JSON with `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`.

**Public:** `GET /api/health`, `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/me` (session probe returning 200 with `authenticated:false` when signed out).
**Protected:** everything else; missing/invalid session → `401 {"error":"Authentication required"}`.

| Method | Path | Request | Response | Description |
|--------|------|---------|----------|-------------|
| GET | `/api/health` | — | `{status, service, version, area, locations, time}` | Public health check |
| POST | `/api/auth/login` | `{email, password}` | `{authenticated, email}` + Set-Cookie | Sign in; 401 invalid, 429 throttled |
| POST | `/api/auth/logout` | — | `{status:"logged_out"}` + expired cookie | Sign out |
| GET | `/api/auth/me` | — | `{authenticated, email}` (200, `authenticated:false` when signed out) | Session probe |
| GET | `/api/stats` | — | area/areas/location, portal_url, feed_url, schedule, location counts, recipient counts, last/next check, notified_today, history/email/queue counts | Dashboard data |
| GET | `/api/config` | — | `Config` | Get configuration |
| PUT | `/api/config` | `Config` | saved `Config` | Validate/normalize and update |
| GET | `/api/recipients` | — | `[]Recipient` | List recipients |
| POST | `/api/recipients` | `{email, name}` | `Recipient` (201) | Add recipient |
| DELETE | `/api/recipients/:id` | — | `{status}` | Remove recipient |
| PATCH | `/api/recipients/:id` | `{active}` | `{status}` | Toggle active |
| GET | `/api/state` | — | `State` (incl. `last_results`) | Last check state |
| GET | `/api/history` | — | `[]HistoryEntry` | Check history |
| DELETE | `/api/history` | — | `{status}` | Clear history |
| GET | `/api/queue` | — | `[]QueueEntry` | Email retry queue |
| POST | `/api/check` | — | `CheckOutcome {status, message, notified, emails_sent, emails_failed, snippet, results, checked_at}` | Manual check across active locations |
| POST | `/api/test-email` | — | `{status, emails_sent, emails_failed}` | Send test email |
| POST | `/api/process-queue` | — | `{status, emails_sent, emails_failed}` | Process retry queue |

---

## 8. Storage File Contracts

Atomic writes: write `<file>.tmp` then rename; reads/writes serialized by store mutex.

| File | Contents | Format |
|------|----------|--------|
| `config.json` | `Config` | JSON object |
| `recipients.json` | `[]Recipient` | JSON array |
| `state.json` | `State` | JSON object |
| `history.json` | `[]HistoryEntry` | JSON array |
| `queue.json` | `[]QueueEntry` | JSON array |

Docker seed flow: image contains `/app/config.json`; entrypoint copies it to `/app/data/config.json` only if missing, chowns `/app/data` to `notifier`, then `exec su-exec notifier /usr/local/bin/eb-notifier ...`.

---

## 9. Concurrency Model

- **Storage mutex:** serializes JSON reads/writes; each file operation is atomic.
- **App locks:** `App.mu` protects config + scheduler snapshot; `App.checkMu` serializes `RunCheck` (scheduler, manual API, startup, `--once`).
- **Sender locks:** `Sender.mu` protects live config fields; `Sender.queueMu` serializes queue mutations and delivery across direct sends and retry worker.
- **Scheduler loop:** one goroutine selects on a 1-minute queue ticker and a timer for the next daily check.
- **Sessions:** `auth.Manager.mu` guards session map and failure map.
- **HTTP server:** one goroutine per request; all shared state is accessed via the above locks or storage manager.

---

## 10. Error Handling Strategy

| Layer | Strategy |
|-------|----------|
| Startup | Fail fast on missing config/active locations/recipients/SMTP env; SMTP probe warning only |
| Scraper | Per-district errors become per-location `error` results; global error only when no active locations or scraper returns error |
| SMTP send | Persist queue entry, attempt direct send; failures stay pending for backoff retries |
| Storage write | Log errors, continue where best-effort (state/history) |
| HTTP | JSON error body with appropriate status code |
| Auth | 401 invalid credentials, 429 rate limited, 401 unauthenticated API |
| Shutdown | 15s graceful timeout on `SIGINT`/`SIGTERM` |

---

## 11. Build & Runtime Configuration

**Build flags:**
```
-X main.version=3.0.0
-X main.buildTime=<RFC3339>
```

**Runtime flags (`cmd/server`):**
```
--env         path to .env file    (default ".env")
--port        HTTP port            (default 1212)
--once        run a single check and exit
--test-email  send a test email and exit
--ui-dir      path to React dist   (default "ui/dist")
```

**Environment (`.env`):**
```
SMTP_PASS="<gmail app password>"
NOTIFY_RECIPIENTS="sudhanop05@gmail.com,raviregi@gmail.com"
TZ="Asia/Kolkata"
```

**Docker:** multi-stage `node:20-alpine` (UI build) → `golang:1.22-alpine` (static Go binary) → `alpine:3.20` runtime with `ca-certificates`, `tzdata`, `su-exec`; port 1212 exposed; healthcheck hits `/api/health`.
