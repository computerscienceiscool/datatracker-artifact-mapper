package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordingCommandPlanAndRefusals(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(source, "recording.json")
	data := `{"schema_version":1,"title":"Fictional recording","url":"https://media.invalid/clip.mp4","target":{"base_url":"http://127.0.0.1:8000","group":"cswg","meeting":"mcp-fictional","session":"12"}}`
	if err := os.WriteFile(input, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	directory := filepath.Join(root, "plan")
	if status := run([]string{"recording", "plan", "--input", input, "--output-dir", directory}, &out, &errOut); status != 0 {
		t.Fatalf("status %d: %s", status, errOut.String())
	}
	var result map[string]string
	if json.Unmarshal(out.Bytes(), &result) != nil || result["plan_json"] != filepath.Join(directory, "recording-plan.json") {
		t.Fatal("missing result paths")
	}
	if strings.Contains(out.String(), "media.invalid") || strings.Contains(out.String(), "Fictional recording") {
		t.Fatal("input content leaked to stdout")
	}
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"recording", "--help"}, 0},
		{[]string{"recording", "plan", "--help"}, 0},
		{[]string{"recording"}, 2},
		{[]string{"recording", "upload"}, 2},
		{[]string{"recording", "create"}, 2},
		{[]string{"recording", "plan"}, 2},
		{[]string{"recording", "plan", "--input", input, "--output-dir", directory, "--cookie-jar", "private"}, 2},
		{[]string{"recording", "plan", "--input", input, "--output-dir", directory, "extra"}, 2},
		{[]string{"recording", "plan", "--input", input, "--output-dir", directory}, 3},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			out.Reset()
			errOut.Reset()
			if got := run(tc.args, &out, &errOut); got != tc.want {
				t.Fatalf("got %d want %d: %s", got, tc.want, errOut.String())
			}
		})
	}
}

func TestRecordingTargetCommandRefusals(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"recording", "target-check", "--help"}, 0},
		{[]string{"recording", "target-check"}, 2},
		{[]string{"recording", "target-check", "--plan", "missing"}, 2},
		{[]string{"recording", "target-check", "--plan", "missing", "--output-dir", "unused"}, 2},
		{[]string{"recording", "target-check", "--plan", "missing", "--output-dir", "unused", "--cookie-jar", "private"}, 2},
		{[]string{"recording", "target-check", "--plan", "missing", "--output-dir", "unused", "--confirm-upload"}, 2},
	} {
		var out, errOut bytes.Buffer
		if got := run(tc.args, &out, &errOut); got != tc.want {
			t.Fatalf("got %d want %d: %s", got, tc.want, errOut.String())
		}
		if out.Len() != 0 {
			t.Fatal("refused command emitted target data")
		}
	}
}
