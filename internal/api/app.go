package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"shutdownnotifier/internal/email"
	"shutdownnotifier/internal/storage"
)

// istZone is the fixed IST zone used for alert dates and dedup keys.
var istZone = time.FixedZone("IST", 5*60*60+30*60)

// CheckOutcome summarizes one full check across all active locations.
type CheckOutcome struct {
	Status       string                   `json:"status"`
	Message      string                   `json:"message"`
	Notified     bool                     `json:"notified"`
	EmailsSent   int                      `json:"emails_sent"`
	EmailsFailed int                      `json:"emails_failed"`
	Snippet      string                   `json:"snippet,omitempty"`
	Results      []storage.LocationResult `json:"results"`
	CheckedAt    string                   `json:"checked_at"`
}

// Snapshot returns the current configuration under the app lock.
func (a *App) Snapshot() storage.Config {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config
}

// SchedulerNextRun returns the next scheduled run time.
func (a *App) SchedulerNextRun(now time.Time) time.Time {
	a.mu.RLock()
	sched := a.sched
	a.mu.RUnlock()
	if sched == nil {
		return now.Add(time.Hour)
	}
	return sched.NextRun(now)
}

// ProcessQueue processes the retry queue.
func (a *App) ProcessQueue() (int, int, error) {
	return a.sender.ProcessQueue()
}

// RunCheck checks every active location, dedups per location per IST day,
// sends one combined alert when needed, updates state and appends history.
// It is used by the scheduler, the manual "Run check now" action and --once.
func (a *App) RunCheck(ctx context.Context) (*CheckOutcome, error) {
	a.checkMu.Lock()
	defer a.checkMu.Unlock()

	cfg := a.Snapshot()
	nowIST := time.Now().In(istZone)
	today := nowIST.Format("2006-01-02")
	dateLabel := nowIST.Format("02 Jan 2006")
	checkedAt := time.Now().UTC()

	results, err := a.scraper.Check(ctx, cfg)
	if err != nil {
		msg := "Check failed: " + err.Error()
		a.recordCheckError(cfg, msg)
		return nil, fmt.Errorf("%s", msg)
	}

	st, _ := a.store.LoadState()
	if st.NotifiedLocations == nil {
		st.NotifiedLocations = map[string]string{}
	}

	var alerts []email.LocationAlert
	var alertIdx []int

	for i := range results {
		r := &results[i]
		if r.Status != "scheduled" {
			continue
		}
		already := false
		if cfg.Dedup {
			if st.NotifiedLocations[r.LocationID] == today {
				already = true
			} else if len(cfg.ActiveLocations()) == 1 && st.LastNotified == today {
				// Backward-compatible dedup from single-location state.
				already = true
				st.NotifiedLocations[r.LocationID] = today
			}
		}
		if already {
			r.AlreadyNotified = true
			continue
		}
		loc := findLocation(cfg, r.LocationID)
		if loc == nil {
			loc = &storage.Location{
				ID: r.LocationID, Name: r.Name, Area: r.Area, District: r.District,
				State: r.State, Active: true,
			}
		}
		alerts = append(alerts, email.LocationAlert{
			Location: *loc,
			Outages:  r.Outages,
			Message:  r.Message,
		})
		alertIdx = append(alertIdx, i)
	}

	sent, failed := 0, 0
	var sendErr error
	if len(alerts) > 0 {
		sent, failed, sendErr = a.sender.SendShutdownAlerts(today, dateLabel, alerts)
		if sendErr != nil {
			a.log.Printf("send alert failed: %v", sendErr)
			failed = 0
		} else {
			// Attach batch delivery counts once to avoid double-counting in stats.
			first := &results[alertIdx[0]]
			first.EmailsSent = sent
			first.EmailsFailed = failed
			if sent > 0 {
				for _, idx := range alertIdx {
					results[idx].Notified = true
					st.NotifiedLocations[results[idx].LocationID] = today
				}
				st.LastNotified = today
			}
		}
	}

	status, message := aggregateResults(results)
	if sendErr != nil {
		message += " Alert delivery error: " + sendErr.Error()
	}
	notified := false
	snippet := ""
	for _, r := range results {
		if r.Notified {
			notified = true
		}
		if snippet == "" && r.Snippet != "" {
			snippet = r.Snippet
		}
	}

	st.LastCheck = checkedAt.Format(time.RFC3339)
	st.LastStatus = status
	st.LastMessage = message
	st.NotifiedToday = computeNotifiedToday(st, today)
	if st.NotifiedToday {
		notified = true
	}
	st.Results = results
	st.NextCheck = a.SchedulerNextRun(time.Now()).UTC().Format(time.RFC3339)
	if err := a.store.SaveState(st); err != nil {
		a.log.Printf("save state: %v", err)
	}

	// Record one history entry per location checked. Email counts live on the
	// first entry of the batch so summing history never double-counts.
	entries := make([]storage.HistoryEntry, 0, len(results))
	for _, r := range results {
		entries = append(entries, storage.HistoryEntry{
			ID:           storage.GenID(),
			LocationID:   r.LocationID,
			Date:         today,
			Area:         r.Area,
			Status:       r.Status,
			Message:      r.Message,
			Notified:     r.Notified,
			EmailsSent:   r.EmailsSent,
			EmailsFailed: r.EmailsFailed,
			CreatedAt:    checkedAt.Format(time.RFC3339),
		})
	}
	if err := a.store.AppendHistoryEntries(entries); err != nil {
		a.log.Printf("append history: %v", err)
	}

	return &CheckOutcome{
		Status:       status,
		Message:      message,
		Notified:     notified,
		EmailsSent:   sent,
		EmailsFailed: failed,
		Snippet:      snippet,
		Results:      results,
		CheckedAt:    checkedAt.Format(time.RFC3339),
	}, nil
}

