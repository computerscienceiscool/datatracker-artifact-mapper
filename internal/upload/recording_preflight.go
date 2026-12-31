package upload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/recording"
	"golang.org/x/net/html"
)

type RecordingPreflightOptions struct{ Plan, CookieJar, OutputDir string }
type RecordingFormObservation struct {
	Route       string `json:"route"`
	Method      string `json:"method"`
	TitleField  string `json:"title_field"`
	URLField    string `json:"url_field"`
	CSRFPresent bool   `json:"csrf_present"`
}
type RecordingPreflightResult struct {
	RecordingTargetResult
	Proposed recording.Form           `json:"proposed_form"`
	Actor    MinutesActor             `json:"actor"`
	Form     RecordingFormObservation `json:"form"`
	Blockers []string                 `json:"blockers"`
}

var recordingCSRF = regexp.MustCompile(`^[A-Za-z0-9]{32}([A-Za-z0-9]{32})?$`)

// recordingCreateForm observes the supported add form; delete forms are never
// selected. The token is checked in memory and deliberately absent from output.
func recordingCreateForm(raw []byte, route string) (RecordingFormObservation, error) {
	form, _, err := recordingCreateControls(raw, route)
	return form, err
}

func recordingCreateControls(raw []byte, route string) (RecordingFormObservation, string, error) {
	result := RecordingFormObservation{Route: route, Method: "post", TitleField: "title", URLField: "url"}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return result, "", errors.New("recording form HTML is incompatible")
	}
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "form" {
			return
		}
		candidate := false
		walk(n, func(c *html.Node) {
			if c.Type == html.ElementNode && (attr(c, "name") == "title" || attr(c, "name") == "url") {
				candidate = true
			}
		})
		if candidate {
			forms = append(forms, n)
		}
	})
	if len(forms) != 1 {
		return result, "", errors.New("one unambiguous recording create form is required")
	}
	form := forms[0]
	if !strings.EqualFold(attr(form, "method"), "post") || (attr(form, "action") != "" && attr(form, "action") != route) ||
		(attr(form, "enctype") != "" && !strings.EqualFold(attr(form, "enctype"), "application/x-www-form-urlencoded")) || hasAttribute(form, "novalidate") {
		return result, "", errors.New("recording create form has unsupported destination or encoding")
	}
	token := ""
	counts := map[string]int{}
	valid := true
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		// External form-associated controls are outside this deliberately narrow adapter.
		if hasAttribute(n, "form") && attr(form, "id") != "" && attr(n, "form") == attr(form, "id") {
			valid = false
		}
	})
	walk(form, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "fieldset" && hasAttribute(n, "disabled") {
			valid = false
		}
		if n.Data != "input" && n.Data != "button" && n.Data != "select" && n.Data != "textarea" {
			return
		}
		if hasAttribute(n, "disabled") || hasAttribute(n, "readonly") || hasAttribute(n, "form") || hasAttribute(n, "formaction") || hasAttribute(n, "formmethod") || hasAttribute(n, "formenctype") {
			valid = false
		}
		name := attr(n, "name")
		if name == "" {
			if n.Data != "button" || (attr(n, "type") != "" && !strings.EqualFold(attr(n, "type"), "submit")) {
				valid = false
			}
			return
		}
		counts[name]++
		if n.Data != "input" {
			valid = false
			return
		}
		switch name {
		case "csrfmiddlewaretoken":
			token = attr(n, "value")
			if attr(n, "type") != "hidden" || !recordingCSRF.MatchString(attr(n, "value")) {
				valid = false
			}
		case "title":
			if attr(n, "type") != "text" || attr(n, "maxlength") != "255" || !hasAttribute(n, "required") || (attr(n, "value") != "" && !validActorText(attr(n, "value"))) || hasAttribute(n, "pattern") {
				valid = false
			}
		case "url":
			if attr(n, "type") != "url" || attr(n, "maxlength") != "200" || !hasAttribute(n, "required") || attr(n, "value") != "" || hasAttribute(n, "pattern") {
				valid = false
			}
		default:
			valid = false
		}
	})
	if !valid || len(counts) != 3 || counts["title"] != 1 || counts["url"] != 1 || counts["csrfmiddlewaretoken"] != 1 {
		return result, "", errors.New("recording create controls are unsupported, disabled or ambiguous")
	}
	result.CSRFPresent = true
	return result, token, nil
}

