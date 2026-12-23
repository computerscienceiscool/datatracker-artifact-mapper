package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/upload"
	"golang.org/x/term"
)

func savedCookies(command, plan, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	var p planner.Plan
	switch command {
	case "upload", "abstract-plan", "approval-plan", "revision-plan", "attribution-plan", "links-plan":
		var e error
		p, e = planner.ReadPlan(plan)
		if e != nil {
			return "", e
		}
	case "links-update":
		var a upload.LinksPlan
		if planner.ReadStructured(plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-related-links-update" {
			return "", errors.New("invalid related-links plan")
		}
		p = a.Source
	case "attribution-update":
		var a upload.AttributionPlan
		if planner.ReadStructured(plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-attribution-update" {
			return "", errors.New("invalid attribution plan")
		}
		p = a.Source
	case "abstract-update":
		var a upload.AbstractPlan
		if planner.ReadStructured(plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-abstract-update" {
			return "", errors.New("invalid abstract plan")
		}
		p = a.Source
	case "approve":
		var a upload.ApprovalPlan
		if planner.ReadStructured(plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-new-publication" {
			return "", errors.New("invalid approval plan")
		}
		p = a.Source
	case "revise":
		var a upload.RevisionPlan
		if planner.ReadStructured(plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-file-revision" {
			return "", errors.New("invalid revision plan")
		}
		p = a.Source
	default:
		return "", errors.New("unsupported saved-login operation")
	}
	p, e := planner.Revalidate(p)
	if e != nil {
		return "", e
	}
	return upload.SavedCookieJar(p.Target.BaseURL)
}
func runAuth(command string, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("dtmap "+command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o upload.AuthOptions
	fs.StringVar(&o.BaseURL, "datatracker-url", "http://127.0.0.1:8000", "Loopback Datatracker origin")
	fs.StringVar(&o.CookieJar, "cookie-jar", "", "Optional explicit private session file")
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			fmt.Fprintf(errOut, "dtmap %s [--datatracker-url LOOPBACK-ORIGIN] [--cookie-jar PRIVATE-FILE]\n", command)
			if command == "login" {
				fmt.Fprintln(errOut, "Prompts at your terminal for account/email and a hidden password; no credential flags or environment variables.")
			}
			return 0
		}
		fmt.Fprintln(errOut, "invalid authentication options; use --help")
		return 4
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "unexpected authentication arguments")
		return 4
	}
	if command == "login" {
		if e := upload.ValidateLoginTarget(o.BaseURL, o.CookieJar); e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
		username, password, e := terminalCredentials(errOut)
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
		defer clear(password)
		o.Username, o.Password = username, password
		r, e := upload.Login(o)
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 4
		}
		if json.NewEncoder(out).Encode(r) != nil {
			return 3
		}
		return 0
	}
	r, e := upload.AuthStatus(o)
	if e != nil {
		fmt.Fprintln(errOut, e)
		return 4
	}
	if json.NewEncoder(out).Encode(r) != nil {
		return 3
	}
	if !r.Authenticated {
		return 4
	}
	return 0
}

// Credentials are read only from an actual terminal. The account reader avoids
// buffering ahead into the password, and ReadPassword disables local echo.
func terminalCredentials(errOut io.Writer) (string, []byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", nil, errors.New("login requires an interactive terminal; run dtmap login yourself")
	}
	state, e := term.GetState(fd)
	if e != nil {
		return "", nil, errors.New("cannot inspect terminal state")
	}
	signals := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	defer close(done)
	defer term.Restore(fd, state)
	go func() {
		select {
		case <-signals:
			term.Restore(fd, state)
			fmt.Fprintln(errOut)
			os.Exit(130)
		case <-done:
		}
	}()
	if _, e = fmt.Fprint(errOut, "Datatracker account/email: "); e != nil {
		return "", nil, errors.New("cannot display login prompt")
	}
	var account []byte
	one := make([]byte, 1)
	for {
		n, e := os.Stdin.Read(one)
		if e != nil || n != 1 {
			return "", nil, errors.New("account input was interrupted")
		}
		if one[0] == '\n' {
			break
		}
		account = append(account, one[0])
		if len(account) > 1024 {
			return "", nil, errors.New("account input is too long")
		}
	}
	if _, e = fmt.Fprint(errOut, "Password: "); e != nil {
		return "", nil, errors.New("cannot display password prompt")
	}
	password, e := term.ReadPassword(fd)
	fmt.Fprintln(errOut)
	if e != nil {
		return "", nil, errors.New("password input was interrupted")
	}
	return strings.TrimSpace(string(account)), password, nil
}
