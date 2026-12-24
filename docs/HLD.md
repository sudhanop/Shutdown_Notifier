# EB Shutdown Notifier — High-Level Design (HLD)

**Project:** EB Shutdown Notifier — ravi sir Office, Hasthampatti, Salem, Tamil Nadu  
**Version:** 3.0.0  
**Date:** 2026-12-23  
**Status:** Production-ready

---

## 1. Purpose

Send an email notification **every morning** when a planned power shutdown is listed for **ravi sir Office, Hasthampatti, Salem, Tamil Nadu** (HASTHAMPATTY feeder and its listed localities) — or for any other locations the administrator adds.

The system must be **highly reliable** (no lost emails, no duplicate daily emails, automatic retries), **secure by default** (fixed single-admin login protecting all APIs), and **clear operationally** (per-location status, history, retry queue).

---

## 2. Goals & Non-Goals

### Goals
- Daily automated check at a configurable time (default 06:00 IST) across **multiple watched locations**.
- **One batched alert email** listing every matched location, with date, time range, affected areas and work type.
- **Zero lost emails**: retry queue persisted to disk, exponential backoff, reprocessed on restart.
- **No duplicate daily emails**: deduplication per location per IST day.
- **Single fixed admin login** (`sudhanop05@gmail.com`): PBKDF2-HMAC-SHA256 password hash, in-memory sessions in an HttpOnly cookie, per-IP rate limiting, no registration/password reset.
- **No CAPTCHA bypass**: read a public, robots-allowed TNPDCL outage feed and link the official CAPTCHA-protected portal for manual verification.
- React UI served by the same Go binary: login, dashboard with per-location results, recipients, locations + data-source configuration, history, delivery queue.
- Deployment via native binary, Docker Compose (port 1212, named data volume), or systemd.
- Startup validation of config/recipients; SMTP auth probe is a non-blocking warning so the server always starts.

### Non-Goals
- No database (all state in JSON files under `data/`).
- No user registration, password reset, or multi-user roles.
- No CAPTCHA solving/bypassing.
- No SMS/push notifications (email only).

---

## 3. System Context

```
+-------------------------------+     HTTPS      +----------------------------+
| Public outage feed            |===============>| Go Scraper (internal/)     |
| outage.nammamap.in/api/v2     |     JSON       | district filter, keyword   |
| (robots-allowed TNPDCL mirror)|                | match, ignore past dates   |
+-------------------------------+                +----------------------------+
                                                              |
+-------------------------------+   link only    +----------------------------+
| Official TNPDCL portal        |<--- (UI/email) | App.RunCheck               |
| (CAPTCHA-gated, never fetched |                | dedup, state, history,     |
|  automatically)               |                | batched alert              |
+-------------------------------+                +----------------------------+
                                                              | SMTP STARTTLS
+-------------------------------+   SMTP         +----------------------------+
| Recipient inboxes             |<---------------| Go Email Sender            |
+-------------------------------+                | HTML+text, retry queue     |
                                                 +----------------------------+
+-------------------------------+   HTTP         +----------------------------+
| Admin browser                 |<==============>| Go API + React UI          |
| (login -> eb_session cookie)  |                | cmd/server, port 1212      |
+-------------------------------+                +----------------------------+
                                                              | JSON files
                                                              v
                                                        +-----------+
                                                        | data/     |
                                                        | (JSON)    |
                                                        +-----------+
```

---

## 4. Components

| Component | Responsibility | Technology |
|-----------|---------------|------------|
| **Auth** (`internal/auth`) | Fixed admin verification (PBKDF2-HMAC-SHA256, 120k iterations), in-memory session tokens, session cookies, per-IP login throttling | Go stdlib (`crypto/hmac`, `crypto/sha256`, `crypto/subtle`, `crypto/rand`) |
| **Scraper** (`internal/scraper`) | Fetch public JSON outage feed per district (cached per run), parse entries, filter past dates, match location area/keywords; HTML keyword fallback for custom URLs; per-location error isolation | Go stdlib (`net/http`, `encoding/json`) |
| **Scheduler** (`internal/scheduler`) | Compute next daily run at configured HH:MM in configured timezone | Go stdlib (`time`) |
| **Email Sender** (`internal/email`) | Render multipart/alternative (HTML + text) batched alerts and test emails, send via SMTP STARTTLS, persistent retry queue with exponential backoff | Go stdlib (`net/smtp`, `html/template`, `text/template`) |
| **Storage** (`internal/storage`) | Atomic JSON store for config, recipients, state, history, queue; default config; legacy config migration/normalization | Go stdlib (`encoding/json`, `os`) |
| **API** (`internal/api`) | Auth middleware, routes, shared `RunCheck` used by scheduler/manual/startup/`--once`, validation and live config updates | Go stdlib (`net/http`) |
| **UI** (`ui/`) | React SPA: login screen, authenticated shell, dashboard, recipients, configuration, history | React 18 + Vite |
| **Reliability** (`internal/reliability`) | Circuit breaker + non-blocking SMTP startup probe | Go stdlib |