func (s *materialSession) recordingReferences(target planner.MappedTarget, owner RecordingOwner) ([]RecordingReference, error) {
	links, err := s.recordingLinks(target)
	if err != nil {
		return nil, err
	}
	refs := []RecordingReference{}
	seen := map[string]bool{}
	for _, link := range links {
		ref, e := s.recordingReference(link, owner)
		if e != nil {
			return nil, e
		}
		if seen[ref.DocumentID] {
			return nil, errors.New("recording document identity is duplicated")
		}
		seen[ref.DocumentID] = true
		refs = append(refs, ref)
	}
	return refs, nil
}

// PreflightRecording makes authenticated GETs only. Form access observes the
// native view's authorization/lifecycle gates; it is not a future write grant.
func PreflightRecording(o RecordingPreflightOptions) (result RecordingPreflightResult, jsonPath, reportPath string, err error) {
	p, binding, err := recording.ReadSavedPlan(o.Plan)
	if err != nil {
		return result, "", "", err
	}
	if _, err = recordingTargetDirectory(p, binding, o.OutputDir); err != nil {
		return result, "", "", err
	}
	cookies := o.CookieJar
	if cookies == "" {
		cookies, err = SavedCookieJar(p.Target.BaseURL)
		if err != nil {
			return result, "", "", err
		}
	}
	base, _ := url.Parse(p.Target.BaseURL)
	jar, err := readCookies(cookies, base)
	if err != nil {
		return result, "", "", err
	}
	client, transport := localClient(jar)
	defer transport.CloseIdleConnections()
	s := &materialSession{client: client, source: planner.Plan{Target: planner.Target{BaseURL: p.Target.BaseURL, Meeting: p.Target.Meeting, Session: p.Target.Session}}}
	result, _, err = observeRecordingAccess(s, p, binding)
	if err != nil {
		return result, "", "", err
	}
	jsonPath, reportPath, err = writeRecordingPreflight(result, p, o.OutputDir)
	return result, jsonPath, reportPath, err
}

// observeRecordingAccess retains no token outside the current operation.
func observeRecordingAccess(s *materialSession, p recording.Plan, binding recording.Source) (result RecordingPreflightResult, token string, err error) {
	actor, err := s.minutesActor()
	if err != nil {
		return result, "", fmt.Errorf("recording account check: %w", err)
	}
	owner, err := s.recordingOwner(p.Target)
	if err != nil {
		return result, "", err
	}
	refs, err := s.recordingReferences(p.Target, owner)
	if err != nil {
		return result, "", err
	}
	observeForm := func() (RecordingFormObservation, string, error) {
		raw, e := s.authenticatedGET(p.FormRoute, 2<<20)
		if e != nil {
			return RecordingFormObservation{}, "", fmt.Errorf("recording form access: %w", e)
		}
		return recordingCreateControls(raw, p.FormRoute)
	}
	form, _, err := observeForm()
	if err != nil {
		return result, "", err
	}
	finalActor, err := s.minutesActor()
	if err != nil || finalActor != actor {
		return result, "", errors.New("signed-in recording actor changed or became unavailable")
	}
	finalOwner, err := s.recordingOwner(p.Target)
	if err != nil || finalOwner != owner {
		return result, "", errors.New("recording target changed during preflight")
	}
	finalRefs, err := s.recordingReferences(p.Target, owner)
	if err != nil || !reflect.DeepEqual(refs, finalRefs) {
		return result, "", errors.New("recording references changed during preflight")
	}
	finalForm, token, err := observeForm()
	if err != nil || finalForm != form {
		return result, "", errors.New("recording form access changed during preflight")
	}
	result = RecordingPreflightResult{
		RecordingTargetResult: RecordingTargetResult{SchemaVersion: 1, Operation: "recording-preflight", Status: "access-observed", Plan: binding, Input: p.Source, Target: p.Target, Observed: owner, Recordings: refs, RecordingsComplete: true, TargetVerifiedOnline: true, Authenticated: true, ActorVerified: true, PermissionsChecked: true, LifecycleChecked: true, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), Warnings: []string{
			"Only authenticated GETs were made. The actor is the signed-in account, not inferred presenter or author credit.",
			"Permission and lifecycle checks mean the native create form passed its current access gates twice; no role or future authorization is inferred.",
			"This is not an atomic snapshot, reservation or write gate. Account, access and records must be rechecked before any later submission.",
			"Media URLs are metadata only. No media availability, privacy or identity was verified; no team approval is inferred.",
			"The offline plan remains unchanged and blocked. Recording creation and exact-record correction are outside this command.",
		}}, Proposed: p.Mapping, Actor: actor, Form: form, Blockers: []string{"Recording creation is not implemented by this command.", "Media review and team approval are unverified."},
	}
	return result, token, nil
}

