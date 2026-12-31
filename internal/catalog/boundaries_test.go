package catalog

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDatesStayLiteralAndDifferentLabelsAreNotConflicts(t *testing.T) {
	root := t.TempDir()
	writeDOCX(t, root, "time.docx", p("Date: December 18")+p("Time: 15:00 Pacific")+p("Start time: 15:00")+p("End time: 16:00"))
	c, err := Build(root)
	if err != nil || len(c.Records[0].DateTimeEvidence) != 4 || has(c.Records[0].Warnings, "multiple_date_time_values") {
		t.Fatalf("complementary labels treated as conflicting: %#v %v", c, err)
	}
	writeDOCX(t, root, "repeated.docx", p("Date: December 18")+p("Date: December 19"))
	c, err = Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if !has(c.Records[0].Warnings, "multiple_date_time_values") {
		t.Fatal("multiple values for the same date label not flagged")
	}
}

func TestExplicitBreakCannotBecomeInventedSourceIdentity(t *testing.T) {
	root := t.TempDir()
	writeDOCX(t, root, "break.docx", `<w:p><w:r><w:t>Name: first</w:t><w:br/><w:t>Title: second</w:t></w:r></w:p>`)
	c, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Records[0]
	if r.SourceName != "" || !has(r.Warnings, "invalid_embedded_source_name") || r.NameEvidence[0].Value != "first\nTitle: second" {
		t.Fatalf("line break was lost or identity invented: %#v", r)
	}
}

func TestCorruptZIPAndDuplicateDocumentParts(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "corrupt.docx"), []byte("not a zip archive"), 0600); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	archive := zip.NewWriter(&raw)
	for i := 0; i < 2; i++ {
		file, err := archive.Create("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("unused")); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "duplicate.docx"), raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Build(root)
	if err != nil || len(c.Records) != 2 {
		t.Fatalf("missing bad-file evidence: %v", err)
	}
	if !has(c.Records[0].Warnings, "invalid_docx_zip") || !has(c.Records[1].Warnings, "duplicate_document_xml") {
		t.Fatal("bad ZIP/duplicate parts not identified")
	}
}

func TestOversizedSourcesAreRefusedBeforeOutput(t *testing.T) {
	root := t.TempDir()
	file, err := os.Create(filepath.Join(root, "oversized.docx"))
	if err != nil {
		t.Fatal(err)
	}
	truncateErr := file.Truncate(maxSourceBytes + 1)
	closeErr := file.Close()
	if truncateErr != nil || closeErr != nil {
		t.Fatalf("cannot create sparse fixture: %v %v", truncateErr, closeErr)
	}
	if _, err := Build(root); err == nil {
		t.Fatal("oversized input accepted")
	}
}

func TestWordRootAndNamespaceAreRequired(t *testing.T) {
	root := t.TempDir()
	writeParts(t, root, "wrong.docx", map[string]string{"word/document.xml": `<wrapper xmlns:w="` + wordNS + `"><w:body>` + p("Name: wrong") + `</w:body></wrapper>`})
	c, err := Build(root)
	if err != nil || !has(c.Records[0].Warnings, "invalid_word_document_root") || c.Records[0].SourceName != "" {
		t.Fatalf("foreign wrapper accepted: %#v %v", c, err)
	}
	if strings.Contains(Markdown(c), "| wrong |") {
		t.Fatal("unresolved identity promoted into the report")
	}
}
