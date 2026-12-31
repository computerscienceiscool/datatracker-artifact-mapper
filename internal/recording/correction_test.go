package recording

import (
	"encoding/json"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCorrectionInputIsSeparateExplicitAndBounded(t *testing.T) {
	base := CorrectionInput{SchemaVersion: 1, DocumentID: "21", Title: "Corrected recording", URL: "https://media.invalid/new.mp4", Target: planner.MappedTarget{BaseURL: "http://127.0.0.1:8000", Group: "cswg", Meeting: "mcp-fictional", Session: "41"}}
	for _, mode := range []string{"valid", "missing-id", "leading-zero", "unknown-field", "duplicate-key", "invalid-url", "remote-origin", "bad-title", "create-input"} {
		t.Run(mode, func(t *testing.T) {
			i := base
			switch mode {
			case "missing-id":
				i.DocumentID = ""
			case "leading-zero":
				i.DocumentID = "021"
			case "invalid-url":
				i.URL = "https://user:pass@media.invalid/a"
			case "remote-origin":
				i.Target.BaseURL = "https://remote.invalid"
			case "bad-title":
				i.Title = " title "
			}
			raw, _ := json.Marshal(i)
			if mode == "unknown-field" {
				raw = append(raw[:len(raw)-1], []byte(`,"unexpected":true}`)...)
			}
			if mode == "duplicate-key" {
				raw = []byte(strings.Replace(string(raw), `"document_id":"21"`, `"document_id":"21","document_id":"22"`, 1))
			}
			if mode == "create-input" {
				raw, _ = json.Marshal(Input{SchemaVersion: 1, Title: base.Title, URL: base.URL, Target: base.Target})
			}
			path := filepath.Join(t.TempDir(), "intent.json")
			if e := os.WriteFile(path, raw, 0600); e != nil {
				t.Fatal(e)
			}
			got, source, e := ReadCorrectionInput(path)
			if (e == nil) != (mode == "valid") {
				t.Fatalf("mode=%s err=%v", mode, e)
			}
			if mode == "valid" && (got != base || source.Path != path || source.Bytes != int64(len(raw)) || source.SHA256 == "") {
				t.Fatal(got, source)
			}
		})
	}
}