func recordingPreflightMarkdown(r RecordingPreflightResult) string {
	var b strings.Builder
	b.WriteString("# Recording account preflight\n\nAuthenticated GET only. No recording created or media requested. Access is an observation, not publication approval.\n\n")
	field := func(label, value string) {
		raw, _ := json.Marshal(value)
		fmt.Fprintf(&b, "%s:\n\n    %s\n\n", label, raw)
	}
	field("Origin", r.Target.BaseURL)
	field("Group", r.Target.Group)
	field("Meeting", r.Target.Meeting)
	field("Session", r.Target.Session)
	field("Actual signed-in Person ID", r.Actor.PersonID.String())
	field("Account", r.Actor.Username)
	field("Display name", r.Actor.Name)
	field("Proposed recording title", r.Proposed.Title)
	field("Proposed recording URL — reference only", r.Proposed.URL)
	field("Create form route", r.Form.Route)
	field("Offline plan SHA-256", r.Plan.SHA256)
	field("Intent SHA-256", r.Input.SHA256)
	field("Observed at", r.CheckedAt)
	fmt.Fprintf(&b, "Complete recording associations observed: %d. CSRF control present: %t; token not retained.\n\n", len(r.Recordings), r.Form.CSRFPresent)
	b.WriteString("## Limits and remaining work\n\n")
	for _, v := range append(append([]string{}, r.Warnings...), r.Blockers...) {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	return b.String()
}

func writeRecordingPreflight(r RecordingPreflightResult, p recording.Plan, directory string) (jsonPath, reportPath string, err error) {
	_, after, err := recording.ReadSavedPlan(r.Plan.Path)
	if err != nil || after != r.Plan {
		return "", "", errors.New("recording plan or source changed during preflight")
	}
	if _, err = recordingTargetDirectory(p, r.Plan, directory); err != nil {
		return "", "", err
	}
	abs, err := planner.ReserveOutputDir(filepath.Dir(p.Source.Path), directory)
	if err != nil {
		return "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(abs))
		}
	}()
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", "", err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{"recording-preflight.json", append(raw, '\n')}, {"recording-preflight.md", []byte(recordingPreflightMarkdown(r))}} {
		file, e := os.CreateTemp(abs, ".dtmap-recording-preflight-")
		if e != nil {
			return "", "", errors.New("cannot create recording preflight output")
		}
		_, writeErr := file.Write(f.data)
		syncErr, closeErr := file.Sync(), file.Close()
		if errors.Join(writeErr, syncErr, closeErr) != nil {
			return "", "", errors.New("cannot finalize recording preflight output")
		}
		if os.Rename(file.Name(), filepath.Join(abs, f.name)) != nil {
			return "", "", errors.New("cannot commit recording preflight output")
		}
	}
	success = true
	return filepath.Join(abs, "recording-preflight.json"), filepath.Join(abs, "recording-preflight.md"), nil
}
