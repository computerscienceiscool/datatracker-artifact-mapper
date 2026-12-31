package minutes

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/catalog"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func writeSource(t *testing.T, path, name string) []byte {
	t.Helper()
	var raw bytes.Buffer
	archive := zip.NewWriter(&raw)
	file, err := archive.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	xml := `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`
	for _, text := range []string{"Name: " + name, "Title: Fictional minutes", "Date: 2026-12-18", "Participants: Alice; Bob"} {
		xml += "<w:p><w:r><w:t>" + text + "</w:t></w:r></w:p>"
	}
	xml += "</w:body></w:document>"
	if _, err := file.Write([]byte(xml)); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return raw.Bytes()
}

func write(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func encode(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

func fixture(t *testing.T) (Options, string, MappingRecord, catalog.Record) {
	t.Helper()
	parent := t.TempDir()
	root := filepath.Join(parent, "MCP source with spaces")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	writeSource(t, filepath.Join(root, "mcp-fixture.docx"), "mcp-fixture")
	c, err := catalog.Build(root)
	if err != nil {
		t.Fatal(err)
	}
	catalogPath, _, err := catalog.WriteFiles(c, filepath.Join(parent, "inventory"))
	if err != nil {
		t.Fatal(err)
	}
	mapping := MappingRecord{"mcp-fixture", planner.MappedTarget{BaseURL: "http://127.0.0.1:8000/", Group: "cswg", Meeting: "mcp-fixture", Session: "123"}, "minutes"}
	path := filepath.Join(parent, "mapping.jsonl")
	write(t, path, encode(t, mapping))
	return Options{Root: root, Catalog: catalogPath, Mapping: path, SourceName: "mcp-fixture"}, parent, mapping, c.Records[0]
}

func TestBuildMappingOnlyPlanAndPrivateEvidence(t *testing.T) {
	options, parent, _, record := fixture(t)
	first, err := Build(options)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Build(options)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("plan is not deterministic: %v", err)
	}
	p := first.Plan
	if p.Operation != "minutes-plan" || p.MaterialKind != "minutes" || p.EligibleForUpload ||
		!p.UploadImplemented || p.ConversionImplemented || p.TargetVerifiedOnline || len(p.Blockers) != 3 || len(p.Warnings) != 0 {
		t.Fatalf("incorrect implementation/eligibility flags: %#v", p)
	}
	if p.Source.SHA256 != record.SHA256 || p.Target.Session != "123" || p.Target.Group != "cswg" || p.Target.BaseURL != "http://127.0.0.1:8000" {
		t.Fatal("identity, target, or origin normalization mismatch")
	}
	if strings.Contains(string(encode(t, p)), "Alice") || strings.Contains(string(encode(t, p)), "participant_evidence") ||
		!strings.Contains(string(first.EvidenceJSON), "Alice; Bob") || p.Evidence.SHA256 != digest(first.EvidenceJSON) {
		t.Fatal("source people leaked into plan fields or were dropped from sidecar")
	}
	for _, binding := range []FileBinding{p.Catalog, p.Mapping} {
		raw, err := os.ReadFile(binding.Path)
		if err != nil || binding.SHA256 != digest(raw) {
			t.Fatal("input binding mismatch")
		}
	}
	output := filepath.Join(parent, "plan")
	jsonPath, mdPath, evidencePath, err := WriteFiles(first, output)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{jsonPath, mdPath, evidencePath} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("file is not private: %s %v", path, err)
		}
	}
	info, err := os.Stat(output)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("directory is not private")
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 3 {
		t.Fatal("unexpected temporary/output files")
	}
	if _, _, _, err := WriteFiles(first, output); err == nil {
		t.Fatal("existing output overwritten")
	}
	if _, _, _, err := WriteFiles(first, filepath.Join(options.Root, "forbidden")); err == nil {
		t.Fatal("output inside source accepted")
	}
	first.EvidenceJSON = []byte("tampered")
	bad := filepath.Join(parent, "bad")
	if _, _, _, err := WriteFiles(first, bad); err == nil {
		t.Fatal("unbound sidecar accepted")
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatal("invalid evidence created output")
	}
}

