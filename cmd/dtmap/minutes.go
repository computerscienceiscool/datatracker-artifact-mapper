package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
)

func runMinutes(args []string, out, errOut io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "guarded-preview", "guarded-upload", "guarded-reconcile":
			return runGuardedMinutes(args[0], args[1:], out, errOut)
		}
	}
	if len(args) > 0 && (args[0] == "upload" || args[0] == "reconcile") {
		return runMinutesSubmit(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "preflight" {
		return runMinutesPreflight(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "upload-plan" {
		return runMinutesUploadPlan(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "impact-plan" {
		return runMinutesImpactPlan(args[1:], out, errOut)
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(errOut, "dtmap minutes plan --mcp-root ROOT --catalog JSONL --mapping JSONL --source-name NAME --output-dir NEW-DIRECTORY [--minutes-format pdf|markdown|html|text ...] [--publish-minutes-format FORMAT] (local preparation only; no upload)")
		fmt.Fprintln(errOut, "dtmap minutes upload-plan (--minutes-plan PATH | --snapshot-receipt PATH) --publish-minutes-format markdown|pdf|text|html|htm --output-dir NEW-DIRECTORY (GET only; no upload)")
		fmt.Fprintln(errOut, "dtmap minutes impact-plan --plan PATH --operation shared-revise|replace|format-change --output-dir NEW-DIRECTORY [--cookie-jar PRIVATE-FILE] (authenticated GET only)")
		fmt.Fprintln(errOut, "dtmap minutes preflight --plan PATH --output-dir NEW-DIRECTORY [--cookie-jar PRIVATE-FILE] [--format-transition txt-to-pdf | --shared-revision | --replace-peer SESSION-ID] (authenticated GET checks only)")
		fmt.Fprintln(errOut, "dtmap minutes upload --preflight PATH --confirm-upload [--cookie-jar PRIVATE-FILE]")
		fmt.Fprintln(errOut, "dtmap minutes reconcile --plan ORIGINAL-UPLOAD-PLAN (GET only)")
		fmt.Fprintln(errOut, "Standalone guarded Minutes v1 (requires a compatible Datatracker server):")
		for _, command := range []string{"guarded-preview", "guarded-upload", "guarded-reconcile"} {
			runGuardedMinutes(command, []string{"--help"}, out, errOut)
		}
		return 0
	}
	if len(args) == 0 || args[0] != "plan" {
		fmt.Fprintln(errOut, "unknown Minutes command; use minutes --help")
		return 2
	}
	flags := flag.NewFlagSet("dtmap minutes plan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var options minutes.Options
	var output string
	flags.StringVar(&options.Root, "mcp-root", "", "Explicit read-only source archive root")
	flags.StringVar(&options.Catalog, "catalog", "", "Inventory JSONL file")
	flags.StringVar(&options.Mapping, "mapping", "", "Supplied Minutes target JSONL map")
	flags.StringVar(&options.SourceName, "source-name", "", "Exact source identity to plan")
	flags.StringVar(&output, "output-dir", "", "New private directory outside the source archive")
	flags.Func("minutes-format", "Repeat for each requested derivative: pdf, markdown, html, text", func(value string) error {
		options.Formats = append(options.Formats, value)
		return nil
	})
	flags.StringVar(&options.PublishFormat, "publish-minutes-format", "", "Explicit planned publication format; must be requested; does not upload")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return runMinutes([]string{"--help"}, out, errOut)
		}
		fmt.Fprintln(errOut, "invalid minutes plan options; use minutes plan --help")
		return 2
	}
	if options.Root == "" || options.Catalog == "" || options.Mapping == "" || options.SourceName == "" || output == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "minutes plan requires explicit root, catalog, mapping, source-name, and output-dir, with no positional arguments")
		return 2
	}
	bundle, err := minutes.Build(options)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	planPath, reportPath, evidencePath, err := minutes.WriteFiles(bundle, output)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 3
	}
	if err := json.NewEncoder(out).Encode(map[string]string{
		"plan_json": planPath, "plan_markdown": reportPath, "source_evidence": evidencePath,
	}); err != nil {
		fmt.Fprintln(errOut, "Minutes files were written but the result could not be emitted")
		return 3
	}
	return 0
}
