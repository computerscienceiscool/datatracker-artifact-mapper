//go:build linux

package upload

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type submitFixture struct {
	opts     MinutesSubmitOptions
	plan     string
	state    *preflightState
	stored   atomic.Bool
	behavior atomic.Value
	sent     chan struct{}
	release  chan struct{}
}

func newSubmitFixture(t *testing.T, kind string) *submitFixture {
	t.Helper()
	format, mode := "markdown", kind
	content := []byte("# Selected fictional minutes\n")
	if kind == "pdf" {
		format, mode = "pdf", "create"
		content = []byte("%PDF-1.4\n\x00\xff\n")
	}
	if kind == "text" {
		format, mode = "text", "create"
		content = []byte("Selected fictional text café.\r\n")
	}
	extension, mediaType := minutesUploadFile(format)
	o, state := minutesPreflightFixtureFor(t, mode, format, content)
	preflight, _, err := PreflightMinutes(o)
	if err != nil {
		t.Fatal(err)
	}
	f := &submitFixture{opts: MinutesSubmitOptions{Preflight: preflight, CookieJar: o.CookieJar, Confirm: true}, plan: o.Plan, state: state, sent: make(chan struct{}, 1), release: make(chan struct{})}
	f.behavior.Store("")
	state.hook.Store(func(w http.ResponseWriter, r *http.Request) bool {
		behavior := f.behavior.Load().(string)
		if r.Method == "POST" {
			state.posts.Add(1)
			if r.URL.Path != "/meeting/fictional/session/41/minutes" {
				t.Error("wrong POST route")
			}
			marker := filepath.Join(filepath.Dir(o.Plan), "minutes-upload-attempt.json")
			var a MinutesAttempt
			raw, err := os.ReadFile(marker)
			if err != nil || json.Unmarshal(raw, &a) != nil || a.State != "uncertain" || !a.PostMayHaveOccurred {
				t.Error("POST preceded durable uncertainty marker")
			}
			if err := r.ParseMultipartForm(8 << 20); err != nil {
				t.Error(err)
				return true
			}
			defer r.MultipartForm.RemoveAll()
			if len(r.MultipartForm.Value) != 1 || len(r.MultipartForm.File) != 1 || r.FormValue("csrfmiddlewaretoken") != fakeCSRF {
				t.Error("unexpected multipart fields or automatic scope expansion")
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return true
			}
			data, _ := io.ReadAll(file)
			file.Close()
			if header.Filename != "minutes"+extension || header.Header.Get("Content-Type") != mediaType || !bytes.Equal(data, content) {
				t.Error("submitted bytes changed")
			}
			if r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" {
				t.Error("origin/referer absent")
			}
			if behavior == "hold" {
				f.sent <- struct{}{}
				<-f.release
			}
			if behavior != "no-commit" {
				f.stored.Store(true)
			}
			if behavior == "lost-response" {
				connection, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return true
				}
				connection.Close()
				return true
			}
			if behavior == "server-error" {
				http.Error(w, "private server body", 500)
				return true
			}
			location := "/meeting/fictional/session/cswg"
			if behavior == "wrong-redirect" {
				location = "/accounts/login/"
			}
			w.Header().Set("Location", location)
			w.WriteHeader(302)
			return true
		}
		if !f.stored.Load() {
			return false
		}
		if behavior == "unavailable" {
			http.Error(w, "unavailable", 503)
			return true
		}
		rev := "01"
		if mode == "create" {
			rev = "00"
		}
		if behavior == "unexpected-revision" {
			rev = "02"
		}
		name := "minutes-fictional-cswg"
		doc := "/api/v1/doc/document/" + name + "/"
		switch r.URL.Path {
		case "/api/v1/meeting/sessionpresentation/":
			_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": 1, "next": nil}, "objects": []any{map[string]any{"id": 9, "document": doc, "session": "/api/v1/meeting/session/41/", "rev": rev}}})
			return true
		case "/api/v1/doc/document/":
			_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": 1, "next": nil}, "objects": []any{map[string]any{"id": 8, "name": name, "title": "Fictional minutes", "rev": rev, "group": "/api/v1/group/group/3/", "type": "/api/v1/name/doctypename/minutes/", "uploaded_filename": name + "-" + rev + extension}}})
			return true
		case "/doc/" + name + "/doc.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"name": name, "rev": rev, "state": "Active"})
			return true
		case "/api/v1/doc/newrevisiondocevent/":
			person := "7"
			if behavior == "wrong-actor" {
				person = "8"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": 1, "next": nil}, "objects": []any{map[string]any{"id": 101, "doc": doc, "by": "/api/v1/person/person/" + person + "/", "rev": rev, "type": "new_revision", "time": "2026-12-31T12:00:00Z"}}})
			return true
		case "/meeting/fictional/materials/" + name + "-" + rev + extension:
			_, _ = w.Write(content)
			return true
		case "/meeting/fictional/materials/" + name + "-00.md":
			if behavior == "old-changed" {
				fmt.Fprint(w, "changed old bytes")
				return true
			}
		}
		return false
	})
	return f
}

