package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func TestAuthenticationCommandGuards(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, command := range []string{"login", "auth-status"} {
		for _, args := range [][]string{{command, "--help"}, {command, "--password=FAKE_SECRET"}, {command, "unexpected"}, {command, "--datatracker-url", "https://example.org"}} {
			var out, errs bytes.Buffer
			code := run(args, &out, &errs)
			if args[len(args)-1] == "--help" {
				if code != 0 || !strings.Contains(errs.String(), command) {
					t.Fatal("auth help failed")
				}
			} else if code != 4 || out.Len() != 0 {
				t.Fatal("invalid auth invocation accepted")
			}
			if strings.Contains(errs.String(), "FAKE_SECRET") {
				t.Fatal("credential flag echoed")
			}
		}
	}
	var out, errs bytes.Buffer
	if code := run([]string{"auth-status"}, &out, &errs); code != 4 {
		t.Fatal("missing session reported authenticated")
	}
	var status map[string]any
	if json.Unmarshal(out.Bytes(), &status) != nil || status["authenticated"] != false {
		t.Fatal("status output is not explicit JSON")
	}
}
func TestSavedSessionSelectionForEveryOperation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	input := filepath.Join(root, "input")
	os.Mkdir(input, 0700)
	os.WriteFile(filepath.Join(input, "deck.pdf"), []byte("%PDF fictional auth test"), 0600)
	manifest := filepath.Join(input, "presentation.json")
	os.WriteFile(manifest, []byte(`{"title":"JJ auth mapping","summary":"Fictional metadata","summary_status":"human-approved","artifacts":{"pdf":"deck.pdf"}}`), 0600)
	p, e := planner.Build(planner.Options{Manifest: manifest, Kind: "slides", Meeting: "990", Session: "41", BaseURL: "http://127.0.0.1:8000"})
	if e != nil {
		t.Fatal(e)
	}
	source, _, e := planner.WriteFiles(p, filepath.Join(root, "plan"))
	if e != nil {
		t.Fatal(e)
	}
	jar, e := upload.DefaultCookieJar(p.Target.BaseURL)
	if e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(filepath.Dir(jar), 0700)
	os.WriteFile(jar, []byte("# Netscape HTTP Cookie File\n# dtmap origin: "+p.Target.BaseURL+"\n127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\tFICTIONAL_AUTH_COOKIE\n"), 0600)
	for _, command := range []string{"upload", "abstract-plan", "approval-plan", "revision-plan", "abstract-update", "approve", "revise", "links-plan", "links-update"} {
		plan := source
		switch command {
		case "abstract-update", "approve", "revise", "links-update":
			operation := map[string]string{"abstract-update": "slides-abstract-update", "approve": "slides-new-publication", "revise": "slides-file-revision", "links-update": "slides-related-links-update"}[command]
			raw, _ := json.Marshal(map[string]any{"schema_version": 1, "operation": operation, "source": p})
			plan = filepath.Join(root, command+".json")
			os.WriteFile(plan, raw, 0600)
		}
		selected, e := savedCookies(command, plan, "")
		if e != nil || selected != jar {
			t.Fatalf("%s did not select origin's saved login: %v", command, e)
		}
		selected, e = savedCookies(command, "nonexistent-plan", "/explicit/private.cookies")
		if e != nil || selected != "/explicit/private.cookies" {
			t.Fatal("explicit override changed")
		}
	}
	os.Remove(jar)
	if _, e = savedCookies("upload", source, ""); e == nil || !strings.Contains(e.Error(), "dtmap login") {
		t.Fatal("missing saved login not actionable")
	}
}
