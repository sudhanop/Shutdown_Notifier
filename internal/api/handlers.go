package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"shutdownnotifier/internal/auth"
	"shutdownnotifier/internal/email"
	"shutdownnotifier/internal/scheduler"
	"shutdownnotifier/internal/scraper"
	"shutdownnotifier/internal/storage"
)

// App wires together all services for the HTTP API.
type App struct {
	store   *storage.Manager
	sender  *email.Sender
	scraper *scraper.Scraper
	auth    *auth.Manager
	sched   *scheduler.Scheduler
	mu      sync.RWMutex
	config  storage.Config
	checkMu sync.Mutex
	log     *log.Logger
}

// New creates the API application with its fixed admin auth manager.
func New(store *storage.Manager, sender *email.Sender, scr *scraper.Scraper, sched *scheduler.Scheduler, cfg storage.Config) *App {
	return &App{
		store:   store,
		sender:  sender,
		scraper: scr,
		auth:    auth.New(),
		sched:   sched,
		config:  cfg,
		log:     log.New(log.Writer(), "[api] ", log.LstdFlags),
	}
}

// Routes returns an http.Handler with all API routes. /api/health and the
// login/session-probe endpoints are public; every other API route requires a
// valid session.
func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", a.handleHealth)
	mux.HandleFunc("/api/auth/login", a.handleLogin)
	mux.HandleFunc("/api/auth/logout", a.handleLogout)
	mux.HandleFunc("/api/auth/me", a.handleMe)
	mux.HandleFunc("/api/stats", a.requireAuth(a.handleStats))
	mux.HandleFunc("/api/config", a.requireAuth(a.handleConfig))
	mux.HandleFunc("/api/recipients", a.requireAuth(a.handleRecipients))
	mux.HandleFunc("/api/recipients/", a.requireAuth(a.handleRecipientByID))
	mux.HandleFunc("/api/state", a.requireAuth(a.handleState))
	mux.HandleFunc("/api/history", a.requireAuth(a.handleHistory))
	mux.HandleFunc("/api/queue", a.requireAuth(a.handleQueue))
	mux.HandleFunc("/api/check", a.requireAuth(a.handleCheck))
	mux.HandleFunc("/api/test-email", a.requireAuth(a.handleTestEmail))
	mux.HandleFunc("/api/process-queue", a.requireAuth(a.handleProcessQueue))
	return mux
}

func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.auth.IsAuthenticated(r) {
			writeError(w, http.StatusUnauthorized, "Authentication required")
			return
		}
		next(w, r)
	}
}

// ---- Auth ----

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	token, err := a.auth.Login(clientIP(r), req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrTooManyAttempts):
			writeError(w, http.StatusTooManyRequests, "Too many failed attempts. Please wait a few minutes and try again.")
		default:
			writeError(w, http.StatusUnauthorized, "Invalid email or password.")
		}
		return
	}
	http.SetCookie(w, auth.SessionCookie(r, token))
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"authenticated": true,
		"email":         a.auth.Email(),
	})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.auth.Logout(auth.TokenFromRequest(r))
	http.SetCookie(w, auth.ClearCookie(r))
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !a.auth.IsAuthenticated(r) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"authenticated": false,
			"email":         "",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"authenticated": true,
		"email":         a.auth.Email(),
	})
}

func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// ---- Health (public, used by Docker HEALTHCHECK) ----

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg := a.Snapshot()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "ok",
		"service":   "eb-shutdown-notifier",
		"version":   "3.0.0",
		"area":      cfg.Area,
		"locations": len(cfg.ActiveLocations()),
		"time":      time.Now().UTC().Format(time.RFC3339),
	})
}

// ---- Stats ----

func (a *App) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg := a.Snapshot()
	recipients, _ := a.store.LoadRecipients()
	state, _ := a.store.LoadState()
	history, _ := a.store.LoadHistory()
	queue, _ := a.store.LoadQueue()

	activeRecipients := 0
	for _, rec := range recipients {
		if rec.Active {
			activeRecipients++
		}
	}
	totalSent, totalFailed := 0, 0
	for _, h := range history {
		totalSent += h.EmailsSent
		totalFailed += h.EmailsFailed
	}
	pending := 0
	for _, q := range queue {
		if !q.Done && q.Status == "pending" {
			pending++
		}
	}

	activeLocations := cfg.ActiveLocations()
	var areas []string
	seen := map[string]bool{}
	for _, loc := range activeLocations {
		if loc.Area != "" && !seen[strings.ToLower(loc.Area)] {
			seen[strings.ToLower(loc.Area)] = true
			areas = append(areas, loc.Area)
		}
	}
	today := time.Now().In(istZone).Format("2006-01-02")

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"area":              cfg.Area,
		"areas":             areas,
		"location":          cfg.LocationLabel(),
		"portal_url":        cfg.EBPortalURL,
		"feed_url":          cfg.OutageFeedURL,
		"check_time":        cfg.CheckTime,
		"timezone":          cfg.Timezone,
		"locations_total":   len(cfg.Locations),
		"locations_active":  len(activeLocations),
		"recipients_total":  len(recipients),
		"recipients_active": activeRecipients,
		"last_check":        state.LastCheck,
		"next_check":        state.NextCheck,
		"last_status":       state.LastStatus,
		"notified_today":    computeNotifiedToday(state, today),
		"history_count":     len(history),
		"emails_sent":       totalSent,
		"emails_failed":     totalFailed,
		"queue_pending":     pending,
	})
}

