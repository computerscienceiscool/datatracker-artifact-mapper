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
	options      GuardedMinutesOptions
	preview      GuardedMinutesOptions
	legacy       MinutesSubmitOptions
	artifact     string
	mode         atomic.Value
	committed    atomic.Bool
	previews     atomic.Int64
	posts        atomic.Int64
	oldReads     atomic.Int64
	currentReads atomic.Int64
	sent         chan struct{}
	release      chan struct{}
}

func newGuardedHTTPFixture(t *testing.T, format, action string) *guardedHTTPFixture {
	t.Helper()
	const route = "/meeting/fictional/session/41/minutes"
	const name = "minutes-fictional-cswg"
	const prefix = "/meeting/fictional/materials/" + name + "-"
	media, oldMedia := "text/html; charset=utf-8", "text/html; charset=utf-8"
	accept, oldAccept := "text/html", "text/html"
	content := []byte(`<p class="example">Fictional Minutes</p>`)
	old := []byte("# Original fictional minutes\n")
	normalized := []byte("<p>Fictional Minutes</p>")
	materialMode := action
	extension, oldExtension := "."+format, "."+format
	operation, submitRoute, version := action, route, 1
	transition := action == "transition"
	shared := action == "shared"
	replacement := action == "replacement"
	if action == "revise" {
		materialMode += "-" + format
	}
	if transition {
		materialMode, operation, submitRoute, version = "revise-txt", minutesguard.TXTToPDF, route+"/transition", 2
		content = []byte("%PDF-1.4\nFictional PDF")
		normalized = content
		oldExtension = ".txt"
		media, oldMedia = "application/pdf", "text/plain; charset=utf-8"
		accept, oldAccept = "application/pdf", "text/plain"
	}
	if shared || replacement {
		materialMode, operation, submitRoute, version = "shared-pdf", minutesguard.SharedPDFRevision, route+"/shared-revision", 3
		if replacement {
			operation, submitRoute, version = minutesguard.PDFOnePeerReplacement, route+"/replacement", 4
		}
		content = []byte("%PDF-1.4\nFictional shared PDF")
		old = []byte("%PDF-1.4\nOriginal fictional PDF\n")
		normalized = content
		media, oldMedia = "application/pdf", "application/pdf"
		accept, oldAccept = "application/pdf", "application/pdf"
	}
	o, server := minutesPreflightFixtureFor(t, materialMode, format, content)
	if transition {
		o.FormatTransition = txtToPDFOption
	}
	o.SharedRevision = shared
	if replacement {
		o.ReplacementPeer = "42"
	}
	preflight, _, err := PreflightMinutes(o)
	if err != nil {
		t.Fatal(err)
	}
	p, _, _, _, err := readMinutesUploadPlan(o.Plan)
	if err != nil {
		t.Fatal(err)
	}
	f := &guardedHTTPFixture{
		options: GuardedMinutesOptions{Plan: o.Plan, CookieJar: o.CookieJar, Confirm: true, ConfirmTransition: transition, ConfirmSharedRevision: shared, ConfirmReplacement: replacement},
		preview: GuardedMinutesOptions{Preflight: preflight, CookieJar: o.CookieJar, Confirm: true,
			OutputDir: filepath.Join(filepath.Dir(o.OutputDir), "preview")},
		legacy:   MinutesSubmitOptions{Preflight: preflight, CookieJar: o.CookieJar, Confirm: true},
		artifact: p.Input.Artifact.Path, sent: make(chan struct{}, 1), release: make(chan struct{}),
	}
	f.mode.Store("")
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
			RevisionEventID: event, DownloadRoute: prefix + rev + output.Extension, Output: output}
		state.Links = []minutesguard.Link{{ID: "9", SessionID: "41", OwnerGroupID: "3", Revision: rev}}
		if shared || replacement {
			state.Links = append(state.Links, minutesguard.Link{ID: "10", SessionID: "42", OwnerGroupID: "3", Revision: rev})
		}
		return state
	}
	if action != "create" {
		oldOutput := representation(old)
		oldOutput.Extension, oldOutput.MediaType = oldExtension, oldMedia
		before = current("00", "18", "99", oldOutput)
	}
	after := current(p.NextRevision, "7", "101", representation(normalized))
	currentRoute := strings.TrimSuffix(prefix, "-")
	var effects minutesguard.TransitionEffects
	if transition {
		effects = minutesguard.TransitionEffects{DocumentID: before.Document.ID, LinkID: before.Links[0].ID,
			NextRevision: p.NextRevision, RevisionEventType: "new_revision", ActorID: "7",
			PreviousDownloadRoute: before.Document.DownloadRoute, NewDownloadRoute: after.Document.DownloadRoute,
			CurrentDownloadRoute: currentRoute, StorageProfile: "local-filesystem+blobdb", DestinationAbsent: true, SessionStatus: "sched"}
	}
	var sharedEffects minutesguard.SharedEffects
	if shared {
		sharedEffects = minutesguard.SharedEffects{DocumentID: before.Document.ID, NextRevision: p.NextRevision,
			RevisionEventType: "new_revision", ActorID: "7", PreviousDownloadRoute: before.Document.DownloadRoute,
			NewDownloadRoute: after.Document.DownloadRoute, CurrentDownloadRoute: currentRoute,
			StorageProfile: "local-filesystem+blobdb", ScheduleFingerprint: strings.Repeat("a", 64), DestinationAbsent: true,
			PreviousLinks: before.Links, NextLinks: after.Links}
	}
	var peerBefore minutesguard.State
	var replacementEffects minutesguard.ReplacementEffects
	var replacementAfter minutesguard.ReplacementState
	if replacement {
		peerBefore = before
		peerBefore.Target.SessionID = "42"
		peer := peerBefore
		peerDocument := *before.Document
		peerDocument.ID, peerDocument.Name, peerDocument.RevisionEventID, peerDocument.RevisionActorID = "12", name+"-peer", "102", "7"
		peerDocument.DownloadRoute = "/meeting/fictional/materials/" + peerDocument.Name + "-00.pdf"
		peer.Document, peer.CanonicalName, peer.Links = &peerDocument, peerDocument.Name, []minutesguard.Link{before.Links[1]}
		after.Links = after.Links[:1]
		replacementEffects = minutesguard.ReplacementEffects{DocumentID: before.Document.ID, NextRevision: p.NextRevision,
			RevisionEventType: "new_revision", ActorID: "7", PreviousDownloadRoute: before.Document.DownloadRoute,
			NewDownloadRoute: after.Document.DownloadRoute, CurrentDownloadRoute: currentRoute, PeerName: peerDocument.Name,
			StorageProfile: "local-filesystem+blobdb", ScheduleFingerprint: strings.Repeat("a", 64), DestinationAbsent: true,
			PreviousLinks: before.Links, OwnerLink: after.Links[0], PeerLink: peer.Links[0], PeerDownloadRoute: peerDocument.DownloadRoute,
			PeerCurrentDownloadRoute: "/meeting/fictional/materials/" + peerDocument.Name}
		replacementAfter = minutesguard.ReplacementState{State: after, PeerState: peer, Copy: &minutesguard.CopyProvenance{
			EventID: "103", ActorID: "7", DocumentID: peerDocument.ID, Revision: "00", SourceDocumentID: before.Document.ID, SourceRevision: "00"}}
	}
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
		if replacement && r.URL.Path == submitRoute+"/state" {
			checkLogin()
			if r.Method != http.MethodGet || r.URL.RawQuery != "peer_session_id=42" {
				t.Error("incorrect joint replacement state request")
			}
			if mode == "lost" || !f.committed.Load() {
				http.Error(w, "unavailable", 503)
				return true
			}
			writeJSON(200, map[string]any{"schema_version": 4, "code": "state", "state": replacementAfter.State,
				"peer_state": replacementAfter.PeerState, "copy": replacementAfter.Copy})
			return true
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
			if shared && mode == "added-link" {
				state.Links = append(append([]minutesguard.Link(nil), before.Links...), minutesguard.Link{ID: "11", SessionID: "43", OwnerGroupID: "3", Revision: "00"})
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
			if r.URL.Path == submitRoute+"/preview" {
				f.previews.Add(1)
				if binding != "" {
					t.Error("preview unexpectedly sent a binding")
				}
				expected := after.Document.Output
				if mode == "changed-preview" {
					expected = representation([]byte("changed normalization"))
				}
				preview := map[string]any{"schema_version": version, "code": "preview_ready", "state": before,
					"operation": operation, "source": source, "normalized": expected,
					"binding": fixtureBinding, "expires_at": time.Now().UTC().Add(time.Minute).Format(time.RFC3339Nano)}
				if transition {
					if mode == "missing-v2" {
						http.NotFound(w, r)
						return true
					}
					changed := effects
					if mode == "changed-effects" {
						changed.StorageProfile = "local-filesystem"
					}
					preview["effects"] = changed
				}
				if shared {
					if mode == "missing-v3" {
						http.NotFound(w, r)
						return true
					}
					changed := sharedEffects
					if mode == "moved-slot" {
						changed.ScheduleFingerprint = strings.Repeat("b", 64)
					}
					preview["effects"] = changed
				}
				if replacement {
					if mode == "missing-v4" {
						http.NotFound(w, r)
						return true
					}
					changed := replacementEffects
					if mode == "changed-copy" {
						changed.DestinationAbsent = false
					}
					preview["peer_state"], preview["effects"] = peerBefore, changed
				}
				writeJSON(200, preview)
				return true
			}
			f.posts.Add(1)
			if r.URL.Path != submitRoute || binding != fixtureBinding {
				t.Error("guarded submit used the wrong route or binding")
			}
			var a guardedMinutesAttempt
			if _, err := readPrivateMinutesJSON(journal, &a); err != nil || a.State != "uncertain" || !a.PostMayHaveOccurred {
				t.Error("guarded POST preceded durable attempt guard")
			}
			if mode == "refused" {
				writeJSON(409, map[string]any{"schema_version": version, "code": "state_changed"})
				return true
			}
			if mode == "forbidden-peer" {
				writeJSON(403, map[string]any{"schema_version": version, "code": "forbidden"})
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
			if action != "create" {
				code, status = "revised", 200
			}
			receipt := map[string]any{"schema_version": version, "code": code, "state": after}
			if transition {
				receipt["operation"], receipt["effects"] = operation, effects
			}
			if shared {
				receipt["operation"], receipt["effects"] = operation, sharedEffects
			}
			if replacement {
				receipt["code"], receipt["operation"], receipt["effects"] = "replaced", operation, replacementEffects
				receipt["peer_state"], receipt["copy"] = replacementAfter.PeerState, replacementAfter.Copy
			}
			writeJSON(status, receipt)
			return true
		}
		if f.committed.Load() && (strings.HasPrefix(r.URL.Path, prefix) || r.URL.Path == currentRoute) {
			checkLogin()
			expectedAccept, mime := accept, media
			if r.URL.Path == prefix+"00"+oldExtension && action != "create" {
				expectedAccept, mime = oldAccept, oldMedia
			}
			if r.Method != http.MethodGet || r.Header.Get("Accept") != expectedAccept || r.Header.Get("Accept-Encoding") != "identity" {
				t.Error("wrong revision request headers")
			}
			w.Header().Set("Content-Type", mime)
			switch r.URL.Path {
			case after.Document.DownloadRoute:
				if mode == "bad-bytes" {
					_, _ = w.Write(content)
				} else {
					_, _ = w.Write(normalized)
				}
			case prefix + "00" + oldExtension:
				f.oldReads.Add(1)
				_, _ = w.Write(old)
			case currentRoute:
				f.currentReads.Add(1)
				if mode == "stale-current" {
					w.Header().Set("Content-Type", oldMedia)
					_, _ = w.Write(old)
				} else {
					_, _ = w.Write(normalized)
				}
			case replacementEffects.PeerDownloadRoute, replacementEffects.PeerCurrentDownloadRoute:
				if mode == "wrong-peer-pdf" {
					_, _ = w.Write(normalized)
				} else {
					f.oldReads.Add(1)
					_, _ = w.Write(old)
				}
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

func TestGuardedTXTToPDFTransitionHTTP(t *testing.T) {
	for _, mode := range []string{"success", "missing-v2", "changed-effects", "lost", "stale-current", "refused"} {
		t.Run(mode, func(t *testing.T) {
			f := newGuardedHTTPFixture(t, "pdf", "transition")
			if _, err := SubmitMinutes(f.legacy); err == nil {
				t.Fatal("legacy upload accepted transition preflight")
			}
			if mode == "missing-v2" {
				f.mode.Store(mode)
				if path, err := PreviewGuardedMinutes(f.preview); err == nil || path != "" || f.posts.Load() != 0 || f.previews.Load() != 1 {
					t.Fatal("missing v2 preview did not fail before submission")
				}
				return
			}
			f.review(t)
			o := f.options
			o.ConfirmTransition = false
			if _, err := SubmitGuardedMinutes(o); err == nil || f.posts.Load() != 0 || f.previews.Load() != 1 {
				t.Fatal("upload without explicit transition confirmation reached native preview or submit")
			}
			f.mode.Store(mode)
			result, err := SubmitGuardedMinutes(f.options)
			switch mode {
			case "success":
				if err != nil || !result.Verified || f.oldReads.Load() != 1 || f.currentReads.Load() != 1 {
					t.Fatalf("transition did not verify all downloads: %+v %v", result, err)
				}
			case "changed-effects":
				if err == nil || result.AttemptPath != "" || f.posts.Load() != 0 {
					t.Fatal("changed reviewed effects reached submission")
				}
				return
			case "refused":
				if err == nil || result.State != "pre_mutation_refusal" || f.committed.Load() {
					t.Fatalf("v2 refusal not preserved: %+v %v", result, err)
				}
			case "lost", "stale-current":
				if err == nil || result.State != "uncertain" || !f.committed.Load() {
					t.Fatalf("unverified current PDF did not retain uncertainty: %+v %v", result, err)
				}
				f.mode.Store("")
				recovered, err := ReconcileGuardedMinutes(f.options)
				if err != nil || !recovered.Verified || recovered.AttemptPath != result.AttemptPath || f.currentReads.Load() == 0 {
					t.Fatalf("transition did not reconcile exact current PDF: %+v %v", recovered, err)
				}
			}
			if _, err = SubmitGuardedMinutes(f.options); err == nil || f.posts.Load() != 1 || f.previews.Load() != 2 {
				t.Fatal("repeated transition made another preview or submit request")
			}
		})
	}
}

func TestGuardedSharedPDFRevisionHTTP(t *testing.T) {
	for _, mode := range []string{"success", "missing-v3", "moved-slot", "added-link", "lost", "forbidden-peer"} {
		t.Run(mode, func(t *testing.T) {
			f := newGuardedHTTPFixture(t, "pdf", "shared")
			if _, err := SubmitMinutes(f.legacy); err == nil {
				t.Fatal("legacy upload accepted explicitly shared revision")
			}
			if mode == "missing-v3" {
				f.mode.Store(mode)
				if path, err := PreviewGuardedMinutes(f.preview); err == nil || path != "" || f.previews.Load() != 1 || f.posts.Load() != 0 {
					t.Fatal("server without v3 preview accepted a shared attempt")
				}
				return
			}
			f.review(t)
			unconfirmed := f.options
			unconfirmed.ConfirmSharedRevision = false
			if _, err := SubmitGuardedMinutes(unconfirmed); err == nil || f.previews.Load() != 1 || f.posts.Load() != 0 {
				t.Fatal("missing explicit shared confirmation reached the server")
			}
			f.mode.Store(mode)
			result, err := SubmitGuardedMinutes(f.options)
			switch mode {
			case "success":
				if err != nil || !result.Verified || f.oldReads.Load() != 1 || f.currentReads.Load() != 1 {
					t.Fatalf("shared result did not verify all downloads: %+v %v", result, err)
				}
			case "moved-slot", "added-link":
				if err == nil || result.AttemptPath != "" || f.posts.Load() != 0 {
					t.Fatalf("changed shared effects reached a submission attempt: %+v %v", result, err)
				}
				return
			case "forbidden-peer":
				if err == nil || result.State != "pre_mutation_refusal" || f.committed.Load() {
					t.Fatalf("v3 peer denial did not preserve the refusal: %+v %v", result, err)
				}
			case "lost":
				if err == nil || result.State != "uncertain" || !f.committed.Load() {
					t.Fatalf("committed response loss did not retain uncertainty: %+v %v", result, err)
				}
				f.mode.Store("")
				recovered, err := ReconcileGuardedMinutes(f.options)
				if err != nil || !recovered.Verified || recovered.AttemptPath != result.AttemptPath || f.currentReads.Load() != 1 {
					t.Fatalf("shared revision did not reconcile through the complete current state: %+v %v", recovered, err)
				}
			}
			if _, err = SubmitGuardedMinutes(f.options); err == nil || f.posts.Load() != 1 || f.previews.Load() != 2 {
				t.Fatal("repeated shared revision made another preview or submit request")
			}
		})
	}
}

func TestGuardedOnePeerReplacementHTTP(t *testing.T) {
	for _, mode := range []string{"success", "missing-v4", "changed-copy", "wrong-peer-pdf", "lost", "forbidden-peer"} {
		t.Run(mode, func(t *testing.T) {
			f := newGuardedHTTPFixture(t, "pdf", "replacement")
			if _, err := SubmitMinutes(f.legacy); err == nil {
				t.Fatal("legacy upload accepted replacement")
			}
			if mode == "missing-v4" {
				f.mode.Store(mode)
				if path, err := PreviewGuardedMinutes(f.preview); err == nil || path != "" || f.previews.Load() != 1 || f.posts.Load() != 0 {
					t.Fatal("missing replacement interface allowed a write")
				}
				return
			}
			f.review(t)
			unconfirmed := f.options
			unconfirmed.ConfirmReplacement, unconfirmed.ConfirmSharedRevision = false, true
			if _, err := SubmitGuardedMinutes(unconfirmed); err == nil || f.previews.Load() != 1 || f.posts.Load() != 0 {
				t.Fatal("shared confirmation authorized replacement")
			}
			f.mode.Store(mode)
			result, err := SubmitGuardedMinutes(f.options)
			switch mode {
			case "success":
				if err != nil || !result.Verified || f.oldReads.Load() != 3 || f.currentReads.Load() != 1 {
					t.Fatalf("replacement did not verify all five downloads: %+v %v", result, err)
				}
			case "changed-copy":
				if err == nil || result.AttemptPath != "" || f.posts.Load() != 0 {
					t.Fatalf("occupied copy destination reached submission: %+v %v", result, err)
				}
				return
			case "forbidden-peer":
				if err == nil || result.State != "pre_mutation_refusal" || f.committed.Load() {
					t.Fatalf("peer authority refusal did not remain definite: %+v %v", result, err)
				}
			case "wrong-peer-pdf", "lost":
				if err == nil || result.State != "uncertain" || !f.committed.Load() {
					t.Fatalf("unverified replacement did not retain uncertainty: %+v %v", result, err)
				}
				f.mode.Store("")
				recovered, err := ReconcileGuardedMinutes(f.options)
				if err != nil || !recovered.Verified || recovered.AttemptPath != result.AttemptPath || f.oldReads.Load() < 3 {
					t.Fatalf("replacement did not reconcile both documents: %+v %v", recovered, err)
				}
			}
			if _, err := SubmitGuardedMinutes(f.options); err == nil || f.posts.Load() != 1 || f.previews.Load() != 2 {
				t.Fatal("repeat replacement issued another transfer or write")
			}
		})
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
