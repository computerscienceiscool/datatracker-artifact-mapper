package upload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

type MinutesPreflightOptions struct {
	Plan, CookieJar, OutputDir, FormatTransition, ReplacementPeer string
	SharedRevision                                                bool
}

const txtToPDFOption = "txt-to-pdf"

type MinutesActor struct {
	PersonID json.Number `json:"person_id"`
	Name     string      `json:"name"`
	Username string      `json:"username"`
}
type MinutesFormObservation struct {
	Route                      string   `json:"route"`
	CSRFPresent                bool     `json:"csrf_present"`
	FileField                  string   `json:"file_field"`
	AdditionalSessionOptions   []string `json:"additional_session_options"`
	SharedScopeAvailable       bool     `json:"shared_scope_available"`
	ProposedAdditionalSessions []string `json:"proposed_additional_sessions"`
}
type MinutesPreflight struct {
	SchemaVersion           int                    `json:"schema_version"`
	Operation               string                 `json:"operation"`
	FormatTransition        string                 `json:"format_transition,omitempty"`
	SharedRevision          bool                   `json:"shared_revision,omitempty"`
	ReplacementPeer         string                 `json:"replacement_peer_session_id,omitempty"`
	Plan                    minutes.FileBinding    `json:"plan"`
	Input                   MinutesUploadInput     `json:"input"`
	Current                 *MinutesCurrent        `json:"current_minutes"`
	Actor                   MinutesActor           `json:"actor"`
	Form                    MinutesFormObservation `json:"form"`
	Authenticated           bool                   `json:"authenticated"`
	ActorVerified           bool                   `json:"actor_verified"`
	PermissionsChecked      bool                   `json:"permissions_checked"`
	UploadImplemented       bool                   `json:"upload_implemented"`
	EligibleForUpload       bool                   `json:"eligible_for_upload"`
	ServerMutationAttempted bool                   `json:"server_mutation_attempted"`
	TeamApprovalVerified    bool                   `json:"team_approval_verified"`
	CheckedAt               string                 `json:"checked_at"`
	Blockers                []string               `json:"blockers"`
}

// readMinutesUploadPlan checks one private saved observation and its unchanged
// local provenance. It never treats a previous GET as current authorization.
func readMinutesUploadPlan(path string) (MinutesUploadPlan, minutes.FileBinding, MinutesUploadOptions, []string, error) {
	var p MinutesUploadPlan
	full, err := canonicalFile(path)
	if err != nil {
		return p, minutes.FileBinding{}, MinutesUploadOptions{}, nil, err
	}
	before, err := os.Lstat(full)
	if err != nil || !before.Mode().IsRegular() || before.Mode().Perm()&0077 != 0 || before.Size() > 4<<20 {
		return p, minutes.FileBinding{}, MinutesUploadOptions{}, nil, errors.New("Minutes upload plan must be a bounded private regular file")
	}
	f, err := os.Open(full)
	if err != nil {
		return p, minutes.FileBinding{}, MinutesUploadOptions{}, nil, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, 4<<20+1))
	opened, statErr := f.Stat()
	closeErr := f.Close()
	after, afterErr := os.Lstat(full)
	if errors.Join(readErr, statErr, closeErr, afterErr) != nil || !os.SameFile(before, opened) || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) || after.Size() != int64(len(raw)) || len(raw) > 4<<20 || !utf8.Valid(raw) || planner.DecodeStrictJSON(raw, &p) != nil {
		return p, minutes.FileBinding{}, MinutesUploadOptions{}, nil, errors.New("Minutes upload plan is invalid or changed while reading")
	}
	o := MinutesUploadOptions{PublishFormat: p.PublishFormat}
	switch p.Input.Kind {
	case "prepared-derivative":
		o.MinutesPlan = p.Input.Binding.Path
	case "received-snapshot":
		o.SnapshotReceipt = p.Input.Binding.Path
	default:
		return p, minutes.FileBinding{}, o, nil, errors.New("unsupported Minutes upload input kind")
	}
	input, _, roots, err := loadMinutesUploadInput(o)
	if err != nil {
		return p, minutes.FileBinding{}, o, nil, err
	}
	if _, err = time.Parse(time.RFC3339Nano, p.CheckedAt); err != nil {
		return p, minutes.FileBinding{}, o, nil, errors.New("invalid Minutes observation timestamp")
	}
	expected := newMinutesUploadPlan(input, p.Current, p.PublishFormat, p.CheckedAt)
	// MAP-06 recorded occupied PDF sessions as blocked. Keep that original
	// intent readable but never upgrade it to a revision without a new plan.
	if p.PublishFormat == "pdf" && p.Current != nil && p.ProposedAction == "blocked" {
		expected = newMinutesUploadPlan(input, nil, p.PublishFormat, p.CheckedAt)
		expected.Current = p.Current
		expected.ProposedAction = "blocked"
		expected.NextRevision = ""
		expected.Blockers = append(expected.Blockers, "pdf_requires_empty_minutes_session")
	}
	// Older observations preserve the capability flags recorded before the uploader existed.
	if !p.UploadImplemented && expected.UploadImplemented {
		expected.UploadImplemented = false
		expected.Blockers = append([]string{"minutes_upload_not_implemented"}, expected.Blockers...)
	}
	if !reflect.DeepEqual(p, expected) {
		return p, minutes.FileBinding{}, o, nil, errors.New("saved Minutes upload plan differs from supported intent or current input bindings")
	}
	roots = append(roots, filepath.Dir(full))
	return p, minutes.FileBinding{Path: full, SHA256: minutesHash(raw)}, o, roots, nil
}

