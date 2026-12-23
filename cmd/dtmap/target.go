package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runTargetCheck(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap target-check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	fs.StringVar(&path, "plan", "", "Eligible unchanged submission plan")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap target-check --plan SUBMISSION-PLAN (anonymous GET requests only; verifies existing session/meeting/group; does not change plan flags)")
			return 0
		}
		fmt.Fprintln(errOut, "invalid target-check options; use --help")
		return 4
	}
	if path == "" || fs.NArg() != 0 {
		fmt.Fprintln(errOut, "target-check requires --plan and no positional arguments")
		return 4
	}
	result, err := upload.CheckTarget(path)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 4
	}
	if json.NewEncoder(out).Encode(result) != nil {
		return 4
	}
	return 0
}
