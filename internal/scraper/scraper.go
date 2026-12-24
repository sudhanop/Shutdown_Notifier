package scraper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"shutdownnotifier/internal/storage"
)

// istZone is the fixed India Standard Time zone used for "today" and the
// display date, independent of tzdata in the runtime image.
var istZone = time.FixedZone("IST", 5*60*60+30*60)

// Scraper checks the watched locations against a public outage feed.
//
// The official TNPDCL lookup page (tnebltd.gov.in/outages/viewshutdown.xhtml)
// asks for an image CAPTCHA. This scraper never bypasses a CAPTCHA. Instead it
// reads a public, robots-allowed structured feed that republishes the planned
// outage list, and falls back to keyword scanning if that URL returns HTML.
type Scraper struct {
	client *http.Client
}

// New creates a scraper with a sensible HTTP timeout.
func New() *Scraper {
	return &Scraper{client: &http.Client{Timeout: 35 * time.Second}}
}

// feedResponse is the JSON envelope returned by the outage feed.
type feedResponse struct {
	Data []feedOutage `json:"data"`
}

// feedOutage is one entry from the public outage feed.
type feedOutage struct {
	Date        string `json:"date"`
	Town        string `json:"town"`
	Substation  string `json:"substation"`
	Feeder      string `json:"feeder"`
	Location    string `json:"location"`
	WorkType    string `json:"workType"`
	FromTime    string `json:"fromTime"`
	ToTime      string `json:"toTime"`
	Circle      string `json:"circle"`
	CircleName  string `json:"circleName"`
	District    string `json:"district"`
	Section     string `json:"section"`
	Division    string `json:"division"`
	Subdivision string `json:"subdivision"`
}

type fetchedDistrict struct {
	items []feedOutage
	html  string
	err   error
}

// Check fetches the outage feed once per district and evaluates every active
// location. Per-district fetch errors are returned as per-location "error"
// results so one bad location/district never blocks the others.
func (s *Scraper) Check(ctx context.Context, cfg storage.Config) ([]storage.LocationResult, error) {
	locs := cfg.ActiveLocations()
	if len(locs) == 0 {
		return nil, fmt.Errorf("no active locations configured")
	}

	now := time.Now().In(istZone)
	today := now.Format("2006-01-02")
	checkedAt := now.UTC().Format(time.RFC3339)

	cache := map[string]fetchedDistrict{}
	results := make([]storage.LocationResult, 0, len(locs))

	for _, loc := range locs {
		res := storage.LocationResult{
			LocationID: loc.ID,
			Name:       loc.Name,
			Area:       loc.Area,
			District:   loc.District,
			State:      loc.State,
			Date:       today,
			CheckedAt:  checkedAt,
		}

		key := strings.ToLower(strings.TrimSpace(loc.District))
		f, ok := cache[key]
		if !ok {
			f = s.fetchDistrict(ctx, cfg.OutageFeedURL, loc.District)
			cache[key] = f
		}

		switch {
		case f.err != nil:
			res.Status = "error"
			res.Message = fmt.Sprintf("Could not fetch the outage feed for %s district: %v", loc.District, f.err)
		case f.html != "":
			applyLegacyHTML(&res, f.html, loc)
		default:
			applyFeed(&res, f.items, loc, today)
		}
		results = append(results, res)
	}
	return results, nil
}

