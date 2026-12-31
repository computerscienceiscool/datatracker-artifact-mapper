package editor

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type receiveFixture struct {
	source      testFixture
	association string
	server      *httptest.Server
	gets        *atomic.Int64
	meta        SnapshotMetadata
	content     []byte
}

func snapshotFixture(t *testing.T, problem string) receiveFixture {
	t.Helper()
	requireLinux(t)
	content := []byte("# Frozen selected notes\n\n- reviewed version café\n")
	size := int64(len(content))
	meta := SnapshotMetadata{SnapshotID: "snapshot-fixture", DocumentID: "doc-fixture-123", Label: "Frozen fixture", CreatedAt: "2026-12-30T15:04:05Z", Bytes: &size, ContentSHA256: sha(content), TextCID: "opaque-text-cid", ReplicaCID: "opaque-replica-cid"}
	var gets atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/api/documents" {
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(validReply(r, body, true))
			return
		}
		gets.Add(1)
		if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("snapshot intake attempted mutation or credentials")
		}
		if r.URL.Path == "/api/snapshots/snapshot-fixture" {
			m := meta
			switch problem {
			case "metadata-403":
				http.Error(w, "secret unrelated response", 403)
				return
			case "metadata-404":
				http.Error(w, "missing", 404)
				return
			case "wrong-document":
				m.DocumentID = "doc-wrong"
			case "wrong-snapshot":
				m.SnapshotID = "snapshot-wrong"
			case "missing-bytes":
				m.Bytes = nil
			case "empty":
				n := int64(0)
				m.Bytes = &n
			case "oversized":
				n := int64(MaxSnapshotBytes + 1)
				m.Bytes = &n
			case "hash":
				m.ContentSHA256 = strings.Repeat("a", 64)
			case "bad-hash":
				m.ContentSHA256 = "not-a-hash"
			case "label":
				m.Label = "\ninvalid"
			case "created-at":
				m.CreatedAt = "yesterday"
			case "cid":
				m.ReplicaCID = ""
			case "invalid-utf8":
				n := int64(1)
				m.Bytes = &n
				m.ContentSHA256 = sha([]byte{0xff})
			case "stall":
				<-r.Context().Done()
				return
			}
			raw, _ := json.Marshal(m)
			if problem == "unknown-field" {
				raw = append([]byte(`{"unknown":true,`), raw[1:]...)
			}
			if problem == "duplicate-json" {
				raw = append([]byte(`{"document_id":"wrong",`), raw[1:]...)
			}
			if problem == "malformed" {
				raw = []byte("secret malformed response")
			}
			_, _ = w.Write(raw)
			return
		}
		if r.URL.Path != "/api/snapshots/snapshot-fixture/export" || r.URL.RawQuery != "format=markdown" {
			t.Error("read something other than the selected frozen Markdown")
			http.NotFound(w, r)
			return
		}
		switch problem {
		case "export-500":
			http.Error(w, "private server detail", 500)
			return
		case "changed-bytes":
			_, _ = w.Write([]byte("wrong text"))
			return
		case "invalid-utf8":
			_, _ = w.Write([]byte{0xff})
			return
		}
		_, _ = w.Write(content)
	}))
	t.Cleanup(server.Close)
	f, _, plan := importPlan(t, server.URL)
	result, err := Import(ImportOptions{plan, true})
	if err != nil {
		t.Fatal(err)
	}
	return receiveFixture{f, result.AssociationPath, server, &gets, meta, content}
}

