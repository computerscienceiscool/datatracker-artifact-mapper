package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runDateCheck(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap date-check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	fs.StringVar(&path, "plan", "", "Eligible unchanged submission plan")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap date-check --plan SUBMISSION-PLAN (anonymous GET requests only; exit 0 match, 3 nonmatch/unknown, 4 error)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid date-check options; use --help")
		return 4
	}
	if path == "" || fs.NArg() != 0 {
		fmt.Fprintln(errOut, "date-check requires --plan and no positional arguments")
		return 4
	}
	result, err := upload.CheckDate(path)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 4
	}
	if json.NewEncoder(out).Encode(result) != nil {
		return 4
	}
	if result.Status != "match" {
		return 3
	}
	return 0
}
