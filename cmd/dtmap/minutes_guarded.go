package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runGuardedMinutes(command string, args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap minutes "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o upload.GuardedMinutesOptions
	var usage string
	flags.StringVar(&o.CookieJar, "cookie-jar", "", "Optional private session file; defaults to saved login")
	switch command {
	case "guarded-preview":
		usage = "--preflight PATH --output-dir NEW-DIRECTORY --confirm-preview (sends the original file for non-mutating native preview)"
		flags.StringVar(&o.Preflight, "preflight", "", "Reviewed authenticated preflight")
		flags.StringVar(&o.OutputDir, "output-dir", "", "New private preview directory")
		flags.BoolVar(&o.Confirm, "confirm-preview", false, "Send the file to Datatracker for preview")
	case "guarded-upload":
		usage = "--preview PATH --confirm-upload [--confirm-format-transition | --confirm-shared-revision | --confirm-replacement] (renews native preview and submits once after matching reviewed evidence)"
		flags.StringVar(&o.Preview, "preview", "", "Reviewed native preview receipt")
		flags.BoolVar(&o.Confirm, "confirm-upload", false, "Confirm one guarded Minutes submission")
		flags.BoolVar(&o.ConfirmTransition, "confirm-format-transition", false, "Confirm the reviewed TXT-to-PDF transition")
		flags.BoolVar(&o.ConfirmSharedRevision, "confirm-shared-revision", false, "Confirm the reviewed PDF revision for all existing linked sessions")
		flags.BoolVar(&o.ConfirmReplacement, "confirm-replacement", false, "Confirm splitting the reviewed peer into its own PDF Minutes document")
	case "guarded-reconcile":
		usage = "--plan ORIGINAL-UPLOAD-PLAN (authenticated GET only)"
		flags.StringVar(&o.Plan, "plan", "", "Original upload plan with a guarded attempt")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintf(errOut, "dtmap minutes %s [--cookie-jar PRIVATE-FILE] %s\n", command, usage)
			return 0
		}
		fmt.Fprintf(errOut, "invalid %s options\n", command)
		return 2
	}
	if flags.NArg() != 0 ||
		(command == "guarded-preview" && (o.Preflight == "" || o.OutputDir == "" || !o.Confirm)) ||
		(command == "guarded-upload" && (o.Preview == "" || !o.Confirm)) ||
		(command == "guarded-reconcile" && o.Plan == "") {
		fmt.Fprintf(errOut, "%s requires %s\n", command, usage)
		return 2
	}
	if command == "guarded-preview" {
		path, err := upload.PreviewGuardedMinutes(o)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		if json.NewEncoder(out).Encode(map[string]string{"preview_json": path}) != nil {
			fmt.Fprintln(errOut, "guarded preview saved but result could not be emitted")
			return 3
		}
		return 0
	}
	var result upload.GuardedMinutesResult
	var err error
	if command == "guarded-upload" {
		result, err = upload.SubmitGuardedMinutes(o)
	} else {
		result, err = upload.ReconcileGuardedMinutes(o)
	}
	if result.AttemptPath != "" && json.NewEncoder(out).Encode(result) != nil {
		fmt.Fprintln(errOut, "guarded attempt saved but result could not be emitted")
		return 4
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
