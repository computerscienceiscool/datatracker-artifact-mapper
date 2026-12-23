package upload

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func datePlan(t *testing.T, base string, date any, include bool) string {
	t.Helper()
	o, p := fixture(t, base)
	raw, err := os.ReadFile(p.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if json.Unmarshal(raw, &meta) != nil {
		t.Fatal("fixture JSON")
	}
	if include {
		meta["date"] = date
	}
	raw, _ = json.Marshal(meta)
	if err = os.WriteFile(p.Manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	p, err = planner.Build(planner.Options{Manifest: p.Manifest, ArtifactDir: p.ArtifactRoot, Artifact: "pdf", Kind: "slides", Meeting: p.Target.Meeting, Session: p.Target.Session, BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	path, _, err := planner.WriteFiles(p, filepath.Join(filepath.Dir(o.Plan), "date-plan"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDateComparison(t *testing.T) {
	cases := []struct {
		name                      string
		date                      any
		include                   bool
		mode, zone, start, status string
		wantError                 bool
	}{
		{name: "UTC midnight converts to prior local day", date: "2026-12-03", include: true, status: "match"},
		{name: "mismatch", date: "2026-12-04", include: true, status: "mismatch"},
		{name: "missing", status: "missing-source-date"},
		{name: "empty", date: "", include: true, status: "missing-source-date"},
		{name: "null", include: true, status: "missing-source-date"},
		{name: "nonstring", date: 20261203, include: true, status: "invalid-source-date"},
		{name: "invalid calendar day", date: "2026-02-30", include: true, status: "invalid-source-date"},
		{name: "timestamp is not source date", date: "2026-12-03T00:00:00Z", include: true, status: "invalid-source-date"},
		{name: "unpadded date", date: "2026-1-03", include: true, status: "invalid-source-date"},
		{name: "summer timezone", date: "2026-07-03", include: true, zone: "America/Los_Angeles", start: "2026-07-04T06:30:00Z", status: "match"},
		{name: "UTC meeting", date: "2026-12-04", include: true, zone: "UTC", status: "match"},
		{name: "explicit positive offset", date: "2026-12-04", include: true, zone: "Asia/Tokyo", status: "match"},
		{name: "base schedule included by official agenda", date: "2026-12-03", include: true, mode: "base", status: "match"},
		{name: "not on official agenda", date: "2026-12-03", include: true, mode: "absent", status: "unresolved-schedule"},
		{name: "no selected schedule", date: "2026-12-03", include: true, mode: "no-schedule", status: "unresolved-schedule"},
		{name: "multiple official entries", date: "2026-12-03", include: true, mode: "duplicate", status: "ambiguous-schedule"},
		{name: "invalid timezone", date: "2026-12-03", include: true, zone: "Unknown/JJ", status: "unresolved-timezone"},
		{name: "missing timezone", date: "2026-12-03", include: true, mode: "no-zone", status: "unresolved-timezone"},
		{name: "host-local timezone refused", date: "2026-12-03", include: true, zone: "Local", status: "unresolved-timezone"},
		{name: "wrong meeting", date: "2026-12-03", include: true, mode: "wrong-meeting", wantError: true},
		{name: "session ID mismatch", date: "2026-12-03", include: true, mode: "wrong-session", wantError: true},
		{name: "external resource refused", date: "2026-12-03", include: true, mode: "external", wantError: true},
		{name: "agenda wrong meeting", date: "2026-12-03", include: true, mode: "wrong-agenda", wantError: true},
		{name: "agenda session URI mismatch", date: "2026-12-03", include: true, mode: "wrong-uri", wantError: true},
		{name: "assignment not attached", date: "2026-12-03", include: true, mode: "unattached", wantError: true},
		{name: "assignment session mismatch", date: "2026-12-03", include: true, mode: "wrong-assignment", wantError: true},
		{name: "timeslot meeting mismatch", date: "2026-12-03", include: true, mode: "wrong-slot-meeting", wantError: true},
		{name: "schedule changes during read", date: "2026-12-03", include: true, mode: "changed", wantError: true},
		{name: "agenda unqualified timestamp", date: "2026-12-03", include: true, mode: "no-offset", wantError: true},
		{name: "redirect refused", date: "2026-12-03", include: true, mode: "redirect", wantError: true},
		{name: "permission refused", date: "2026-12-03", include: true, mode: "forbidden", wantError: true},
		{name: "malformed JSON", date: "2026-12-03", include: true, mode: "bad-json", wantError: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			count := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count++
				if r.Method != "GET" {
					t.Error("date check attempted mutation")
					w.WriteHeader(405)
					return
				}
				if r.Header.Get("Cookie") != "" {
					t.Error("anonymous date check sent a cookie")
				}
				if r.Header.Get("Cache-Control") != "no-cache" {
					t.Error("missing fresh-read request")
				}
				if c.mode == "redirect" {
					http.Redirect(w, r, "/unexpected", 302)
					return
				}
				if c.mode == "forbidden" {
					w.WriteHeader(403)
					return
				}
				if c.mode == "bad-json" {
					w.Write([]byte("not JSON"))
					return
				}
				var data any
				start := c.start
				if start == "" {
					start = "2026-12-04T01:00:00Z"
				}
				switch r.URL.Path {
				case "/api/v1/meeting/session/41/":
					id := 41
					if c.mode == "wrong-session" {
						id = 42
					}
					meeting := "/api/v1/meeting/meeting/2/"
					if c.mode == "external" {
						meeting = "https://example.test/meeting/2/"
					}
					assignments := []string{"/api/v1/meeting/schedtimesessassignment/5/"}
					if c.mode == "unattached" {
						assignments = nil
					}
					data = map[string]any{"id": id, "meeting": meeting, "assignments": assignments}
				case "/api/v1/meeting/meeting/2/":
					zone := c.zone
					if zone == "" {
						zone = "America/Los_Angeles"
					}
					if c.mode == "no-zone" {
						zone = ""
					}
					number := "990"
					if c.mode == "wrong-meeting" {
						number = "991"
					}
					var schedule any = "/api/v1/meeting/schedule/3/"
					if c.mode == "no-schedule" {
						schedule = nil
					}
					data = map[string]any{"number": number, "time_zone": zone, "schedule": schedule, "date": "2026-11-30"}
				case "/meeting/990/agenda.json":
					uri := "/api/v1/meeting/session/41/"
					if c.mode == "wrong-uri" {
						uri = "/api/v1/meeting/session/42/"
					}
					if c.mode == "no-offset" {
						start = "2026-12-04T01:00:00"
					}
					row := map[string]any{"objtype": "session", "id": 5, "session_id": 41, "session_res_uri": uri, "start": start}
					rows := []any{map[string]any{"objtype": "parent", "id": 41}, row}
					if c.mode == "absent" {
						rows = rows[:1]
					}
					if c.mode == "duplicate" {
						rows = append(rows, row)
					}
					key := "990"
					if c.mode == "wrong-agenda" {
						key = "991"
					}
					data = map[string]any{key: rows}
				case "/api/v1/meeting/schedtimesessassignment/5/":
					session := "/api/v1/meeting/session/41/"
					if c.mode == "wrong-assignment" {
						session = "/api/v1/meeting/session/42/"
					}
					schedule := "/api/v1/meeting/schedule/3/"
					if c.mode == "base" {
						schedule = "/api/v1/meeting/schedule/4/"
					}
					data = map[string]any{"id": 5, "session": session, "timeslot": "/api/v1/meeting/timeslot/6/", "schedule": schedule}
				case "/api/v1/meeting/timeslot/6/":
					meeting := "/api/v1/meeting/meeting/2/"
					if c.mode == "wrong-slot-meeting" {
						meeting = "/api/v1/meeting/meeting/9/"
					}
					if c.mode == "changed" {
						start = "2026-12-05T01:00:00Z"
					}
					data = map[string]any{"meeting": meeting, "time": start}
				default:
					t.Error("unexpected GET", r.URL.Path)
					w.WriteHeader(404)
					return
				}
				json.NewEncoder(w).Encode(data)
			}))
			defer server.Close()
			path := datePlan(t, server.URL, c.date, c.include)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			result, err := CheckDate(path)
			if (err != nil) != c.wantError {
				t.Fatalf("result=%+v error=%v", result, err)
			}
			if !c.wantError && result.Status != c.status {
				t.Fatalf("result=%+v expected=%s", result, c.status)
			}
			if result.Status == "match" && (result.SessionDate != result.SourceDate || result.AssignmentID != "5" || result.StartUTC == "" || result.StartLocal == "" || count != 5) {
				t.Fatalf("incomplete comparison %+v GETs=%d", result, count)
			}
			if err == nil && (result.Status == "missing-source-date" || result.Status == "invalid-source-date") {
				if count != 0 {
					t.Fatal("invalid/missing date made network requests")
				}
			}
			after, _ := os.ReadFile(path)
			if string(before) != string(after) {
				t.Fatal("plan modified")
			}
		})
	}
}

func TestDateCheckRejectsChangedSourceBeforeRequests(t *testing.T) {
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count++; w.WriteHeader(500) }))
	defer server.Close()
	path := datePlan(t, server.URL, "2026-12-03", true)
	p, err := planner.ReadPlan(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p.Manifest)
	if err = os.WriteFile(p.Manifest, append(raw, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = CheckDate(path); err == nil || count != 0 {
		t.Fatal("changed source not refused before GET")
	}
}
