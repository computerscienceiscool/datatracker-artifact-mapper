package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIPlanAndExitContract(t *testing.T) {
	dir := t.TempDir()
	inputs := filepath.Join(dir, "inputs")
	os.Mkdir(inputs, 0700)
	os.WriteFile(filepath.Join(inputs, "deck.pdf"), []byte("%PDF JJ fixture"), 0600)
	manifest := filepath.Join(inputs, "presentation.json")
	os.WriteFile(manifest, []byte(`{"title":"JJ CLI example","summary_status":"ai-generated-unreviewed","artifacts":{"pdf":"deck.pdf"}}`), 0600)
	outDir := filepath.Join(dir, "plan")
	args := []string{"--manifest", manifest, "--kind", "slides", "--meeting", "mcp-503-cswg-workshop-status", "--session", "36233", "--output-dir", outDir, "--format", "json"}
	var out, errOut bytes.Buffer
	if code := run(args, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var plan map[string]any
	if json.Unmarshal(out.Bytes(), &plan) != nil {
		t.Fatal("stdout was not JSON")
	}
	if plan["eligible_for_upload"] != false {
		t.Fatal("unreviewed summary accepted")
	}
	if _, err := os.Stat(filepath.Join(outDir, "submission-plan.md")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := run(args, &out, &errOut); code != 3 {
		t.Fatalf("collision exit %d", code)
	}
	if out.Len() != 0 {
		t.Fatal("failure wrote stdout")
	}
}
func TestCLIRejectsBeforeWritingAndNeverUploads(t *testing.T) {
	cases := []struct {
		args []string
		code int
	}{{[]string{"plan"}, 2}, {[]string{"upload", "--confirm-upload", "--cookie-jar", "not-a-real-secret"}, 4}, {[]string{"--password=not-a-real-secret"}, 2}, {[]string{"minutes", "plan"}, 2}}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		if code := run(c.args, &out, &errOut); code != c.code {
			t.Fatalf("exit %d, expected %d", code, c.code)
		}
		if out.Len() != 0 {
			t.Fatal("failure stdout not empty")
		}
		if strings.Contains(errOut.String(), "not-a-real-secret") {
			t.Fatal("credential leaked")
		}
	}
}

func TestInvalidManifestDoesNotCreateOutput(t *testing.T) {
	root := t.TempDir()
	manifest := filepath.Join(root, "bad.json")
	os.WriteFile(manifest, []byte(`{"artifacts":{}}`), 0600)
	output := filepath.Join(root, "must-not-exist")
	args := []string{"plan", "--manifest", manifest, "--kind", "slides", "--meeting", "990", "--session", "1", "--output-dir", output}
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid manifest exit %d", code)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("invalid input created output")
	}
	if stdout.Len() != 0 {
		t.Fatal("invalid input wrote stdout")
	}
}

func TestAbstractCommandGuards(t *testing.T) {
	for _, command := range []string{"abstract-plan", "abstract-update"} {
		for _, args := range [][]string{{command, "--help"}, {command}, {command, "--unknown"}, {command, "unexpected"}} {
			var out, errs bytes.Buffer
			code := run(args, &out, &errs)
			if args[len(args)-1] == "--help" {
				if code != 0 || out.Len() != 0 || !strings.Contains(errs.String(), command) {
					t.Fatal("abstract help invalid")
				}
			} else if code != 4 || out.Len() != 0 {
				t.Fatal("invalid abstract command accepted")
			}
		}
	}
}

func TestApprovalCommandGuards(t *testing.T) {
	for _, command := range []string{"approval-plan", "approve"} {
		for _, args := range [][]string{{command, "--help"}, {command}, {command, "--unknown"}, {command, "unexpected"}} {
			var out, errs bytes.Buffer
			code := run(args, &out, &errs)
			if args[len(args)-1] == "--help" {
				if code != 0 || out.Len() != 0 || !strings.Contains(errs.String(), command) {
					t.Fatal("approval help invalid")
				}
			} else if code != 4 || out.Len() != 0 {
				t.Fatal("invalid approval command accepted")
			}
		}
	}
}

func TestRevisionCommandGuards(t *testing.T) {
	for _, command := range []string{"revision-plan", "revise"} {
		for _, args := range [][]string{{command, "--help"}, {command}, {command, "--unknown"}, {command, "unexpected"}} {
			var out, errs bytes.Buffer
			code := run(args, &out, &errs)
			if args[len(args)-1] == "--help" {
				if code != 0 || out.Len() != 0 || !strings.Contains(errs.String(), command) {
					t.Fatal("revision help invalid")
				}
			} else if code != 4 || out.Len() != 0 {
				t.Fatal("invalid revision command accepted")
			}
		}
	}
}
