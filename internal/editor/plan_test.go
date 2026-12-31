package editor

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/catalog"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

type testFixture struct {
	options                                            Options
	parent, root, document, catalog, mapping, markdown string
	plan                                               minutes.Plan
}

func put(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}
func encode(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

// Converter-independent prepared fixtures deliberately use fictional tool
// evidence; these tests qualify planning, not a fresh conversion invocation.
func fixture(t *testing.T, content []byte) testFixture {
	t.Helper()
	parent := t.TempDir()
	root := filepath.Join(parent, "MCP source with spaces")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	document := filepath.Join(root, "mcp-fictional.docx")
	var raw bytes.Buffer
	z := zip.NewWriter(&raw)
	f, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	xml := `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Name: mcp-fictional</w:t></w:r></w:p><w:p><w:r><w:t>Participants: Alice; Bob</w:t></w:r></w:p></w:body></w:document>`
	if _, err := f.Write([]byte(xml)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	put(t, document, raw.Bytes())
	c, err := catalog.Build(root)
	if err != nil {
		t.Fatal(err)
	}
	catalogPath, _, err := catalog.WriteFiles(c, filepath.Join(parent, "catalog"))
	if err != nil {
		t.Fatal(err)
	}
	mapping := filepath.Join(parent, "mapping.jsonl")
	mappingJSON, err := json.Marshal(minutes.MappingRecord{SourceName: "mcp-fictional", MaterialKind: "minutes", Target: planner.MappedTarget{BaseURL: "http://127.0.0.1:8000", Group: "cswg", Meeting: "fictional", Session: "123"}})
	if err != nil {
		t.Fatal(err)
	}
	put(t, mapping, append(mappingJSON, '\n'))
	bundle, err := minutes.Build(minutes.Options{Root: root, Catalog: catalogPath, Mapping: mapping, SourceName: "mcp-fictional"})
	if err != nil {
		t.Fatal(err)
	}
	path, _, _, err := minutes.WriteFiles(bundle, filepath.Join(parent, "prepared"))
	if err != nil {
		t.Fatal(err)
	}
	md := filepath.Join(parent, "prepared", "derivatives", "markdown", "minutes.md")
	if err := os.MkdirAll(filepath.Dir(md), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, md, content)
	p := bundle.Plan
	p.RequestedFormats = []string{"markdown"}
	p.ConversionImplemented = true
	p.Blockers = []string{"minutes_upload_not_implemented", "target_not_verified_online", "derivatives_require_human_review", "publish_minutes_format_not_selected"}
	p.Derivatives = []minutes.Derivative{{Format: "markdown", Status: "prepared", Converter: minutes.Converter{Name: "pandoc", Path: "/fictional-tools/pandoc", Version: "pandoc fictional fixture"}, Files: []minutes.ConvertedFile{{Path: "derivatives/markdown/minutes.md", SHA256: sha(content), Bytes: int64(len(content))}}}}
	put(t, path, encode(t, p))
	return testFixture{Options{path, "http://127.0.0.1:7025", "Fictional review notes"}, parent, root, document, catalogPath, mapping, md, p}
}

func TestOfflinePlanPreservesExactRequestAndPrivateContext(t *testing.T) {
	content := []byte("# Fictional notes\r\n\r\n- [x] café — reviewed\r\n\r\n[Reference](https://example.invalid/a?q=1#b)\r\n")
	f := fixture(t, content)
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "must not be called", 500)
	}))
	defer server.Close()
	f.options.Origin = server.URL
	fixed := func() (string, error) { return "dtmap-fictional-fixed-key", nil }
	a, err := build(f.options, fixed)
	if err != nil {
		t.Fatal(err)
	}
	b, err := build(f.options, fixed)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("fixed inputs/key not stable: %v", err)
	}
	if requests.Load() != 0 {
		t.Fatal("offline planner contacted editor")
	}
	p := a.Plan
	if !p.InputsReady || p.Eligible || !p.ImportImplemented || p.EligibleForUpload || p.EditorVerifiedOnline || len(p.Issues) != 0 || len(p.Blockers) != 1 {
		t.Fatalf("incorrect readiness/approval claims: %#v", p)
	}
	var request CreateRequest
	if err := json.Unmarshal(a.RequestJSON, &request); err != nil {
		t.Fatal(err)
	}
	if request.Content != string(content) || request.Title != f.options.Title || request.Format != "markdown" || request.Description != "" || len(request.Tags) != 0 || len(request.Collections) != 0 {
		t.Fatal("generic request differs from intended content")
	}
	for _, private := range []string{f.root, "Alice", `"target"`, `"session"`, `"source_name"`, p.IdempotencyKey} {
		if bytes.Contains(a.RequestJSON, []byte(private)) {
			t.Fatalf("mapper context leaked into create payload: %s", private)
		}
	}
	if p.Target.Session != "123" || p.Markdown.SHA256 != sha(content) || p.Request.SHA256 != sha(a.RequestJSON) {
		t.Fatal("source/request binding lost")
	}
	dir := filepath.Join(f.parent, "editor plan")
	planPath, reportPath, requestPath, err := WriteFiles(a, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{planPath, reportPath, requestPath} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("output not private")
		}
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("output directory not private")
	}
	saved, err := os.ReadFile(requestPath)
	if err != nil || !bytes.Equal(saved, a.RequestJSON) {
		t.Fatal("saved request not exact")
	}
	if _, _, _, err := WriteFiles(a, dir); err == nil {
		t.Fatal("existing output overwritten")
	}
	if _, _, _, err := WriteFiles(a, filepath.Join(f.root, "forbidden")); err == nil {
		t.Fatal("source archive accepted as output")
	}
	if _, _, _, err := WriteFiles(a, filepath.Join(filepath.Dir(f.options.MinutesPlan), "forbidden-editor-output")); err == nil {
		t.Fatal("prepared bundle accepted as output parent")
	}
	alias := filepath.Join(f.parent, "alias")
	if err := os.Symlink(f.root, alias); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := WriteFiles(a, filepath.Join(alias, "forbidden")); err == nil {
		t.Fatal("symlink alias into source accepted")
	}
	modified := a
	modified.RequestJSON = []byte("tampered")
	if _, _, _, err := WriteFiles(modified, filepath.Join(f.parent, "tampered")); err == nil {
		t.Fatal("unbound request accepted")
	}
}

