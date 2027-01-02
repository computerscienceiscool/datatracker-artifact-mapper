package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func runMinutesUploadPlan(args []string, out, errOut io.Writer) int {
	help := func() int {
		fmt.Fprintln(errOut, "dtmap minutes upload-plan (--minutes-plan PATH | --snapshot-receipt PATH) --publish-minutes-format markdown|pdf|text --output-dir NEW-DIRECTORY (anonymous GET-only; PDF and text require a prepared plan)")
		return 0
	}
	flags := flag.NewFlagSet("dtmap minutes upload-plan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o upload.MinutesUploadOptions
	flags.StringVar(&o.MinutesPlan, "minutes-plan", "", "Prepared Minutes plan to revalidate")
	flags.StringVar(&o.SnapshotReceipt, "snapshot-receipt", "", "Received immutable snapshot receipt to revalidate")
	flags.StringVar(&o.OutputDir, "output-dir", "", "New private directory outside input bundles")
	formatCount := 0
	flags.Func("publish-minutes-format", "Select markdown, pdf, or text explicitly", func(v string) error { formatCount++; o.PublishFormat = v; return nil })
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return help()
		}
		fmt.Fprintln(errOut, "invalid Minutes upload-plan options; use minutes upload-plan --help")
		return 2
	}
	if formatCount != 1 || (o.PublishFormat != "markdown" && o.PublishFormat != "pdf" && o.PublishFormat != "text") || (o.MinutesPlan == "") == (o.SnapshotReceipt == "") || o.OutputDir == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "upload-plan requires one input, exactly one --publish-minutes-format markdown, pdf, or text, and --output-dir")
		return 2
	}
	plan, report, err := upload.PlanMinutesUpload(o)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if json.NewEncoder(out).Encode(map[string]string{"plan_json": plan, "plan_markdown": report}) != nil {
		fmt.Fprintln(errOut, "Minutes upload plan was saved but the result could not be emitted")
		return 3
	}
	return 0
}
