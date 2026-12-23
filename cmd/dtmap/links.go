package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runLinks(command string, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap "+command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o upload.LinksOptions
	fs.StringVar(&o.Plan, "plan", "", "Reviewed submission or links plan")
	fs.StringVar(&o.CookieJar, "cookie-jar", "", "Optional private saved session")
	if command == "links-plan" {
		fs.StringVar(&o.Document, "document", "", "Existing canonical slide name")
		fs.StringVar(&o.OutputDir, "output-dir", "", "New private plan directory")
	} else {
		fs.BoolVar(&o.Confirm, "confirm-links", false, "Apply exactly the reviewed resource collection")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			if command == "links-plan" {
				fmt.Fprintln(errOut, "dtmap links-plan --plan SUBMISSION-PLAN --document SLIDES-NAME --output-dir NEW-DIR [--cookie-jar PRIVATE-FILE] (GET requests only)")
			} else {
				fmt.Fprintln(errOut, "dtmap links-update --plan LINKS-PLAN --confirm-links [--cookie-jar PRIVATE-FILE]")
			}
			return 0
		}
		fmt.Fprintln(errOut, "invalid related-link options; use --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected related-link arguments")
		return 4
	}
	if o.CookieJar == "" && (command == "links-plan" || o.Confirm) {
		var err error
		o.CookieJar, err = savedCookies(command, o.Plan, "")
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 4
		}
	}
	if command == "links-plan" {
		jp, mp, err := upload.PlanLinks(o)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 4
		}
		if json.NewEncoder(out).Encode(map[string]string{"links_plan_json": jp, "links_plan_markdown": mp}) != nil {
			return 3
		}
		return 0
	}
	result, err := upload.UpdateLinks(o)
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
