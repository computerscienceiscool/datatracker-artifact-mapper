package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func run(args []string, out, errOut io.Writer) int {
	if len(args) > 0 && args[0] == "version" {
		json.NewEncoder(out).Encode(map[string]string{"version": planner.Version})
		return 0
	}
	if len(args) > 0 && args[0] == "upload" {
		fmt.Fprintln(errOut, "upload is not implemented in this plan-only build; review a plan first")
		return 4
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
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
