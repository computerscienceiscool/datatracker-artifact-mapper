package editor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadReceivedRevalidatesSavedChainWithoutRequests(t *testing.T) {
	f := snapshotFixture(t, "")
	r, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", filepath.Join(f.source.parent, "received")})
	if err != nil {
		t.Fatal(err)
	}
	before := f.gets.Load()
	got, err := ReadReceived(r.ReceiptJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.MarkdownBytes, f.content) || got.Receipt.Target.Session != "123" || len(got.ProtectedRoots) != 4 || f.gets.Load() != before {
		t.Fatal("received snapshot lost exact content, context, roots or performed HTTP")
	}
}

func TestReadReceivedRejectsChangedEvidence(t *testing.T) {
	for _, mode := range []string{"markdown", "metadata", "receipt-target", "approval", "association", "source", "unknown-field", "duplicate-field"} {
		t.Run(mode, func(t *testing.T) {
			f := snapshotFixture(t, "")
			r, err := Receive(ReceiveOptions{f.association, "snapshot-fixture", filepath.Join(f.source.parent, "received")})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(r.ReceiptJSON)
			if err != nil {
				t.Fatal(err)
			}
			var receipt SnapshotReceipt
			if json.Unmarshal(raw, &receipt) != nil {
				t.Fatal("fixture receipt")
			}
			switch mode {
			case "markdown":
				put(t, r.Markdown, []byte("changed\n"))
			case "metadata":
				put(t, r.Metadata, []byte(`{}`))
			case "receipt-target":
				receipt.Target.Session = "999"
				put(t, r.ReceiptJSON, encode(t, receipt))
			case "approval":
				receipt.TeamApprovalVerified = true
				put(t, r.ReceiptJSON, encode(t, receipt))
			case "association":
				put(t, f.association, []byte(`{}`))
			case "source":
				put(t, f.source.document, []byte("changed"))
			case "unknown-field":
				put(t, r.ReceiptJSON, append([]byte(`{"surprise":true,`), raw[1:]...))
			case "duplicate-field":
				put(t, r.ReceiptJSON, append([]byte(`{"operation":"wrong",`), raw[1:]...))
			}
			before := f.gets.Load()
			if _, err := ReadReceived(r.ReceiptJSON); err == nil {
				t.Fatal("changed receipt chain accepted")
			}
			if f.gets.Load() != before {
				t.Fatal("local validation contacted editor")
			}
		})
	}
}