---

## 5. Data Flow

### Scheduled / Manual Check (`App.RunCheck`)
1. Scheduler fires at 06:00 IST, or admin clicks **Run check now**, or startup/`--once` triggers a check.
2. Scraper loads active locations, groups by district, and fetches the public feed once per district (`?district=<District>`).
3. For each location:
   - Entries with dates before today (IST) are ignored.
   - A location matches when its `area` or any of its `keywords` appears (case-insensitive) in the entry's `location`, `town`, `section`, `substation`, `feeder`, `subdivision` or `workType` text.
   - Result is `scheduled` (with outage list), `none`, `unknown` (HTML fallback needs review) or `error` (district fetch failed).
4. For each `scheduled` location not already alerted today (per-location dedup in `state.notified_locations`):
   - Location is added to a single batched alert.
5. One combined alert email is enqueued per active recipient and delivered directly via SMTP:
   - Success marks the queue entry `delivered`.
   - Failure leaves the entry `pending` for the retry worker.
   - Alerted locations are recorded in `state.notified_locations` for today.
6. `state.json` is updated (last check, aggregate status/message, per-location `last_results`, next check, `notified_today`).
7. One history entry per checked location is appended to `history.json`.

### Retry Queue
- Background goroutine ticks every 60 seconds and on startup.
- Pending entries whose `next_retry` has passed are retried with backoff `delay * 2^(attempts-1)`.
- After `max_attempts`, the entry is marked `failed`.
- Direct-send successes are marked `delivered` immediately so they are never retried or double-sent.

### Authentication Flow
1. `POST /api/auth/login` with `{email, password}`.
2. Server compares email case-insensitively against `sudhanop05@gmail.com` and the password against the stored PBKDF2 hash in constant time; failures are rate-limited per IP.
3. On success, a random 256-bit session token is stored in memory with a 7-day expiry and set as the `eb_session` cookie (HttpOnly, SameSite=Lax, Secure when HTTPS).
4. Middleware validates the cookie on every API route except `/api/health`, `/api/auth/login`, `/api/auth/logout` and the `/api/auth/me` session probe.
5. `POST /api/auth/logout` deletes the session server-side and clears the cookie. Sessions are intentionally in memory: restart signs everyone out.

### Configuration Flow
- `PUT /api/config` validates/normalizes locations and URLs, saves `config.json`, rebuilds the scheduler in memory, applies new config to the email sender, and updates `next_check` in state. The scraper reads the latest config snapshot on every check.

---

## 6. Deployment Options

| Option | Command | Best For |
|--------|---------|----------|
| Native | `./shutdown-manager.sh start` | Single server / VM |
| Docker | `./shutdown-manager.sh deploy` | Containerised hosts (named volume `eb-notifier-data`) |
| systemd | `sudo ./shutdown-manager.sh install-systemd` | Linux servers with systemd |

The UI and API are served on **port 1212**. Docker health checks call the public `/api/health`.

---

## 7. Reliability Guarantees

| Guarantee | Mechanism |
|-----------|-----------|
| No lost emails | Queue persisted before send; reprocessed on restart |
| No duplicate daily emails | Per-location dedup map in `state.json` keyed by IST date |
| No double-send | Direct successes mark queue entries `delivered`; only pending entries are retried |
| Bad config caught early | Startup validation for config, active locations, feed/portal URLs, SMTP fields, active recipients |
| SMTP probe is non-blocking | Warning logged; server starts and failed sends retry later |
| Automatic retry | Exponential backoff queue worker |
| Graceful shutdown | `SIGINT/SIGTERM` → HTTP shutdown with 15s timeout |
| Partial outage tolerance | A district fetch error marks only those locations `error`; other districts still check; next run retries |
| Auth protection | Session middleware on all non-public API routes; login rate limiting |

---

## 8. Operational Interfaces

- **UI:** `http://localhost:1212/` — sign in, dashboard, recipients, configuration, history
- **API health (public):** `http://localhost:1212/api/health`
- **API docs/auth:** see README API Reference
- **Logs:** `data/notifier.log` + stdout (Docker: `docker compose logs -f`)

---

## 9. Security Notes

- The admin password is **never stored in plaintext**; only a PBKDF2-HMAC-SHA256 hash and salt are embedded in `internal/auth/auth.go`.
- Sessions are random 256-bit tokens held in memory; cookies are HttpOnly and SameSite=Lax.
- There are no registration or password-change endpoints; only the fixed admin email can sign in.
- SMTP password is never stored in config; it is read from the `SMTP_PASS` env var (`.env`).
- `.env` is git-ignored and excluded from the Docker build context.
- The app never solves or bypasses the official portal's CAPTCHA; it uses a public, robots-allowed feed and links the official portal for manual verification.
