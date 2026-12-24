package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"shutdownnotifier/internal/storage"
)

func TestCheckFeedMatchingAndDates(t *testing.T) {
	now := time.Now().In(istZone)
	today := now.Format("02-01-2006")
	tomorrow := now.AddDate(0, 0, 1).Format("02-01-2006")
	yesterday := now.AddDate(0, 0, -1).Format("02-01-2006")

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if got := r.URL.Query().Get("district"); got != "Salem" {
			t.Errorf("expected district=Salem, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"data": []map[string]interface{}{
				{
					"date": today, "town": "Valapady", "location": "Athanoorpatty, Pulithikuttai",
					"substation": "BELUR SS", "fromTime": "10:00", "toTime": "15:00",
					"workType": "SS and feeder Maintenance", "section": "BELUR II", "district": "Salem",
				},
				{
					"date": tomorrow, "town": "Thoppur", "location": "Thoppur, Sekkarapatty",
					"fromTime": "10:00", "toTime": "15:00", "workType": "Monthly maintenance", "district": "Salem",
				},
				{
					"date": yesterday, "town": "Valapady", "location": "Athanoorpatty old outage",
					"fromTime": "09:00", "toTime": "12:00", "district": "Salem",
				},
			},
		})
	}))
	defer srv.Close()

	cfg := storage.Config{
		OutageFeedURL: srv.URL + "/api/v2/outages",
		Locations: []storage.Location{
			{ID: "home", Name: "Home", Area: "Hasthampatti", Keywords: []string{"Hasthambatti", "Mahendrapuri"}, District: "Salem", State: "Tamil Nadu", Active: true},
			{ID: "belur", Name: "Family", Area: "Athanoorpatty", District: "Salem", State: "Tamil Nadu", Active: true},
			{ID: "paused", Area: "Thoppur", District: "Salem", Active: false},
		},
	}

	s := New()
	results, err := s.Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 active results, got %d", len(results))
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected feed fetched once for the shared district, got %d calls", got)
	}

	home, belur := results[0], results[1]
	if home.Status != "none" {
		t.Errorf("Hasthampatti should not match Athanoorpatty: status=%q message=%q", home.Status, home.Message)
	}
	if belur.Status != "scheduled" {
		t.Fatalf("Athanoorpatty should be scheduled, got %q (%s)", belur.Status, belur.Message)
	}
	if len(belur.Outages) != 1 {
		t.Fatalf("past outage should be filtered out; got %d outages", len(belur.Outages))
	}
	o := belur.Outages[0]
	if o.Date != now.Format("2006-01-02") {
		t.Errorf("expected normalized ISO date %s, got %q", now.Format("2006-01-02"), o.Date)
	}
	if o.FromTime != "10:00" || o.ToTime != "15:00" || o.Town != "Valapady" {
		t.Errorf("unexpected outage fields: %+v", o)
	}
	if !strings.Contains(belur.Message, "10:00–15:00") {
		t.Errorf("message should include time range: %q", belur.Message)
	}
	if !strings.Contains(belur.Snippet, "Athanoorpatty") {
		t.Errorf("snippet should include matched location: %q", belur.Snippet)
	}
	if home.Date != now.Format("2006-01-02") || home.LocationID != "home" {
		t.Errorf("unexpected result metadata: %+v", home)
	}
}

