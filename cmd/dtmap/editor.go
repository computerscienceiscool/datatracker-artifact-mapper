package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/editor"
)

func runEditor(args []string, out, errOut io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(errOut, "dtmap editor plan --minutes-plan PATH --editor-url LOOPBACK-ORIGIN --title TITLE --output-dir NEW-DIR (offline only; no editor import)")
		return 0
	}
	if len(args) == 0 || args[0] != "plan" {
		fmt.Fprintln(errOut, "editor supports plan only; import and snapshot intake are not implemented")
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
