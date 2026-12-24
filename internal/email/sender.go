package email

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"log"
	"mime"
	"net"
	"net/smtp"
	"regexp"
	"strings"
	"sync"
	"time"

	"shutdownnotifier/internal/storage"
)

// LocationAlert is one watched location with a listed shutdown, passed to
// SendShutdownAlerts.
type LocationAlert struct {
	Location storage.Location
	Outages  []storage.Outage
	Message  string
}

// Sender delivers emails via SMTP with a persistent retry queue so no email
// is ever lost, even if the process restarts mid-delivery.
type Sender struct {
	mu        sync.RWMutex
	queueMu   sync.Mutex
	host      string
	port      int
	username  string
	password  string
	from      string
	fromName  string
	portalURL string
	location  string
	area      string
	areas     []string
	checkTime string
	store     *storage.Manager
	maxAtt    int
	delay     time.Duration
	log       *log.Logger
}

// New creates a Sender from the application configuration. password is
// resolved from the environment by the caller.
func New(cfg storage.Config, password string, st *storage.Manager) *Sender {
	s := &Sender{
		password: password,
		store:    st,
		log:      log.New(log.Writer(), "[email] ", log.LstdFlags),
	}
	s.UpdateConfig(cfg)
	return s
}

// UpdateConfig applies live configuration changes (portal URL, areas, SMTP
// identity, retry policy) to subsequent sends.
func (s *Sender) UpdateConfig(cfg storage.Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.host = cfg.SMTP.Host
	s.port = cfg.SMTP.Port
	s.username = cfg.SMTP.Username
	s.from = cfg.SMTP.From
	if strings.TrimSpace(s.from) == "" {
		s.from = cfg.SMTP.Username
	}
	s.fromName = cfg.SMTP.FromName
	s.portalURL = cfg.EBPortalURL
	s.location = cfg.LocationLabel()
	s.area = cfg.Area
	s.checkTime = cfg.CheckTime
	s.maxAtt = cfg.Retry.MaxAttempts
	s.delay = time.Duration(cfg.Retry.DelaySeconds) * time.Second

	var areas []string
	seen := map[string]bool{}
	for _, loc := range cfg.ActiveLocations() {
		a := strings.TrimSpace(loc.Area)
		if a != "" && !seen[strings.ToLower(a)] {
			seen[strings.ToLower(a)] = true
			areas = append(areas, a)
		}
	}
	s.areas = areas
}

func (s *Sender) snapshot() struct {
	host, username, from, fromName, portalURL, location, area, checkTime string
	port, maxAtt                                                         int
	delay                                                                time.Duration
	areas                                                                []string
} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return struct {
		host, username, from, fromName, portalURL, location, area, checkTime string
		port, maxAtt                                                         int
		delay                                                                time.Duration
		areas                                                                []string
	}{
		host: s.host, port: s.port, username: s.username, from: s.from, fromName: s.fromName,
		portalURL: s.portalURL, location: s.location, area: s.area, checkTime: s.checkTime,
		maxAtt: s.maxAtt, delay: s.delay, areas: append([]string(nil), s.areas...),
	}
}

// RecipientList returns active recipient emails from storage.
func (s *Sender) RecipientList() ([]string, error) {
	rs, err := s.store.LoadRecipients()
	if err != nil {
		return nil, err
	}
	return storage.ActiveEmails(rs), nil
}

