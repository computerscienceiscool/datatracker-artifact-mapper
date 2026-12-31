package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
	"io"
)

func runRecordingPreflight(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap recording preflight", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o upload.RecordingPreflightOptions
	flags.StringVar(&o.Plan, "plan", "", "Unchanged saved offline recording plan")
	flags.StringVar(&o.OutputDir, "output-dir", "", "New private output outside intent and plan directories")
	flags.StringVar(&o.CookieJar, "cookie-jar", "", "Private Netscape cookie jar; defaults to this origin's saved login")
	help := "dtmap recording preflight --plan PATH --output-dir NEW-DIRECTORY [--cookie-jar PRIVATE] (authenticated GET only; no media fetch or creation)"
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, help)
			return 0
		}
		fmt.Fprintln(errOut, "invalid recording preflight options")
		return 2
	}
	if o.Plan == "" || o.OutputDir == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "recording preflight requires plan and output-dir without positional arguments")
		return 2
	}
	_, path, report, err := upload.PreflightRecording(o)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if json.NewEncoder(out).Encode(map[string]string{"preflight_json": path, "preflight_markdown": report}) != nil {
		fmt.Fprintln(errOut, "recording preflight files were written but result paths could not be emitted")
		return 3
	}
	return 0
}
