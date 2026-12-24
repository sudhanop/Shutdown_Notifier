package storage

import (
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"
)

const (
	// DefaultOutageFeedURL is a public, robots-allowed structured feed that
	// republishes the TNPDCL planned outage list. The official TNPDCL lookup
	// page asks for an image CAPTCHA; this notifier never bypasses CAPTCHAs.
	DefaultOutageFeedURL = "https://outage.nammamap.in/api/v2/outages"
	// DefaultOfficialPortalURL is the official TNPDCL planned outage lookup
	// page, linked from alerts so recipients can verify manually.
	DefaultOfficialPortalURL = "https://www.tnebltd.gov.in/outages/viewshutdown.xhtml"
)

// ---- Config ----

type Config struct {
	Location      string     `json:"location"`
	Area          string     `json:"area"`
	District      string     `json:"district"`
	State         string     `json:"state"`
	Locations     []Location `json:"locations"`
	EBPortalURL   string     `json:"eb_portal_url"`
	OutageFeedURL string     `json:"outage_feed_url"`
	CheckTime     string     `json:"check_time"` // HH:MM
	Timezone      string     `json:"timezone"`
	RunOnStart    bool       `json:"run_on_start"`
	DataDir       string     `json:"data_dir"`
	Recipients    []string   `json:"recipients"`
	Dedup         bool       `json:"dedup"`
	SMTP          SMTPConf   `json:"smtp"`
	Retry         RetryConf  `json:"retry"`
	UpdatedAt     string     `json:"updated_at"`
}

// Location is one watched area/keyword set. Multiple locations can be watched
// with one schedule; alerts match any of the location's terms against the
// affected-area text published in the outage feed.
type Location struct {
	ID        string   `json:"id"`
	Name      string   `json:"name,omitempty"`
	Area      string   `json:"area"`
	Keywords  []string `json:"keywords,omitempty"`
	District  string   `json:"district"`
	State     string   `json:"state,omitempty"`
	Circle    string   `json:"circle,omitempty"`
	Latitude  float64  `json:"latitude,omitempty"`
	Longitude float64  `json:"longitude,omitempty"`
	MapsURL   string   `json:"maps_url,omitempty"`
	Active    bool     `json:"active"`
}

// Title is a short display name for the location.
func (l Location) Title() string {
	if strings.TrimSpace(l.Name) != "" {
		return strings.TrimSpace(l.Name)
	}
	return l.Area
}

// Label returns a friendly location string, e.g. "Hasthampatti, Salem, Tamil Nadu".
func (l Location) Label() string {
	var parts []string
	for _, p := range []string{l.Area, l.District, l.State} {
		if strings.TrimSpace(p) != "" {
			parts = append(parts, strings.TrimSpace(p))
		}
	}
	return strings.Join(parts, ", ")
}

// Terms returns the matching keywords for this location: the primary area
// followed by any aliases, trimmed and de-duplicated case-insensitively.
func (l Location) Terms() []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		key := strings.ToLower(s)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, s)
	}
	add(l.Area)
	for _, k := range l.Keywords {
		add(k)
	}
	return out
}

// Slug converts text into a URL/ID-friendly lowercase slug.
func Slug(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// LocationLabel returns a friendly location string for the primary location.
func (c Config) LocationLabel() string {
	if loc := c.PrimaryLocation(); loc != nil {
		return loc.Label()
	}
	if c.Location != "" {
		return c.Location
	}
	parts := []string{c.Area, c.District, c.State}
	var nonEmpty []string
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, ", ")
}

// PrimaryLocation returns the first active location, or the first location if
// none are active.
func (c Config) PrimaryLocation() *Location {
	for i := range c.Locations {
		if c.Locations[i].Active {
			return &c.Locations[i]
		}
	}
	if len(c.Locations) > 0 {
		return &c.Locations[0]
	}
	return nil
}

// ActiveLocations returns a copy of all active locations.
func (c Config) ActiveLocations() []Location {
	var out []Location
	for _, l := range c.Locations {
		if l.Active {
			out = append(out, l)
		}
	}
	return out
}

