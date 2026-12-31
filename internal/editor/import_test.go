package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func requireLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("Linux import lock qualification")
	}
}

func importPlan(t *testing.T, origin string) (testFixture, Bundle, string) {
	t.Helper()
	f := fixture(t, []byte("# Fictional shared notes\n\n- original text café\n"))
	f.options.Origin = origin
	b, err := Build(f.options)
	if err != nil {
		t.Fatal(err)
	}
	path, _, _, err := WriteFiles(b, filepath.Join(f.parent, "editor-plan"))
	if err != nil {
		t.Fatal(err)
	}
	return f, b, path
}

func validReply(request *http.Request, body []byte, created bool) createReply {
	var input CreateRequest
	_ = json.Unmarshal(body, &input)
	size := int64(len([]byte(input.Content)))
	format := "markdown"
	return createReply{DocumentID: "doc-fixture-123", Title: input.Title, Format: &format, Bytes: &size, ContentSHA256: sha([]byte(input.Content)), EditorURL: "http://" + request.Host + "/?doc=doc-fixture-123", Created: &created}
}

func TestImportLostResponseRetriesSameIntentAndRecoversReceipts(t *testing.T) {
	requireLinux(t)
	var posts, created atomic.Int64
	var path string
	var expected []byte
	var expectedKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api/documents" || !bytes.Equal(body, expected) || r.Header.Get("Idempotency-Key") != expectedKey || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected generic import request or credentials")
		}
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "editor-import-attempt.json"))
		if err != nil {
			t.Error("request arrived before durable checkpoint")
			return
		}
		var a importAttempt
		if json.Unmarshal(raw, &a) != nil || len(a.Runs) == 0 || a.Runs[len(a.Runs)-1].State != "outcome-unknown" || a.IdempotencyKey != expectedKey {
			t.Error("checkpoint missing exact pending retry intent")
		}
		if posts.Load() == 1 {
			created.Add(1)
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(validReply(r, body, false))
	}))
	defer server.Close()
	f, b, p := importPlan(t, server.URL)
	path = p
	expected = b.RequestJSON
	expectedKey = b.Plan.IdempotencyKey
	sourceBefore, err := os.ReadFile(f.document)
	if err != nil {
		t.Fatal(err)
	}
	first, err := Import(ImportOptions{path, true})
	var failure *ImportFailure
	if !errors.As(err, &failure) || !failure.Attempted || !first.PostAttempted || first.Classification != "outcome-unknown" {
		t.Fatalf("lost response not retained: %#v %v", first, err)
	}
	associationPath := filepath.Join(filepath.Dir(path), "editor-association.json")
	if _, err := os.Stat(associationPath); !os.IsNotExist(err) {
		t.Fatal("uncertain response created association")
	}
	second, err := Import(ImportOptions{path, true})
	if err != nil {
		t.Fatal(err)
	}
	if second.DocumentID != "doc-fixture-123" || second.HTTPStatus != 200 || posts.Load() != 2 || created.Load() != 1 || second.AttemptCount != 2 {
		t.Fatalf("retry duplicated or lost intent: %#v", second)
	}
	raw, err := os.ReadFile(associationPath)
	if err != nil {
		t.Fatal(err)
	}
	var association Association
	if err := json.Unmarshal(raw, &association); err != nil {
		t.Fatal(err)
	}
	if association.Source.SHA256 != b.Plan.Source.SHA256 || association.Target.Session != "123" || association.IdempotencyKey != expectedKey || association.ImportedSHA256 != b.Plan.Markdown.SHA256 || association.Published {
		t.Fatal("association provenance incorrect")
	}
	third, err := Import(ImportOptions{path, true})
	if err != nil || third.Classification != "already-imported" || third.PostAttempted || posts.Load() != 2 {
		t.Fatalf("known success resent: %#v %v", third, err)
	}
	// A verified checkpoint can recreate a result/association after an interrupted
	// local finalization without contacting the editor again.
	if err := os.Remove(associationPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(path), "editor-import-result.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(ImportOptions{path, true}); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(associationPath)
	if err != nil || !bytes.Equal(raw, restored) || posts.Load() != 2 {
		t.Fatal("receipt recovery changed provenance or resent request")
	}
	sourceAfter, err := os.ReadFile(f.document)
	if err != nil || !bytes.Equal(sourceBefore, sourceAfter) {
		t.Fatal("source changed")
	}
	for _, name := range []string{"editor-import-attempt.json", "editor-association.json", "editor-import-result.json", "editor-import-result.md", ".editor-import.lock"} {
		info, err := os.Stat(filepath.Join(filepath.Dir(path), name))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("receipt not private: %s", name)
		}
	}
}