// fetchDistrict requests the feed filtered to one district and parses JSON.
// Non-JSON bodies (for custom HTML sources) are returned for keyword scanning.
func (s *Scraper) fetchDistrict(ctx context.Context, feedURL, district string) fetchedDistrict {
	endpoint, err := withDistrict(feedURL, district)
	if err != nil {
		return fetchedDistrict{err: fmt.Errorf("invalid feed URL: %w", err)}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fetchedDistrict{err: err}
	}
	req.Header.Set("User-Agent", "EB-Shutdown-Notifier/3.0 (+local monitoring app)")
	req.Header.Set("Accept", "application/json, text/html;q=0.9, */*;q=0.5")

	resp, err := s.client.Do(req)
	if err != nil {
		return fetchedDistrict{err: fmt.Errorf("request failed: %w", err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fetchedDistrict{err: fmt.Errorf("feed returned HTTP %d", resp.StatusCode)}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fetchedDistrict{err: fmt.Errorf("read feed body: %w", err)}
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		// JSON envelope: {"data":[...], ...}
		var env feedResponse
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Data != nil {
			return fetchedDistrict{items: env.Data}
		}
		var env2 struct {
			Data []feedOutage `json:"data"`
		}
		if err := json.Unmarshal(trimmed, &env2); err == nil && env2.Data != nil {
			return fetchedDistrict{items: env2.Data}
		}
		// Bare JSON array of outage entries.
		var arr []feedOutage
		if err := json.Unmarshal(trimmed, &arr); err == nil {
			return fetchedDistrict{items: arr}
		}
		return fetchedDistrict{err: fmt.Errorf("invalid JSON from outage feed")}
	}
	return fetchedDistrict{html: string(body)}
}

func withDistrict(feedURL, district string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(feedURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("not an http(s) URL")
	}
	q := u.Query()
	if strings.TrimSpace(district) != "" {
		q.Set("district", strings.TrimSpace(district))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// applyFeed matches feed entries against a location's terms and fills res.
func applyFeed(res *storage.LocationResult, items []feedOutage, loc storage.Location, today string) {
	terms := loc.Terms()
	var matched []storage.Outage

	for _, o := range items {
		date := normalizeFeedDate(o.Date)
		if iso, ok := parseISODate(date); ok && iso < today {
			continue // past outage, not relevant
		}
		if !matchesTerms(o, terms) {
			continue
		}
		matched = append(matched, storage.Outage{
			Date:       date,
			Town:       strings.TrimSpace(o.Town),
			Substation: strings.TrimSpace(o.Substation),
			Feeder:     strings.TrimSpace(o.Feeder),
			Location:   strings.TrimSpace(o.Location),
			WorkType:   strings.TrimSpace(o.WorkType),
			FromTime:   strings.TrimSpace(o.FromTime),
			ToTime:     strings.TrimSpace(o.ToTime),
			Circle:     firstNonEmpty(o.CircleName, o.Circle),
			District:   strings.TrimSpace(o.District),
			Section:    strings.TrimSpace(o.Section),
		})
	}

	if len(matched) == 0 {
		res.Status = "none"
		res.Message = fmt.Sprintf("No planned shutdown listed for %s (%s district) right now.", loc.Area, loc.District)
		return
	}

	res.Status = "scheduled"
	res.Outages = matched
	res.Snippet = buildSnippet(matched)

	first := matched[0]
	if len(matched) == 1 {
		res.Message = fmt.Sprintf("Power shutdown listed for %s on %s%s.", loc.Area, formatShortDate(first.Date), formatTimeSuffix(first))
	} else {
		res.Message = fmt.Sprintf("%d power shutdowns listed for %s — next on %s%s.", len(matched), loc.Area, formatShortDate(first.Date), formatTimeSuffix(first))
	}
}

func matchesTerms(o feedOutage, terms []string) bool {
	hay := strings.ToLower(strings.Join([]string{
		o.Location, o.Town, o.Section, o.Substation, o.Feeder,
		o.Division, o.Subdivision, o.WorkType,
	}, " "))
	for _, t := range terms {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && strings.Contains(hay, t) {
			return true
		}
	}
	return false
}

func buildSnippet(outages []storage.Outage) string {
	o := outages[0]
	var parts []string
	if o.Town != "" {
		parts = append(parts, o.Town)
	}
	if r := timeRange(o); r != "" {
		parts = append(parts, r)
	}
	if o.Location != "" {
		parts = append(parts, o.Location)
	} else if o.Section != "" {
		parts = append(parts, o.Section)
	}
	if o.WorkType != "" {
		parts = append(parts, o.WorkType)
	}
	s := strings.Join(parts, " · ")
	if len(outages) > 1 {
		s += fmt.Sprintf(" (+%d more)", len(outages)-1)
	}
	if len(s) > 360 {
		s = s[:360] + "…"
	}
	return s
}

func timeRange(o storage.Outage) string {
	switch {
	case o.FromTime != "" && o.ToTime != "":
		return o.FromTime + "–" + o.ToTime
	case o.FromTime != "":
		return o.FromTime
	case o.ToTime != "":
		return "until " + o.ToTime
	default:
		return ""
	}
}

func formatTimeSuffix(o storage.Outage) string {
	if r := timeRange(o); r != "" {
		return " (" + r + ")"
	}
	return ""
}

func formatShortDate(iso string) string {
	if t, err := time.Parse("2006-01-02", iso); err == nil {
		return t.Format("02 Jan 2006")
	}
	return iso
}

func normalizeFeedDate(raw string) string {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"02-01-2006", "2006-01-02", "02/01/2006", "2-1-2006", "2/1/2006"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return raw
}

func parseISODate(s string) (string, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ---- HTML keyword fallback (for custom public HTML pages) ----

var shutdownKeywords = []string{
	"shutdown", "power cut", "powercut", "power-cut",
	"planned outage", "maintenance", "outage", "load shedding",
	"மின் தடை",
}

func applyLegacyHTML(res *storage.LocationResult, page string, loc storage.Location) {
	low := strings.ToLower(page)
	terms := loc.Terms()

	mentioned := false
	for _, t := range terms {
		if t != "" && strings.Contains(low, strings.ToLower(t)) {
			mentioned = true
			break
		}
	}
	hasShutdown := false
	for _, kw := range shutdownKeywords {
		if strings.Contains(low, kw) {
			hasShutdown = true
			break
		}
	}

	res.Snippet = extractSnippet(page, terms)
	switch {
	case mentioned && hasShutdown:
		res.Status = "scheduled"
		res.Message = fmt.Sprintf("The portal page mentions %s along with a shutdown/power-cut notice (checked %s).", loc.Area, res.Date)
	case mentioned:
		res.Status = "none"
		res.Message = fmt.Sprintf("The portal page mentions %s but lists no shutdown notice for %s.", loc.Area, res.Date)
	case hasShutdown:
		res.Status = "unknown"
		res.Message = fmt.Sprintf("The portal page lists shutdown notices, but none clearly mention %s.", loc.Area)
	default:
		res.Status = "none"
		res.Message = fmt.Sprintf("No shutdown notice found for %s on %s.", loc.Area, res.Date)
	}
}

func extractSnippet(page string, terms []string) string {
	low := strings.ToLower(page)
	idx := -1
	for _, t := range terms {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		if i := strings.Index(low, t); i != -1 {
			if idx == -1 || i < idx {
				idx = i
			}
		}
	}
	if idx == -1 {
		for _, kw := range shutdownKeywords {
			if i := strings.Index(low, kw); i != -1 {
				idx = i
				break
			}
		}
	}
	if idx == -1 {
		return ""
	}
	start := idx - 200
	if start < 0 {
		start = 0
	}
	end := idx + 500
	if end > len(page) {
		end = len(page)
	}
	frag := stripTags(page[start:end])
	frag = collapseWhitespace(html.UnescapeString(frag))
	if len(frag) > 500 {
		frag = frag[:500] + "…"
	}
	return frag
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string { return tagRe.ReplaceAllString(s, " ") }

var wsRe = regexp.MustCompile(`\s+`)

func collapseWhitespace(s string) string {
	return strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
}
