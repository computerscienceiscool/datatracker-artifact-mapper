package catalog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func escaped(value string) string {
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "\n", " ", "\r", " ", "<", "&lt;", ">", "&gt;").Replace(value)
}

func Markdown(c Catalog) string {
	var report strings.Builder
	report.WriteString("# MCP inventory review\n\n")
	fmt.Fprintf(&report, "Source root: %s\n\nRegular DOCX files: %d\n\n", escaped(c.Root), len(c.Records))
	report.WriteString("Source values are evidence, not verified people, attendance, target mappings, approval, or publication. Date/time text is retained without timezone inference.\n\n")
	report.WriteString("| Relative source | Source name | Review flags |\n|---|---|---|\n")
	for _, record := range c.Records {
		name := record.SourceName
		if name == "" {
			name = "Unresolved"
		}
		flags := strings.Join(record.Warnings, ", ")
		if flags == "" {
			flags = "None in supported metadata fields"
		}
		fmt.Fprintf(&report, "| %s | %s | %s |\n", escaped(record.RelativePath), escaped(name), escaped(flags))
	}
	if len(c.Records) == 0 {
		report.WriteString("\nNo regular DOCX inputs were found.\n")
	}
	if len(c.Skipped) > 0 {
		report.WriteString("\n## Skipped entries — not followed\n\n")
		for _, item := range c.Skipped {
			fmt.Fprintf(&report, "- %s (%s)\n", escaped(item.RelativePath), item.Reason)
		}
	}
	report.WriteString("\n## Extraction limits\n\nOnly word/document.xml is read. Explicit Name/Title/date/time/participant-role labels and the Word Title paragraph style are supported. Labels must include their value in the same paragraph. Other layouts, tables with separate label/value paragraphs, images, headers, comments, and earlier editor history are not inferred. Review raw evidence in catalog.jsonl; missing fields remain flagged. No document conversion, target lookup, upload, or account creation occurred.\n")
	return report.String()
}

// WriteFiles reserves a new private directory outside the canonical source root.
// Files are individually finalized atomically; consumers wait for CLI success
// before using the pair. A failure removes only this newly reserved directory.
func WriteFiles(c Catalog, directory string) (catalogPath, reportPath string, err error) {
	if c.Root == "" {
		return "", "", errors.New("catalog has no explicit source root")
	}
	raw, err := JSONL(c)
	if err != nil {
		return "", "", err
	}
	abs, err := planner.ReserveOutputDir(c.Root, directory)
	if err != nil {
		return "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(abs))
		}
	}()
	for _, output := range []struct {
		name string
		data []byte
	}{{"catalog.jsonl", raw}, {"inventory-report.md", []byte(Markdown(c))}} {
		file, createErr := os.CreateTemp(abs, ".dtmap-inventory-")
		if createErr != nil {
			return "", "", errors.New("cannot create inventory file")
		}
		_, writeErr := file.Write(output.data)
		syncErr, closeErr := file.Sync(), file.Close()
		if errors.Join(writeErr, syncErr, closeErr) != nil {
			return "", "", errors.New("cannot finalize inventory file")
		}
		if renameErr := os.Rename(file.Name(), filepath.Join(abs, output.name)); renameErr != nil {
			return "", "", errors.New("cannot commit inventory file")
		}
	}
	success = true
	return filepath.Join(abs, "catalog.jsonl"), filepath.Join(abs, "inventory-report.md"), nil
}
