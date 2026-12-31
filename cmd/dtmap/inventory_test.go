package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryCommandGuards(t *testing.T) {
	for _, args := range [][]string{{"inventory", "--help"}, {"inventory"}, {"inventory", "--unknown"}, {"inventory", "extra"}, {"inventory", "--output-dir", "unused"}} {
		var out, errs bytes.Buffer
		code := run(args, &out, &errs)
		if args[len(args)-1] == "--help" {
			if code != 0 || out.Len() != 0 || !strings.Contains(errs.String(), "inventory") {
				t.Fatal("inventory help contract failed")
			}
		} else if code != 2 || out.Len() != 0 || errs.Len() == 0 {
			t.Fatalf("invalid inventory accepted: %v, %d", args, code)
		}
	}
}

func TestInventoryCommandOfflineCatalogAndNoOverwrite(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "MCP source with spaces")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	archive := zip.NewWriter(&raw)
	file, err := archive.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Name: mcp-fixture</w:t></w:r></w:p></w:body></w:document>`)); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(root, "mcp-fixture.docx")
	if err := os.WriteFile(input, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(parent, "new output")
	args := []string{"inventory", "--mcp-root", root, "--output-dir", directory}
	var out, errs bytes.Buffer
	if code := run(args, &out, &errs); code != 0 || errs.Len() != 0 {
		t.Fatalf("inventory failed: %d %s", code, errs.String())
	}
	var result struct {
		Catalog string `json:"catalog_jsonl"`
		Report  string `json:"report_markdown"`
		Count   int    `json:"records"`
		Review  int    `json:"review_required"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Count != 1 || result.Review != 1 {
		t.Fatalf("invalid machine output: %s %v", out.String(), err)
	}
	if result.Catalog != filepath.Join(directory, "catalog.jsonl") || result.Report != filepath.Join(directory, "inventory-report.md") {
		t.Fatal("incorrect output paths")
	}
	data, err := os.ReadFile(result.Catalog)
	if err != nil || !json.Valid(bytes.TrimSpace(data)) {
		t.Fatal("catalog is not readable JSONL")
	}
	out.Reset()
	errs.Reset()
	if code := run(args, &out, &errs); code != 3 || out.Len() != 0 || errs.Len() == 0 {
		t.Fatal("existing output not refused")
	}
	unchanged, err := os.ReadFile(input)
	if err != nil || !bytes.Equal(unchanged, raw.Bytes()) {
		t.Fatal("source was changed")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatal("inventory wrote into source archive")
	}
}
