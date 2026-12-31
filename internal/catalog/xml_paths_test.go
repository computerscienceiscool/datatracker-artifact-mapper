package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWordXMLRequiresOneCompleteDocument(t *testing.T) {
	valid := `<w:document xmlns:w="` + wordNS + `"><w:body>` + p("Name: fixture") + `</w:body></w:document>`
	for _, text := range []string{valid + valid, valid + "trailing text"} {
		root := t.TempDir()
		writeParts(t, root, "invalid.docx", map[string]string{"word/document.xml": text})
		c, err := Build(root)
		if err != nil || !has(c.Records[0].Warnings, "docx_extraction_failed") || c.Records[0].SourceName != "" {
			t.Fatalf("invalid multi-root/trailing XML accepted: %#v %v", c, err)
		}
	}
}

func TestStrictWordNamespaceIsSupported(t *testing.T) {
	root := t.TempDir()
	text := `<w:document xmlns:w="http://purl.oclc.org/ooxml/wordprocessingml/main"><w:body>` + p("Name: strict") + `</w:body></w:document>`
	writeParts(t, root, "strict.docx", map[string]string{"word/document.xml": text})
	c, err := Build(root)
	if err != nil || c.Records[0].SourceName != "strict" || has(c.Records[0].Warnings, "docx_extraction_failed") {
		t.Fatalf("strict namespace not supported: %#v %v", c, err)
	}
}

func TestNonUTF8SourcePathsAreNotLossilySerialized(t *testing.T) {
	root := t.TempDir()
	name := string([]byte{'b', 0xff}) + ".docx"
	if err := os.WriteFile(filepath.Join(root, name), []byte("not read"), 0600); err != nil {
		t.Skipf("filesystem does not support non-UTF-8 filenames: %v", err)
	}
	if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("non-UTF-8 path not refused: %v", err)
	}
}