func TestSavedIntentGetsOnePersistentKeyAndNewPlansGetNewKeys(t *testing.T) {
	f := fixture(t, []byte("# Notes\n"))
	a, err := Build(f.options)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(f.options)
	if err != nil {
		t.Fatal(err)
	}
	if a.Plan.IdempotencyKey == b.Plan.IdempotencyKey || len(a.Plan.IdempotencyKey) != 70 || !bytes.Equal(a.RequestJSON, b.RequestJSON) {
		t.Fatal("new plan must have distinct intent key and same content")
	}
	path, _, _, err := WriteFiles(a, filepath.Join(f.parent, "plan"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved Plan
	if err := json.Unmarshal(raw, &saved); err != nil || saved.IdempotencyKey != a.Plan.IdempotencyKey || saved.Request.SHA256 != a.Plan.Request.SHA256 {
		t.Fatal("persisted retry intent not stable")
	}
}

func TestInputAndTitleBounds(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content []byte
		title   string
		valid   bool
	}{
		{"empty", nil, "Title", false}, {"invalid-utf8", []byte{0xff}, "Title", false}, {"oversized", bytes.Repeat([]byte("a"), MaxContentBytes+1), "Title", false}, {"exact-limit", bytes.Repeat([]byte("a"), MaxContentBytes), "Title", true},
		{"no-title", []byte("text"), "", false}, {"title-controls", []byte("text"), "a\nb", false}, {"title-long", []byte("text"), strings.Repeat("é", 161), false}, {"unicode-limit", []byte("text"), strings.Repeat("é", 160), true}, {"title-whitespace", []byte("text"), " Title", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(t, tc.content)
			f.options.Title = tc.title
			_, err := Build(f.options)
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected validity: %v", err)
			}
		})
	}
}