func TestImportRequiresConfirmationAndUnchangedInputs(t *testing.T) {
	requireLinux(t)
	var posts atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1); http.Error(w, "unexpected", 500) }))
	defer server.Close()
	f, b, path := importPlan(t, server.URL)
	if _, err := Import(ImportOptions{path, false}); err == nil || posts.Load() != 0 {
		t.Fatal("unconfirmed import sent request")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), ".editor-import.lock")); !os.IsNotExist(err) {
		t.Fatal("unconfirmed import created state")
	}
	bodyPath := filepath.Join(filepath.Dir(path), "editor-request.json")
	put(t, bodyPath, append(b.RequestJSON, ' '))
	if _, err := Import(ImportOptions{path, true}); err == nil || posts.Load() != 0 {
		t.Fatal("changed request sent")
	}
	put(t, bodyPath, b.RequestJSON)
	put(t, f.markdown, []byte("changed"))
	if _, err := Import(ImportOptions{path, true}); err == nil || posts.Load() != 0 {
		t.Fatal("changed Markdown sent")
	}
}

func TestImportLegacySliceAPlan(t *testing.T) {
	requireLinux(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(validReply(r, body, true))
	}))
	defer server.Close()
	_, b, path := importPlan(t, server.URL)
	b.Plan.ImportImplemented = false
	b.Plan.Blockers = append([]string{"editor_import_not_implemented"}, b.Plan.Blockers...)
	put(t, path, encode(t, b.Plan))
	if _, err := Import(ImportOptions{path, true}); err != nil {
		t.Fatalf("original slice-A plan refused: %v", err)
	}
}

func TestImportCheckpointAndConcurrentLock(t *testing.T) {
	requireLinux(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var posts atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		body, _ := io.ReadAll(r.Body)
		close(entered)
		<-release
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(validReply(r, body, true))
	}))
	defer server.Close()
	_, _, path := importPlan(t, server.URL)
	done := make(chan error, 1)
	go func() { _, err := Import(ImportOptions{path, true}); done <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first import did not enter")
	}
	_, err := Import(ImportOptions{path, true})
	if err == nil || posts.Load() != 1 {
		t.Error("concurrent import did not fail before sending")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestImportCannotPostWithoutWritableCheckpoint(t *testing.T) {
	requireLinux(t)
	if os.Geteuid() == 0 {
		t.Skip("permission behavior requires non-root")
	}
	var posts atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1) }))
	defer server.Close()
	_, _, path := importPlan(t, server.URL)
	dir := filepath.Dir(path)
	put(t, filepath.Join(dir, ".editor-import.lock"), nil)
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	if _, err := Import(ImportOptions{path, true}); err == nil || posts.Load() != 0 {
		t.Fatal("sent before durable checkpoint")
	}
}

func TestImportResponseValidationAndPrivacy(t *testing.T) {
	requireLinux(t)
	for _, problem := range []string{"401", "403", "409", "500", "invalid-json", "duplicate-json", "unknown-field", "hash", "bytes", "title", "format", "id", "url", "created", "missing-created", "missing-bytes", "oversized", "no-format"} {
		t.Run(problem, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				reply := validReply(r, body, true)
				switch problem {
				case "401":
					w.WriteHeader(401)
				case "403":
					w.WriteHeader(403)
				case "409":
					w.WriteHeader(409)
				case "500":
					w.WriteHeader(500)
				default:
					w.WriteHeader(201)
				}
				switch problem {
				case "401", "403", "409", "500":
					_, _ = w.Write([]byte("secret server detail"))
					return
				case "invalid-json":
					_, _ = w.Write([]byte("secret invalid response"))
					return
				case "hash":
					reply.ContentSHA256 = strings.Repeat("a", 64)
				case "bytes":
					n := int64(1)
					reply.Bytes = &n
				case "title":
					reply.Title = "different"
				case "format":
					s := "html"
					reply.Format = &s
				case "id":
					reply.DocumentID = "../escape"
				case "url":
					reply.EditorURL = "https://user:secret@outside.invalid/?doc=doc-fixture-123"
				case "created":
					v := false
					reply.Created = &v
				case "missing-created":
					reply.Created = nil
				case "missing-bytes":
					reply.Bytes = nil
				case "no-format":
					reply.Format = nil
				case "oversized":
					_, _ = w.Write(bytes.Repeat([]byte("x"), (64<<10)+1))
					return
				}
				raw, _ := json.Marshal(reply)
				if problem == "duplicate-json" {
					raw = append([]byte(`{"document_id":"doc-other",`), raw[1:]...)
				}
				if problem == "unknown-field" {
					raw = append([]byte(`{"secret":"server detail",`), raw[1:]...)
				}
				_, _ = w.Write(raw)
			}))
			defer server.Close()
			_, _, path := importPlan(t, server.URL)
			_, err := Import(ImportOptions{path, true})
			if problem == "no-format" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("invalid response accepted or leaked: %v", err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), "editor-association.json")); !os.IsNotExist(err) {
				t.Fatal("invalid response created association")
			}
			raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "editor-import-result.json"))
			if err != nil || bytes.Contains(raw, []byte("secret")) {
				t.Fatal("error receipt missing or leaked raw response")
			}
		})
	}
}