func reserveMinutesOutput(root, directory string, protected []string) (string, error) {
	if directory == "" {
		return "", errors.New("explicit new output directory is required")
	}
	abs, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", errors.New("Minutes output parent must exist")
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	for _, input := range protected {
		rel, e := filepath.Rel(input, abs)
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", errors.New("Minutes output must be outside source and input bundles")
		}
	}
	return planner.ReserveOutputDir(root, abs)
}

func newMinutesUploadPlan(input MinutesUploadInput, current *MinutesCurrent, format, checkedAt string) MinutesUploadPlan {
	p := MinutesUploadPlan{SchemaVersion: 1, Operation: "minutes-upload-plan", Input: input, PublishFormat: format,
		ProposedAction: "create", FormRoute: "/meeting/" + input.Target.Meeting + "/session/" + input.Target.Session + "/minutes",
		Current: current, NextRevision: "00", TargetVerifiedOnline: true, UploadImplemented: !guardedOnlyFormat(format), CheckedAt: checkedAt,
		Blockers: []string{"authenticated_permissions_and_actor_not_checked", "explicit_submission_confirmation_required"}}
	if guardedOnlyFormat(format) {
		p.Blockers = append(p.Blockers, "guarded_minutes_preview_required")
	}
	if current != nil {
		p.ProposedAction = "revise"
		p.NextRevision, _ = followingRevision(current.Revision)
		if len(current.Links) > 1 {
			p.Blockers = append(p.Blockers, "shared_minutes_scope_requires_separate_review")
		}
		extension, _ := minutesUploadFile(format)
		if filepath.Ext(current.UploadedFilename) != extension {
			p.Blockers = append(p.Blockers, "current_minutes_format_change_requires_review")
		}
	}
	if len(input.Issues) > 0 {
		p.Blockers = append(p.Blockers, "markdown_content_or_assets_require_review")
	}
	return p
}

func minutesWriteScope(p MinutesUploadPlan) error {
	if p.ProposedAction == "blocked" {
		return errors.New("saved PDF plan is blocked; create and review a fresh plan for the current scope")
	}
	if len(p.Input.Issues) > 0 {
		return errors.New("Minutes content or assets require separate review")
	}
	extension, _ := minutesUploadFile(p.PublishFormat)
	if p.Current != nil && (len(p.Current.Links) != 1 || filepath.Ext(p.Current.UploadedFilename) != extension) {
		return errors.New("shared Minutes and format changes require separate review; only a same-format single-session revision is supported")
	}
	return nil
}