func TestReceiveSelectedSnapshotAndPreserveOriginals(t *testing.T) {
	f := snapshotFixture(t, "")
	originals := map[string][]byte{}
	for _, p := range []string{f.source.document, f.source.markdown, f.association} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		originals[p] = raw
	}
	out := filepath.Join(f.source.parent, "received-one")
	result, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", out})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(result.Markdown)
	if err != nil || !bytes.Equal(raw, f.content) {
		t.Fatal("snapshot bytes changed")
	}
	var receipt SnapshotReceipt
	raw, err = os.ReadFile(result.ReceiptJSON)
	if err != nil || json.Unmarshal(raw, &receipt) != nil {
		t.Fatal("receipt invalid")
	}
	if receipt.Snapshot.DocumentID != "doc-fixture-123" || receipt.Snapshot.SnapshotID != "snapshot-fixture" || receipt.Markdown.SHA256 != sha(f.content) || receipt.ImportedMarkdown.SHA256 == receipt.Markdown.SHA256 || receipt.ServerMutationAttempted || receipt.TeamApprovalVerified || receipt.EligibleForUpload {
		t.Fatalf("receipt lost provenance or inferred approval: %#v", receipt)
	}
	metaRaw, err := os.ReadFile(result.Metadata)
	if err != nil || sha(metaRaw) != receipt.Metadata.SHA256 {
		t.Fatal("metadata response not bound")
	}
	for _, p := range []string{result.ReceiptJSON, result.ReceiptMarkdown, result.Markdown, result.Metadata} {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("snapshot output not private")
		}
	}
	info, err := os.Stat(out)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("output directory not private")
	}
	if _, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", out}); err == nil || f.gets.Load() != 2 {
		t.Fatal("existing output was overwritten or queried again")
	}
	if _, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", filepath.Join(f.source.parent, "received-two")}); err != nil {
		t.Fatal(err)
	}
	if current, err := os.ReadFile(result.ReceiptJSON); err != nil || !bytes.Equal(current, raw) {
		t.Fatal("old snapshot receipt changed")
	}
	for p, expected := range originals {
		current, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(current, expected) {
			t.Fatalf("input changed: %s", p)
		}
	}
}

func TestReceiveRefusesInvalidMetadataOrExportAndRemovesOutput(t *testing.T) {
	for _, problem := range []string{"metadata-403", "metadata-404", "wrong-document", "wrong-snapshot", "missing-bytes", "empty", "oversized", "hash", "bad-hash", "label", "created-at", "cid", "invalid-utf8", "unknown-field", "duplicate-json", "malformed", "export-500", "changed-bytes"} {
		t.Run(problem, func(t *testing.T) {
			f := snapshotFixture(t, problem)
			out := filepath.Join(f.source.parent, "invalid-output")
			_, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", out})
			if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "private server detail") {
				t.Fatalf("invalid snapshot accepted or leaked: %v", err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("failed intake retained partial output")
			}
		})
	}
}

func TestReceivePreflightDoesNotQueryOrOverwriteInputs(t *testing.T) {
	f := snapshotFixture(t, "")
	for _, id := range []string{"", "https://example.invalid/snapshot", "../snapshot", "snapshot?latest=1", "snapshot/escape"} {
		if _, err := Receive(ReceiveOptions{f.association, id, filepath.Join(f.source.parent, "bad-id")}); err == nil {
			t.Fatal("invalid snapshot ID accepted")
		}
	}
	for _, out := range []string{filepath.Join(f.source.root, "forbidden"), filepath.Join(filepath.Dir(f.association), "forbidden"), filepath.Join(filepath.Dir(f.source.options.MinutesPlan), "forbidden")} {
		if _, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", out}); err == nil {
			t.Fatal("input-tree output accepted")
		}
	}
	alias := filepath.Join(f.source.parent, "alias")
	if err := os.Symlink(f.source.root, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", filepath.Join(alias, "forbidden")}); err == nil {
		t.Fatal("source alias accepted")
	}
	var a Association
	raw, err := os.ReadFile(f.association)
	if err != nil || json.Unmarshal(raw, &a) != nil {
		t.Fatal("fixture association unreadable")
	}
	a.DocumentID = "doc-other"
	put(t, f.association, encode(t, a))
	if _, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", filepath.Join(f.source.parent, "forged")}); err == nil {
		t.Fatal("forged association accepted")
	}
	if f.gets.Load() != 0 {
		t.Fatal("preflight made a remote request")
	}
}

func TestReceiveRejectsRedirectAndBoundsDeadline(t *testing.T) {
	f := snapshotFixture(t, "stall")
	c, tr := importClient(50 * time.Millisecond)
	defer tr.CloseIdleConnections()
	out := filepath.Join(f.source.parent, "timeout")
	if _, err := receiveWithClient(ReceiveOptions{f.association, "snapshot-fixture", out}, c); err == nil {
		t.Fatal("stalled snapshot did not time out")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("timed-out intake retained output")
	}
	var followed atomic.Int64
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed.Add(1) }))
	defer redirect.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(validReply(r, body, true))
			return
		}
		w.Header().Set("Location", redirect.URL+"/private")
		w.WriteHeader(302)
	}))
	defer server.Close()
	s, _, plan := importPlan(t, server.URL)
	result, err := Import(ImportOptions{plan, true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Receive(ReceiveOptions{result.AssociationPath, "snapshot-fixture", filepath.Join(s.parent, "redirect")}); err == nil || followed.Load() != 0 {
		t.Fatal("snapshot redirect followed")
	}
}