func TestImportDoesNotFollowRedirectsOrUseEnvironmentProxy(t *testing.T) {
	requireLinux(t)
	var outside atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { outside.Add(1) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target.URL+"/stolen")
		w.WriteHeader(307)
	}))
	defer server.Close()
	t.Setenv("HTTP_PROXY", target.URL)
	t.Setenv("HTTPS_PROXY", target.URL)
	t.Setenv("ALL_PROXY", target.URL)
	_, _, path := importPlan(t, server.URL)
	if _, err := Import(ImportOptions{path, true}); err == nil || outside.Load() != 0 {
		t.Fatal("redirect/proxy was used")
	}
}

func TestImportDeadlineRetainsUnknownCheckpoint(t *testing.T) {
	requireLinux(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.ReadAll(r.Body); <-r.Context().Done() }))
	defer server.Close()
	_, _, path := importPlan(t, server.URL)
	c, tr := importClient(50 * time.Millisecond)
	defer tr.CloseIdleConnections()
	_, err := importWithClient(ImportOptions{path, true}, c)
	if err == nil {
		t.Fatal("stalled response did not time out")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "editor-import-attempt.json"))
	if err != nil {
		t.Fatal(err)
	}
	var a importAttempt
	if json.Unmarshal(raw, &a) != nil || len(a.Runs) != 1 || a.Runs[0].State != "outcome-unknown" {
		t.Fatal("unknown checkpoint lost")
	}
}

func TestAttemptRejectsChangedIntentBeforeRetry(t *testing.T) {
	requireLinux(t)
	var posts atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1); http.Error(w, "unavailable", 503) }))
	defer server.Close()
	_, b, path := importPlan(t, server.URL)
	_, _ = Import(ImportOptions{path, true})
	b.Plan.IdempotencyKey = "dtmap-" + strings.Repeat("a", 64)
	put(t, path, encode(t, b.Plan))
	if _, err := Import(ImportOptions{path, true}); err == nil || posts.Load() != 1 {
		t.Fatal("attempt reused with changed intent")
	}
}

func TestImportPreservesExistingAssociationAndRejectsBlockedPlan(t *testing.T) {
	requireLinux(t)
	var posts atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(validReply(r, body, true))
	}))
	defer server.Close()
	_, _, path := importPlan(t, server.URL)
	if _, err := Import(ImportOptions{path, true}); err != nil {
		t.Fatal(err)
	}
	associationPath := filepath.Join(filepath.Dir(path), "editor-association.json")
	changed := []byte("private changed association")
	put(t, associationPath, changed)
	if _, err := Import(ImportOptions{path, true}); err == nil || posts.Load() != 1 {
		t.Fatal("changed association overwritten or request repeated")
	}
	raw, err := os.ReadFile(associationPath)
	if err != nil || !bytes.Equal(raw, changed) {
		t.Fatal("existing association changed")
	}
	f := fixture(t, []byte("![picture](media/image.png)\n"))
	f.options.Origin = server.URL
	b, err := Build(f.options)
	if err != nil {
		t.Fatal(err)
	}
	blocked, _, _, err := WriteFiles(b, filepath.Join(f.parent, "blocked-plan"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Import(ImportOptions{blocked, true}); err == nil || posts.Load() != 1 {
		t.Fatal("blocked image plan imported")
	}
}
