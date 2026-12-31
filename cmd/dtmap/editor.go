package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/editor"
)

func runEditor(args []string, out, errOut io.Writer) int {
	if len(args) > 0 && args[0] == "receive" {
		return runEditorReceive(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "import" {
		return runEditorImport(args[1:], out, errOut)
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(errOut, "dtmap editor plan --minutes-plan PATH --editor-url LOOPBACK-ORIGIN --title TITLE --output-dir NEW-DIR (offline only; sends no request)\n  dtmap editor import --plan PATH --confirm-import (explicit local document creation)\n  dtmap editor receive --association PATH --snapshot ID --output-dir NEW-DIR (GET only)")
		return 0
	}
	if len(args) == 0 || args[0] != "plan" {
		fmt.Fprintln(errOut, "editor supports plan, confirmed import and read-only receive")
		return 2
	}
	flags := flag.NewFlagSet("dtmap editor plan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var options editor.Options
	var output string
	flags.StringVar(&options.MinutesPlan, "minutes-plan", "", "Prepared Minutes plan JSON")
	flags.StringVar(&options.Origin, "editor-url", "", "Explicit loopback editor origin")
	flags.StringVar(&options.Title, "title", "", "Explicit generic editor title")
	flags.StringVar(&output, "output-dir", "", "New private output directory outside source archive")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return runEditor([]string{"--help"}, out, errOut)
		}
		fmt.Fprintln(errOut, "invalid editor plan options; use editor plan --help")
		return 2
	}
	if options.MinutesPlan == "" || options.Origin == "" || options.Title == "" || output == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "editor plan requires explicit minutes-plan, editor-url, title and output-dir, with no positional arguments")
		return 2
	}
	bundle, err := editor.Build(options)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	plan, report, request, err := editor.WriteFiles(bundle, output)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 3
	}
	if err := json.NewEncoder(out).Encode(map[string]string{"plan_json": plan, "plan_markdown": report, "request_json": request}); err != nil {
		fmt.Fprintln(errOut, "editor files were written but the result could not be emitted")
		return 3
	}
	return 0
}

func runEditorImport(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap editor import", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var options editor.ImportOptions
	flags.StringVar(&options.Plan, "plan", "", "Saved reviewed editor-import plan")
	flags.BoolVar(&options.Confirm, "confirm-import", false, "Explicitly create one editor document using the saved retry key")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap editor import --plan PATH --confirm-import (loopback only; retry the same saved plan after uncertainty)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid editor import options; use editor import --help")
		return 4
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected editor import arguments")
		return 4
	}
	result, err := editor.Import(options)
	if err != nil {
		fmt.Fprintln(errOut, err)
		var failure *editor.ImportFailure
		if errors.As(err, &failure) && failure.Attempted {
			return 5
		}
		return 4
	}
	if err := json.NewEncoder(out).Encode(map[string]any{"classification": result.Classification, "document_id": result.DocumentID, "editor_url": result.EditorURL, "association_json": result.AssociationPath, "result_json": filepath.Join(filepath.Dir(result.PlanPath), "editor-import-result.json"), "result_markdown": filepath.Join(filepath.Dir(result.PlanPath), "editor-import-result.md"), "post_attempted": result.PostAttempted}); err != nil {
		fmt.Fprintln(errOut, "import result could not be emitted; preserve the saved plan and receipts")
		return 5
	}
	return 0
}

func runEditorReceive(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap editor receive", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var options editor.ReceiveOptions
	flags.StringVar(&options.Association, "association", "", "Private verified import association JSON")
	flags.StringVar(&options.Snapshot, "snapshot", "", "Explicit immutable snapshot ID, not a URL")
	flags.StringVar(&options.OutputDir, "output-dir", "", "New private output directory outside inputs")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap editor receive --association PATH --snapshot ID --output-dir NEW-DIR (GET only; does not freeze or publish)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid editor receive options; use editor receive --help")
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected editor receive arguments")
		return 2
	}
	result, err := editor.Receive(options)
	if err != nil {
		fmt.Fprintln(errOut, err)
		var failure *editor.ReceiveFailure
		if errors.As(err, &failure) {
			if failure.Stage == "output" {
				return 3
			}
			if failure.Stage == "remote" {
				return 4
			}
		}
		return 2
	}
	if err := json.NewEncoder(out).Encode(map[string]string{"receipt_json": result.ReceiptJSON, "receipt_markdown": result.ReceiptMarkdown, "markdown": result.Markdown, "metadata_json": result.Metadata}); err != nil {
		fmt.Fprintln(errOut, "snapshot files were written but result output failed")
		return 3
	}
	return 0
}
