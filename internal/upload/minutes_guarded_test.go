//go:build linux

package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutesguard"
)

const fixtureBinding = "fictional-ephemeral-guard-binding"

type guardedHTTPFixture struct {
	options   GuardedMinutesOptions
	preview   GuardedMinutesOptions
	legacy    MinutesSubmitOptions
	artifact  string
	mode      atomic.Value
	committed atomic.Bool
	previews  atomic.Int64
	posts     atomic.Int64
	oldReads  atomic.Int64
	sent      chan struct{}
	release   chan struct{}
}

func newGuardedHTTPFixture(t *testing.T, format, action string) *guardedHTTPFixture {
	t.Helper()
	const route = "/meeting/fictional/session/41/minutes"
	const name = "minutes-fictional-cswg"
	const prefix = "/meeting/fictional/materials/" + name + "-"
	const media = "text/html; charset=utf-8"
	content := []byte(`<p class="example">Fictional Minutes</p>`)
	old := []byte("# Original fictional minutes\n")
	normalized := []byte("<p>Fictional Minutes</p>")
	materialMode := action
	if action == "revise" {
		materialMode += "-" + format
	}
	o, server := minutesPreflightFixtureFor(t, materialMode, format, content)
	preflight, _, err := PreflightMinutes(o)
	if err != nil {
		t.Fatal(err)
	}
	p, _, _, _, err := readMinutesUploadPlan(o.Plan)
	if err != nil {
		t.Fatal(err)
	}
	f := &guardedHTTPFixture{
		options: GuardedMinutesOptions{Plan: o.Plan, CookieJar: o.CookieJar, Confirm: true},
		preview: GuardedMinutesOptions{Preflight: preflight, CookieJar: o.CookieJar, Confirm: true,
			OutputDir: filepath.Join(filepath.Dir(o.OutputDir), "preview")},
		legacy:   MinutesSubmitOptions{Preflight: preflight, CookieJar: o.CookieJar, Confirm: true},
		artifact: p.Input.Artifact.Path, sent: make(chan struct{}, 1), release: make(chan struct{}),
	}
	f.mode.Store("")
	extension := "." + format
	representation := func(data []byte) minutesguard.Representation {
		return minutesguard.Representation{Extension: extension, MediaType: media,
			Fingerprint: minutesguard.Fingerprint{SHA256: minutesHash(data), Bytes: int64(len(data))}}
	}
	before := minutesguard.State{Kind: "absent", ActorID: "7", ValidatorID: "mock-v1", CanonicalName: name, Links: []minutesguard.Link{},
		Target: minutesguard.Target{Origin: p.Input.Target.BaseURL, GroupID: "3", Group: "cswg", MeetingID: "2", Meeting: "fictional", SessionID: "41"}}
	current := func(rev, actor, event string, output minutesguard.Representation) minutesguard.State {
		state := before
		state.Kind = "current"
		state.Document = &minutesguard.Document{ID: "8", Name: name, OwnerGroupID: "3", Revision: rev, RevisionActorID: actor,
			RevisionEventID: event, DownloadRoute: prefix + rev + extension, Output: output}
		state.Links = []minutesguard.Link{{ID: "9", SessionID: "41", OwnerGroupID: "3", Revision: rev}}
		return state
	}
	if action == "revise" {
		before = current("00", "18", "99", representation(old))
	}
	after := current(p.NextRevision, "7", "101", representation(normalized))
	source := guardedMinutesSource(p)
	journal := filepath.Join(filepath.Dir(o.Plan), minutesAttemptFile)
	server.hook.Store(func(w http.ResponseWriter, r *http.Request) bool {
		mode := f.mode.Load().(string)
		writeJSON := func(status int, fields map[string]any) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if err := json.NewEncoder(w).Encode(fields); err != nil {
				t.Error(err)
			}
		}
		checkLogin := func() {
			cookie, err := r.Cookie("sessionid")
			if err != nil || cookie.Value != fakeSession {
				t.Error("guarded request did not use the target's login")
			}
		}
		if r.URL.Path == route+"/state" {
			checkLogin()
			if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/json" {
				t.Error("unexpected state request")
			}
			state := before
			if mode == "occupied" {
				state = after
			}
			if f.committed.Load() {
				if mode == "lost" {
					http.Error(w, "unavailable", 503)
					return true
				}
				state = after
			}
			writeJSON(200, map[string]any{"schema_version": 1, "code": "state", "state": state})
			return true
		}
		if r.Method == http.MethodPost {
			checkLogin()
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				t.Error(err)
				http.Error(w, "invalid multipart", 400)
				return true
			}
			defer r.MultipartForm.RemoveAll()
			if len(r.MultipartForm.Value) != 1 || len(r.MultipartForm.File) != 1 || r.FormValue("csrfmiddlewaretoken") != fakeCSRF {
				t.Error("incorrect form scope or CSRF")
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				http.Error(w, "file missing", 400)
				return true
			}
			input, err := io.ReadAll(file)
			file.Close()
			if err != nil || !bytes.Equal(input, content) || header.Filename != source.Filename ||
				header.Header.Get("Content-Type") != source.DeclaredMIME || r.Header.Get("Origin") != before.Target.Origin ||
				r.Header.Get("Referer") != before.Target.Origin+route {
				t.Error("guarded upload altered source bytes, headers or metadata")
			}
			binding := r.Header.Get("Datatracker-Minutes-Preview")
			if r.URL.Path == route+"/preview" {
				f.previews.Add(1)
				if binding != "" {
					t.Error("preview unexpectedly sent a binding")
				}
				expected := after.Document.Output
				if mode == "changed-preview" {
					expected = representation([]byte("changed normalization"))
				}
				writeJSON(200, map[string]any{"schema_version": 1, "code": "preview_ready", "state": before,
					"operation": action, "source": source, "normalized": expected,
					"binding": fixtureBinding, "expires_at": time.Now().UTC().Add(time.Minute).Format(time.RFC3339Nano)})
				return true
			}
			f.posts.Add(1)
			if r.URL.Path != route || binding != fixtureBinding {
				t.Error("guarded submit used the wrong route or binding")
			}
			var a guardedMinutesAttempt
			if _, err := readPrivateMinutesJSON(journal, &a); err != nil || a.State != "uncertain" || !a.PostMayHaveOccurred {
				t.Error("guarded POST preceded durable attempt guard")
			}
			if mode == "refused" {
				writeJSON(409, map[string]any{"schema_version": 1, "code": "state_changed"})
				return true
			}
			if mode == "hold" {
				f.sent <- struct{}{}
				<-f.release
			}
			f.committed.Store(true)
			if mode == "lost" {
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return true
				}
				conn.Close()
				return true
			}
			code, status := "created", 201
			if action == "revise" {
				code, status = "revised", 200
			}
			writeJSON(status, map[string]any{"schema_version": 1, "code": code, "state": after})
			return true
		}
		if f.committed.Load() && strings.HasPrefix(r.URL.Path, prefix) {
			checkLogin()
			if r.Method != http.MethodGet || r.Header.Get("Accept") != "text/html" || r.Header.Get("Accept-Encoding") != "identity" {
				t.Error("wrong revision request headers")
			}
			w.Header().Set("Content-Type", media)
			switch r.URL.Path {
			case after.Document.DownloadRoute:
				if mode == "bad-bytes" {
					_, _ = w.Write(content)
				} else {
					_, _ = w.Write(normalized)
				}
			case prefix + "00" + extension:
				f.oldReads.Add(1)
				_, _ = w.Write(old)
			default:
				t.Error("unreviewed material route")
				http.NotFound(w, r)
			}
			return true
		}
		return false
	})
	return f
}

