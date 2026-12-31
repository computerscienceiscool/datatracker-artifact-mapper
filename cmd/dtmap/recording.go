package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/recording"
)

func runRecording(args []string, out, errOut io.Writer) int {
	if len(args) > 0 && (args[0] == "correction-plan" || args[0] == "correct" || args[0] == "correction-reconcile") {
		return runRecordingCorrection(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && (args[0] == "create" || args[0] == "reconcile") {
		return runRecordingSubmit(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "preflight" {
		return runRecordingPreflight(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "target-check" {
		return runRecordingTargetCheck(args[1:], out, errOut)
	}
	help := "dtmap recording plan --input RECORDING-JSON --output-dir NEW-DIRECTORY (offline only; no login, media fetch or recording creation)"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(errOut, help)
		fmt.Fprintln(errOut, "dtmap recording correction-plan --input PATH --output-dir NEW (authenticated GET only)")
		fmt.Fprintln(errOut, "dtmap recording correct --plan PATH --confirm-correction")
		fmt.Fprintln(errOut, "dtmap recording correction-reconcile --plan PATH (GET only)")
		fmt.Fprintln(errOut, "dtmap recording create --preflight PATH --confirm-create [--cookie-jar PRIVATE]")
		fmt.Fprintln(errOut, "dtmap recording reconcile --plan PATH [--cookie-jar PRIVATE] (GET only)")
		fmt.Fprintln(errOut, "dtmap recording preflight --plan PATH --output-dir NEW-DIRECTORY [--cookie-jar PRIVATE] (authenticated GET only)")
		fmt.Fprintln(errOut, "dtmap recording target-check --plan PATH --output-dir NEW-DIRECTORY (anonymous GET only)")
		return 0
	}
	if len(args) == 0 || args[0] != "plan" {
		fmt.Fprintln(errOut, "recording supports plan, target-check, preflight, confirmed create, GET-only reconcile and exact-ID correction commands; use recording --help")
		return 2
	}
	flags := flag.NewFlagSet("dtmap recording plan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var input, directory string
	flags.StringVar(&input, "input", "", "Explicit standalone recording intent JSON")
	flags.StringVar(&directory, "output-dir", "", "New private directory outside the input directory")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, help)
			return 0
		}
		fmt.Fprintln(errOut, "invalid recording plan options; use recording plan --help")
		return 2
	}
	if input == "" || directory == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "recording plan requires explicit input and output-dir without positional arguments")
		return 2
	}
	plan, err := recording.Build(input)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	path, report, err := recording.WriteFiles(plan, directory)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 3
	}
	if json.NewEncoder(out).Encode(map[string]string{"plan_json": path, "plan_markdown": report}) != nil {
		fmt.Fprintln(errOut, "recording plan files were written but result paths could not be emitted")
		return 3
	}
	return 0
}
