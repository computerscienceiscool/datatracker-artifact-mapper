package recording

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

func fixture(t *testing.T) (string, string, Input) {
	t.Helper()
	root := t.TempDir()
	inputDir := filepath.Join(root, "input")
	if err := os.Mkdir(inputDir, 0700); err != nil {
		t.Fatal(err)
	}
	input := Input{SchemaVersion: 1, Title: "Fictional recording", URL: "https://media.invalid/clip.mp4", Target: planner.MappedTarget{BaseURL: "http://127.0.0.1:8000", Group: "cswg", Meeting: "mcp-fictional", Session: "12"}}
	path := filepath.Join(inputDir, "recording.json")
	writeInput(t, path, input)
	return root, path, input
}

func writeInput(t *testing.T, path string, input Input) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildPrivateOfflinePlan(t *testing.T) {
	root, source, input := fixture(t)
	input.Target.BaseURL = "http://LOCALHOST:08000/"
	writeInput(t, source, input)
	before, _ := os.ReadFile(source)
	p, err := Build(source)
	if err != nil {
		t.Fatal(err)
	}
	if p.Mapping.Title != input.Title || p.Mapping.URL != input.URL || p.Target.BaseURL != "http://localhost:8000" || p.FormRoute != "/meeting/mcp-fictional/session/12/recordings" {
		t.Fatalf("wrong mapping: %+v", p)
	}
	if !p.InputValidated || p.Authenticated || p.ActorVerified || p.TargetVerifiedOnline || p.PermissionsChecked || p.LifecycleChecked || p.MediaVerified || p.TeamApprovalVerified || p.ServerMutationAttempted || p.CreationImplemented || p.EligibleForSubmission || len(p.Blockers) == 0 {
		t.Fatal("offline plan inferred execution or authority")
	}
	if p.Source.SHA256 != digest(before) || p.Source.Bytes != int64(len(before)) || p.Source.Path != source {
		t.Fatal("source binding mismatch")
	}
	dir := filepath.Join(root, "plan")
	planPath, reportPath, err := WriteFiles(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{planPath, reportPath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatal("non-private plan file")
		}
	}
	info, _ := os.Stat(dir)
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
		t.Fatal("non-private plan directory")
	}
	after, _ := os.ReadFile(source)
	if !bytes.Equal(before, after) {
		t.Fatal("input changed")
	}
	raw, _ := os.ReadFile(planPath)
	if !bytes.Contains(raw, []byte(`"operation": "recording-reference-plan"`)) {
		t.Fatal("wrong operation")
	}
}

func TestURLValidation(t *testing.T) {
	valid := []string{"https://www.youtube.com/watch?v=00000000001", "http://127.0.0.1:9/a.webm", "https://media.invalid/a.mp4?version=2#t=5", "http://[::1]:8000/a.mp4", "https://xn--r8jz45g.xn--zckzah/a.mp4"}
	for _, value := range valid {
		if !validMediaURL(value) {
			t.Errorf("valid URL rejected: %q", value)
		}
	}
	invalid := []string{"", "media.invalid/a.mp4", "//media.invalid/a.mp4", "ftp://media.invalid/a.mp4", "javascript:alert(1)", "data:video/mp4;base64,AAAA", "https://u:p@media.invalid/a.mp4", "https://@media.invalid/a.mp4", "\nhttps://media.invalid/a.mp4", "https://media.invalid/a.mp4\t", "https://media.invalid/a?x=%00", "https://media.invalid/a?x=%0d%0a", "https://media.invalid/a?x=%7f", "https://media.invalid/a?x=%zz", "https://media.invalid/a b", "https://media.invalid/a\\b", "https://media.invalid:", "https://media.invalid:65536/a", "https://media.invalid:0/a", "https://[not-an-ip]/a", "https://singlelabel/a", "https://-bad.invalid/a", "https://999.999.999.999/a"}
	for _, value := range invalid {
		if validMediaURL(value) {
			t.Errorf("invalid URL accepted: %q", value)
		}
	}
	prefix := "https://media.invalid/"
	boundary := prefix + strings.Repeat("x", 200-len(prefix))
	if !validMediaURL(boundary) || validMediaURL(boundary+"x") {
		t.Fatal("URL column boundary not enforced")
	}
}

