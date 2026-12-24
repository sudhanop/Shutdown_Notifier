package storage

import (
	"fmt"
	"strings"
	"time"
)

// Manager holds all typed JSON stores.
type Manager struct {
	store *Store
}

// NewManager opens (or creates) the data directory stores.
func NewManager(dir string) *Manager {
	return &Manager{store: New(dir)}
}

func DefaultConfig() Config {
	c := Config{
		Location: "Hasthampatti, Salem, Tamil Nadu",
		Area:     "Hasthampatti",
		District: "Salem",
		State:    "Tamil Nadu",
		Locations: []Location{{
			ID:   "home-hasthampatti-salem",
			Name: "ravi sir Office",
			Area: "Hasthampatti",
			Keywords: []string{
				"Hasthambatti",
				"Hasthampatty",
				"Aathukaadu",
				"ATC Nagar",
				"Housing Board",
				"Vasanthapuram",
				"Mahendrapuri",
				"Mahendenrapuri",
				"Thirunagar",
				"Itteri Road",
				"Iteri Road",
				"Iterl Road",
				"Sri Nagar",
				"Jonson Nagar",
				"Ramakrishna Salai",
				"Vinvent",
				"Vincent",
				"Sankar Nagar",
				"TVS Colony",
				"Collector Bunglow",
				"Collector Bungalow",
				"Gorimedu",
			},
			District:  "Salem",
			State:     "Tamil Nadu",
			Circle:    "SALEM",
			Latitude:  11.682098,
			Longitude: 78.163099,
			MapsURL:   "https://maps.app.goo.gl/Xj6Cokbqc8oAonAdA",
			Active:    true,
		}},
		EBPortalURL:   DefaultOfficialPortalURL,
		OutageFeedURL: DefaultOutageFeedURL,
		CheckTime:     "06:00",
		Timezone:      "Asia/Kolkata",
		RunOnStart:    true,
		DataDir:       "./data",
		Recipients:    []string{},
		Dedup:         true,
		SMTP: SMTPConf{
			Host:        "smtp.gmail.com",
			Port:        587,
			Username:    "sudhanop9944@gmail.com",
			PasswordEnv: "SMTP_PASS",
			From:        "sudhanop9944@gmail.com",
			FromName:    "EB Shutdown Notifier",
		},
		Retry: RetryConf{
			MaxAttempts:  5,
			DelaySeconds: 30,
		},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	c.EnsureLocations()
	return c
}

// ---- Config ----

func (m *Manager) LoadConfig() (Config, error) {
	var c Config
	err := m.store.readJSON("config.json", &c)
	if err != nil {
		if IsNotExist(err) {
			c = DefaultConfig()
			c.DataDir = "./data"
			_ = m.SaveConfig(c)
			return c, nil
		}
		return Config{}, err
	}
	// Backward-compatible migration: older config files had only a single
	// area/location and no locations array or outage feed URL.
	if c.EnsureLocations() {
		if err := m.SaveConfig(c); err != nil {
			return c, err
		}
	}
	return c, nil
}

func (m *Manager) SaveConfig(c Config) error {
	c.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return m.store.writeJSON("config.json", c)
}

// ---- Recipients ----

func (m *Manager) LoadRecipients() ([]Recipient, error) {
	var rs []Recipient
	err := m.store.readJSON("recipients.json", &rs)
	if err != nil {
		if IsNotExist(err) {
			return []Recipient{}, nil
		}
		return nil, err
	}
	return rs, nil
}

func (m *Manager) SaveRecipients(rs []Recipient) error {
	return m.store.writeJSON("recipients.json", rs)
}

func (m *Manager) AddRecipient(email, name string) (Recipient, error) {
	rs, err := m.LoadRecipients()
	if err != nil {
		return Recipient{}, err
	}
	for _, r := range rs {
		if strings.EqualFold(r.Email, email) {
			return Recipient{}, fmt.Errorf("recipient already exists: %s", email)
		}
	}
	r := Recipient{
		ID:      genID(),
		Email:   email,
		Name:    name,
		Active:  true,
		AddedAt: time.Now().UTC().Format(time.RFC3339),
	}
	rs = append(rs, r)
	if err := m.SaveRecipients(rs); err != nil {
		return Recipient{}, err
	}
	return r, nil
}

func (m *Manager) RemoveRecipient(id string) error {
	rs, err := m.LoadRecipients()
	if err != nil {
		return err
	}
	n := 0
	for _, r := range rs {
		if r.ID != id {
			rs[n] = r
			n++
		}
	}
	rs = rs[:n]
	return m.SaveRecipients(rs)
}

func (m *Manager) SetRecipientActive(id string, active bool) error {
	rs, err := m.LoadRecipients()
	if err != nil {
		return err
	}
	for i := range rs {
		if rs[i].ID == id {
			rs[i].Active = active
			break
		}
	}
	return m.SaveRecipients(rs)
}

func ActiveEmails(rs []Recipient) []string {
	var out []string
	for _, r := range rs {
		if r.Active && r.Email != "" {
			out = append(out, r.Email)
		}
	}
	return out
}

// ---- State ----

func (m *Manager) LoadState() (State, error) {
	var st State
	err := m.store.readJSON("state.json", &st)
	if err != nil {
		if IsNotExist(err) {
			return State{}, nil
		}
		return State{}, err
	}
	return st, nil
}

func (m *Manager) SaveState(st State) error {
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return m.store.writeJSON("state.json", st)
}

// ---- History ----

func (m *Manager) LoadHistory() ([]HistoryEntry, error) {
	var hs []HistoryEntry
	err := m.store.readJSON("history.json", &hs)
	if err != nil {
		if IsNotExist(err) {
			return []HistoryEntry{}, nil
		}
		return nil, err
	}
	return hs, nil
}

func (m *Manager) AppendHistory(e HistoryEntry) error {
	return m.AppendHistoryEntries([]HistoryEntry{e})
}

// AppendHistoryEntries appends a batch of history entries with a single write.
func (m *Manager) AppendHistoryEntries(entries []HistoryEntry) error {
	if len(entries) == 0 {
		return nil
	}
	hs, err := m.LoadHistory()
	if err != nil {
		return err
	}
	hs = append(hs, entries...)
	return m.store.writeJSON("history.json", hs)
}

func (m *Manager) ClearHistory() error {
	return m.store.writeJSON("history.json", []HistoryEntry{})
}

// ---- Queue ----

func (m *Manager) LoadQueue() ([]QueueEntry, error) {
	var qs []QueueEntry
	err := m.store.readJSON("queue.json", &qs)
	if err != nil {
		if IsNotExist(err) {
			return []QueueEntry{}, nil
		}
		return nil, err
	}
	return qs, nil
}

func (m *Manager) SaveQueue(qs []QueueEntry) error {
	return m.store.writeJSON("queue.json", qs)
}

func (m *Manager) Enqueue(q QueueEntry) error {
	qs, err := m.LoadQueue()
	if err != nil {
		return err
	}
	qs = append(qs, q)
	return m.SaveQueue(qs)
}

func (m *Manager) UpdateQueueEntry(id string, fn func(*QueueEntry)) error {
	qs, err := m.LoadQueue()
	if err != nil {
		return err
	}
	for i := range qs {
		if qs[i].ID == id {
			fn(&qs[i])
			break
		}
	}
	return m.SaveQueue(qs)
}

func (m *Manager) RemoveQueueEntry(id string) error {
	qs, err := m.LoadQueue()
	if err != nil {
		return err
	}
	n := 0
	for _, q := range qs {
		if q.ID != id {
			qs[n] = q
			n++
		}
	}
	qs = qs[:n]
	return m.SaveQueue(qs)
}

// ensure files exist as empty arrays/objects so UI never sees missing files.
func (m *Manager) EnsureFiles() error {
	if !m.store.Exists("recipients.json") {
		_ = m.store.writeJSON("recipients.json", []Recipient{})
	}
	if !m.store.Exists("history.json") {
		_ = m.store.writeJSON("history.json", []HistoryEntry{})
	}
	if !m.store.Exists("queue.json") {
		_ = m.store.writeJSON("queue.json", []QueueEntry{})
	}
	if !m.store.Exists("state.json") {
		_ = m.store.writeJSON("state.json", State{})
	}
	return nil
}

func genID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// GenID returns a unique ID (exported for use by other packages).
func GenID() string {
	return genID()
}
