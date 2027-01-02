package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runMinutesImpactPlan(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("dtmap minutes impact-plan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o upload.MinutesImpactOptions
	flags.StringVar(&o.Plan, "plan", "", "Existing reviewed upload plan")
	operations := 0
	flags.Func("operation", "shared-revise, replace, or format-change", func(value string) error {
		operations++
		o.Operation = value
		return nil
	})
	flags.StringVar(&o.OutputDir, "output-dir", "", "New private output directory")
	flags.StringVar(&o.CookieJar, "cookie-jar", "", "Private cookie file for the exact target")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap minutes impact-plan --plan PATH --operation shared-revise|replace|format-change --output-dir NEW-DIRECTORY [--cookie-jar PRIVATE-FILE] (authenticated GET-only observation)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid impact-plan options; use minutes impact-plan --help")
		return 2
	}
	if flags.NArg() != 0 || o.Plan == "" || operations != 1 || o.Operation == "" || o.OutputDir == "" {
		fmt.Fprintln(errOut, "impact-plan requires an explicit upload plan, one operation, and a new output directory")
		return 2
	}
	plan, report, err := upload.PlanMinutesImpact(o)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if err := json.NewEncoder(out).Encode(map[string]string{"impact_json": plan, "impact_markdown": report}); err != nil {
		fmt.Fprintln(errOut, "impact evidence was saved but the result could not be emitted")
		return 3
	}
	return 0
}
