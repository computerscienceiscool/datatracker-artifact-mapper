package upload

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordingSubmitFixture struct {
	mu                           sync.Mutex
	mode                         string
	posts, gets                  int
	plan, source, marker, origin string
	options                      RecordingCreateOptions
}

func newRecordingSubmitFixture(t *testing.T, existingMatch bool) *recordingSubmitFixture {
	t.Helper()
	f := &recordingSubmitFixture{mode: "valid"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		c, e := r.Cookie("sessionid")
		if e != nil || c.Value != fakeSession {
			t.Error("wrong account cookie")
		}
		w.Header().Set("X-Datatracker-Is-Authenticated", "yes")
		if r.Method == "POST" {
			f.posts++
			if r.URL.Path != "/meeting/mcp-fictional/session/41/recordings" {
				t.Error("wrong POST route")
			}
			var a RecordingAttempt
			raw, e := os.ReadFile(f.marker)
			if e != nil || json.Unmarshal(raw, &a) != nil || !a.PostMayHaveOccurred || a.State != "uncertain" {
				t.Error("POST preceded durable attempt")
			}
			if e := r.ParseForm(); e != nil {
				t.Error(e)
			}
			if len(r.PostForm) != 3 || r.PostForm.Get("title") != "Fictional recording" || r.PostForm.Get("url") != f.origin+"/media/never-fetch.mp4" || r.PostForm.Get("csrfmiddlewaretoken") != recordingTestToken || r.Header.Get("Origin") != f.origin || r.Header.Get("Referer") != f.origin+r.URL.Path {
				t.Error("submitted wrong reviewed form")
			}
			if f.mode == "lost-response" {
				conn, _, e := w.(http.Hijacker).Hijack()
				if e != nil {
					t.Error(e)
				} else {
					_ = conn.Close()
				}
				return
			}
			if f.mode == "rejected" {
				w.WriteHeader(403)
				return
			}
			w.Header().Set("Location", "/must-not-follow")
			w.WriteHeader(302)
			return
		}
		if r.Method != "GET" {
			t.Error("unexpected mutation")
		}
		f.gets++
		if f.mode == "unavailable" && f.posts > 0 {
			w.WriteHeader(503)
			return
		}
		newCount := 0
		if (f.posts > 0 && f.mode != "rejected") || f.mode == "changed-state" {
			newCount = 1
		}
		if f.posts > 0 && f.mode == "ambiguous" {
			newCount = 2
		}
		var rows []map[string]any
		switch r.URL.Path {
		case profileRoute:
			name := "Fictional Alice"
			if f.mode == "changed-actor" {
				name = "Fictional Bob"
			}
			fmt.Fprintf(w, `<form method="post"><div><label>User name</label><p class="form-control-plaintext">fixture@example.test</p></div><input name="name" value="%s"></form>`, name)
			return
		case "/api/v1/person/person/":
			rows = []map[string]any{{"id": 7, "name": r.URL.Query().Get("name")}}
		case "/api/v1/meeting/session/":
			rows = []map[string]any{{"id": 41, "group": "/api/v1/group/group/3/", "meeting": "/api/v1/meeting/meeting/2/"}}
		case "/api/v1/meeting/meeting/":
			rows = []map[string]any{{"id": 2, "number": "mcp-fictional"}}
		case "/api/v1/group/group/":
			rows = []map[string]any{{"id": 3, "acronym": "cswg"}}
		case "/api/v1/meeting/sessionpresentation/":
			rows = []map[string]any{{"id": 11, "document": "/api/v1/doc/document/recording-old/", "session": "/api/v1/meeting/session/41/", "rev": "00"}}
			for i := 0; i < newCount; i++ {
				rows = append(rows, map[string]any{"id": 12 + i, "document": fmt.Sprintf("/api/v1/doc/document/recording-new%d/", i), "session": "/api/v1/meeting/session/41/", "rev": "00"})
			}
		case "/api/v1/doc/document/":
			name := r.URL.Query().Get("name")
			id, title, media := 21, "Earlier reference", "https://media.invalid/earlier.mp4"
			if name != "recording-old" {
				id = 22
				if name == "recording-new1" {
					id = 23
				}
				title = "Fictional recording"
				media = f.origin + "/media/never-fetch.mp4"
				if f.mode == "wrong-url" {
					media = "https://media.invalid/wrong.mp4"
				}
			}
			if existingMatch && name == "recording-old" {
				title = "Fictional recording"
				media = f.origin + "/media/never-fetch.mp4"
			}
			if f.posts > 0 && f.mode == "old-changed" && name == "recording-old" {
				title = "Changed old reference"
			}
			rows = []map[string]any{{"id": id, "name": name, "type": "/api/v1/name/doctypename/recording/", "group": "/api/v1/group/group/3/", "title": title, "rev": "00", "external_url": media}}
		case "/api/v1/doc/newrevisiondocevent/":
			actor := "/api/v1/person/person/7/"
			if f.mode == "wrong-event-actor" {
				actor = "/api/v1/person/person/8/"
			}
			eventTime := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339Nano)
			if f.mode == "old-event" {
				eventTime = "2001-01-01T00:00:00Z"
			}
			rows = []map[string]any{{"id": 31, "by": actor, "doc": "/api/v1/doc/document/" + r.URL.Query().Get("doc__name") + "/", "rev": "00", "type": "new_revision", "time": eventTime}}
		case "/doc/recording-new0/doc.json":
			state := "Active"
			if f.mode == "inactive" {
				state = "Deleted"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "recording-new0", "rev": "00", "state": state})
			return
		case "/meeting/mcp-fictional/session/41/recordings":
			if f.mode == "forbidden" {
				w.WriteHeader(403)
				return
			}
			fmt.Fprint(w, recordingTestForm())
			return
		default:
			t.Error("media request, redirect or unexpected route", r.URL.Path)
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": len(rows), "next": nil}, "objects": rows})
	}))
	t.Cleanup(server.Close)
	f.origin = server.URL
	target, source := recordingTargetFixture(t, server.URL)
	f.plan, f.source = target.Plan, source
	f.marker = filepath.Join(filepath.Dir(target.Plan), "recording-create-attempt.json")
	jar := filepath.Join(filepath.Dir(target.OutputDir), "cookies.txt")
	if e := os.WriteFile(jar, []byte("127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t"+fakeSession+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	_, path, _, e := PreflightRecording(RecordingPreflightOptions{Plan: target.Plan, OutputDir: target.OutputDir, CookieJar: jar})
	if e != nil {
		t.Fatal(e)
	}
	f.options = RecordingCreateOptions{Preflight: path, CookieJar: jar, Confirm: true}
	return f
}
func (f *recordingSubmitFixture) setMode(mode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mode = mode
}
func (f *recordingSubmitFixture) postCount() int { f.mu.Lock(); defer f.mu.Unlock(); return f.posts }

func TestRecordingCreateAndReadOnlyRecovery(t *testing.T) {
	for _, mode := range []string{"valid", "lost-response", "rejected", "ambiguous", "wrong-url", "wrong-event-actor", "old-event", "inactive", "old-changed", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			f := newRecordingSubmitFixture(t, false)
			f.setMode(mode)
			planBefore, _ := os.ReadFile(f.plan)
			result, err := CreateRecording(f.options)
			if mode == "valid" {
				if err != nil || !result.Verified {
					t.Fatalf("%+v %v", result, err)
				}
			} else {
				if err == nil || result.State != "uncertain" || result.AttemptPath == "" {
					t.Fatalf("unsafe result %+v %v", result, err)
				}
			}
			if f.postCount() != 1 {
				t.Fatal("POST was not exactly once")
			}
			if _, e := CreateRecording(f.options); e == nil {
				t.Fatal("repeated create accepted")
			}
			if f.postCount() != 1 {
				t.Fatal("repeated POST")
			}
			if mode == "unavailable" {
				f.setMode("valid")
			}
			recovered, e := ReconcileRecording(f.plan, f.options.CookieJar)
			want := mode == "valid" || mode == "lost-response" || mode == "unavailable"
			if (e == nil) != want || recovered.Verified != want {
				t.Fatalf("mode=%s %+v %v", mode, recovered, e)
			}
			if f.postCount() != 1 {
				t.Fatal("reconcile posted")
			}
			after, _ := os.ReadFile(f.plan)
			if !bytes.Equal(planBefore, after) {
				t.Fatal("offline plan mutated")
			}
			for _, path := range []string{result.AttemptPath, result.ReceiptPath, result.ReportPath} {
				raw, e := os.ReadFile(path)
				if e != nil {
					t.Fatal(e)
				}
				if bytes.Contains(raw, []byte(recordingTestToken)) || bytes.Contains(raw, []byte(fakeSession)) || bytes.Contains(raw, []byte(f.options.CookieJar)) {
					t.Fatal("secret leaked")
				}
				info, _ := os.Stat(path)
				if info.Mode().Perm() != 0600 {
					t.Fatal("nonprivate evidence")
				}
			}
			if mode == "valid" {
				f.setMode("ambiguous")
				changed, e := ReconcileRecording(f.plan, f.options.CookieJar)
				if e == nil || changed.Verified {
					t.Fatal("stale successful result retained as current")
				}
				var a RecordingAttempt
				raw, _ := os.ReadFile(result.AttemptPath)
				if json.Unmarshal(raw, &a) != nil || a.VerifiedOutcome == nil || a.Outcome.Classification == "verified" {
					t.Fatal("first verification lost")
				}
			}
		})
	}
}
func TestRecordingCreateRefusesChangedOrUnreviewedInput(t *testing.T) {
	for _, mode := range []string{"unconfirmed", "existing-match", "changed-actor", "changed-state", "forbidden", "source-change", "missing-proposed", "attempt-present", "concurrent-lock"} {
		t.Run(mode, func(t *testing.T) {
			f := newRecordingSubmitFixture(t, mode == "existing-match")
			switch mode {
			case "unconfirmed":
				f.options.Confirm = false
			case "source-change":
				file, e := os.OpenFile(f.source, os.O_APPEND|os.O_WRONLY, 0600)
				if e != nil {
					t.Fatal(e)
				}
				_, _ = file.WriteString(" ")
				_ = file.Close()
			case "missing-proposed":
				var r RecordingPreflightResult
				raw, _ := os.ReadFile(f.options.Preflight)
				if e := json.Unmarshal(raw, &r); e != nil {
					t.Fatal(e)
				}
				r.Proposed.Title = ""
				if e := saveMinutesState(f.options.Preflight, r, false); e != nil {
					t.Fatal(e)
				}
			case "attempt-present":
				if e := os.WriteFile(f.marker, []byte("partial durable attempt"), 0600); e != nil {
					t.Fatal(e)
				}
			case "concurrent-lock":
				lock, e := lockRecordingIntent(filepath.Dir(f.plan))
				if e != nil {
					t.Fatal(e)
				}
				defer lock.Close()
			default:
				f.setMode(mode)
			}
			if _, e := CreateRecording(f.options); e == nil {
				t.Fatal("unsafe creation allowed")
			}
			if f.postCount() != 0 {
				t.Fatal("refused operation posted")
			}
		})
	}
}
func TestRecordingReportDoesNotFollowSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "outside")
	report := filepath.Join(dir, "report")
	if e := os.WriteFile(outside, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, report); e != nil {
		t.Fatal(e)
	}
	if e := saveRecordingReport(report, []byte("replace")); e == nil {
		t.Fatal("accepted report symlink")
	}
	raw, _ := os.ReadFile(outside)
	if strings.TrimSpace(string(raw)) != "keep" {
		t.Fatal("overwrote another file")
	}
}
