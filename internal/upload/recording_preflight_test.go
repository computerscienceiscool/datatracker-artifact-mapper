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
	"sync/atomic"
	"testing"
)

const recordingTestToken = "abcdefghijklmnopqrstuvwxyzABCDEF"

func recordingTestForm() string {
	return `<form method="post" id="delete"><input name="delete"></form><form method="post" id="create"><input type="hidden" name="csrfmiddlewaretoken" value="` + recordingTestToken + `"><input type="text" name="title" maxlength="255" required><input type="url" name="url" maxlength="200" required><button type="submit">Add recording</button></form>`
}

func TestRecordingCreateFormContract(t *testing.T) {
	route := "/meeting/mcp-fictional/session/41/recordings"
	base := recordingTestForm()
	for _, tc := range []struct {
		name, body string
		ok         bool
	}{
		{"native-create-and-delete", base, true},
		{"explicit-self-action", strings.Replace(base, `id="create"`, `id="create" action="`+route+`"`, 1), true},
		{"foreign-action", strings.Replace(base, `id="create"`, `id="create" action="https://remote.invalid/steal"`, 1), false},
		{"other-action", strings.Replace(base, `id="create"`, `id="create" action="/delete"`, 1), false},
		{"wrong-method", strings.ReplaceAll(base, `method="post"`, `method="get"`), false},
		{"missing-title", strings.Replace(base, `name="title"`, `name="other"`, 1), false},
		{"missing-url", strings.Replace(base, `name="url"`, `name="other"`, 1), false},
		{"missing-csrf", strings.Replace(base, `name="csrfmiddlewaretoken"`, `name="other"`, 1), false},
		{"bad-csrf", strings.Replace(base, recordingTestToken, "untrusted-token", 1), false},
		{"ambiguous", base + base, false},
		{"duplicate-url", strings.Replace(base, `<button`, `<input name="url" type="url" maxlength="200" required><button`, 1), false},
		{"disabled", strings.Replace(base, `name="title"`, `name="title" disabled`, 1), false},
		{"readonly", strings.Replace(base, `name="url"`, `name="url" readonly`, 1), false},
		{"fieldset", strings.Replace(base, `<button`, `<fieldset disabled><button`, 1) + `</fieldset>`, false},
		{"external-control", base + `<input name="url" form="create">`, false},
		{"redirect-submit", strings.Replace(base, `<button type="submit">`, `<button type="submit" formaction="/wrong">`, 1), false},
		{"unexpected-control", strings.Replace(base, `<button`, `<input type="hidden" name="delete" value="2"><button`, 1), false},
		{"native-title-default", strings.Replace(base, `name="title"`, `name="title" value="Video recording of fictional session"`, 1), true},
		{"wrong-limit", strings.Replace(base, `maxlength="200"`, `maxlength="199"`, 1), false},
		{"wrong-url-type", strings.Replace(base, `type="url"`, `type="text"`, 1), false},
		{"not-required", strings.Replace(base, ` required`, "", 1), false},
		{"encoding", strings.Replace(base, `id="create"`, `id="create" enctype="multipart/form-data"`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, e := recordingCreateForm([]byte(tc.body), route)
			if (e == nil) != tc.ok {
				t.Fatalf("ok=%t err=%v", tc.ok, e)
			}
			if tc.ok && (!r.CSRFPresent || r.Route != route) {
				t.Fatal(r)
			}
		})
	}
}

