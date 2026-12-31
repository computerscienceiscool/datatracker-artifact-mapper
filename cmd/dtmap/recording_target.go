package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runRecordingTargetCheck(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap recording target-check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var options upload.RecordingTargetOptions
	flags.StringVar(&options.Plan, "plan", "", "Unchanged saved offline recording plan")
	flags.StringVar(&options.OutputDir, "output-dir", "", "New private output outside intent and plan directories")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap recording target-check --plan PATH --output-dir NEW-DIRECTORY (anonymous GET only; no media fetch or creation)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid recording target-check options")
		return 2
	}
	if options.Plan == "" || options.OutputDir == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "recording target-check requires plan and output-dir without positional arguments")
		return 2
	}
	_, path, report, err := upload.CheckRecordingTarget(options)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if json.NewEncoder(out).Encode(map[string]string{"check_json": path, "check_markdown": report}) != nil {
		fmt.Fprintln(errOut, "recording check files were written but result paths could not be emitted")
		return 3
	}
	return 0
}