// TestOfficeLocationMatchesPortalRow locks the office configuration to the
// first row shown on the official TNPDCL portal (HASTHAMPATTY feeder, Town
// East): the HASTHAMPATTY spelling and the listed localities must match.
func TestOfficeLocationMatchesPortalRow(t *testing.T) {
	now := time.Now().In(istZone)
	today := now.Format("02-01-2006")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": []map[string]interface{}{
				{
					"date": today, "town": "East", "substation": "HASTHAMPATTY SS", "feeder": "HASTHAMPATTY",
					"location": "Aathukaadu, ATC nagar, Housing board, Vasanthapuram, Mahendenrapuri, thirunagar, iterl road, Sri nagar, Jonson nagar, ramakrishna salai, vinvent, sankar nagar,TVS colony, collector bunglow",
					"workType": "feeder maintenance", "fromTime": "10:00", "toTime": "15:00", "district": "Salem",
				},
				{
					"date": today, "town": "Salem", "substation": "OTHER SS", "feeder": "OTHER FEEDER",
					"location": "Aathukaadu, Some other area",
					"workType": "maintenance", "fromTime": "09:00", "toTime": "12:00", "district": "Salem",
				},
			},
		})
	}))
	defer srv.Close()

	cfg := storage.DefaultConfig()
	cfg.OutageFeedURL = srv.URL + "/api/v2/outages"

	results, err := New().Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 active office location, got %d", len(results))
	}
	res := results[0]
	if res.Status != "scheduled" {
		t.Fatalf("office should match portal row, got status=%q message=%q", res.Status, res.Message)
	}
	if len(res.Outages) != 2 {
		t.Fatalf("expected both HASTHAMPATTY feeder and Aathukaadu locality rows, got %d outages", len(res.Outages))
	}
	o := res.Outages[0]
	if o.Substation != "HASTHAMPATTY SS" || o.Feeder != "HASTHAMPATTY" || o.FromTime != "10:00" || o.ToTime != "15:00" {
		t.Errorf("unexpected outage fields: %+v", o)
	}
	if !strings.Contains(res.Snippet, "HASTHAMPATTY") && !strings.Contains(res.Snippet, "East") {
		t.Errorf("snippet should mention matched row: %q", res.Snippet)
	}
}

func TestCheckMultipleLocationsAndDistrictFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("district") {
		case "Salem":
			_, _ = fmt.Fprintf(w, `{"data":[]}`)
		case "Erode":
			http.Error(w, "upstream down", http.StatusBadGateway)
		default:
			t.Errorf("unexpected district %q", r.URL.Query().Get("district"))
		}
	}))
	defer srv.Close()

	cfg := storage.Config{
		OutageFeedURL: srv.URL,
		Locations: []storage.Location{
			{ID: "a", Area: "Hasthampatti", District: "Salem", Active: true},
			{ID: "b", Area: "Perundurai", District: "Erode", Active: true},
		},
	}
	results, err := New().Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if results[0].Status != "none" {
		t.Errorf("Salem should be none, got %q (%s)", results[0].Status, results[0].Message)
	}
	if results[1].Status != "error" || !strings.Contains(results[1].Message, "HTTP 502") {
		t.Errorf("Erode should surface an error result, got %q (%s)", results[1].Status, results[1].Message)
	}
}

func TestCheckHTMLFallback(t *testing.T) {
	markup := `<html><body><h1>Planned power shutdown</h1><p>Power shutdown on 10:00 to 15:00 in Hasthampatti and nearby areas.</p></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(markup))
	}))
	defer srv.Close()

	cfg := storage.Config{
		OutageFeedURL: srv.URL,
		Locations: []storage.Location{
			{ID: "a", Area: "Hasthampatti", District: "Salem", Active: true},
			{ID: "b", Area: "Mettur", District: "Salem", Active: true},
		},
	}
	results, err := New().Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if results[0].Status != "scheduled" {
		t.Errorf("HTML page mentioning Hasthampatti + shutdown should be scheduled, got %q", results[0].Status)
	}
	if results[1].Status != "unknown" {
		t.Errorf("location not mentioned on a page with shutdown notices should be unknown, got %q", results[1].Status)
	}
	if !strings.Contains(results[0].Snippet, "Hasthampatti") {
		t.Errorf("expected snippet around Hasthampatti, got %q", results[0].Snippet)
	}
}

func TestCheckInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data": [ broken`))
	}))
	defer srv.Close()
	cfg := storage.Config{
		OutageFeedURL: srv.URL,
		Locations:     []storage.Location{{ID: "a", Area: "Hasthampatti", District: "Salem", Active: true}},
	}
	results, err := New().Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Check should return per-location errors, not a global error: %v", err)
	}
	if results[0].Status != "error" {
		t.Errorf("broken JSON should mark the location as error, got %q", results[0].Status)
	}
}

func TestNoActiveLocations(t *testing.T) {
	if _, err := New().Check(context.Background(), storage.Config{}); err == nil {
		t.Fatal("expected an error when no active locations are configured")
	}
}