func TestRecordingPreflightAuthenticatedGETOnly(t *testing.T) {
	for _, mode := range []string{"valid", "expired", "missing-auth-header", "ambiguous-person", "actor-change", "forbidden", "cutoff", "canceled", "form-change", "target-change", "links-change", "metadata-change", "source-change", "unsafe-output", "bad-cookie"} {
		t.Run(mode, func(t *testing.T) {
			var gets, profiles, forms, sessions, links, documents atomic.Int32
			var source atomic.Value
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gets.Add(1)
				if r.Method != "GET" {
					t.Error("preflight attempted mutation")
				}
				cookie, e := r.Cookie("sessionid")
				if e != nil || cookie.Value != fakeSession {
					t.Error("saved credential absent")
				}
				w.Header().Set("X-Datatracker-Is-Authenticated", "yes")
				if mode == "source-change" && gets.Load() == 1 {
					f, e := os.OpenFile(source.Load().(string), os.O_APPEND|os.O_WRONLY, 0600)
					if e != nil {
						t.Error(e)
					} else {
						_, _ = f.WriteString(" ")
						_ = f.Close()
					}
				}
				var rows []map[string]any
				switch r.URL.Path {
				case profileRoute:
					call := profiles.Add(1)
					if mode == "expired" {
						http.Redirect(w, r, loginRoute, 302)
						return
					}
					if mode == "missing-auth-header" {
						w.Header().Del("X-Datatracker-Is-Authenticated")
					}
					name := "Fictional Alice"
					if mode == "actor-change" && call > 1 {
						name = "Fictional Bob"
					}
					fmt.Fprintf(w, `<form method="post"><div><label>User name</label><p class="form-control-plaintext">fixture@example.test</p></div><input name="name" value="%s"></form>`, name)
					return
				case "/api/v1/person/person/":
					rows = []map[string]any{{"id": 7, "name": r.URL.Query().Get("name")}}
					if mode == "ambiguous-person" {
						rows = append(rows, map[string]any{"id": 8, "name": r.URL.Query().Get("name")})
					}
				case "/api/v1/meeting/session/":
					call := sessions.Add(1)
					group := "/api/v1/group/group/3/"
					if mode == "target-change" && call > 1 {
						group = "/api/v1/group/group/9/"
					}
					rows = []map[string]any{{"id": 41, "group": group, "meeting": "/api/v1/meeting/meeting/2/"}}
				case "/api/v1/meeting/meeting/":
					rows = []map[string]any{{"id": 2, "number": "mcp-fictional"}}
				case "/api/v1/group/group/":
					rows = []map[string]any{{"id": 3, "acronym": "cswg"}}
				case "/api/v1/meeting/sessionpresentation/":
					call := links.Add(1)
					rows = []map[string]any{{"id": 11, "document": "/api/v1/doc/document/recording-own/", "session": "/api/v1/meeting/session/41/", "rev": nil}}
					if mode == "links-change" && call > 1 {
						rows = []map[string]any{}
					}
				case "/api/v1/doc/document/":
					call := documents.Add(1)
					title := "Existing recording"
					if mode == "metadata-change" && call > 1 {
						title = "Changed recording"
					}
					rows = []map[string]any{{"id": 21, "name": "recording-own", "type": "/api/v1/name/doctypename/recording/", "group": "/api/v1/group/group/9/", "title": title, "rev": "00", "external_url": "https://remote.invalid/never-fetch.mp4"}}
				case "/meeting/mcp-fictional/session/41/recordings":
					call := forms.Add(1)
					if mode == "forbidden" || mode == "canceled" || (mode == "form-change" && call > 1) {
						w.WriteHeader(403)
						return
					}
					if mode == "cutoff" {
						w.WriteHeader(404)
						return
					}
					fmt.Fprint(w, recordingTestForm())
					return
				default:
					t.Error("unexpected request", r.URL.Path)
					w.WriteHeader(500)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": len(rows), "next": nil}, "objects": rows})
			}))
			defer server.Close()
			target, path := recordingTargetFixture(t, server.URL)
			source.Store(path)
			cookie := filepath.Join(filepath.Dir(target.OutputDir), "cookies.txt")
			if e := os.WriteFile(cookie, []byte("127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t"+fakeSession+"\n"), 0600); e != nil {
				t.Fatal(e)
			}
			o := RecordingPreflightOptions{Plan: target.Plan, OutputDir: target.OutputDir, CookieJar: cookie}
			if mode == "unsafe-output" {
				o.OutputDir = filepath.Join(filepath.Dir(path), "output")
			}
			if mode == "bad-cookie" {
				if e := os.Chmod(cookie, 0644); e != nil {
					t.Fatal(e)
				}
			}
			before, e := os.ReadFile(o.Plan)
			if e != nil {
				t.Fatal(e)
			}
			result, jsonPath, reportPath, e := PreflightRecording(o)
			if mode != "valid" {
				if e == nil {
					t.Fatal("unsafe preflight succeeded")
				}
				if _, e := os.Stat(o.OutputDir); !os.IsNotExist(e) {
					t.Fatal("failed preflight left output")
				}
				if (mode == "unsafe-output" || mode == "bad-cookie") && gets.Load() != 0 {
					t.Fatal("invalid local input caused HTTP")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if !result.Authenticated || !result.ActorVerified || !result.PermissionsChecked || !result.LifecycleChecked || result.Actor.PersonID != "7" || result.CreationImplemented || result.EligibleForSubmission || result.ServerMutationAttempted || result.MediaVerified || result.TeamApprovalVerified || result.SnapshotAtomic {
				t.Fatal(result)
			}
			if len(result.Recordings) != 1 || result.Recordings[0].OwnedByTargetGroup || result.Recordings[0].AssociationRevision != nil {
				t.Fatal("lost foreign ownership/null revision")
			}
			if profiles.Load() != 2 || forms.Load() != 2 || documents.Load() != 2 {
				t.Fatal("state not rechecked")
			}
			after, _ := os.ReadFile(o.Plan)
			if !bytes.Equal(before, after) {
				t.Fatal("offline plan changed")
			}
			for _, path := range []string{jsonPath, reportPath} {
				raw, e := os.ReadFile(path)
				if e != nil {
					t.Fatal(e)
				}
				if bytes.Contains(raw, []byte(recordingTestToken)) || bytes.Contains(raw, []byte(fakeSession)) || bytes.Contains(raw, []byte(cookie)) {
					t.Fatal("credential leaked")
				}
				info, _ := os.Stat(path)
				if info.Mode().Perm() != 0600 {
					t.Fatal("nonprivate receipt")
				}
			}
			info, _ := os.Stat(o.OutputDir)
			if info.Mode().Perm() != 0700 {
				t.Fatal("nonprivate output")
			}
			if _, _, _, e := PreflightRecording(o); e == nil {
				t.Fatal("overwrote existing output")
			}
		})
	}
}