func TestPreparedBundleIntegrityRefusals(t *testing.T) {
	for _, problem := range []string{"source", "catalog", "mapping", "evidence", "markdown", "schema", "unknown", "duplicate-json", "target", "warnings", "traversal", "symlink", "blocked", "duplicate-format", "missing-main", "plan-flags", "oversized-plan"} {
		t.Run(problem, func(t *testing.T) {
			f := fixture(t, []byte("# Notes\n"))
			p := f.plan
			switch problem {
			case "source":
				put(t, f.document, []byte("changed"))
			case "catalog":
				file, err := os.OpenFile(f.catalog, os.O_APPEND|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.WriteString("\n"); err != nil {
					t.Fatal(err)
				}
				if err := file.Close(); err != nil {
					t.Fatal(err)
				}
			case "mapping":
				put(t, f.mapping, []byte(`{"source_name":"wrong"}`))
			case "evidence":
				put(t, filepath.Join(filepath.Dir(f.options.MinutesPlan), "source-evidence.json"), []byte("{}"))
			case "markdown":
				put(t, f.markdown, []byte("changed"))
			case "schema":
				p.SchemaVersion = 2
			case "target":
				p.Target.Session = "999"
			case "warnings":
				p.Warnings = append(p.Warnings, "invented")
			case "traversal":
				p.Derivatives[0].Files[0].Path = "derivatives/markdown/../../source-evidence.json"
			case "symlink":
				if err := os.Remove(f.markdown); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(f.catalog, f.markdown); err != nil {
					t.Fatal(err)
				}
			case "blocked":
				p.Derivatives[0].Status = "blocked"
				p.Derivatives[0].Issue = "converter_missing"
				p.Derivatives[0].Files = []minutes.ConvertedFile{}
			case "duplicate-format":
				p.RequestedFormats = append(p.RequestedFormats, "markdown")
			case "missing-main":
				p.Derivatives[0].Files = []minutes.ConvertedFile{}
			case "plan-flags":
				p.EligibleForUpload = true
			}
			raw := encode(t, p)
			if problem == "unknown" {
				raw = append([]byte(`{"unrecognized":true,`), raw[1:]...)
			}
			if problem == "duplicate-json" {
				raw = append([]byte(`{"schema_version":1,`), raw[1:]...)
			}
			if problem == "oversized-plan" {
				raw = bytes.Repeat([]byte(" "), (4<<20)+1)
			}
			put(t, f.options.MinutesPlan, raw)
			if _, err := Build(f.options); err == nil {
				t.Fatal("invalid prepared bundle accepted")
			}
		})
	}
}

func TestPreparedAssetsAreCheckedThenRemainBlocked(t *testing.T) {
	f := fixture(t, []byte("# Notes\n\n![Picture](media/picture.png)\n"))
	asset := filepath.Join(filepath.Dir(f.markdown), "media", "picture.png")
	if err := os.Mkdir(filepath.Dir(asset), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, asset, []byte("fictional image"))
	p := f.plan
	p.Derivatives[0].Files = append(p.Derivatives[0].Files, minutes.ConvertedFile{Path: "derivatives/markdown/media/picture.png", SHA256: sha([]byte("fictional image")), Bytes: 15})
	put(t, f.options.MinutesPlan, encode(t, p))
	plan, err := Build(f.options)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Plan.InputsReady || len(plan.Plan.Issues) != 2 {
		t.Fatalf("image transfer falsely claimed: %v", plan.Plan.Issues)
	}
	put(t, asset, []byte("tampered"))
	if _, err := Build(f.options); err == nil {
		t.Fatal("changed asset ignored")
	}
}