// EnsureLocations performs backward-compatible migration and fills defaults.
// It returns true when anything was changed.
func (c *Config) EnsureLocations() bool {
	changed := false

	if strings.TrimSpace(c.OutageFeedURL) == "" {
		c.OutageFeedURL = DefaultOutageFeedURL
		changed = true
	}
	// The old placeholder (www.tangedco.gov.in) did not resolve; migrate it
	// to the official TNPDCL planned-outage lookup page.
	if strings.TrimSpace(c.EBPortalURL) == "" || strings.Contains(c.EBPortalURL, "tangedco.gov.in") {
		c.EBPortalURL = DefaultOfficialPortalURL
		changed = true
	}

	if len(c.Locations) == 0 && strings.TrimSpace(c.Area) != "" {
		id := Slug(c.Area + "-" + c.District)
		if id == "" {
			id = fmt.Sprintf("location-%d", time.Now().UnixNano())
		}
		c.Locations = []Location{{
			ID:       id,
			Area:     strings.TrimSpace(c.Area),
			District: strings.TrimSpace(c.District),
			State:    strings.TrimSpace(c.State),
			Active:   true,
		}}
		changed = true
	}

	seenIDs := map[string]bool{}
	for i := range c.Locations {
		l := &c.Locations[i]
		l.Area = strings.TrimSpace(l.Area)
		l.Name = strings.TrimSpace(l.Name)
		l.District = strings.TrimSpace(l.District)
		l.State = strings.TrimSpace(l.State)
		l.Circle = strings.TrimSpace(l.Circle)
		l.MapsURL = strings.TrimSpace(l.MapsURL)
		if l.District == "" && c.District != "" {
			l.District = strings.TrimSpace(c.District)
			changed = true
		}
		if l.State == "" && c.State != "" {
			l.State = strings.TrimSpace(c.State)
			changed = true
		}
		// Clean keywords: trim, drop empties, de-duplicate, drop the area itself.
		var cleaned []string
		seenKw := map[string]bool{strings.ToLower(l.Area): true}
		for _, k := range l.Keywords {
			k = strings.TrimSpace(k)
			if k == "" || seenKw[strings.ToLower(k)] {
				continue
			}
			seenKw[strings.ToLower(k)] = true
			cleaned = append(cleaned, k)
		}
		if len(cleaned) != len(l.Keywords) {
			changed = true
		}
		l.Keywords = cleaned
		if l.ID == "" {
			base := Slug(l.Area + "-" + l.District)
			if base == "" {
				base = fmt.Sprintf("location-%d", time.Now().UnixNano())
			}
			id := base
			for n := 2; seenIDs[id]; n++ {
				id = fmt.Sprintf("%s-%d", base, n)
			}
			l.ID = id
			changed = true
		}
		seenIDs[l.ID] = true
	}

	if p := c.PrimaryLocation(); p != nil {
		if c.Area != p.Area {
			c.Area = p.Area
			changed = true
		}
		if c.District != p.District {
			c.District = p.District
			changed = true
		}
		if c.State != p.State {
			c.State = p.State
			changed = true
		}
		if label := p.Label(); c.Location != label {
			c.Location = label
			changed = true
		}
	}
	return changed
}

// Normalize validates a configuration submitted by an admin and fills IDs and
// defaults. It mutates c in place and returns a descriptive error on invalid
// input.
func (c *Config) Normalize() error {
	c.CheckTime = strings.TrimSpace(c.CheckTime)
	c.Timezone = strings.TrimSpace(c.Timezone)
	c.EBPortalURL = strings.TrimSpace(c.EBPortalURL)
	c.OutageFeedURL = strings.TrimSpace(c.OutageFeedURL)

	if len(c.Locations) == 0 {
		return fmt.Errorf("at least one watched location is required")
	}
	if c.Timezone == "" {
		c.Timezone = "Asia/Kolkata"
	}
	if c.CheckTime == "" {
		return fmt.Errorf("daily check time is required (HH:MM)")
	}
	if _, err := time.Parse("15:04", c.CheckTime); err != nil {
		return fmt.Errorf("check_time must be in 24-hour HH:MM format")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("invalid timezone %q: use an IANA name like Asia/Kolkata", c.Timezone)
	}
	if c.EBPortalURL == "" {
		return fmt.Errorf("official portal URL is required")
	}
	if u, err := url.Parse(c.EBPortalURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("official portal URL must be a valid http(s) URL")
	}
	if c.OutageFeedURL == "" {
		return fmt.Errorf("outage feed URL is required")
	}
	if u, err := url.Parse(c.OutageFeedURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("outage feed URL must be a valid http(s) URL")
	}

	seenIDs := map[string]bool{}
	seenAreas := map[string]bool{}
	active := 0
	for i := range c.Locations {
		l := &c.Locations[i]
		l.Name = strings.TrimSpace(l.Name)
		l.Area = strings.TrimSpace(l.Area)
		l.District = strings.TrimSpace(l.District)
		l.State = strings.TrimSpace(l.State)
		l.Circle = strings.TrimSpace(l.Circle)
		l.MapsURL = strings.TrimSpace(l.MapsURL)

		if l.Area == "" {
			return fmt.Errorf("location %d: area / locality is required", i+1)
		}
		if l.District == "" {
			return fmt.Errorf("location %q: district is required", l.Area)
		}
		if l.State == "" {
			l.State = "Tamil Nadu"
		}
		if l.Latitude < -90 || l.Latitude > 90 {
			return fmt.Errorf("location %q: latitude must be between -90 and 90", l.Area)
		}
		if l.Longitude < -180 || l.Longitude > 180 {
			return fmt.Errorf("location %q: longitude must be between -180 and 180", l.Area)
		}
		if l.MapsURL != "" {
			if u, err := url.Parse(l.MapsURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("location %q: maps URL must be a valid http(s) URL", l.Area)
			}
		}
		if l.ID == "" {
			base := Slug(l.Area + "-" + l.District)
			if base == "" {
				base = fmt.Sprintf("location-%d", time.Now().UnixNano())
			}
			id := base
			for n := 2; seenIDs[id]; n++ {
				id = fmt.Sprintf("%s-%d", base, n)
			}
			l.ID = id
		}
		if seenIDs[l.ID] {
			return fmt.Errorf("duplicate location id %q", l.ID)
		}
		seenIDs[l.ID] = true

		key := strings.ToLower(l.Area + "|" + l.District)
		if seenAreas[key] {
			return fmt.Errorf("duplicate location %q in %s", l.Area, l.District)
		}
		seenAreas[key] = true

		// Clean aliases: trim, drop empties, de-duplicate, drop the area itself.
		var cleaned []string
		seenKw := map[string]bool{strings.ToLower(l.Area): true}
		for _, k := range l.Keywords {
			k = strings.TrimSpace(k)
			if k == "" || seenKw[strings.ToLower(k)] {
				continue
			}
			seenKw[strings.ToLower(k)] = true
			cleaned = append(cleaned, k)
		}
		l.Keywords = cleaned

		if l.Active {
			active++
		}
	}
	if active == 0 {
		return fmt.Errorf("at least one location must be active")
	}

	if p := c.PrimaryLocation(); p != nil {
		c.Area = p.Area
		c.District = p.District
		c.State = p.State
		c.Location = p.Label()
	}
	return nil
}

