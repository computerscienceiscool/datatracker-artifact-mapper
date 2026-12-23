package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDateCheckCommand(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {}, {"--unknown"}, {"unexpected"}, {"--plan", "/nonexistent/jj-date-plan"}} {
		var out, errs bytes.Buffer
		code := run(append([]string{"date-check"}, args...), &out, &errs)
		if len(args) == 1 && args[0] == "--help" {
			if code != 0 || !strings.Contains(errs.String(), "GET requests only") {
				t.Fatal("help contract")
			}
		} else if code != 4 {
			t.Fatalf("args=%v code=%d", args, code)
		}
		if out.Len() != 0 {
			t.Fatal("invalid invocation wrote stdout")
		}
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(source, "deck.pdf"), []byte("%PDF fixture"), 0600)
	manifest := filepath.Join(source, "presentation.json")
	os.WriteFile(manifest, []byte(`{"title":"JJ date CLI fixture","summary_status":"human-approved","artifacts":{"pdf":"deck.pdf"}}`), 0600)
	plan := filepath.Join(dir, "plan")
	var out, errs bytes.Buffer
	if code := run([]string{"plan", "--manifest", manifest, "--kind", "slides", "--meeting", "990", "--session", "41", "--output-dir", plan}, &out, &errs); code != 0 {
		t.Fatal(code, errs.String())
	}
	out.Reset()
	errs.Reset()
	if code := run([]string{"date-check", "--plan", filepath.Join(plan, "submission-plan.json")}, &out, &errs); code != 3 {
		t.Fatal(code, errs.String())
	}
	var result struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(out.Bytes(), &result) != nil || result.Status != "missing-source-date" || errs.Len() != 0 {
		t.Fatal("unknown result must be machine readable")
	}
}