func (f *guardedHTTPFixture) review(t *testing.T) {
	t.Helper()
	path, err := PreviewGuardedMinutes(f.preview)
	if err != nil {
		t.Fatal(err)
	}
	f.options.Preview = path
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte(fixtureBinding)) || bytes.Contains(data, []byte(fakeCSRF)) || bytes.Contains(data, []byte(fakeSession)) {
		t.Fatal("preview did not persist private, non-secret evidence")
	}
}

func TestGuardedMinutesHTTPCreateAndRevise(t *testing.T) {
	for _, format := range []string{"html", "htm"} {
		for _, action := range []string{"create", "revise"} {
			t.Run(format+"/"+action, func(t *testing.T) {
				f := newGuardedHTTPFixture(t, format, action)
				if _, err := SubmitMinutes(f.legacy); err == nil || f.posts.Load() != 0 {
					t.Fatal("HTML or HTM reached legacy submission")
				}
				f.review(t)
				result, err := SubmitGuardedMinutes(f.options)
				if err != nil || !result.Verified || f.previews.Load() != 2 || f.posts.Load() != 1 {
					t.Fatalf("guarded submission failed: %+v %v", result, err)
				}
				if action == "revise" && f.oldReads.Load() != 1 {
					t.Fatal("old revision not downloaded")
				}
				if _, err = SubmitGuardedMinutes(f.options); err == nil || f.posts.Load() != 1 || f.previews.Load() != 2 {
					t.Fatal("guarded repeat was not refused before any POST")
				}
				data, err := os.ReadFile(result.AttemptPath)
				if err != nil || bytes.Contains(data, []byte(fixtureBinding)) || bytes.Contains(data, []byte(fakeCSRF)) || bytes.Contains(data, []byte(fakeSession)) {
					t.Fatal("attempt persisted a secret")
				}
			})
		}
	}
}

