package upload

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/recording"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

func recordingTargetFixture(t *testing.T, origin string) (RecordingTargetOptions, string) {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(source, "intent.json")
	data, _ := json.Marshal(recording.Input{SchemaVersion: 1, Title: "Fictional recording", URL: origin + "/media/never-fetch.mp4", Target: planner.MappedTarget{BaseURL: origin, Group: "cswg", Meeting: "mcp-fictional", Session: "41"}})
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := recording.Build(path)
	if err != nil {
		t.Fatal(err)
	}
	plan, _, err := recording.WriteFiles(p, filepath.Join(root, "offline"))
	if err != nil {
		t.Fatal(err)
	}
	return RecordingTargetOptions{Plan: plan, OutputDir: filepath.Join(root, "checked")}, path
}

func TestRecordingTargetObservationsAndRefusals(t *testing.T) {
	modes := []string{"valid", "empty", "wrong-session", "wrong-meeting", "wrong-group", "missing-session", "duplicate-session", "forbidden", "redirect", "bad-json", "wrong-session-uri", "absolute-doc-uri", "duplicate-link", "missing-revision", "wrong-document-type", "missing-url", "missing-title", "missing-document-revision", "duplicate-document-id", "paginated", "missing-total", "oversized-total", "target-change", "links-change", "source-change"}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			var requests, sessionCalls, linkCalls atomic.Int32
			var source atomic.Value
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Error("not an anonymous GET")
				}
				if mode == "source-change" && requests.Load() == 1 {
					path := source.Load().(string)
					f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
					if err != nil {
						t.Error(err)
						return
					}
					_, _ = f.WriteString(" ")
					_ = f.Close()
				}
				if mode == "forbidden" {
					w.WriteHeader(403)
					return
				}
				if mode == "redirect" {
					http.Redirect(w, r, "/must-not-follow", 302)
					return
				}
				if mode == "bad-json" {
					_, _ = w.Write([]byte("not JSON"))
					return
				}
				var rows []map[string]any
				switch r.URL.Path {
				case "/api/v1/meeting/session/":
					call := sessionCalls.Add(1)
					group := "/api/v1/group/group/3/"
					if mode == "target-change" && call > 1 {
						group = "/api/v1/group/group/9/"
					}
					id := 41
					if mode == "wrong-session" {
						id = 42
					}
					rows = []map[string]any{{"id": id, "group": group, "meeting": "/api/v1/meeting/meeting/2/"}}
					if mode == "missing-session" {
						rows = []map[string]any{}
					}
					if mode == "duplicate-session" {
						rows = append(rows, rows[0])
					}
				case "/api/v1/meeting/meeting/":
					number := "mcp-fictional"
					if mode == "wrong-meeting" {
						number = "other"
					}
					rows = []map[string]any{{"id": 2, "number": number}}
				case "/api/v1/group/group/":
					group := "cswg"
					if mode == "wrong-group" {
						group = "other"
					}
					rows = []map[string]any{{"id": 3, "acronym": group}}
				case "/api/v1/meeting/sessionpresentation/":
					call := linkCalls.Add(1)
					if r.URL.Query().Get("session") != "41" || r.URL.Query().Get("document__type") != "recording" {
						t.Error("wrong recording filter")
					}
					rows = []map[string]any{
						{"id": 11, "session": "/api/v1/meeting/session/41/", "document": "/api/v1/doc/document/recording-own/", "rev": "00"},
						{"id": 12, "session": "/api/v1/meeting/session/41/", "document": "/api/v1/doc/document/recording-foreign/", "rev": nil},
					}
					if mode == "empty" {
						rows = []map[string]any{}
					}
					if mode == "wrong-session-uri" {
						rows[0]["session"] = "/api/v1/meeting/session/42/"
					}
					if mode == "absolute-doc-uri" {
						rows[0]["document"] = "https://remote.invalid/recording-own/"
					}
					if mode == "duplicate-link" {
						rows = append(rows, rows[0])
					}
					if mode == "missing-revision" {
						delete(rows[0], "rev")
					}
					if mode == "links-change" && call > 1 {
						rows = rows[:1]
					}
				case "/api/v1/doc/document/":
					name := r.URL.Query().Get("name")
					id, group := 21, "/api/v1/group/group/3/"
					if name == "recording-foreign" {
						id, group = 22, "/api/v1/group/group/9/"
					}
					if mode == "duplicate-document-id" {
						id = 21
					}
					row := map[string]any{"id": id, "name": name, "type": "/api/v1/name/doctypename/recording/", "group": group, "title": "![image](https://remote.invalid/x) <script>x</script>", "rev": "00", "external_url": "https://remote.invalid/never-fetch.mp4"}
					if mode == "wrong-document-type" {
						row["type"] = "/api/v1/name/doctypename/slides/"
					}
					if mode == "missing-url" {
						delete(row, "external_url")
					}
					if mode == "missing-title" {
						delete(row, "title")
					}
					if mode == "missing-document-revision" {
						delete(row, "rev")
					}
					rows = []map[string]any{row}
				default:
					t.Error("unexpected path, redirect or media request", r.URL.Path)
					w.WriteHeader(500)
					return
				}
				meta := map[string]any{"total_count": len(rows), "next": nil}
				if r.URL.Path == "/api/v1/meeting/sessionpresentation/" {
					if mode == "paginated" {
						meta["next"] = "https://remote.invalid/page2"
					}
					if mode == "missing-total" {
						delete(meta, "total_count")
					}
					if mode == "oversized-total" {
						meta["total_count"] = 101
					}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"meta": meta, "objects": rows})
			}))
			defer server.Close()
			options, path := recordingTargetFixture(t, server.URL)
			source.Store(path)
			before, _ := os.ReadFile(options.Plan)
			r, saved, report, err := CheckRecordingTarget(options)
			if mode != "valid" && mode != "empty" {
				if err == nil {
					t.Fatal("incompatible observation accepted")
				}
				if _, err := os.Stat(options.OutputDir); !os.IsNotExist(err) {
					t.Fatal("failure left success output")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !r.TargetVerifiedOnline || !r.RecordingsComplete || r.Authenticated || r.ActorVerified || r.PermissionsChecked || r.LifecycleChecked || r.MediaVerified || r.TeamApprovalVerified || r.ServerMutationAttempted || r.CreationImplemented || r.EligibleForSubmission || r.SnapshotAtomic {
				t.Fatal("GET observation inferred authority or atomicity")
			}
			if r.Observed.GroupID != "3" || r.Observed.MeetingID != "2" || r.Observed.SessionID != "41" {
				t.Fatal("wrong observed identities")
			}
			if mode == "empty" {
				if len(r.Recordings) != 0 || r.Recordings == nil {
					t.Fatal("empty observation not explicit")
				}
			} else {
				if len(r.Recordings) != 2 || !r.Recordings[0].OwnedByTargetGroup || r.Recordings[1].OwnedByTargetGroup || r.Recordings[1].OwnerGroupID != "9" || r.Recordings[1].AssociationRevision != nil {
					t.Fatal("association, foreign ownership or null revision lost")
				}
			}
			after, _ := os.ReadFile(options.Plan)
			if !bytes.Equal(before, after) {
				t.Fatal("offline plan changed")
			}
			for _, file := range []string{saved, report} {
				info, err := os.Stat(file)
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatal("output not private", err)
				}
			}
			raw, _ := os.ReadFile(report)
			var html bytes.Buffer
			if err := goldmark.New(goldmark.WithExtensions(extension.GFM)).Convert(raw, &html); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(html.String(), "<img") || strings.Contains(html.String(), "<script") {
				t.Fatal("remote metadata became active report content")
			}
		})
	}
}

func TestRecordingTargetRefusesChangedPlanAndOutputBeforeNetwork(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	defer server.Close()
	options, source := recordingTargetFixture(t, server.URL)
	if err := os.Mkdir(options.OutputDir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := CheckRecordingTarget(options); err == nil {
		t.Fatal("existing output accepted")
	}
	options.OutputDir = filepath.Join(filepath.Dir(options.Plan), "nested")
	if _, _, _, err := CheckRecordingTarget(options); err == nil {
		t.Fatal("output inside offline plan directory accepted")
	}
	options.OutputDir = filepath.Join(filepath.Dir(filepath.Dir(options.Plan)), "check2")
	f, err := os.OpenFile(source, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(" ")
	_ = f.Close()
	if _, _, _, err := CheckRecordingTarget(options); err == nil {
		t.Fatal("changed source accepted")
	}
	if calls.Load() != 0 {
		t.Fatal("invalid local state contacted API")
	}
}