func (a *App) recordCheckError(cfg storage.Config, msg string) {
	st, _ := a.store.LoadState()
	now := time.Now().UTC()
	today := now.In(istZone).Format("2006-01-02")
	st.LastCheck = now.Format(time.RFC3339)
	st.LastStatus = "error"
	st.LastMessage = msg
	st.NotifiedToday = computeNotifiedToday(st, today)
	st.NextCheck = a.SchedulerNextRun(time.Now()).UTC().Format(time.RFC3339)
	if err := a.store.SaveState(st); err != nil {
		a.log.Printf("save state: %v", err)
	}
}

func findLocation(cfg storage.Config, id string) *storage.Location {
	for i := range cfg.Locations {
		if cfg.Locations[i].ID == id {
			return &cfg.Locations[i]
		}
	}
	return nil
}

// aggregateResults derives the overall dashboard status across locations.
func aggregateResults(results []storage.LocationResult) (string, string) {
	scheduled := 0
	var scheduledAreas []string
	firstScheduledMsg := ""
	errorsN, unknowns := 0, 0
	firstErr, firstUnknown := "", ""
	noneMsg := ""

	for _, r := range results {
		switch r.Status {
		case "scheduled":
			scheduled++
			scheduledAreas = append(scheduledAreas, r.Area)
			if firstScheduledMsg == "" {
				firstScheduledMsg = r.Message
			}
		case "error":
			errorsN++
			if firstErr == "" {
				firstErr = r.Message
			}
		case "unknown":
			unknowns++
			if firstUnknown == "" {
				firstUnknown = r.Message
			}
		default:
			if noneMsg == "" {
				noneMsg = r.Message
			}
		}
	}

	switch {
	case scheduled == 1:
		return "scheduled", firstScheduledMsg
	case scheduled > 1:
		return "scheduled", fmt.Sprintf("Power shutdowns listed for %d locations: %s.", scheduled, strings.Join(scheduledAreas, ", "))
	case errorsN > 0:
		if errorsN == len(results) {
			return "error", firstErr
		}
		return "error", fmt.Sprintf("%d of %d locations could not be checked. %s", errorsN, len(results), firstErr)
	case unknowns > 0:
		return "unknown", firstUnknown
	case noneMsg != "" && len(results) == 1:
		return "none", noneMsg
	case len(results) > 0:
		return "none", fmt.Sprintf("No planned shutdown listed for %d watched locations right now.", len(results))
	default:
		return "none", "No active locations configured."
	}
}

// computeNotifiedToday reports whether any location has been notified on the
// given IST date, so the flag resets automatically at midnight.
func computeNotifiedToday(st storage.State, today string) bool {
	for _, d := range st.NotifiedLocations {
		if d == today {
			return true
		}
	}
	if len(st.NotifiedLocations) == 0 && st.LastNotified == today {
		return true
	}
	return false
}