// SendShutdownAlerts queues and delivers a single combined alert email to all
// active recipients, covering one or more locations with listed shutdowns.
func (s *Sender) SendShutdownAlerts(dateISO, dateLabel string, alerts []LocationAlert) (int, int, error) {
	recipients, err := s.RecipientList()
	if err != nil {
		return 0, 0, fmt.Errorf("load recipients: %w", err)
	}
	if len(recipients) == 0 || len(alerts) == 0 {
		return 0, 0, nil
	}

	snap := s.snapshot()
	sentAt := time.Now().In(istZone).Format(emailTimeFormat)

	view := alertData{
		Date:      dateLabel,
		PortalURL: snap.portalURL,
		SentAt:    sentAt,
	}
	for _, a := range alerts {
		loc := a.Location
		title := loc.Title()
		label := loc.Label()
		if label == "" {
			label = title
		}
		lv := alertLocation{
			Name:    title,
			Area:    loc.Area,
			Label:   label,
			Summary: a.Message,
		}
		for _, o := range a.Outages {
			lv.Outages = append(lv.Outages, alertOutage{
				Date:  formatOutageDate(o.Date),
				Time:  formatOutageTime(o),
				Place: outagePlace(o),
				Areas: stringOr(o.Location, "—"),
				Work:  outageWork(o),
			})
		}
		view.Locations = append(view.Locations, lv)
	}

	var subject, areaLabel string
	if len(alerts) == 1 {
		loc := alerts[0].Location
		areaLabel = loc.Area
		view.Headline = fmt.Sprintf("Scheduled power cut in %s", loc.Area)
		view.Intro = fmt.Sprintf("A planned power shutdown is listed for %s. Details from the public TNPDCL outage feed are below.", loc.Area)
		view.Preheader = fmt.Sprintf("Power shutdown listed for %s — %s.", loc.Area, dateLabel)
		subject = fmt.Sprintf("⚡ EB Shutdown Notice — %s — %s", loc.Area, dateLabel)
	} else {
		areaLabel = fmt.Sprintf("%d locations", len(alerts))
		view.Headline = fmt.Sprintf("Scheduled power cuts in %d locations", len(alerts))
		view.Intro = "Planned power shutdowns are listed for several of your watched locations. Details are below."
		view.Preheader = fmt.Sprintf("Power shutdowns listed for %d watched locations — %s.", len(alerts), dateLabel)
		subject = fmt.Sprintf("⚡ EB Shutdown Notice — %d locations — %s", len(alerts), dateLabel)
	}

	htmlBody := renderAlertHTML(view)
	textBody := renderAlertText(view)
	if htmlBody == "" {
		// Template failure: never drop the alert — fall back to plain text.
		htmlBody = textBody
	}

	sent, failed := s.deliverToAll(recipients, dateISO, areaLabel, subject, htmlBody, textBody)
	return sent, failed, nil
}

// deliverToAll enqueues and directly delivers one email per recipient,
// marking each queue entry delivered/failed so the retry worker never
// duplicates a successful send. It returns (sent, failed).
func (s *Sender) deliverToAll(recipients []string, date, area, subject, htmlBody, textBody string) (int, int) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()

	s.mu.RLock()
	maxAtt := s.maxAtt
	s.mu.RUnlock()
	if maxAtt <= 0 {
		maxAtt = 5
	}
	now := time.Now().UTC()

	sent, failed := 0, 0
	for _, to := range recipients {
		q := storage.QueueEntry{
			ID:          storage.GenID(),
			Date:        date,
			Area:        area,
			To:          []string{to},
			Subject:     subject,
			Body:        htmlBody,
			TextBody:    textBody,
			Attempts:    0,
			MaxAttempts: maxAtt,
			LastError:   "",
			CreatedAt:   now.Format(time.RFC3339),
			NextRetry:   now.Format(time.RFC3339),
			Done:        false,
			Status:      "pending",
		}
		if err := s.store.Enqueue(q); err != nil {
			s.log.Printf("failed to enqueue email to %s: %v", to, err)
			failed++
			continue
		}
		if err := s.deliver(&q); err != nil {
			s.log.Printf("email to %s failed: %v", to, err)
			s.markFailed(q.ID, err)
			failed++
		} else {
			s.markDelivered(q.ID)
			sent++
		}
	}
	return sent, failed
}

