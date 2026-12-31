package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/catalog"
)

func runInventory(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap inventory", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var root, directory string
	flags.StringVar(&root, "mcp-root", "", "Explicit read-only DOCX archive root")
	flags.StringVar(&directory, "output-dir", "", "New private directory outside the source root")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap inventory --mcp-root DIRECTORY --output-dir NEW-DIRECTORY (offline, read-only source; emits catalog.jsonl and inventory-report.md)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid inventory options; use inventory --help")
		return 2
	}
	if root == "" || directory == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "inventory requires explicit --mcp-root and --output-dir, with no positional arguments")
		return 2
	}
	result, err := catalog.Build(root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	catalogPath, reportPath, err := catalog.WriteFiles(result, directory)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 3
	}
	review := 0
	for _, record := range result.Records {
		if record.ReviewRequired {
			review++
		}
	}
	summary := struct {
		CatalogJSONL   string `json:"catalog_jsonl"`
		ReportMarkdown string `json:"report_markdown"`
		Records        int    `json:"records"`
		ReviewRequired int    `json:"review_required"`
		SkippedEntries int    `json:"skipped_entries"`
	}{catalogPath, reportPath, len(result.Records), review, len(result.Skipped)}
	if err := json.NewEncoder(out).Encode(summary); err != nil {
		fmt.Fprintln(errOut, "inventory files were written but the result could not be emitted")
		return 3
	}
	return 0
}