type SMTPConf struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	PasswordEnv string `json:"password_env"`
	From        string `json:"from"`
	FromName    string `json:"from_name"`
}

type RetryConf struct {
	MaxAttempts  int `json:"max_attempts"`
	DelaySeconds int `json:"delay_seconds"`
}

// ---- Recipient ----

type Recipient struct {
	ID      string `json:"id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Active  bool   `json:"active"`
	AddedAt string `json:"added_at"`
}

// ---- Outage / Location check result ----

// Outage is one planned shutdown entry from the public outage feed.
type Outage struct {
	Date       string `json:"date"` // YYYY-MM-DD when parseable
	Town       string `json:"town,omitempty"`
	Substation string `json:"substation,omitempty"`
	Feeder     string `json:"feeder,omitempty"`
	Location   string `json:"location,omitempty"`
	WorkType   string `json:"work_type,omitempty"`
	FromTime   string `json:"from_time,omitempty"`
	ToTime     string `json:"to_time,omitempty"`
	Circle     string `json:"circle,omitempty"`
	District   string `json:"district,omitempty"`
	Section    string `json:"section,omitempty"`
}

// LocationResult is the outcome of checking one watched location.
type LocationResult struct {
	LocationID      string   `json:"location_id"`
	Name            string   `json:"name,omitempty"`
	Area            string   `json:"area"`
	District        string   `json:"district,omitempty"`
	State           string   `json:"state,omitempty"`
	Status          string   `json:"status"` // scheduled|none|unknown|error
	Message         string   `json:"message"`
	Date            string   `json:"date,omitempty"`
	Snippet         string   `json:"snippet,omitempty"`
	Outages         []Outage `json:"outages,omitempty"`
	Notified        bool     `json:"notified"`
	AlreadyNotified bool     `json:"already_notified,omitempty"`
	EmailsSent      int      `json:"emails_sent,omitempty"`
	EmailsFailed    int      `json:"emails_failed,omitempty"`
	CheckedAt       string   `json:"checked_at,omitempty"`
}

// IsScheduled reports whether the location has a listed shutdown.
func (r LocationResult) IsScheduled() bool { return r.Status == "scheduled" }

// ---- State ----

type State struct {
	LastCheck         string            `json:"last_check"`
	NextCheck         string            `json:"next_check"`
	LastStatus        string            `json:"last_status"` // scheduled|none|unknown|error
	LastMessage       string            `json:"last_message"`
	LastNotified      string            `json:"last_notified"` // date last notified
	NotifiedToday     bool              `json:"notified_today"`
	NotifiedLocations map[string]string `json:"notified_locations,omitempty"` // location id -> YYYY-MM-DD
	Results           []LocationResult  `json:"last_results,omitempty"`
	UpdatedAt         string            `json:"updated_at"`
}

// ---- History entry ----

type HistoryEntry struct {
	ID           string `json:"id"`
	LocationID   string `json:"location_id,omitempty"`
	Date         string `json:"date"` // YYYY-MM-DD
	Area         string `json:"area"`
	Status       string `json:"status"` // scheduled|none|unknown|error
	Message      string `json:"message"`
	Notified     bool   `json:"notified"`
	EmailsSent   int    `json:"emails_sent"`
	EmailsFailed int    `json:"emails_failed"`
	CreatedAt    string `json:"created_at"`
}

// ---- Queue entry (pending email) ----

type QueueEntry struct {
	ID          string   `json:"id"`
	Date        string   `json:"date"`
	Area        string   `json:"area"`
	To          []string `json:"to"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
	TextBody    string   `json:"text_body,omitempty"`
	Attempts    int      `json:"attempts"`
	MaxAttempts int      `json:"max_attempts"`
	LastError   string   `json:"last_error"`
	CreatedAt   string   `json:"created_at"`
	NextRetry   string   `json:"next_retry"`
	Done        bool     `json:"done"`
	Status      string   `json:"status"` // pending|delivered|failed
}
