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
	if len(args) > 0 && args[0] == "recording" {
		return runRecording(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "editor" {
		return runEditor(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "minutes" {
		return runMinutes(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "inventory" {
		return runInventory(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "target-check" {
		return runTargetCheck(args[1:], out, errOut)
	}
	if len(args) > 0 && (args[0] == "links-plan" || args[0] == "links-update") {
		return runLinks(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "date-check" {
		return runDateCheck(args[1:], out, errOut)
	}
	if len(args) > 0 && (args[0] == "attribution-plan" || args[0] == "attribution-update") {
		return runAttribution(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && (args[0] == "login" || args[0] == "auth-status") {
		return runAuth(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "version" {
		json.NewEncoder(out).Encode(map[string]string{"version": planner.Version})
		return 0
	}
	if len(args) > 0 && (args[0] == "abstract-plan" || args[0] == "abstract-update") {
		return runAbstract(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && (args[0] == "approval-plan" || args[0] == "approve") {
		return runApproval(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && (args[0] == "revision-plan" || args[0] == "revise") {
		return runRevision(args[0], args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "upload" {
		return runUpload(args[1:], out, errOut)
	}

	if len(args) > 0 && args[0] == "plan" {
		args = args[1:]
	} else if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(errOut, "unsupported command; use recording plan, recording target-check, recording preflight, recording create, recording reconcile, recording correction-plan, recording correct, recording correction-reconcile, inventory, minutes plan, minutes upload-plan, minutes preflight, minutes upload, minutes reconcile, editor plan, plan, upload, abstract-plan, abstract-update, approval-plan, approve, revision-plan, revise, login, auth-status, attribution-plan, attribution-update, date-check, links-plan, links-update, target-check, or version")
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
	fs.StringVar(&o.BaseURL, "datatracker-url", "", "Loopback origin (default local; mapped plans use map origin)")
	fs.StringVar(&o.TargetMap, "target-map", "", "Reviewed MCP source-to-target JSONL file")
	fs.StringVar(&dir, "output-dir", "", "New output directory outside input root")
	fs.StringVar(&format, "format", "files", "files or json")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(errOut, "dtmap plan --manifest PATH --kind slides|minutes [--meeting ID --session ID | --target-map JSONL] --output-dir NEW-DIR [--artifact KEY] [--artifact-dir DIR] [--datatracker-url LOOPBACK-ORIGIN] [--format files|json]")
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
			fmt.Fprintln(errOut, "dtmap upload --plan PATH [--cookie-jar PRIVATE-FILE] --confirm-upload")
			return 0
		}
		fmt.Fprintln(errOut, "invalid upload options; use upload --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected upload arguments")
		return 4
	}
	if o.CookieJar == "" && o.Confirm {
		var e error
		o.CookieJar, e = savedCookies("upload", o.Plan, "")
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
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
func runAbstract(command string, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap "+command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o upload.AbstractOptions
	fs.StringVar(&o.Plan, "plan", "", "Reviewed submission or abstract plan")
	fs.StringVar(&o.CookieJar, "cookie-jar", "", "Private Netscape cookie jar")
	if command == "abstract-plan" {
		fs.StringVar(&o.Document, "document", "", "Canonical existing slides document name")
		fs.StringVar(&o.OutputDir, "output-dir", "", "New private output directory")
	} else {
		fs.BoolVar(&o.Confirm, "confirm-abstract", false, "Save exactly the reviewed abstract")
	}
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			if command == "abstract-plan" {
				fmt.Fprintln(errOut, "dtmap abstract-plan --plan SUBMISSION-PLAN --document SLIDES-NAME [--cookie-jar PRIVATE-FILE] --output-dir NEW-DIR (GET requests only)")
			} else {
				fmt.Fprintln(errOut, "dtmap abstract-update --plan ABSTRACT-PLAN [--cookie-jar PRIVATE-FILE] --confirm-abstract")
			}
			return 0
		}
		fmt.Fprintln(errOut, "invalid abstract options; use --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected abstract arguments")
		return 4
	}
	if command == "abstract-plan" {
		if o.CookieJar == "" {
			var e error
			o.CookieJar, e = savedCookies(command, o.Plan, "")
			if e != nil {
				fmt.Fprintln(errOut, e)
				return 4
			}
		}
		jp, mp, e := upload.PlanAbstract(o)
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
		if json.NewEncoder(out).Encode(map[string]string{"abstract_plan_json": jp, "abstract_plan_markdown": mp}) != nil {
			return 3
		}
		return 0
	}
	if o.CookieJar == "" && o.Confirm {
		var e error
		o.CookieJar, e = savedCookies(command, o.Plan, "")
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
	}
	r, e := upload.UpdateAbstract(o)
	if e != nil {
		fmt.Fprintln(errOut, e)
		var f *upload.Failure
		if errors.As(e, &f) && f.Attempted {
			return 5
		}
		return 4
	}
	if json.NewEncoder(out).Encode(map[string]string{"classification": r.Classification, "document_url": r.DocumentURL, "result_json": filepath.Join(filepath.Dir(r.PlanPath), "abstract-result.json"), "result_markdown": filepath.Join(filepath.Dir(r.PlanPath), "abstract-result.md")}) != nil {
		return 5
	}
	return 0
}
func runApproval(command string, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap "+command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o upload.ApprovalOptions
	fs.StringVar(&o.Plan, "plan", "", "Reviewed submission or approval plan")
	fs.StringVar(&o.CookieJar, "cookie-jar", "", "Private Netscape cookie jar")
	if command == "approval-plan" {
		fs.StringVar(&o.UploadResult, "upload-result", "", "Verified pending upload receipt")
		fs.StringVar(&o.OutputDir, "output-dir", "", "New private output directory")
	} else {
		fs.BoolVar(&o.Confirm, "confirm-publication", false, "Explicitly publish one reviewed new slide deck")
	}
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			if command == "approval-plan" {
				fmt.Fprintln(errOut, "dtmap approval-plan --plan SUBMISSION-PLAN --upload-result UPLOAD-RESULT [--cookie-jar PRIVATE-FILE] --output-dir NEW-DIR (GET only)")
			} else {
				fmt.Fprintln(errOut, "dtmap approve --plan APPROVAL-PLAN [--cookie-jar PRIVATE-FILE] --confirm-publication")
			}
			return 0
		}
		fmt.Fprintln(errOut, "invalid approval options; use --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected approval arguments")
		return 4
	}
	if command == "approval-plan" {
		if o.CookieJar == "" {
			var e error
			o.CookieJar, e = savedCookies(command, o.Plan, "")
			if e != nil {
				fmt.Fprintln(errOut, e)
				return 4
			}
		}
		jp, mp, e := upload.PlanApproval(o)
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
		if json.NewEncoder(out).Encode(map[string]string{"approval_plan_json": jp, "approval_plan_markdown": mp}) != nil {
			return 3
		}
		return 0
	}
	if o.CookieJar == "" && o.Confirm {
		var e error
		o.CookieJar, e = savedCookies(command, o.Plan, "")
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
	}
	r, e := upload.Approve(o)
	if e != nil {
		fmt.Fprintln(errOut, e)
		var f *upload.Failure
		if errors.As(e, &f) && f.Attempted {
			return 5
		}
		return 4
	}
	if json.NewEncoder(out).Encode(map[string]string{"classification": r.Classification, "document_url": r.DocumentURL, "revision": r.Revision, "result_json": filepath.Join(filepath.Dir(r.PlanPath), "approval-result.json"), "result_markdown": filepath.Join(filepath.Dir(r.PlanPath), "approval-result.md")}) != nil {
		return 5
	}
	return 0
}
func runRevision(command string, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap "+command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o upload.RevisionOptions
	fs.StringVar(&o.Plan, "plan", "", "Reviewed replacement submission or revision plan")
	fs.StringVar(&o.CookieJar, "cookie-jar", "", "Private manager cookie jar")
	if command == "revision-plan" {
		fs.StringVar(&o.Document, "document", "", "Explicit canonical existing slide document")
		fs.StringVar(&o.OutputDir, "output-dir", "", "New private output directory")
	} else {
		fs.BoolVar(&o.Confirm, "confirm-revision", false, "Publish the reviewed replacement file")
	}
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			if command == "revision-plan" {
				fmt.Fprintln(errOut, "dtmap revision-plan --plan SUBMISSION-PLAN --document SLIDES-NAME [--cookie-jar PRIVATE-FILE] --output-dir NEW-DIR (GET only)")
			} else {
				fmt.Fprintln(errOut, "dtmap revise --plan REVISION-PLAN [--cookie-jar PRIVATE-FILE] --confirm-revision")
			}
			return 0
		}
		fmt.Fprintln(errOut, "invalid revision options; use --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected revision arguments")
		return 4
	}
	if command == "revision-plan" {
		if o.CookieJar == "" {
			var e error
			o.CookieJar, e = savedCookies(command, o.Plan, "")
			if e != nil {
				fmt.Fprintln(errOut, e)
				return 4
			}
		}
		jp, mp, e := upload.PlanRevision(o)
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
		if json.NewEncoder(out).Encode(map[string]string{"revision_plan_json": jp, "revision_plan_markdown": mp}) != nil {
			return 3
		}
		return 0
	}
	if o.CookieJar == "" && o.Confirm {
		var e error
		o.CookieJar, e = savedCookies(command, o.Plan, "")
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
	}
	r, e := upload.Revise(o)
	if e != nil {
		fmt.Fprintln(errOut, e)
		var f *upload.Failure
		if errors.As(e, &f) && f.Attempted {
			return 5
		}
		return 4
	}
	if json.NewEncoder(out).Encode(map[string]string{"classification": r.Classification, "document_url": r.DocumentURL, "revision": r.ObservedRevision, "result_json": filepath.Join(filepath.Dir(r.PlanPath), "revision-result.json"), "result_markdown": filepath.Join(filepath.Dir(r.PlanPath), "revision-result.md")}) != nil {
		return 5
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
