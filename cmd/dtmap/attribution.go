package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runAttribution(command string, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap "+command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o upload.AttributionOptions
	fs.StringVar(&o.Plan, "plan", "", "Reviewed source or attribution plan")
	fs.StringVar(&o.CookieJar, "cookie-jar", "", "Optional private session file")
	if command == "attribution-plan" {
		fs.StringVar(&o.Document, "document", "", "Existing canonical slide name")
		fs.StringVar(&o.OutputDir, "output-dir", "", "New private plan directory")
		fs.Func("on-behalf-of", "Explicit author Person ID; repeat in source presenter order", func(value string) error {
			o.OnBehalfOf = append(o.OnBehalfOf, value)
			return nil
		})
	} else {
		fs.BoolVar(&o.Confirm, "confirm-attribution", false, "Apply the exact reviewed author plan")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			if command == "attribution-plan" {
				fmt.Fprintln(errOut, "dtmap attribution-plan --plan SUBMISSION-PLAN --document SLIDES-NAME --output-dir NEW-DIR [--on-behalf-of PERSON-ID]... [--cookie-jar PRIVATE-FILE] (GET requests only; existing Secretariat permission required)")
			} else {
				fmt.Fprintln(errOut, "dtmap attribution-update --plan ATTRIBUTION-PLAN --confirm-attribution [--cookie-jar PRIVATE-FILE]")
			}
			return 0
		}
		fmt.Fprintln(errOut, "invalid attribution options; use --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected attribution arguments")
		return 4
	}
	if o.CookieJar == "" && (command == "attribution-plan" || o.Confirm) {
		var err error
		o.CookieJar, err = savedCookies(command, o.Plan, "")
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 4
		}
	}
	if command == "attribution-plan" {
		jp, mp, err := upload.PlanAttribution(o)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 4
		}
		if json.NewEncoder(out).Encode(map[string]string{"attribution_plan_json": jp, "attribution_plan_markdown": mp}) != nil {
			return 3
		}
		return 0
	}
	result, err := upload.UpdateAttribution(o)
	if err != nil {
		fmt.Fprintln(errOut, err)
		var failure *upload.Failure
		if errors.As(err, &failure) && failure.Attempted {
			return 5
		}
		return 4
	}
	if json.NewEncoder(out).Encode(result) != nil {
		return 5
	}
	return 0
}
