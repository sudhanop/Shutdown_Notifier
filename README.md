# EB Shutdown Notifier — Salem / Hasthampatti (v3 Full Stack)

> Get an email every morning when a planned power shutdown is listed for **Hasthampatti (Mahendrapuri), Salem, Tamil Nadu** — or for any other locations you add.

A production-grade, full-stack notification system: **Go backend** + **React UI**, **JSON file storage** (no database), **single fixed admin login**, **multi-location matching**, and a **persisted retry queue** so no email is lost.

---

## Table of Contents

1. [Features](#features)
2. [Architecture Overview](#architecture-overview)
3. [Quick Start](#quick-start)
4. [How to Use](#how-to-use)
   - [4.1 Sign In](#41-sign-in)
   - [4.2 Watched Locations](#42-watched-locations)
   - [4.3 Data Source & CAPTCHA](#43-data-source--captcha)
   - [4.4 Add / Manage Recipient Emails](#44-add--manage-recipient-emails)
   - [4.5 Edit Configuration](#45-edit-configuration)
   - [4.6 Run a Manual Check](#46-run-a-manual-check)
   - [4.7 Send a Test Email](#47-send-a-test-email)
   - [4.8 View History & Queue](#48-view-history--queue)
   - [4.9 Start / Stop / Restart](#49-start--stop--restart)
   - [4.10 Deploy with Docker](#410-deploy-with-docker)
   - [4.11 Deploy without Docker (native Linux)](#411-deploy-without-docker-native-linux)
5. [Configuration Reference](#configuration-reference)
6. [Reliability Guarantees](#reliability-guarantees)
7. [File Layout](#file-layout)
8. [API Reference](#api-reference)
9. [Troubleshooting](#troubleshooting)
10. [Design Documents](#design-documents)

---

## Features

| Feature | Description |
|---------|-------------|
| 🔐 Fixed admin login | Only `sudhanop05@gmail.com` can sign in; PBKDF2-HMAC-SHA256 verification, HttpOnly session cookie, login rate limiting, no registration or password reset |
| 📍 Multiple watched locations | Add as many locations as you want in **Configuration** — each with area, aliases, district, coordinates and Google Maps link |
| ⏰ Daily morning check | Configurable time (default **06:00 IST**) |
| ⚡ Batched shutdown alert | One combined email lists every matched location with date, time range, affected areas and work type |
| 🧭 Public outage feed | Reads the robots-allowed JSON feed `outage.nammamap.in/api/v2/outages?district=Salem`; never bypasses the official portal's CAPTCHA |
| 🔒 Per-location daily dedup | Each location is alerted at most once per IST day, so repeated checks never resend |
| 🔁 Reliable retries | Failed emails stay queued and are retried with exponential backoff; persisted to disk |
| 💾 Zero lost emails | Queue entry written before send; reprocessed on restart |
| 🖥️ React Web UI | Login page, status dashboard with per-location result cards, recipient manager, location editor, configuration, history and delivery queue |
| ✉️ Premium HTML emails | Table-based, inline-CSS alert & test emails with plain-text fallback and link to the official portal |
| 📦 No database | All state in JSON files under `data/` |
| 🚀 Multiple deploy modes | Native binary, Docker Compose, or systemd |
| 🏥 Fail-fast startup | SMTP auth + config validated before the server starts listening |

---

## Architecture Overview

```
┌──────────────────────────────┐   HTTPS   ┌──────────────────────────────────┐
│ Public outage feed           │──────────►│ Go Scraper (internal/scraper)     │
│ outage.nammamap.in/api/v2    │  JSON     │ district filter → area/keyword   │
│ (robots-allowed mirror of    │           │ match → ignore past dates         │
│  TNPDCL planned outages)     │           └──────────────────────────────────┘
└──────────────────────────────┘                         │
                                                         │ scheduled / manual
                                                         ▼
┌──────────────────────────────┐            ┌──────────────────────────────────┐
│ Official TNPDCL portal       │            │ App.RunCheck (internal/api)       │
│ (CAPTCHA-protected lookup —  │◄──link─────│ dedup per location per IST day   │
│  linked, never auto-fetched) │  in alerts │ state + history + batched email   │
└──────────────────────────────┘            └───────────────┬──────────────────┘
                                                            │ SMTP STARTTLS
                                                            ▼
┌──────────────────────────────┐   SMTP    ┌──────────────────────────────────┐
│ Recipient inboxes            │◄──────────│ Go Email Sender (internal/email)  │
└──────────────────────────────┘           │ HTML + text, persistent retry     │
                                           └──────────────────────────────────┘
┌──────────────────────────────┐   HTTP    ┌──────────────────────────────────┐
│ Admin browser                │◄─────────►│ Go API + React UI (port 1212)     │
│ (login → session cookie)     │           │ cmd/server + ui/dist              │
└──────────────────────────────┘           └───────────────┬──────────────────┘
                                                            │ JSON files
                                                            ▼
                                                     ┌─────────────┐
                                                     │ /app/data   │
                                                     │ (JSON)      │
                                                     └─────────────┘
```

---

## Quick Start

```bash
# 1. Enter the project folder
cd /home/sudhan_dev/Downloads/code/shutdownnotifier

# 2. Create private runtime configuration from the tracked examples
cp .env.example .env
cp config.example.json config.json
# Edit .env with SMTP_PASS and NOTIFY_RECIPIENTS.
# Edit config.json with your locations and SMTP sender settings.
nano .env
nano config.json

# 3. Build the React UI + Go binary
./shutdown-manager.sh build

# 4. Start the notifier (runs in background)
./shutdown-manager.sh start

# 5. Open the UI in your browser and sign in
#    http://localhost:1212/
```

You are now running. The system checks the public outage feed every morning at 06:00 IST and emails all active recipients when a shutdown is listed for any active watched location.

`config.json`, `.env`, and runtime `data/` are local/private and excluded from Git and Docker build contexts. Commit the sanitized `config.example.json` and `.env.example` templates instead. Startup and deployment commands explain how to create either file if it is missing.

> **VPS alternative:** `./shutdown-manager.sh deploy` interactively deploys by IP and selected port using Docker or native Linux. See [4.10](#410-deploy-with-docker) and [4.11](#411-deploy-without-docker-native-linux).

---

## How to Use

### 4.1 Sign In

Open `http://localhost:1212/` and sign in with the single fixed administrator account:

- **Email:** `sudhanop05@gmail.com`
- **Password:** the fixed administrator password configured for this deployment.

Security details:

- The password is never stored in plaintext; only a **PBKDF2-HMAC-SHA256** hash (120,000 iterations, random salt) lives in `internal/auth/auth.go`.
- A successful login sets an **HttpOnly, SameSite=Lax** session cookie (`eb_session`, valid 7 days). Sessions are held in memory, so a restart signs everyone out.
- **Every API endpoint except `/api/health`, `/api/auth/login`, `/api/auth/logout` and the `/api/auth/me` session probe requires a valid session.**
- There is **no registration, password reset or password change endpoint**, and no other account can sign in.
- Repeated failed logins are throttled per client IP (8 failures per 5 minutes).

Click the sign-out icon in the sidebar or top bar to end the session.

---

### 4.2 Watched Locations

The initial location is **ravi sir Office**, pinned at `https://maps.app.goo.gl/Xj6Cokbqc8oAonAdA` and configured as per the first row of the official TNPDCL shutdown table (Town `East`, Substation `HASTHAMPATTY SS`, Feeder `HASTHAMPATTY`):

- **Coordinates:** `11.682098, 78.163099` → *Mahendrapuri, Hasthampatti, Salem, Tamil Nadu 636007*
- Stored as **ravi sir Office** — area `Hasthampatti`, district `Salem`, state `Tamil Nadu`, EB circle `SALEM`.
- Aliases / keywords cover the first-row affected localities and common spellings: `Hasthambatti`, `Hasthampatty`, `Aathukaadu`, `ATC Nagar`, `Housing Board`, `Vasanthapuram`, `Mahendrapuri`, `Mahendenrapuri`, `Thirunagar`, `Itteri Road`, `Iteri Road`, `Iterl Road`, `Sri Nagar`, `Jonson Nagar`, `Ramakrishna Salai`, `Vinvent`, `Vincent`, `Sankar Nagar`, `TVS Colony`, `Collector Bunglow`, `Collector Bungalow`, `Gorimedu`.

**To add another location:**
1. Open **Configuration → Watched locations** and click **Add location**.
2. In Google Maps, search the locality, tap **Share → Copy link** and paste it into **Google Maps link** (short `maps.app.goo.gl` links are fine).
3. Fill **Label**, **Area / locality** (the spelling used in outage notices, e.g. `Fairlands`), **Aliases / keywords** (comma-separated alternate spellings, e.g. `Fairlands, Five Roads`), **District** (e.g. `Salem`) and optionally **State**, **EB circle**, **Latitude**, **Longitude**.
4. Keep **Active** on and click **Save changes**. Paused locations are skipped. At least one location must stay active.

Each location is stored in `config.json` in this exact format:

```json
{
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
}
```

- `area` and `district` are required; `keywords` is optional; `id` is generated from `area + district` when omitted.
- An outage matches a location when **any** of its terms (`area` or `keywords`) appears in the feed entry's affected-location, town, section, subdivision, feeder or substation text. Matching is case-insensitive.
- The first active location is the primary location shown in the sidebar and used in test emails.
- Legacy single-location configs (`area` / `district` / `state` at top level) are migrated automatically on load, and the top-level fields are kept in sync with the primary location.

---

### 4.3 Data Source & CAPTCHA

**Why a CAPTCHA?** The official TNPDCL planned-outage lookup page (`https://www.tnebltd.gov.in/outages/viewshutdown.xhtml`) is a JSF form protected by an image CAPTCHA. Automated solving or bypassing of that CAPTCHA is not implemented and will not be — bypassing an access control is both unreliable and inappropriate.

**How the notifier gets data anyway:**

1. Each check calls a **public, robots-allowed JSON feed** that republishes the TNPDCL planned outage list:
   `https://outage.nammamap.in/api/v2/outages?district=<District>` (documented in that site's `llms.txt` and explicitly allowed by its `robots.txt`).
2. The response is `{"data": [ ... ]}`. Each entry includes `date` (`DD-MM-YYYY`), `town`, `location` (affected areas), `substation`, `feeder`, `section`, `subdivision`, `workType`, `fromTime`, `toTime`, `district`, `circleName` and more.
3. The scraper filters entries by **district**, ignores dates before today (IST), and matches `area` + `keywords` against the entry text.
4. The **official portal is never fetched automatically while CAPTCHA-gated**. Instead it is linked from the dashboard and from every alert email ("Verify on the official TNPDCL portal") so a person can confirm manually.
5. If you point `outage_feed_url` at a public HTML page instead of the JSON feed, the scraper falls back to keyword scanning and reports `unknown` ("needs manual review") when it cannot match a location clearly.

At the time of writing the feed lists 2 outages for Salem district, neither in Hasthampatti, so a check correctly reports **No shutdown listed**.

---

### 4.4 Add / Manage Recipient Emails

You can add **as many email IDs as you want**.

**Via the UI:**
1. Open `http://localhost:1212/` and sign in.
2. Click **Recipients** in the sidebar.
3. Enter an email and optional name, then click **Add**.
4. Toggle the Active switch to pause/resume a recipient without deleting.
5. Click **Remove** to delete a recipient.

**Via `.env` (seeded on first run):**
```env
NOTIFY_RECIPIENTS="sudhanop05@gmail.com,raviregi@gmail.com"
```
These are imported into `data/recipients.json` the first time the server starts with an empty recipient list.

---

### 4.5 Edit Configuration

**Via the UI:**
1. Open **Configuration**.
2. Manage **Watched locations** (see [4.2](#42-watched-locations)).
3. Review the **Data source** section and edit the official portal URL or outage feed URL if needed.
4. Edit **Daily check time**, **Timezone**, **Run on start** and **Skip duplicate emails**.
5. Click **Save changes**.

Saving applies immediately to the scheduler, the scraper and the email sender — no restart required.

---

### 4.6 Run a Manual Check

Checks all active locations, updates dashboard state and history, and sends one combined alert email if any location has a listed shutdown (and was not already alerted today).

**Via CLI:**
```bash
./shutdown-manager.sh once
```

**Via the UI:**
- Dashboard → **Run check now**

**Via API (authenticated):**
```bash
curl -c cookies.txt -s -X POST http://localhost:1212/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"sudhanop05@gmail.com","password":"<admin password>"}'

curl -b cookies.txt -X POST http://localhost:1212/api/check
```

---

### 4.7 Send a Test Email

Verify your SMTP settings and recipient list before relying on morning alerts.

**Via CLI:**
```bash
./shutdown-manager.sh test-email       # send from the local app
./shutdown-manager.sh vps-test-email  # prompt for VPS connection and send there
```

The VPS command detects Docker vs. native deployment and asks for confirmation before sending to the VPS's active recipients. You can also send from the web UI using **Dashboard → Send test email**.

**Via the UI:**
- Dashboard → **Send test email**

**Via API (authenticated):**
```bash
curl -b cookies.txt -X POST http://localhost:1212/api/test-email
```

---

### 4.8 View History & Queue

**Via the UI:**
- **Dashboard** — status hero, per-location result cards (with outage details and official portal link), recent activity, delivery queue.
- **History** — every location check with status, area, message and emails sent/failed; filterable and clearable.

**Via API (authenticated):**
```bash
curl -b cookies.txt http://localhost:1212/api/history
curl -b cookies.txt http://localhost:1212/api/queue
```

---

### 4.9 Start / Stop / Restart

```bash
./shutdown-manager.sh start       # start background daemon
./shutdown-manager.sh stop        # stop
./shutdown-manager.sh restart     # restart
./shutdown-manager.sh status      # show status
./shutdown-manager.sh logs        # show recent logs
./shutdown-manager.sh follow-logs # tail logs live
```

Or run the interactive TUI (default when no args):
```bash
./shutdown-manager.sh
```

---

### 4.10 Deploy with Docker

The interactive manager can deploy the full application to a Linux VPS by IP and port, without configuring a domain or reverse proxy:

```bash
cp .env.example .env
# Edit .env and set a real SMTP_PASS and NOTIFY_RECIPIENTS.
./shutdown-manager.sh deploy
```

Choose **Docker Compose**, then confirm or change the defaults for VPS host (`laxmi-prod`), SSH user (`sysInfra`), SSH port (`22`), key path, and install directory (`/apps/shutdown`). The browser port defaults to `1212`. If the default key is unavailable, the script accepts another key or falls back to SSH-agent/password authentication. The script uploads the application, builds and starts it on the VPS, and verifies the health check. It checks for a port conflict before starting. It does not rewrite other projects' domains or port mappings. When asked, it can add a UFW rule for the selected port; the VPS provider firewall/security group may also need that TCP port opened.

When deployment succeeds, open the printed address, for example `http://203.0.113.10:1212/`. The app binds to all interfaces. Use the port you selected, not an unrelated frontend or backend port already used by another project.

The Docker deployment requires Docker Engine and the Docker Compose plugin on the VPS, and the SSH account must be allowed to run Docker. Runtime state persists in the `eb-notifier-data` named volume; configuration is copied from `config.json` on first boot and `.env` is uploaded separately (never included in the image). The container restarts automatically after a reboot.

For local Docker testing, set a host port explicitly if desired:

```bash
./shutdown-manager.sh docker-compose-up --port 1212
curl http://localhost:1212/api/health
docker compose logs -f
./shutdown-manager.sh docker-compose-down
```

---

### 4.11 Deploy without Docker (native Linux)

```bash
./shutdown-manager.sh deploy
```

Choose **Native Linux + systemd**. The script detects whether the VPS is `amd64` or `arm64`, builds the UI and matching Go binary, uploads the files, installs an `eb-notifier` systemd service, enables it at boot, and checks `/api/health`. This option requires Go/Node only on the machine running the deployment script; the VPS needs systemd and SSH sudo access.

If you decline systemd, the manager runs the app in the background without Docker or sudo; that fallback does not automatically restart after a VPS reboot. Native deployments keep JSON runtime state under the remote app directory's `data/` folder.

---

## Configuration Reference

### `config.json`

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `locations` | array | ravi sir Office / Hasthampatti / Salem | Watched locations (schema below) |
| `eb_portal_url` | string | `https://www.tnebltd.gov.in/outages/viewshutdown.xhtml` | Official TNPDCL lookup page linked in UI/alerts; not auto-fetched (CAPTCHA) |
| `outage_feed_url` | string | `https://outage.nammamap.in/api/v2/outages` | Public JSON feed; queried with `?district=<District>` |
| `check_time` | string | `06:00` | HH:MM 24-hour local time |
| `timezone` | string | `Asia/Kolkata` | IANA timezone |
| `run_on_start` | bool | `true` | Run a check when the service starts |
| `data_dir` | string | `./data` | Data directory override (Docker uses `/app/data`) |
| `dedup` | bool | `true` | Skip duplicate alerts for the same location on the same IST day |
| `smtp.host` | string | `smtp.gmail.com` | SMTP host (STARTTLS) |
| `smtp.port` | int | `587` | SMTP port |
| `smtp.username` | string | `sudhanop9944@gmail.com` | SMTP username |
| `smtp.password_env` | string | `SMTP_PASS` | Env var name holding the SMTP password |
| `smtp.from` | string | `sudhanop9944@gmail.com` | Sender address |
| `smtp.from_name` | string | `EB Shutdown Notifier` | Sender display name |
| `retry.max_attempts` | int | `5` (`3` in repo config) | Max attempts per queued email |
| `retry.delay_seconds` | int | `30` | Base retry delay (exponential backoff) |

Legacy top-level fields (`location`, `area`, `district`, `state`) are still written and kept in sync with the primary (first active) location for backward compatibility.

**Location object:**

| Key | Type | Required | Description |
|-----|------|----------|-------------|
| `id` | string | auto | Generated slug from `area + district` if omitted |
| `name` | string | no | Short label (e.g. `Home`, `Office`) |
| `area` | string | **yes** | Primary locality name to match |
| `keywords` | []string | no | Alternate spellings / nearby landmarks |
| `district` | string | **yes** | District used to filter the feed |
| `state` | string | no | Defaults to `Tamil Nadu` |
| `circle` | string | no | EB circle reference (e.g. `SALEM`) |
| `latitude` | float | no | Between -90 and 90 |
| `longitude` | float | no | Between -180 and 180 |
| `maps_url` | string | no | Shared Google Maps link |
| `active` | bool | yes | Paused locations are skipped; at least one must be active |

### `.env`

| Variable | Required | Description |
|----------|----------|-------------|
| `SMTP_PASS` | **Yes** | Gmail App Password for `sudhanop9944@gmail.com` |
| `NOTIFY_RECIPIENTS` | **Yes** (first run) | Comma-separated recipient email IDs |
| `TZ` | No | Timezone (default `Asia/Kolkata`) |

> ⚠️ `SMTP_PASS` is read from the environment at runtime — it is **never** written to `config.json` or exposed by the API. The admin password is stored only as a PBKDF2 hash.

---

## Reliability Guarantees

| Guarantee | How it's achieved |
|-----------|-------------------|
| **No lost emails** | Every email is written to `data/queue.json` **before** sending. On restart, the queue is reprocessed. |
| **No duplicate daily emails** | `state.json` stores `notified_locations` (location ID → IST date), so each location alerts at most once per day. |
| **Never double-sent** | Direct sends mark the queue entry `delivered`; only pending entries are retried. |
| **Startup validation** | Config and active recipients are required; the SMTP AUTH probe is warning-only, so the server still starts and sends retry later. |
| **Automatic retry** | Exponential backoff: `30s, 60s, 120s, ...` up to `max_attempts`. |
| **Graceful shutdown** | `SIGINT/SIGTERM` → HTTP server shuts down with a 15s timeout. |
| **Feed outage tolerance** | A failed district fetch marks those locations as `error`; other districts still check normally and the next run retries. |
| **Circuit breaker** | SMTP failures trip a circuit breaker that fails fast while the backend is down, then auto-recovers. |
| **Auth protection** | All API routes except health and login require a valid session; login attempts are rate limited. |

---

## File Layout

```
/home/sudhan_dev/Downloads/code/shutdownnotifier/
├── cmd/server/main.go              # Go entrypoint (API + scheduler + UI server)
├── internal/
│   ├── api/
│   │   ├── app.go                  # RunCheck: check → dedup → email → state/history
│   │   └── handlers.go             # HTTP routes, auth middleware, config/recipients/history/queue
│   ├── auth/                       # Fixed admin login, PBKDF2 verification, sessions, rate limit
│   ├── email/
│   │   ├── sender.go               # Batched alerts, test email, retry queue, MIME builder
│   │   ├── template.go             # Table-based HTML alert/test templates + plain-text fallbacks
│   │   └── sender_test.go          # MIME/HTML rendering tests
│   ├── reliability/                # Circuit breaker + startup probes
│   ├── scheduler/                  # Daily scheduler
│   ├── scraper/
│   │   ├── scraper.go              # Public JSON outage feed + district/area/keyword matching
│   │   └── scraper_test.go
│   └── storage/
│       ├── types.go                # Config, Location, State, HistoryEntry, QueueEntry, Outage
│       ├── manager.go              # Defaults, migration, atomic JSON persistence
│       └── store.go
├── ui/                             # React + Vite frontend
│   ├── src/
│   │   ├── App.jsx                 # Auth gating, shell, navigation, clock
│   │   ├── api.js                  # API client + IST formatters
│   │   ├── icons.jsx               # Inline SVG icon set
│   │   ├── index.css               # Design system + login + multi-location styles
│   │   └── components/
│   │       ├── Login.jsx           # Fixed-credential sign-in page
│   │       ├── Dashboard.jsx       # Status hero, location results, activity, queue
│   │       ├── Config.jsx          # Locations editor, data source, schedule, SMTP
│   │       ├── Recipients.jsx      # Recipient manager
│   │       └── History.jsx         # Searchable/filterable check history
│   └── dist/                       # Built static assets (served by Go)
├── config.json                     # Runtime configuration (seeds Docker data volume)
├── .env                            # Secrets: SMTP_PASS, NOTIFY_RECIPIENTS
├── .env.example                    # Template for .env
├── data/                           # JSON runtime state for native runs
│   ├── config.json
│   ├── recipients.json
│   ├── state.json
│   ├── history.json
│   └── queue.json
├── shutdown-manager.sh             # Master CLI + TUI
├── scripts/build.sh                # Build helper (ui|go|all|docker|clean)
├── scripts/test.sh                 # Go vet + test + build checks
├── Dockerfile                      # Multi-stage (UI build + Go binary, non-root runtime)
├── docker-entrypoint.sh            # Seeds data volume, fixes ownership, drops to notifier user
├── .dockerignore                   # Keeps secrets/runtime state out of the image
├── docker-compose.yml              # Docker deployment (configurable host port, named volume)
├── systemd/eb-notifier.service     # systemd unit
├── docs/HLD.md                     # High-Level Design
├── docs/LLD.md                     # Low-Level Design
└── README.md                       # This file
```

---

## API Reference

Base: `http://localhost:1212/api/`

**Public routes** (no session required): `GET /health`, `POST /auth/login`, `POST /auth/logout`, `GET /auth/me` (returns `{authenticated:false}` when signed out).

All other API routes require the `eb_session` cookie set by login (or return `401 {"error":"Authentication required"}`).

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| GET | `/health` | Public | Service health (Docker health check) |
| POST | `/auth/login` | Public | Sign in `{email, password}`; sets HttpOnly session cookie |
| POST | `/auth/logout` | — | Clear session and cookie |
| GET | `/auth/me` | Public | Session probe: `{authenticated, email}` (200 with `authenticated:false` if signed out) |
| GET | `/stats` | Session | Dashboard stats: locations, recipients, last check, counts |
| GET | `/config` | Session | Get full configuration |
| PUT | `/config` | Session | Validate and update configuration (locations, feed URLs, schedule) |
| GET | `/recipients` | Session | List recipients |
| POST | `/recipients` | Session | Add recipient `{email, name}` |
| DELETE | `/recipients/:id` | Session | Remove recipient |
| PATCH | `/recipients/:id` | Session | Toggle active `{active: bool}` |
| GET | `/state` | Session | Last check state, including `last_results` per location |
| GET | `/history` | Session | Check history |
| DELETE | `/history` | Session | Clear history |
| GET | `/queue` | Session | Email retry queue |
| POST | `/check` | Session | Run a check across all active locations now |
| POST | `/test-email` | Session | Send test email to all active recipients |
| POST | `/process-queue` | Session | Process the retry queue |

---

## Troubleshooting

| Problem | Likely Cause | Fix |
|---------|--------------|-----|
| Login says "Invalid email or password" | Not the fixed admin email, or wrong password | Use `sudhanop05@gmail.com` and the fixed admin password |
| Login says "Too many failed attempts" | 8 failed attempts from this IP in 5 minutes | Wait 5 minutes and try again |
| Signed out after restart | Sessions are in memory | Sign in again |
| `SMTP password not set` | `SMTP_PASS` missing from `.env` | Add `SMTP_PASS="..."` to `.env` |
| `smtp auth` warning on startup | Wrong app password | Regenerate Gmail App Password; update `.env` |
| No recipients | `NOTIFY_RECIPIENTS` empty | Add emails to `.env` or via UI → Recipients |
| UI shows 404 | `ui/dist` not built | Run `./shutdown-manager.sh build` |
| No alert email despite an outage | Already alerted for that location today (dedup), or area spelling does not match | Check the location result card; add spelling variants to **Aliases / keywords**; wait for next day or disable dedup while testing |
| Check returns "No shutdown listed" | Feed has no current match for the district/area | Verify on the official TNPDCL portal via the dashboard link |
| Check fails for a location | Outage feed unreachable or URL wrong | Check `outage_feed_url` and network; other districts still check |
| Binary won't start | Port 1212 in use | Change `--port` or stop the conflicting service |

### Viewing logs

```bash
./shutdown-manager.sh logs          # last 100 lines
./shutdown-manager.sh follow-logs   # live tail
# Or directly:
tail -f data/notifier.log
```

---

## Design Documents

- [docs/HLD.md](docs/HLD.md) — High-Level Design (goals, context, components, deployment)
- [docs/LLD.md](docs/LLD.md) — Low-Level Design (data models, auth, state flows, API contracts, concurrency)

---

## License

Internal use — EB shutdown notifications for Salem, Hasthampatti (Mahendrapuri), Tamil Nadu.
# Shutdown_Notifier
