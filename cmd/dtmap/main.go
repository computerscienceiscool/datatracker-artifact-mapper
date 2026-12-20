package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
)

func run(args []string, out, errOut io.Writer) int {
	if len(args) > 0 && args[0] == "version" {
		json.NewEncoder(out).Encode(map[string]string{"version": planner.Version})
		return 0
	}
	if len(args) > 0 && args[0] == "upload" {
		return runUpload(args[1:], out, errOut)
	}

	if len(args) > 0 && args[0] == "plan" {
		args = args[1:]
	} else if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(errOut, "unsupported command; use plan or version")
		return 2
	}
	fs := flag.NewFlagSet("dtmap plan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o planner.Options
	var dir, format string
	fs.StringVar(&o.Manifest, "manifest", "", "Explicit presentation.json path")
	fs.StringVar(&o.ArtifactDir, "artifact-dir", "", "Artifact directory, default manifest directory")
	fs.StringVar(&o.Artifact, "artifact", "pdf", "Selected artifact key")
	fs.StringVar(&o.Kind, "kind", "", "slides or minutes")
	fs.StringVar(&o.Meeting, "meeting", "", "Existing meeting identifier")
	fs.StringVar(&o.Session, "session", "", "Existing positive session ID")
	fs.StringVar(&o.BaseURL, "datatracker-url", "http://127.0.0.1:8000", "Loopback origin")
	fs.StringVar(&dir, "output-dir", "", "New output directory outside input root")
	fs.StringVar(&format, "format", "files", "files or json")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap plan --manifest PATH --kind slides|minutes --meeting ID --session ID --output-dir NEW-DIR [--artifact KEY] [--artifact-dir DIR] [--datatracker-url LOOPBACK-ORIGIN] [--format files|json]")
			return 0
		}
		fmt.Fprintln(errOut, "invalid command options; use --help")
		return 2
	}
	if fs.NArg() != 0 || dir == "" || (format != "files" && format != "json") {
		fmt.Fprintln(errOut, "explicit output-dir and valid options are required")
		return 2
	}
	p, err := planner.Build(o)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	jsonPath, mdPath, err := planner.WriteFiles(p, dir)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 3
	}
	if format == "json" {
		b, err := planner.JSON(p)
		if err != nil {
			return 3
		}
		if _, err = out.Write(b); err != nil {
			return 3
		}
	} else if json.NewEncoder(out).Encode(map[string]string{"plan_json": jsonPath, "plan_markdown": mdPath}) != nil {
		return 3
	}
	return 0
}
func runUpload(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap upload", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o upload.Options
	fs.StringVar(&o.Plan, "plan", "", "Reviewed submission plan")
	fs.StringVar(&o.CookieJar, "cookie-jar", "", "Private Netscape-format cookie jar")
	fs.BoolVar(&o.Confirm, "confirm-upload", false, "Explicitly submit one pending slide proposal")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap upload --plan PATH --cookie-jar PRIVATE-FILE --confirm-upload")
			return 0
		}
		fmt.Fprintln(errOut, "invalid upload options; use upload --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected upload arguments")
		return 4
	}
	result, err := upload.Run(o)
	if err != nil {
		fmt.Fprintln(errOut, err)
		var f *upload.Failure
		if errors.As(err, &f) && f.Attempted {
			return 5
		}
		return 4
	}
	if json.NewEncoder(out).Encode(map[string]string{"classification": result.Classification, "proposal_url": result.ProposalURL, "result_json": filepath.Join(filepath.Dir(result.PlanPath), "upload-result.json"), "result_markdown": filepath.Join(filepath.Dir(result.PlanPath), "upload-result.md")}) != nil {
		return 5
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
