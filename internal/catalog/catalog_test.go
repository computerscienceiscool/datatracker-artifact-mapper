package catalog

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

func writeDOCX(t *testing.T, root, name, body string) []byte {
	t.Helper()
	return writeParts(t, root, name, map[string]string{"word/document.xml": `<w:document xmlns:w="` + wordNS + `"><w:body>` + body + `</w:body></w:document>`})
}

func writeParts(t *testing.T, root, name string, parts map[string]string) []byte {
	t.Helper()
	var raw bytes.Buffer
	archive := zip.NewWriter(&raw)
	for name, text := range parts {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return raw.Bytes()
}

func p(text string) string {
	return `<w:p><w:r><w:t>` + text + `</w:t></w:r></w:p>`
}

func has(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func TestBuildDeterministicCatalogAndLiteralEvidence(t *testing.T) {
	root := t.TempDir()
	body := `<w:p><w:r><w:t>Na</w:t></w:r><w:hyperlink><w:r><w:t>me: mcp-001-example</w:t></w:r></w:hyperlink></w:p>` +
		p("Title: Fictional meeting – café &amp; review") + p("Date: 2026-12-18 15:00 PST") +
		p("Participants: Alice; Bob") + p("Chair: Alice")
	raw := writeDOCX(t, root, "mcp-001-example.docx", body)
	writeDOCX(t, root, "nested/z.DOCX", p("Title: Another fixture"))
	if err := os.WriteFile(filepath.Join(root, "ignore.txt"), []byte("not a DOCX"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := JSONL(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := JSONL(second)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("unstable inventory: %v", err)
	}
	if len(first.Records) != 2 || first.Records[0].RelativePath != "mcp-001-example.docx" || first.Records[1].RelativePath != "nested/z.DOCX" {
		t.Fatalf("unexpected records: %#v", first.Records)
	}
	r := first.Records[0]
	digest := sha256.Sum256(raw)
	if r.SourceName != "mcp-001-example" || r.SourceNameOrigin != "embedded-name" || r.SHA256 != hex.EncodeToString(digest[:]) || r.Bytes != int64(len(raw)) || r.ReviewRequired {
		t.Fatalf("incorrect identity/hash/review: %#v", r)
	}
	if !reflect.DeepEqual(r.TitleEvidence, []Evidence{{"Fictional meeting – café & review", "title", 2}}) ||
		!reflect.DeepEqual(r.DateTimeEvidence, []Evidence{{"2026-12-18 15:00 PST", "date", 3}}) ||
		!reflect.DeepEqual(r.ParticipantEvidence, []Evidence{{"Alice; Bob", "participants", 4}, {"Alice", "chair", 5}}) {
		t.Fatalf("incorrect literal metadata: %#v", r)
	}
	for _, line := range bytes.Split(bytes.TrimSpace(a), []byte("\n")) {
		if !json.Valid(line) {
			t.Fatal("catalog record is not JSONL")
		}
	}
	unchanged, err := os.ReadFile(filepath.Join(root, "mcp-001-example.docx"))
	if err != nil || !bytes.Equal(unchanged, raw) {
		t.Fatal("source changed")
	}
}

func TestMissingConflictingAndDuplicateMetadata(t *testing.T) {
	for _, test := range []struct {
		name, body, identity, origin string
		flags                        []string
	}{
		{"fallback.docx", p("Meeting body"), "fallback", "filename-stem", []string{"source_name_from_filename", "title_evidence_missing", "date_time_evidence_missing", "participant_evidence_missing"}},
		{"conflict.docx", p("Name: first") + p("Name: second"), "", "unresolved", []string{"ambiguous_embedded_source_name"}},
		{"invalid.docx", p("Name: identity.docx"), "", "unresolved", []string{"invalid_embedded_source_name"}},
		{"mcp-001.docx", p("Name: mcp-001") + p("Name: mcp-001") + p("Title: A") + p("Title: B"), "mcp-001", "embedded-name", []string{"multiple_title_values"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeDOCX(t, root, test.name, test.body)
			result, err := Build(root)
			if err != nil {
				t.Fatal(err)
			}
			r := result.Records[0]
			if r.SourceName != test.identity || r.SourceNameOrigin != test.origin || !r.ReviewRequired {
				t.Fatalf("incorrect identity evidence: %#v", r)
			}
			for _, flag := range test.flags {
				if !has(r.Warnings, flag) {
					t.Fatalf("missing %s: %#v", flag, r.Warnings)
				}
			}
		})
	}
	root := t.TempDir()
	writeDOCX(t, root, "a.docx", p("Name: duplicate"))
	writeDOCX(t, root, "nested/b.docx", p("Name: duplicate"))
	c, err := Build(root)
	if err != nil || len(c.Records) != 2 {
		t.Fatalf("duplicates were dropped: %v", err)
	}
	for _, record := range c.Records {
		if !has(record.Warnings, "duplicate_source_name") {
			t.Fatal("duplicate identity not flagged")
		}
	}
}

func TestBrokenDOCXRetainsFileEvidence(t *testing.T) {
	for _, test := range []struct{ name, xml string }{
		{"missing", ""},
		{"invalid", "<w:document"},
		{"foreign", "<body><p>Name: wrong</p></body>"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			parts := map[string]string{}
			if test.xml != "" {
				parts["word/document.xml"] = test.xml
			}
			raw := writeParts(t, root, test.name+".docx", parts)
			c, err := Build(root)
			if err != nil || len(c.Records) != 1 {
				t.Fatalf("file evidence missing: %v", err)
			}
			r := c.Records[0]
			if !has(r.Warnings, "docx_extraction_failed") || r.SourceName != "" || !r.ReviewRequired || r.Bytes != int64(len(raw)) || len(r.SHA256) != 64 {
				t.Fatalf("bad extraction handling: %#v", r)
			}
		})
	}
}

func TestTitleStyleTrackedChangesAndSymlinkSkipping(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeDOCX(t, root, "styled.docx", `<w:p><w:pPr><w:pStyle w:val="Title"/></w:pPr><w:ins><w:r><w:t>Styled title</w:t></w:r></w:ins></w:p>`)
	writeDOCX(t, outside, "external.docx", p("Name: must-not-be-read"))
	if err := os.Symlink(filepath.Join(outside, "external.docx"), filepath.Join(root, "linked.docx")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked-directory")); err != nil {
		t.Fatal(err)
	}
	c, err := Build(root)
	if err != nil || len(c.Records) != 1 || len(c.Skipped) != 2 {
		t.Fatalf("symlink traversal or missing skip evidence: %#v %v", c, err)
	}
	if c.Records[0].TitleEvidence[0].Value != "Styled title" || !has(c.Records[0].Warnings, "tracked_changes_present") {
		t.Fatal("styled/changed title not identified")
	}
}

func TestPrivateOutputAndSourceConfinement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "archive")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	writeDOCX(t, root, "a.docx", p("Name: a"))
	c, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{root, filepath.Join(root, "generated")} {
		if _, _, err := WriteFiles(c, target); err == nil {
			t.Fatal("output inside archive accepted")
		}
	}
	link := filepath.Join(parent, "archive-link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := WriteFiles(c, filepath.Join(link, "generated")); err == nil {
		t.Fatal("output through archive symlink accepted")
	}
	output := filepath.Join(parent, "catalog")
	jsonPath, mdPath, err := WriteFiles(c, output)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		path string
		mode os.FileMode
	}{{output, 0700}, {jsonPath, 0600}, {mdPath, 0600}} {
		info, err := os.Stat(item.path)
		if err != nil || info.Mode().Perm() != item.mode {
			t.Fatalf("incorrect private mode: %s %v", item.path, err)
		}
	}
	before, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := WriteFiles(c, output); err == nil {
		t.Fatal("existing output replaced")
	}
	after, err := os.ReadFile(jsonPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("existing catalog was changed")
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 2 {
		t.Fatal("unexpected temporary or output files")
	}
	if !strings.Contains(Markdown(c), "evidence, not verified people") {
		t.Fatal("evidence boundary missing")
	}
}

func TestExplicitRootAndEmptyCatalog(t *testing.T) {
	for _, root := range []string{"", filepath.Join(t.TempDir(), "missing")} {
		if _, err := Build(root); err == nil {
			t.Fatal("invalid root accepted")
		}
	}
	c, err := Build(t.TempDir())
	if err != nil || len(c.Records) != 0 {
		t.Fatalf("empty archive failed: %v", err)
	}
	data, err := JSONL(c)
	if err != nil || len(data) != 0 || !strings.Contains(Markdown(c), "No regular DOCX") {
		t.Fatal("incorrect empty catalog")
	}
}