func TestInputAndTargetRefusals(t *testing.T) {
	cases := map[string]func(*Input){
		"schema":               func(i *Input) { i.SchemaVersion = 2 },
		"empty title":          func(i *Input) { i.Title = "" },
		"title spaces":         func(i *Input) { i.Title = " trailing " },
		"title controls":       func(i *Input) { i.Title = "bad\ntext" },
		"title length":         func(i *Input) { i.Title = strings.Repeat("é", 256) },
		"URL":                  func(i *Input) { i.URL = "https://u:p@media.invalid/a" },
		"origin missing":       func(i *Input) { i.Target.BaseURL = "" },
		"remote target":        func(i *Input) { i.Target.BaseURL = "https://datatracker.invalid" },
		"origin credentials":   func(i *Input) { i.Target.BaseURL = "http://u:p@localhost:8000" },
		"origin path":          func(i *Input) { i.Target.BaseURL = "http://localhost:8000/path" },
		"origin query":         func(i *Input) { i.Target.BaseURL = "http://localhost:8000?x=1" },
		"empty port":           func(i *Input) { i.Target.BaseURL = "http://localhost:" },
		"group missing":        func(i *Input) { i.Target.Group = "" },
		"group path":           func(i *Input) { i.Target.Group = "../other" },
		"meeting missing":      func(i *Input) { i.Target.Meeting = "" },
		"meeting path":         func(i *Input) { i.Target.Meeting = "../other" },
		"session missing":      func(i *Input) { i.Target.Session = "" },
		"session zero":         func(i *Input) { i.Target.Session = "0" },
		"session leading zero": func(i *Input) { i.Target.Session = "012" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			_, path, input := fixture(t)
			change(&input)
			writeInput(t, path, input)
			if _, err := Build(path); err == nil {
				t.Fatal("invalid recording input accepted")
			}
		})
	}
	_, path, input := fixture(t)
	input.Title = strings.Repeat("é", 255)
	writeInput(t, path, input)
	if _, err := Build(path); err != nil {
		t.Fatal("255 Unicode characters should fit", err)
	}
}

func TestStrictSourceAndBounds(t *testing.T) {
	_, path, _ := fixture(t)
	original, _ := os.ReadFile(path)
	for name, raw := range map[string][]byte{
		"duplicate":    append(append([]byte{}, original[:len(original)-1]...), []byte(`,"title":"other"}`)...),
		"unknown":      append(append([]byte{}, original[:len(original)-1]...), []byte(`,"password":"fictional"}`)...),
		"extra JSON":   append(append([]byte{}, original...), original...),
		"invalid UTF8": []byte{'{', 0xff, '}'},
		"oversized":    bytes.Repeat([]byte(" "), int(MaxInputBytes)+1),
		"array":        []byte("[]"),
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Build(path); err == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
	if _, err := Build(filepath.Dir(path)); err == nil {
		t.Fatal("directory source accepted")
	}
	if _, err := Build(path + ".missing"); err == nil {
		t.Fatal("missing source accepted")
	}
	if err := os.WriteFile(path, append(original, bytes.Repeat([]byte(" "), int(MaxInputBytes)-len(original))...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(path); err != nil {
		t.Fatal("exact input byte limit rejected", err)
	}
}

func TestOutputProtectionAndSourceBinding(t *testing.T) {
	root, path, input := fixture(t)
	p, err := Build(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := WriteFiles(p, filepath.Join(filepath.Dir(path), "nested")); err == nil {
		t.Fatal("output in input directory accepted")
	}
	existing := filepath.Join(root, "existing")
	if err := os.Mkdir(existing, 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := WriteFiles(p, existing); err == nil {
		t.Fatal("existing output overwritten")
	}
	alias := filepath.Join(root, "alias")
	if os.Symlink(filepath.Dir(path), alias) == nil {
		if _, _, err := WriteFiles(p, filepath.Join(alias, "nested")); err == nil {
			t.Fatal("symlink bypass of input protection")
		}
	}
	input.Title = "Changed after planning"
	writeInput(t, path, input)
	out := filepath.Join(root, "changed")
	if _, _, err := WriteFiles(p, out); err == nil {
		t.Fatal("stale source accepted")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("stale plan reserved output")
	}
	p, err = Build(path)
	if err != nil {
		t.Fatal(err)
	}
	p.EligibleForSubmission = true
	if _, _, err := WriteFiles(p, out); err == nil {
		t.Fatal("forged eligibility accepted")
	}
}

func TestReportDoesNotRenderSuppliedHTMLOrLinks(t *testing.T) {
	_, path, input := fixture(t)
	input.Title = `![external](https://media.invalid/p.png) <script>alert(1)</script>`
	writeInput(t, path, input)
	p, err := Build(path)
	if err != nil {
		t.Fatal(err)
	}
	var html bytes.Buffer
	if err := goldmark.New(goldmark.WithExtensions(extension.GFM)).Convert([]byte(Markdown(p)), &html); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"<img", "<script", `<a href="https://media.invalid`} {
		if strings.Contains(html.String(), forbidden) {
			t.Fatal("supplied text became executable/link content")
		}
	}
}