func TestConfirmedMinutesUploadCreatesOrRevisesOnce(t *testing.T) {
	for _, kind := range []string{"create", "revise", "pdf", "text"} {
		t.Run(kind, func(t *testing.T) {
			f := newSubmitFixture(t, kind)
			result, err := SubmitMinutes(f.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Verified || f.state.posts.Load() != 1 {
				t.Fatal("upload did not verify exactly one POST")
			}
			var a MinutesAttempt
			raw, err := os.ReadFile(result.AttemptPath)
			if err != nil || json.Unmarshal(raw, &a) != nil {
				t.Fatal("invalid attempt")
			}
			if a.Outcome == nil || a.Outcome.Event == nil || !a.Outcome.ActiveStateVerified || (kind == "revise" && !a.Outcome.OldFileVerified) {
				t.Fatal("missing revision, actor, state or history evidence")
			}
			for _, p := range []string{result.AttemptPath, result.ReceiptPath, result.ReportPath} {
				data, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(data, []byte(fakeSession)) || bytes.Contains(data, []byte(fakeCSRF)) {
					t.Fatal("secret in receipt")
				}
			}
			if _, err = SubmitMinutes(f.opts); err == nil || f.state.posts.Load() != 1 {
				t.Fatal("repeated intent was resubmitted")
			}
			again, err := ReconcileMinutes(f.plan)
			if err != nil || !again.Verified || f.state.posts.Load() != 1 {
				t.Fatal("GET-only successful reconciliation failed")
			}
		})
	}
}

func TestMinutesLostResponseReconcilesWithoutAnotherPOST(t *testing.T) {
	for _, kind := range []string{"revise", "pdf"} {
		t.Run(kind, func(t *testing.T) {
			f := newSubmitFixture(t, kind)
			f.behavior.Store("lost-response")
			r, err := SubmitMinutes(f.opts)
			if err == nil || r.Verified || r.State != "uncertain" || f.state.posts.Load() != 1 {
				t.Fatal("lost response was not preserved as uncertainty")
			}
			if _, err = SubmitMinutes(f.opts); err == nil || f.state.posts.Load() != 1 {
				t.Fatal("uncertain POST repeated")
			}
			f.behavior.Store("")
			r, err = ReconcileMinutes(f.plan)
			if err != nil || !r.Verified || f.state.posts.Load() != 1 {
				t.Fatal("accepted revision not recovered without POST", err)
			}
		})
	}
}

func TestPDFUnexpectedRedirectRequiresReconciliation(t *testing.T) {
	f := newSubmitFixture(t, "pdf")
	f.behavior.Store("wrong-redirect")
	result, err := SubmitMinutes(f.opts)
	if err == nil || result.State != "uncertain" || f.state.posts.Load() != 1 {
		t.Fatalf("unexpected redirect verified: %v, %v", result, err)
	}
	result, err = ReconcileMinutes(f.plan)
	if err != nil || !result.Verified || f.state.posts.Load() != 1 {
		t.Fatalf("GET-only reconciliation failed: %v, %v", result, err)
	}
}

func TestMinutesUnchangedDivergedAndUnavailableStayUncertain(t *testing.T) {
	for _, mode := range []string{"no-commit", "wrong-actor", "old-changed", "unexpected-revision", "server-error"} {
		t.Run(mode, func(t *testing.T) {
			f := newSubmitFixture(t, "revise")
			f.behavior.Store(mode)
			r, err := SubmitMinutes(f.opts)
			if err == nil || r.Verified {
				t.Fatal("unverified result declared success")
			}
			if mode == "server-error" {
				f.behavior.Store("unavailable")
			}
			r, err = ReconcileMinutes(f.plan)
			if err == nil || r.Verified || f.state.posts.Load() != 1 {
				t.Fatal("uncertain outcome was retried or declared successful")
			}
			if _, err = SubmitMinutes(f.opts); err == nil || f.state.posts.Load() != 1 {
				t.Fatal("repeated divergent attempt")
			}
		})
	}
}

func TestMinutesSubmissionRequiresConfirmationAndUnsharedScope(t *testing.T) {
	f := newSubmitFixture(t, "create")
	f.opts.Confirm = false
	before := f.state.gets.Load()
	if _, err := SubmitMinutes(f.opts); err == nil || f.state.gets.Load() != before || f.state.posts.Load() != 0 {
		t.Fatal("missing confirmation caused network mutation")
	}
	f = newSubmitFixture(t, "shared")
	if _, err := SubmitMinutes(f.opts); err == nil || f.state.posts.Load() != 0 {
		t.Fatal("shared scope silently revised")
	}
}

func TestMinutesConcurrentIntentCannotPostTwice(t *testing.T) {
	f := newSubmitFixture(t, "revise")
	f.behavior.Store("hold")
	done := make(chan error, 1)
	go func() { _, err := SubmitMinutes(f.opts); done <- err }()
	select {
	case <-f.sent:
	case <-time.After(10 * time.Second):
		close(f.release)
		t.Fatal("upload did not reach the held POST")
	}
	_, err := SubmitMinutes(f.opts)
	close(f.release)
	if err == nil {
		t.Error("concurrent upload accepted")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if f.state.posts.Load() != 1 {
		t.Fatal("concurrent duplicate POST")
	}
}

func TestMinutesJournalObstructionPreventsPOST(t *testing.T) {
	f := newSubmitFixture(t, "create")
	previous := f.state.hook.Load().(func(http.ResponseWriter, *http.Request) bool)
	var once atomic.Bool
	f.state.hook.Store(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == profileRoute && once.CompareAndSwap(false, true) {
			if err := os.Mkdir(filepath.Join(filepath.Dir(f.plan), "minutes-upload-attempt.json"), 0700); err != nil {
				t.Error(err)
			}
		}
		return previous(w, r)
	})
	if _, err := SubmitMinutes(f.opts); err == nil || f.state.posts.Load() != 0 {
		t.Fatal("POST sent without writable initial attempt record")
	}
}

func TestMinutesReceiptTamperingRefusedBeforePOST(t *testing.T) {
	f := newSubmitFixture(t, "create")
	raw, err := os.ReadFile(f.opts.Preflight)
	if err != nil {
		t.Fatal(err)
	}
	var r MinutesPreflight
	if json.Unmarshal(raw, &r) != nil {
		t.Fatal("fixture")
	}
	r.ActorVerified = false
	raw, err = json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(f.opts.Preflight, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = SubmitMinutes(f.opts); err == nil || f.state.posts.Load() != 0 {
		t.Fatal("unverified preflight accepted")
	}
}

func TestMinutesAttemptDoesNotAllowConfirmationThroughState(t *testing.T) {
	f := newSubmitFixture(t, "create")
	f.opts.Confirm = false
	_, err := SubmitMinutes(f.opts)
	if err == nil || !strings.Contains(err.Error(), "confirm-upload") {
		t.Fatal("confirmation not required")
	}
}

func TestMinutesRecoveryKeepsEarlierVerifiedEvidence(t *testing.T) {
	f := newSubmitFixture(t, "revise")
	r, err := SubmitMinutes(f.opts)
	if err != nil {
		t.Fatal(err)
	}
	f.behavior.Store("unexpected-revision")
	if _, err = ReconcileMinutes(f.plan); err == nil {
		t.Fatal("later divergent state declared matching")
	}
	var a MinutesAttempt
	raw, err := os.ReadFile(r.AttemptPath)
	if err != nil || json.Unmarshal(raw, &a) != nil || a.VerifiedOutcome == nil || a.VerifiedOutcome.Classification != "verified" || a.Outcome.Classification != "needs-review" {
		t.Fatal("the first successful evidence was erased by later observation")
	}
}

func TestMinutesUploadAcceptsHistoricalCapabilitySnapshots(t *testing.T) {
	f := newSubmitFixture(t, "create")
	var r MinutesPreflight
	raw, err := os.ReadFile(f.opts.Preflight)
	if err != nil || json.Unmarshal(raw, &r) != nil {
		t.Fatal("preflight fixture")
	}
	var p MinutesUploadPlan
	raw, err = os.ReadFile(f.plan)
	if err != nil || json.Unmarshal(raw, &p) != nil {
		t.Fatal("plan fixture")
	}
	p.UploadImplemented = false
	p.Blockers = append([]string{"minutes_upload_not_implemented"}, p.Blockers...)
	raw, err = json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(f.plan, raw, 0600); err != nil {
		t.Fatal(err)
	}
	r.Plan.SHA256 = minutesHash(raw)
	r.UploadImplemented = false
	r.Blockers = preflightBlockers(p, false)
	raw, err = json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(f.opts.Preflight, raw, 0600); err != nil {
		t.Fatal(err)
	}
	result, err := SubmitMinutes(f.opts)
	if err != nil || !result.Verified || f.state.posts.Load() != 1 {
		t.Fatal("known historical observations no longer work", err)
	}
}