func TestGuardedMinutesHTTPRefusalsAndRecovery(t *testing.T) {
	for _, mode := range []string{"occupied", "changed-preview", "stale-input", "refused", "lost", "bad-bytes"} {
		t.Run(mode, func(t *testing.T) {
			f := newGuardedHTTPFixture(t, "html", "create")
			f.review(t)
			f.mode.Store(mode)
			if mode == "stale-input" {
				if err := os.WriteFile(f.artifact, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			result, err := SubmitGuardedMinutes(f.options)
			if err == nil || result.Verified {
				t.Fatal("guarded failure returned success")
			}
			switch mode {
			case "occupied", "changed-preview", "stale-input":
				if result.AttemptPath != "" || f.posts.Load() != 0 || f.committed.Load() {
					t.Fatal("stale input or preview reached mutation")
				}
			case "refused":
				if result.State != "pre_mutation_refusal" || f.posts.Load() != 1 || f.committed.Load() {
					t.Fatal("native refusal was not preserved")
				}
			case "lost", "bad-bytes":
				if result.State != "uncertain" || f.posts.Load() != 1 || !f.committed.Load() {
					t.Fatal("lost or mismatched response did not stay uncertain")
				}
				f.mode.Store("")
				recovered, err := ReconcileGuardedMinutes(f.options)
				if err != nil || !recovered.Verified || f.posts.Load() != 1 || f.previews.Load() != 2 {
					t.Fatalf("authenticated GET-only recovery failed: %+v %v", recovered, err)
				}
			}
		})
	}
}

func TestGuardedMinutesHTTPConcurrentAttempt(t *testing.T) {
	f := newGuardedHTTPFixture(t, "html", "create")
	f.review(t)
	f.mode.Store("hold")
	defer func() {
		select {
		case <-f.release:
		default:
			close(f.release)
		}
	}()
	finished := make(chan error, 1)
	go func() {
		_, err := SubmitGuardedMinutes(f.options)
		finished <- err
	}()
	select {
	case <-f.sent:
	case err := <-finished:
		t.Fatalf("first submission ended before its POST: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("first guarded submission did not reach POST")
	}
	if _, err := SubmitGuardedMinutes(f.options); err == nil || f.posts.Load() != 1 || f.previews.Load() != 2 {
		t.Error("concurrent duplicate was not refused at the local intent lock")
	}
	close(f.release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}

// The default tests exercise the same upload functions without building a
// second binary. Pass an absolute compiled mapper path to qualify CLI I/O too.
func TestGuardedMinutesCompiledCLI(t *testing.T) {
	binary := os.Getenv("DTMAP_GUARDED_FIXTURE_BINARY")
	if binary == "" {
		t.Skip("set DTMAP_GUARDED_FIXTURE_BINARY to a compiled dtmap")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("fixture binary path must be absolute")
	}
	f := newGuardedHTTPFixture(t, "htm", "revise")
	run := func(exit int, output any, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		args = append(append([]string{"minutes"}, args...), "--cookie-jar", f.options.CookieJar)
		cmd := exec.CommandContext(ctx, binary, args...)
		var diagnostics bytes.Buffer
		cmd.Stderr = &diagnostics
		stdout, err := cmd.Output()
		actual := 0
		if err != nil {
			exitErr, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatal(err)
			}
			actual = exitErr.ExitCode()
		}
		for _, secret := range []string{fakeSession, fakeCSRF, fixtureBinding} {
			if bytes.Contains(stdout, []byte(secret)) || bytes.Contains(diagnostics.Bytes(), []byte(secret)) {
				t.Fatal("CLI emitted transient authentication or binding material")
			}
		}
		if actual != exit || json.Unmarshal(stdout, output) != nil {
			t.Fatalf("%s exited %d, expected %d with JSON result; diagnostics %s", args[1], actual, exit, diagnostics.String())
		}
	}
	var preview map[string]string
	run(0, &preview, "guarded-preview", "--preflight", f.preview.Preflight, "--output-dir", f.preview.OutputDir, "--confirm-preview")
	if preview["preview_json"] == "" {
		t.Fatal("missing CLI preview receipt path")
	}
	f.mode.Store("lost")
	var attempted GuardedMinutesResult
	run(4, &attempted, "guarded-upload", "--preview", preview["preview_json"], "--confirm-upload")
	if attempted.State != "uncertain" || attempted.Verified || attempted.AttemptPath == "" {
		t.Fatal("CLI lost-response status did not retain the attempt")
	}
	f.mode.Store("")
	var recovered GuardedMinutesResult
	run(0, &recovered, "guarded-reconcile", "--plan", f.options.Plan)
	if !recovered.Verified || recovered.AttemptPath != attempted.AttemptPath || f.posts.Load() != 1 || f.previews.Load() != 2 || f.oldReads.Load() != 1 {
		t.Fatal("compiled CLI did not reconcile by GET with the same attempt and previous revision")
	}
}