// SendTest queues and delivers a test email to all active recipients.
func (s *Sender) SendTest() (int, int, error) {
	recipients, err := s.RecipientList()
	if err != nil {
		return 0, 0, fmt.Errorf("load recipients: %w", err)
	}
	if len(recipients) == 0 {
		return 0, 0, nil
	}

	snap := s.snapshot()
	areas := "your watched locations"
	if len(snap.areas) > 0 {
		areas = strings.Join(snap.areas, ", ")
	}
	location := snap.location
	if location == "" {
		location = areas
	}
	checkTime := snap.checkTime
	if checkTime == "" {
		checkTime = "06:00"
	}
	view := testData{
		Preheader: "Test email — your EB Shutdown Notifier is ready to send alerts.",
		Areas:     areas,
		Location:  location,
		PortalURL: snap.portalURL,
		CheckTime: checkTime,
		SentAt:    time.Now().In(istZone).Format(emailTimeFormat),
	}
	htmlBody := renderTestHTML(view)
	textBody := renderTestText(view)
	if htmlBody == "" {
		htmlBody = textBody
	}

	subject := "EB Shutdown Notifier — Test Email"
	date := time.Now().In(istZone).Format("2006-01-02")
	sent, failed := s.deliverToAll(recipients, date, "Test", subject, htmlBody, textBody)
	return sent, failed, nil
}

// markDelivered records a successful direct send in the persistent queue so
// the retry worker never sends the same email twice. Callers hold queueMu.
func (s *Sender) markDelivered(id string) {
	if err := s.store.UpdateQueueEntry(id, func(e *storage.QueueEntry) {
		e.Attempts = 1
		e.Done = true
		e.Status = "delivered"
		e.LastError = ""
	}); err != nil {
		s.log.Printf("failed to mark queue entry %s delivered: %v", id, err)
	}
}

// markFailed records a failed direct send. The entry stays pending for the
// retry worker (with a backoff) until max attempts are exhausted. Callers
// hold queueMu.
func (s *Sender) markFailed(id string, sendErr error) {
	s.mu.RLock()
	delay := s.delay
	if delay <= 0 {
		delay = 30 * time.Second
	}
	s.mu.RUnlock()
	if err := s.store.UpdateQueueEntry(id, func(e *storage.QueueEntry) {
		e.Attempts = 1
		e.LastError = sendErr.Error()
		if e.MaxAttempts <= 1 {
			e.Done = true
			e.Status = "failed"
			return
		}
		e.NextRetry = time.Now().UTC().Add(delay).Format(time.RFC3339)
	}); err != nil {
		s.log.Printf("failed to update queue entry %s: %v", id, err)
	}
}

// ProcessQueue retries all pending queue entries whose next_retry has arrived.
func (s *Sender) ProcessQueue() (int, int, error) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()

	qs, err := s.store.LoadQueue()
	if err != nil {
		return 0, 0, err
	}
	s.mu.RLock()
	delay := s.delay
	s.mu.RUnlock()
	if delay <= 0 {
		delay = 30 * time.Second
	}

	now := time.Now().UTC()
	sent, failed := 0, 0
	changed := false

	for i := range qs {
		q := &qs[i]
		if q.Done || q.Status != "pending" {
			continue
		}
		next, _ := time.Parse(time.RFC3339, q.NextRetry)
		if now.Before(next) {
			continue
		}
		q.Attempts++
		err := s.deliver(q)
		if err == nil {
			q.Done = true
			q.Status = "delivered"
			q.LastError = ""
			sent++
		} else {
			q.LastError = err.Error()
			if q.Attempts >= q.MaxAttempts {
				q.Done = true
				q.Status = "failed"
				failed++
			} else {
				// exponential backoff: delay * 2^(attempts-1)
				backoff := delay * time.Duration(1<<(q.Attempts-1))
				q.NextRetry = now.Add(backoff).UTC().Format(time.RFC3339)
			}
		}
		changed = true
	}
	if changed {
		if err := s.store.SaveQueue(qs); err != nil {
			return sent, failed, fmt.Errorf("save queue: %w", err)
		}
	}
	return sent, failed, nil
}

// deliver performs a single SMTP send attempt.
func (s *Sender) deliver(q *storage.QueueEntry) error {
	s.mu.RLock()
	host, port, username, password := s.host, s.port, s.username, s.password
	from, fromName := s.from, s.fromName
	s.mu.RUnlock()

	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	auth := smtp.PlainAuth("", username, password, host)

	tlsConfig := &tls.Config{ServerName: host}

	client, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer client.Close()

	// Gmail (and most providers) require STARTTLS before AUTH on port 587.
	if err := client.StartTLS(tlsConfig); err != nil {
		return fmt.Errorf("starttls: %w", err)
	}

	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("smtp auth: %w", err)
	}

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("mail from: %w", err)
	}
	for _, to := range q.To {
		if err := client.Rcpt(to); err != nil {
			return fmt.Errorf("rcpt to %s: %w", to, err)
		}
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	msg := buildMessage(fromName, from, q.To, q.Subject, q.Body, q.TextBody)
	if _, err := w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("close data: %w", err)
	}
	return client.Quit()
}