func minutesTransitionScope(p MinutesUploadPlan, transition string) error {
	if transition != txtToPDFOption || p.PublishFormat != "pdf" || p.Input.Kind != "prepared-derivative" ||
		p.ProposedAction != "revise" || !p.UploadImplemented || len(p.Input.Issues) != 0 || p.Current == nil ||
		len(p.Current.Links) != 1 || filepath.Ext(p.Current.UploadedFilename) != ".txt" ||
		len(p.Current.Revision) != 2 || p.Current.Revision == "99" {
		return errors.New("format transition requires a current unshared TXT at revision 00–98 and a prepared standalone PDF")
	}
	link := p.Current.Links[0]
	if link.Session != p.Input.Target.Session || link.Group != p.Input.Target.Group || link.Meeting != p.Input.Target.Meeting ||
		link.Revision != p.Current.Revision {
		return errors.New("format transition requires the exact current association for the mapped session and group")
	}
	return nil
}

func minutesSharedPDFScope(p MinutesUploadPlan) error {
	if p.PublishFormat != "pdf" || p.Input.Kind != "prepared-derivative" || p.ProposedAction != "revise" ||
		!p.UploadImplemented || len(p.Input.Issues) != 0 || p.Current == nil ||
		len(p.Current.Links) < 2 || len(p.Current.Links) > 100 || filepath.Ext(p.Current.UploadedFilename) != ".pdf" ||
		len(p.Current.Revision) != 2 || p.Current.Revision == "99" || p.NextRevision == "" {
		return errors.New("shared revision requires an existing shared PDF at revision 00–98 and a prepared standalone PDF")
	}
	found := false
	for _, link := range p.Current.Links {
		if link.Group != p.Input.Target.Group || link.Meeting != p.Input.Target.Meeting || link.Revision != p.Current.Revision {
			return errors.New("every shared Minutes association must match the reviewed group, meeting and revision")
		}
		found = found || link.Session == p.Input.Target.Session
	}
	if !found {
		return errors.New("the route session is absent from the reviewed shared Minutes links")
	}
	return nil
}

func minutesPreflightWriteScope(p MinutesUploadPlan, o MinutesPreflightOptions) error {
	switch {
	case o.FormatTransition != "" && o.SharedRevision || o.ReplacementPeer != "" && (o.FormatTransition != "" || o.SharedRevision):
		return errors.New("select one guarded Minutes operation")
	case o.FormatTransition != "":
		return minutesTransitionScope(p, o.FormatTransition)
	case o.SharedRevision:
		return minutesSharedPDFScope(p)
	case o.ReplacementPeer != "":
		return minutesReplacementScope(p, o.ReplacementPeer)
	case p.PublishFormat != "markdown":
		return minutesWriteScope(p)
	default:
		return nil
	}
}

