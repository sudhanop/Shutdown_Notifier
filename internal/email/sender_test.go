package email

import (
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"

	"shutdownnotifier/internal/storage"
)

func sampleAlertData() alertData {
	return alertData{
		Preheader: "Power shutdown listed for Hasthampatti — 23 Dec 2026.",
		Headline:  "Scheduled power cut in Hasthampatti",
		Intro:     "A planned power shutdown is listed for Hasthampatti. Details from the public TNPDCL outage feed are below.",
		Date:      "23 Dec 2026",
		PortalURL: "https://www.tnebltd.gov.in/outages/viewshutdown.xhtml",
		SentAt:    "23 Dec 2026, 06:00 am",
		Locations: []alertLocation{{
			Name:    "Home",
			Area:    "Hasthampatti",
			Label:   "Hasthampatti, Salem, Tamil Nadu",
			Summary: "Power shutdown listed for Hasthampatti on 23 Dec 2026 (10:00–15:00).",
			Outages: []alertOutage{{
				Date:  "23 Dec 2026",
				Time:  "10:00 – 15:00",
				Place: "Valapady · BELUR II section",
				Areas: "Hasthampatti <section 4>, Pulithikuttai",
				Work:  "SS and feeder Maintenance",
			}},
		}},
	}
}

func TestAlertEmailIsMultipartWithHTMLAndText(t *testing.T) {
	view := sampleAlertData()
	htmlBody := renderAlertHTML(view)
	if htmlBody == "" {
		t.Fatal("renderAlertHTML returned empty output")
	}
	for _, want := range []string{"Shutdown alert", "Scheduled power cut in Hasthampatti", "Home", "Hasthampatti", "10:00 – 15:00", "Verify on the official TNPDCL portal"} {
		if !strings.Contains(htmlBody, want) {
			t.Fatalf("HTML body missing %q", want)
		}
	}
	if !strings.Contains(htmlBody, "&lt;section 4&gt;") || strings.Contains(htmlBody, "<section 4>") {
		t.Fatal("HTML body did not escape the affected-areas field")
	}
	textBody := renderAlertText(view)
	for _, want := range []string{"EB SHUTDOWN NOTICE", "Hasthampatti", "10:00 – 15:00", "Affected areas: Hasthampatti <section 4>"} {
		if !strings.Contains(textBody, want) {
			t.Fatalf("text body missing %q:\n%s", want, textBody)
		}
	}

	msg := buildMessage(
		"EB Shutdown Notifier",
		"sender@example.com",
		[]string{"a@example.com", "b@example.com"},
		"⚡ EB Shutdown Notice — Hasthampatti — 23 Dec 2026",
		htmlBody,
		textBody,
	)

	parsed, err := mail.ReadMessage(strings.NewReader(msg))
	if err != nil {
		t.Fatalf("message does not parse: %v", err)
	}
	dec := new(mime.WordDecoder)
	subject, err := dec.DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("decode subject: %v", err)
	}
	if !strings.Contains(subject, "EB Shutdown Notice — Hasthampatti") {
		t.Fatalf("unexpected subject: %q", subject)
	}
	if got := parsed.Header.Get("To"); !strings.Contains(got, "a@example.com") || !strings.Contains(got, "b@example.com") {
		t.Fatalf("unexpected To header: %q", got)
	}
	if parsed.Header.Get("Date") == "" || parsed.Header.Get("Message-ID") == "" {
		t.Fatal("expected Date and Message-ID headers")
	}

	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("expected multipart/alternative, got %q (%v)", mediaType, err)
	}
	mr := multipart.NewReader(parsed.Body, params["boundary"])

	var parts []struct{ ct, body string }
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("next part: %v", err)
		}
		raw, _ := io.ReadAll(p)
		decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(string(raw), "\r\n", ""))
		if err != nil {
			t.Fatalf("base64 decode part %s: %v", p.Header.Get("Content-Type"), err)
		}
		parts = append(parts, struct{ ct, body string }{p.Header.Get("Content-Type"), string(decoded)})
	}
	if len(parts) != 2 {
		t.Fatalf("expected 2 MIME parts, got %d", len(parts))
	}
	if !strings.HasPrefix(parts[0].ct, "text/plain") || !strings.Contains(parts[0].body, "EB SHUTDOWN NOTICE") {
		t.Fatalf("first part should be plain text: %q", parts[0].ct)
	}
	if !strings.HasPrefix(parts[1].ct, "text/html") || !strings.Contains(parts[1].body, "<!DOCTYPE html>") {
		t.Fatalf("second part should be HTML: %q", parts[1].ct)
	}
}