// ---- Formatting helpers for outage details ----

func formatOutageDate(iso string) string {
	if t, err := time.Parse("2006-01-02", iso); err == nil {
		return t.Format("02 Jan 2006")
	}
	return iso
}

func formatOutageTime(o storage.Outage) string {
	switch {
	case o.FromTime != "" && o.ToTime != "":
		return o.FromTime + " – " + o.ToTime
	case o.FromTime != "":
		return "from " + o.FromTime
	case o.ToTime != "":
		return "until " + o.ToTime
	default:
		return ""
	}
}

func outagePlace(o storage.Outage) string {
	var parts []string
	if o.Town != "" {
		parts = append(parts, o.Town)
	}
	if o.Section != "" {
		parts = append(parts, o.Section+" section")
	} else if o.Substation != "" {
		parts = append(parts, o.Substation)
	}
	return strings.Join(parts, " · ")
}

func outageWork(o storage.Outage) string {
	if o.WorkType != "" {
		return o.WorkType
	}
	if o.Feeder != "" {
		return o.Feeder
	}
	return ""
}

func stringOr(s, fallback string) string {
	if strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}

// buildMessage builds an RFC 5322 message. When htmlBody is a full HTML
// document it produces a multipart/alternative message with HTML and a
// plain-text fallback. Legacy plain-text queue entries are sent as a single
// text/plain part.
func buildMessage(fromName, from string, to []string, subject, htmlBody, textBody string) string {
	var b strings.Builder
	b.WriteString("From: " + formatAddress(fromName, from) + "\r\n")
	b.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
	b.WriteString("Subject: " + encodeHeader(subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + randomToken(12) + "@eb-shutdown-notifier.local>\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("X-Mailer: EB-Shutdown-Notifier/3.0\r\n")

	isHTML := strings.Contains(strings.ToLower(htmlBody), "<html")

	if !isHTML {
		// Legacy plain-text entry (queued before the HTML template existed).
		b.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n")
		b.WriteString("\r\n")
		b.WriteString(base64Wrap(htmlBody))
		b.WriteString("\r\n")
		return b.String()
	}

	if strings.TrimSpace(textBody) == "" {
		textBody = stripHTML(htmlBody)
	}
	boundary := "ebn-" + randomToken(12)
	b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n")
	b.WriteString("\r\n")

	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("\r\n")
	b.WriteString(base64Wrap(textBody))
	b.WriteString("\r\n")

	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("\r\n")
	b.WriteString(base64Wrap(htmlBody))
	b.WriteString("\r\n")

	b.WriteString("--" + boundary + "--\r\n")
	return b.String()
}

// base64Wrap encodes s as base64 wrapped at 76 characters per line (CRLF).
func base64Wrap(s string) string {
	enc := base64.StdEncoding.EncodeToString([]byte(s))
	var b strings.Builder
	for len(enc) > 76 {
		b.WriteString(enc[:76])
		b.WriteString("\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc)
	return b.String()
}

// encodeHeader RFC 2047-encodes a header value only when it contains non-ASCII.
func encodeHeader(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] > 126 {
			return mime.BEncoding.Encode("utf-8", s)
		}
	}
	return s
}

func formatAddress(name, addr string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return addr
	}
	return encodeHeader(name) + " <" + addr + ">"
}

func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

var tagRE = regexp.MustCompile(`(?s)<[^>]*>`)

// stripHTML produces a rough plain-text fallback from HTML.
func stripHTML(s string) string {
	out := tagRE.ReplaceAllString(s, " ")
	out = html.UnescapeString(out)
	return strings.Join(strings.Fields(out), " ")
}
