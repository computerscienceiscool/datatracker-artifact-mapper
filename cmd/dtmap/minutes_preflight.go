package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runMinutesPreflight(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap minutes preflight", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o upload.MinutesPreflightOptions
	flags.StringVar(&o.Plan, "plan", "", "Saved read-only Minutes upload plan")
	flags.StringVar(&o.FormatTransition, "format-transition", "", "Select txt-to-pdf for the guarded native transition")
	flags.BoolVar(&o.SharedRevision, "shared-revision", false, "Review a same-group PDF revision for every existing linked session")
	flags.StringVar(&o.ReplacementPeer, "replace-peer", "", "Review a replacement that splits this existing peer session into its own PDF document")
	flags.StringVar(&o.CookieJar, "cookie-jar", "", "Optional private cookie file; defaults to saved login for the plan origin")
	flags.StringVar(&o.OutputDir, "output-dir", "", "New private output directory")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap minutes preflight --plan PATH --output-dir NEW-DIRECTORY [--cookie-jar PRIVATE-FILE] [--format-transition txt-to-pdf | --shared-revision | --replace-peer SESSION-ID] (authenticated GET checks only; no submission)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid Minutes preflight options; use minutes preflight --help")
		return 2
	}
	if o.Plan == "" || o.OutputDir == "" || (o.FormatTransition != "" && o.FormatTransition != "txt-to-pdf") || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "Minutes preflight requires --plan and --output-dir, without positional arguments")
		return 2
	}
	receipt, report, err := upload.PreflightMinutes(o)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if json.NewEncoder(out).Encode(map[string]string{"preflight_json": receipt, "preflight_markdown": report}) != nil {
		fmt.Fprintln(errOut, "Minutes preflight saved but result could not be emitted")
		return 3
	}
	return 0
}