func TestSendShutdownAlertsBuildsMultiLocationTemplate(t *testing.T) {
	view := sampleAlertData()
	view.Headline = "Scheduled power cuts in 2 locations"
	view.Locations = append(view.Locations, alertLocation{
		Name:    "Office",
		Area:    "Fairlands",
		Label:   "Fairlands, Salem, Tamil Nadu",
		Summary: "Power shutdown listed for Fairlands on 24 Dec 2026 (09:00–14:00).",
		Outages: []alertOutage{{Date: "24 Dec 2026", Time: "09:00 – 14:00", Place: "Salem · Fairlands", Areas: "Fairlands, Five Roads"}},
	})
	htmlBody := renderAlertHTML(view)
	for _, want := range []string{"Scheduled power cuts in 2 locations", "Hasthampatti", "Fairlands", "Five Roads", "24 Dec 2026"} {
		if !strings.Contains(htmlBody, want) {
			t.Fatalf("multi-location HTML missing %q", want)
		}
	}
	if text := renderAlertText(view); !strings.Contains(text, "Fairlands") || !strings.Contains(text, "Hasthampatti") {
		t.Fatal("multi-location text template missing a location")
	}
}

func TestTestEmailRenders(t *testing.T) {
	view := testData{
		Preheader: "Test email — your EB Shutdown Notifier is ready to send alerts.",
		Areas:     "Hasthampatti, Fairlands",
		Location:  "Hasthampatti, Salem, Tamil Nadu",
		PortalURL: "https://www.tnebltd.gov.in/outages/viewshutdown.xhtml",
		CheckTime: "06:00",
		SentAt:    "23 Dec 2026, 06:00 am",
	}
	htmlBody := renderTestHTML(view)
	if htmlBody == "" || !strings.Contains(htmlBody, "Test email") || !strings.Contains(htmlBody, "Hasthampatti, Fairlands") {
		t.Fatal("test HTML template failed to render")
	}
	if textBody := renderTestText(view); !strings.Contains(textBody, "configured correctly") {
		t.Fatal("test plain-text template failed to render")
	}
}

func TestOutageFormatting(t *testing.T) {
	o := storage.Outage{Date: "2026-12-23", Town: "Valapady", Section: "BELUR II", FromTime: "10:00", ToTime: "15:00", WorkType: "Maintenance"}
	if got := formatOutageDate(o.Date); got != "23 Dec 2026" {
		t.Errorf("formatOutageDate = %q", got)
	}
	if got := formatOutageTime(o); got != "10:00 – 15:00" {
		t.Errorf("formatOutageTime = %q", got)
	}
	if got := outagePlace(o); got != "Valapady · BELUR II section" {
		t.Errorf("outagePlace = %q", got)
	}
	if got := formatOutageTime(storage.Outage{}); got != "" {
		t.Errorf("empty time should be empty, got %q", got)
	}
}

func TestLegacyPlainTextMessage(t *testing.T) {
	msg := buildMessage("EB Shutdown Notifier", "sender@example.com", []string{"a@example.com"}, "Test", "plain body text", "")
	if !strings.Contains(msg, "Content-Type: text/plain") {
		t.Fatal("legacy plain-text entry should produce text/plain message")
	}
	if strings.Contains(msg, "multipart") {
		t.Fatal("legacy plain-text entry must not be multipart")
	}
}