func minutesReplacementScope(p MinutesUploadPlan, peer string) error {
	if err := minutesSharedPDFScope(p); err != nil {
		return err
	}
	if len(p.Current.Links) != 2 || peer == p.Input.Target.Session || !positiveID.MatchString(peer) ||
		(p.Current.Links[0].Session != peer && p.Current.Links[1].Session != peer) {
		return errors.New("replacement requires exactly the owner and the explicitly named existing peer session")
	}
	return nil
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	walk(n, func(v *html.Node) {
		if v.Type == html.TextNode {
			b.WriteString(v.Data)
		}
	})
	return strings.Join(strings.Fields(b.String()), " ")
}
func validActorText(s string) bool {
	return s != "" && len(s) <= 1024 && strings.TrimSpace(s) == s && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

// The signed-in profile supplies both values. Resolve the Person by exact
// profile name and require uniqueness; duplicate names are refused, not guessed.
func profileActorFields(raw []byte) (username, name string, err error) {
	doc, e := html.Parse(bytes.NewReader(raw))
	if e != nil {
		return "", "", errors.New("invalid account profile")
	}
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && strings.EqualFold(attr(n, "method"), "post") && (attr(n, "action") == "" || attr(n, "action") == profileRoute) {
			found := false
			walk(n, func(v *html.Node) {
				if v.Type == html.ElementNode && v.Data == "input" && attr(v, "name") == "name" {
					found = true
				}
			})
			if found {
				forms = append(forms, n)
			}
		}
	})
	if len(forms) != 1 {
		return "", "", errors.New("supported signed-in account profile is absent or ambiguous")
	}
	var names, usernames []string
	walk(forms[0], func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "input" && attr(n, "name") == "name" {
			names = append(names, attr(n, "value"))
		}
		if n.Data == "label" && nodeText(n) == "User name" && n.Parent != nil {
			walk(n.Parent, func(v *html.Node) {
				if v.Type == html.ElementNode && v.Data == "p" && hasClass(v, "form-control-plaintext") {
					usernames = append(usernames, nodeText(v))
				}
			})
		}
	})
	if len(names) != 1 || len(usernames) != 1 || !validActorText(names[0]) || !validActorText(usernames[0]) {
		return "", "", errors.New("account name or username is absent, ambiguous or incompatible")
	}
	return usernames[0], names[0], nil
}

func (s *materialSession) authenticatedGET(route string, limit int64) ([]byte, error) {
	response, err := s.client.Get(s.source.Target.BaseURL + route)
	if err != nil {
		return nil, errors.New("authenticated Minutes GET failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("X-Datatracker-Is-Authenticated") != "yes" {
		return nil, errors.New("expected signed-in HTTP 200; expired login, missing permission, cutoff, inactive session or redirect refused")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("authenticated Minutes response is unreadable or too large")
	}
	return raw, nil
}
func (s *materialSession) minutesActor() (MinutesActor, error) {
	raw, err := s.authenticatedGET(profileRoute, 2<<20)
	if err != nil {
		return MinutesActor{}, err
	}
	username, name, err := profileActorFields(raw)
	if err != nil {
		return MinutesActor{}, err
	}
	rows, err := currentList[struct {
		ID   json.Number `json:"id"`
		Name string      `json:"name"`
	}](s, "/api/v1/person/person/?name="+url.QueryEscape(name)+"&limit=2")
	if err != nil {
		return MinutesActor{}, err
	}
	if len(rows) != 1 || !positiveID.MatchString(rows[0].ID.String()) || rows[0].Name != name {
		return MinutesActor{}, errors.New("signed-in profile does not resolve to one unambiguous Person")
	}
	// UserResource is not published by this Datatracker and its reference can
	// be empty. Identity comes from the authenticated profile and a unique
	// exact-name Person match, not that optional serialized reference.
	return MinutesActor{rows[0].ID, name, username}, nil
}

func minutesUploadForm(raw []byte, route string) (MinutesFormObservation, error) {
	result := MinutesFormObservation{Route: route, FileField: "file", AdditionalSessionOptions: []string{}, ProposedAdditionalSessions: []string{}}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return result, errors.New("invalid Minutes upload form")
	}
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && strings.EqualFold(attr(n, "method"), "post") && strings.EqualFold(attr(n, "enctype"), "multipart/form-data") && (attr(n, "action") == "" || attr(n, "action") == route) {
			forms = append(forms, n)
		}
	})
	if len(forms) != 1 {
		return result, errors.New("Minutes upload form is absent or ambiguous")
	}
	fileCount, csrfCount := 0, 0
	valid := true
	seenSessions, scopes := map[string]bool{}, map[string]bool{}
	walk(forms[0], func(n *html.Node) {
		if n.Type != html.ElementNode || (n.Data != "input" && n.Data != "button" && n.Data != "select" && n.Data != "textarea") {
			return
		}
		for _, a := range n.Attr {
			if a.Key == "disabled" || a.Key == "formaction" || a.Key == "formmethod" || a.Key == "formenctype" || a.Key == "form" {
				valid = false
			}
		}
		name := attr(n, "name")
		if name == "" {
			return
		}
		switch name {
		case "file":
			fileCount++
			valid = valid && n.Data == "input" && attr(n, "type") == "file"
		case "csrfmiddlewaretoken":
			csrfCount++
			token := attr(n, "value")
			valid = valid && n.Data == "input" && attr(n, "type") == "hidden" && len(token) >= 8 && len(token) <= 1024 && strings.IndexFunc(token, unicode.IsSpace) < 0
		case "apply_to_sessions":
			id := attr(n, "value")
			if n.Data != "input" || attr(n, "type") != "checkbox" || !positiveID.MatchString(id) || seenSessions[id] {
				valid = false
			}
			seenSessions[id] = true
			result.AdditionalSessionOptions = append(result.AdditionalSessionOptions, id)
		case "scope":
			value := attr(n, "value")
			if n.Data != "input" || attr(n, "type") != "radio" || (value != "revise" && value != "replace") || scopes[value] {
				valid = false
			}
			scopes[value] = true
		default:
			valid = false
		}
	})
	if !valid || fileCount != 1 || csrfCount != 1 || (len(scopes) != 0 && (len(scopes) != 2 || !scopes["revise"] || !scopes["replace"])) {
		return result, errors.New("Minutes upload form has missing, duplicate or unsupported controls")
	}
	result.CSRFPresent = true
	result.SharedScopeAvailable = len(scopes) > 0
	sort.Strings(result.AdditionalSessionOptions)
	return result, nil
}