func TestMinutesMappingRefusals(t *testing.T) {
	for _, name := range []string{"missing", "duplicate", "wrong-kind", "missing-kind", "unknown-field", "duplicate-key", "remote", "credentials", "query", "missing-origin", "invalid-group", "invalid-session", "invalid-unselected"} {
		t.Run(name, func(t *testing.T) {
			options, _, record, _ := fixture(t)
			raw := encode(t, record)
			switch name {
			case "missing":
				record.SourceName = "other"
				raw = encode(t, record)
			case "duplicate":
				raw = append(raw, raw...)
			case "wrong-kind":
				record.MaterialKind = "slides"
				raw = encode(t, record)
			case "missing-kind":
				raw = bytes.ReplaceAll(raw, []byte(`,"material_kind":"minutes"`), nil)
			case "unknown-field":
				raw = append([]byte(`{"reviewed":true,`), raw[1:]...)
			case "duplicate-key":
				raw = append([]byte(`{"source_name":"mcp-fixture",`), raw[1:]...)
			case "remote":
				record.Target.BaseURL = "https://remote.invalid"
				raw = encode(t, record)
			case "credentials":
				record.Target.BaseURL = "http://user:secret@127.0.0.1:8000"
				raw = encode(t, record)
			case "query":
				record.Target.BaseURL += "?token=no"
				raw = encode(t, record)
			case "missing-origin":
				record.Target.BaseURL = ""
				raw = encode(t, record)
			case "invalid-group":
				record.Target.Group = "unresolved group"
				raw = encode(t, record)
			case "invalid-session":
				record.Target.Session = "0123"
				raw = encode(t, record)
			case "invalid-unselected":
				record.SourceName, record.Target.Session = "other", "not-a-session"
				raw = append(raw, encode(t, record)...)
			}
			write(t, options.Mapping, raw)
			if _, err := Build(options); err == nil {
				t.Fatal("invalid Minutes mapping accepted")
			}
		})
	}
}

func TestCatalogAndSelectedSourceRefusals(t *testing.T) {
	for _, name := range []string{"missing-name", "case-mismatch", "unresolved-name", "duplicate-path", "unknown-field", "duplicate-key", "traversal", "wrong-schema", "tampered-metadata", "tampered-hash", "changed-docx", "symlinked-source", "ambiguous-identity"} {
		t.Run(name, func(t *testing.T) {
			options, parent, _, record := fixture(t)
			raw := encode(t, record)
			switch name {
			case "missing-name":
				options.SourceName = "missing"
			case "case-mismatch":
				options.SourceName = "MCP-FIXTURE"
			case "unresolved-name":
				record.SourceName, record.SourceNameOrigin = "", "unresolved"
				raw = encode(t, record)
			case "duplicate-path":
				raw = append(raw, raw...)
			case "unknown-field":
				raw = append([]byte(`{"approval":true,`), raw[1:]...)
			case "duplicate-key":
				raw = append([]byte(`{"schema_version":1,`), raw[1:]...)
			case "traversal":
				record.RelativePath = "../outside.docx"
				record.SourcePath = filepath.Join(parent, "outside.docx")
				raw = encode(t, record)
			case "wrong-schema":
				record.SchemaVersion = 2
				raw = encode(t, record)
			case "tampered-metadata":
				record.ParticipantEvidence[0].Value = "Changed source people"
				raw = encode(t, record)
			case "tampered-hash":
				record.SHA256 = strings.Repeat("0", 64)
				raw = encode(t, record)
			case "changed-docx":
				writeSource(t, record.SourcePath, "changed-source")
			case "symlinked-source":
				outside := filepath.Join(parent, "outside.docx")
				writeSource(t, outside, "mcp-fixture")
				if err := os.Remove(record.SourcePath); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, record.SourcePath); err != nil {
					t.Fatal(err)
				}
			case "ambiguous-identity":
				writeSource(t, filepath.Join(options.Root, "another.docx"), "mcp-fixture")
				c, err := catalog.Build(options.Root)
				if err != nil {
					t.Fatal(err)
				}
				raw, err = catalog.JSONL(c)
				if err != nil {
					t.Fatal(err)
				}
			}
			write(t, options.Catalog, raw)
			if _, err := Build(options); err == nil {
				t.Fatal("invalid or stale catalog/source accepted")
			}
		})
	}
}