// ---- Config ----

func (a *App) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.Snapshot())
	case http.MethodPut:
		var c storage.Config
		if err := decodeBody(r, &c); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		cur := a.Snapshot()
		// Keep infrastructure settings the UI doesn't edit when omitted.
		if strings.TrimSpace(c.SMTP.Host) == "" {
			c.SMTP = cur.SMTP
		}
		if c.Retry.MaxAttempts <= 0 {
			c.Retry = cur.Retry
		}
		if strings.TrimSpace(c.DataDir) == "" {
			c.DataDir = cur.DataDir
		}
		if strings.TrimSpace(c.Timezone) == "" {
			c.Timezone = cur.Timezone
		}
		if err := c.Normalize(); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		sched, err := scheduler.New(c.Timezone, c.CheckTime)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		c.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		if err := a.store.SaveConfig(c); err != nil {
			writeError(w, http.StatusInternalServerError, "save failed: "+err.Error())
			return
		}
		a.mu.Lock()
		a.config = c
		a.sched = sched
		a.mu.Unlock()
		a.sender.UpdateConfig(c)

		// Reflect the new schedule in the stored state immediately.
		if st, err := a.store.LoadState(); err == nil {
			st.NextCheck = sched.NextRun(time.Now()).UTC().Format(time.RFC3339)
			if err := a.store.SaveState(st); err != nil {
				a.log.Printf("save state after config update: %v", err)
			}
		}
		writeJSON(w, http.StatusOK, c)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// ---- Recipients ----

func (a *App) handleRecipients(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rs, err := a.store.LoadRecipients()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rs)
	case http.MethodPost:
		var req struct {
			Email string `json:"email"`
			Name  string `json:"name"`
		}
		if err := decodeBody(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		req.Email = strings.TrimSpace(req.Email)
		if req.Email == "" {
			writeError(w, http.StatusBadRequest, "email is required")
			return
		}
		rec, err := a.store.AddRecipient(req.Email, strings.TrimSpace(req.Name))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, rec)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleRecipientByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/recipients/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id required")
		return
	}
	switch r.Method {
	case http.MethodDelete:
		if err := a.store.RemoveRecipient(id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	case http.MethodPatch:
		var req struct {
			Active bool `json:"active"`
		}
		if err := decodeBody(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		if err := a.store.SetRecipientActive(id, req.Active); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// ---- State ----

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	state, err := a.store.LoadState()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	state.NotifiedToday = computeNotifiedToday(state, time.Now().In(istZone).Format("2006-01-02"))
	writeJSON(w, http.StatusOK, state)
}

// ---- History ----

func (a *App) handleHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		hs, err := a.store.LoadHistory()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, hs)
	case http.MethodDelete:
		if err := a.store.ClearHistory(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// ---- Queue ----

func (a *App) handleQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	qs, err := a.store.LoadQueue()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, qs)
}

// ---- Check ----

func (a *App) handleCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()

	out, err := a.RunCheck(ctx)
	if err != nil {
		a.log.Printf("check failed: %v", err)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	a.log.Printf("check status=%s locations=%d sent=%d failed=%d", out.Status, len(out.Results), out.EmailsSent, out.EmailsFailed)
	writeJSON(w, http.StatusOK, out)
}

// ---- Test email ----

func (a *App) handleTestEmail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	sent, failed, err := a.sender.SendTest()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "test email failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":        "sent",
		"emails_sent":   sent,
		"emails_failed": failed,
	})
}

// ---- Process queue ----

func (a *App) handleProcessQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	sent, failed, err := a.sender.ProcessQueue()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "process queue failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":        "processed",
		"emails_sent":   sent,
		"emails_failed": failed,
	})
}

// ---- Helpers ----

func decodeBody(r *http.Request, v interface{}) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