// PreflightMinutes performs authenticated GET checks only. It never posts,
// grants a role, persists credentials or upgrades the saved plan's authority.
func PreflightMinutes(o MinutesPreflightOptions) (receiptPath, reportPath string, err error) {
	p, binding, _, roots, err := readMinutesUploadPlan(o.Plan)
	if err != nil {
		return "", "", err
	}
	if err = minutesPreflightWriteScope(p, o); err != nil {
		return "", "", err
	}
	abs, err := reserveMinutesOutput(p.Input.SourceRoot, o.OutputDir, roots)
	if err != nil {
		return "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(abs))
		}
	}()
	cookies := o.CookieJar
	if cookies == "" {
		cookies, err = SavedCookieJar(p.Input.Target.BaseURL)
		if err != nil {
			return "", "", err
		}
	}
	base, _ := url.Parse(p.Input.Target.BaseURL)
	jar, err := readCookies(cookies, base)
	if err != nil {
		return "", "", err
	}
	client, transport := localClient(jar)
	defer transport.CloseIdleConnections()
	s := &materialSession{client: client, source: planner.Plan{Target: planner.Target{BaseURL: p.Input.Target.BaseURL, Meeting: p.Input.Target.Meeting, Session: p.Input.Target.Session}, TargetMap: &planner.TargetBinding{Record: planner.TargetRecord{SourceName: p.Input.Source.Name, Target: p.Input.Target}}}}
	actor, err := s.minutesActor()
	if err != nil {
		return "", "", err
	}
	if _, err = s.checkTarget(); err != nil {
		return "", "", err
	}
	current, err := s.observeMinutes(p.Input.Target)
	if err != nil {
		return "", "", err
	}
	if !reflect.DeepEqual(current, p.Current) {
		return "", "", errors.New("Minutes revision, bytes or session links changed; create and review a new upload plan")
	}
	raw, err := s.authenticatedGET(p.FormRoute, 8<<20)
	if err != nil {
		return "", "", err
	}
	form, err := minutesUploadForm(raw, p.FormRoute)
	if err != nil {
		return "", "", err
	}
	if form.SharedScopeAvailable != (p.Current != nil && len(p.Current.Links) > 1) {
		return "", "", errors.New("Minutes form scope disagrees with observed session links")
	}
	actorAfter, err := s.minutesActor()
	if err != nil || !reflect.DeepEqual(actor, actorAfter) {
		return "", "", errors.New("signed-in actor changed during preflight")
	}
	if _, err = s.checkTarget(); err != nil {
		return "", "", err
	}
	currentAfter, err := s.observeMinutes(p.Input.Target)
	if err != nil || !reflect.DeepEqual(current, currentAfter) {
		return "", "", errors.New("Minutes changed during preflight; review a fresh plan")
	}
	fresh, freshBinding, _, _, err := readMinutesUploadPlan(o.Plan)
	if err != nil || !reflect.DeepEqual(p, fresh) || freshBinding != binding {
		return "", "", errors.New("saved Minutes plan or provenance changed during preflight")
	}
	implemented := !guardedOnlyFormat(p.PublishFormat) && o.FormatTransition == "" && !o.SharedRevision && o.ReplacementPeer == ""
	r := MinutesPreflight{SchemaVersion: 1, Operation: "minutes-authenticated-preflight", FormatTransition: o.FormatTransition, SharedRevision: o.SharedRevision, ReplacementPeer: o.ReplacementPeer, Plan: binding, Input: p.Input, Current: current, Actor: actor, Form: form, Authenticated: true, ActorVerified: true, PermissionsChecked: true, UploadImplemented: implemented, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), Blockers: []string{}}
	r.Blockers = minutesPreflightBlockers(p, r)
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", "", err
	}
	report := fmt.Sprintf("# Authenticated Minutes preflight\n\nOnly GET requests were made. No upload or content approval occurred.\n\nActing account: %s\n\nPerson: %s (ID %s), resolved uniquely from the signed-in profile.\n\nTarget: group %s · meeting %s · session %s\n\nThe current Minutes matched the saved plan before and after the form check. The existing upload form was accessible and had the supported file/CSRF controls. No token, cookie or raw profile was saved. Additional sessions are not proposed.\n\n", snapshotSafe(actor.Username), snapshotSafe(actor.Name), actor.PersonID, snapshotSafe(p.Input.Target.Group), snapshotSafe(p.Input.Target.Meeting), p.Input.Target.Session)
	report += fmt.Sprintf("Selected format: %s\n\nSelected SHA-256: `%s` (%d bytes)\n\nProposed action: %s · revision %s\n\n", p.PublishFormat, p.Input.Artifact.SHA256, p.Input.Artifact.Bytes, p.ProposedAction, p.NextRevision)
	if r.FormatTransition != "" {
		report += "Requested transition: TXT to PDF. Native v2 preview and explicit transition confirmation are required.\n\n"
	}
	if r.SharedRevision {
		report += "Requested shared PDF revision. Native shared preview must check every existing linked session before explicit confirmation.\n\n"
	}
	if r.ReplacementPeer != "" {
		report += fmt.Sprintf("Requested PDF replacement with peer session %s. Native v4 preview must verify both sessions and the unused peer destination.\n\n", r.ReplacementPeer)
	}
	report += "## Remaining blockers\n\n"
	for _, b := range r.Blockers {
		report += "- " + b + "\n"
	}
	report += "\nPermission, identity and state are observations, not an atomic authorization or reservation. They must be rechecked immediately before a future confirmed POST. An expired session, new cutoff, group-role change or concurrent revision can invalidate this preflight. The server will record the actual account at submission time.\n"
	for _, file := range []struct {
		name string
		data []byte
	}{{"minutes-preflight.json", append(data, '\n')}, {"minutes-preflight.md", []byte(report)}} {
		f, e := os.OpenFile(filepath.Join(abs, file.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return "", "", e
		}
		_, writeErr := f.Write(file.data)
		if err = errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
			return "", "", err
		}
	}
	success = true
	return filepath.Join(abs, "minutes-preflight.json"), filepath.Join(abs, "minutes-preflight.md"), nil
}

func snapshotSafe(s string) string {
	return strings.NewReplacer("\\", "\\\\", "`", "\\`", "[", "\\[", "]", "\\]", "!", "\\!", "*", "\\*", "_", "\\_", "<", "&lt;", ">", "&gt;", "\r", " ", "\n", " ").Replace(s)
}
