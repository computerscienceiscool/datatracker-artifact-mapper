package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
	"io"
)

func runRecordingSubmit(command string, args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap recording "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o upload.RecordingCreateOptions
	var plan string
	flags.StringVar(&o.CookieJar, "cookie-jar", "", "Optional private session file; defaults to this origin's saved login")
	if command == "create" {
		flags.StringVar(&o.Preflight, "preflight", "", "Reviewed authenticated recording preflight")
		flags.BoolVar(&o.Confirm, "confirm-create", false, "Confirm one immediate recording-reference creation")
	} else {
		flags.StringVar(&plan, "plan", "", "Original retained offline plan with an attempt record")
	}
	help := "dtmap recording create --preflight PATH --confirm-create [--cookie-jar PRIVATE]"
	if command == "reconcile" {
		help = "dtmap recording reconcile --plan ORIGINAL-OFFLINE-PLAN [--cookie-jar PRIVATE] (GET only; never resubmits)"
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, help)
			return 0
		}
		fmt.Fprintln(errOut, "invalid recording "+command+" options")
		return 2
	}
	if flags.NArg() != 0 || (command == "create" && (o.Preflight == "" || !o.Confirm)) || (command == "reconcile" && plan == "") {
		fmt.Fprintln(errOut, help)
		return 2
	}
	var result upload.RecordingCreateResult
	var err error
	if command == "create" {
		result, err = upload.CreateRecording(o)
	} else {
		result, err = upload.ReconcileRecording(plan, o.CookieJar)
	}
	if result.AttemptPath != "" {
		if e := json.NewEncoder(out).Encode(result); e != nil {
			fmt.Fprintln(errOut, "recording state saved but result paths could not be emitted")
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
