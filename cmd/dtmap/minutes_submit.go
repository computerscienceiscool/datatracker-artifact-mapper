package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runMinutesSubmit(command string, args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap minutes "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o upload.MinutesSubmitOptions
	var plan string
	if command == "upload" {
		flags.StringVar(&o.Preflight, "preflight", "", "Reviewed authenticated preflight receipt")
		flags.StringVar(&o.CookieJar, "cookie-jar", "", "Optional private session file; defaults to saved login")
		flags.BoolVar(&o.Confirm, "confirm-upload", false, "Confirm one upload that immediately changes active Minutes")
	} else {
		flags.StringVar(&plan, "plan", "", "Original retained upload plan with an attempt record")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			if command == "upload" {
				fmt.Fprintln(errOut, "dtmap minutes upload --preflight PATH --confirm-upload [--cookie-jar PRIVATE-FILE]")
			} else {
				fmt.Fprintln(errOut, "dtmap minutes reconcile --plan ORIGINAL-UPLOAD-PLAN (GET only; never resubmits)")
			}
			return 0
		}
		fmt.Fprintln(errOut, "invalid Minutes "+command+" options")
		return 2
	}
	if flags.NArg() != 0 || (command == "upload" && (!o.Confirm || o.Preflight == "")) || (command == "reconcile" && plan == "") {
		fmt.Fprintln(errOut, "Minutes upload requires --preflight and --confirm-upload; reconcile requires --plan")
		return 2
	}
	var result upload.MinutesSubmitResult
	var err error
	if command == "upload" {
		result, err = upload.SubmitMinutes(o)
	} else {
		result, err = upload.ReconcileMinutes(plan)
	}
	if result.AttemptPath != "" {
		if encodeErr := json.NewEncoder(out).Encode(result); encodeErr != nil {
			fmt.Fprintln(errOut, "operation state saved but result could not be emitted")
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
