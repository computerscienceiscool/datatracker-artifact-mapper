package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
	"io"
)

func runRecordingCorrection(command string, args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("dtmap recording "+command, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	var o upload.RecordingCorrectionOptions
	var plan string
	var confirm bool
	f.StringVar(&o.CookieJar, "cookie-jar", "", "Optional private session; default saved login for origin")
	help := "dtmap recording correction-plan --input CORRECTION-JSON --output-dir NEW [--cookie-jar PRIVATE] (authenticated GET only)"
	if command == "correction-plan" {
		f.StringVar(&o.Input, "input", "", "Explicit correction intent JSON with document_id")
		f.StringVar(&o.OutputDir, "output-dir", "", "New private directory outside input directory")
	} else {
		f.StringVar(&plan, "plan", "", "Original reviewed correction plan")
		if command == "correct" {
			f.BoolVar(&confirm, "confirm-correction", false, "Confirm one exact recording metadata correction")
			help = "dtmap recording correct --plan PATH --confirm-correction [--cookie-jar PRIVATE]"
		} else {
			help = "dtmap recording correction-reconcile --plan PATH [--cookie-jar PRIVATE] (GET only)"
		}
	}
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, help)
			return 0
		}
		fmt.Fprintln(errOut, "invalid recording correction options")
		return 2
	}
	if f.NArg() != 0 || (command == "correction-plan" && (o.Input == "" || o.OutputDir == "")) || (command != "correction-plan" && plan == "") || (command == "correct" && !confirm) {
		fmt.Fprintln(errOut, help)
		return 2
	}
	if command == "correction-plan" {
		path, report, err := upload.PlanRecordingCorrection(o)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		if json.NewEncoder(out).Encode(map[string]string{"correction_plan": path, "review_markdown": report}) != nil {
			fmt.Fprintln(errOut, "plan saved but paths could not be emitted")
			return 3
		}
		return 0
	}
	var result upload.RecordingCreateResult
	var err error
	if command == "correct" {
		result, err = upload.CorrectRecording(plan, o.CookieJar, confirm)
	} else {
		result, err = upload.ReconcileRecordingCorrection(plan, o.CookieJar)
	}
	if result.AttemptPath != "" {
		if e := json.NewEncoder(out).Encode(result); e != nil {
			fmt.Fprintln(errOut, "correction state saved but paths could not be emitted")
			return 4
		}
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		if result.AttemptPath != "" {
			return 4
		}
		return 2
	}
	return 0
}
