package upload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

type MinutesSubmitOptions struct {
	Preflight, CookieJar string
	Confirm              bool
}

const minutesAttemptFile = "minutes-upload-attempt.json"

type MinutesRevisionEvent struct {
	ID   json.Number `json:"id"`
	By   string      `json:"by"`
	Doc  string      `json:"doc"`
	Rev  string      `json:"rev"`
	Type string      `json:"type"`
	Time string      `json:"time"`
}
type MinutesOutcome struct {
	Classification      string                `json:"classification"`
	Current             *MinutesCurrent       `json:"current_minutes"`
	Event               *MinutesRevisionEvent `json:"revision_event"`
	OldFileRequired     bool                  `json:"old_file_required"`
	OldFileVerified     bool                  `json:"old_file_verified"`
	ActiveStateVerified bool                  `json:"active_state_verified"`
	Message             string                `json:"message"`
}
type MinutesAttempt struct {
	SchemaVersion        int                 `json:"schema_version"`
	Operation            string              `json:"operation"`
	Plan                 minutes.FileBinding `json:"plan"`
	Preflight            minutes.FileBinding `json:"preflight"`
	Before               MinutesUploadPlan   `json:"before"`
	Actor                MinutesActor        `json:"actor"`
	StartedAt            string              `json:"started_at"`
	State                string              `json:"state"`
	PostMayHaveOccurred  bool                `json:"post_may_have_occurred"`
	HTTPStatus           int                 `json:"http_status,omitempty"`
	Outcome              *MinutesOutcome     `json:"outcome,omitempty"`
	VerifiedOutcome      *MinutesOutcome     `json:"verified_outcome,omitempty"`
	TeamApprovalVerified bool                `json:"team_approval_verified"`
}
type MinutesSubmitResult struct {
	AttemptPath string `json:"attempt_json"`
	ReceiptPath string `json:"receipt_json"`
	ReportPath  string `json:"receipt_markdown"`
	State       string `json:"state"`
	Verified    bool   `json:"verified"`
}

func readPrivateMinutesJSON(path string, dest any) (minutes.FileBinding, error) {
	full, err := canonicalFile(path)
	if err != nil {
		return minutes.FileBinding{}, err
	}
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 4<<20 {
		return minutes.FileBinding{}, errors.New("operation state must be a bounded private regular file")
	}
	f, err := os.Open(full)
	if err != nil {
		return minutes.FileBinding{}, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, 4<<20+1))
	opened, statErr := f.Stat()
	closeErr := f.Close()
	after, afterErr := os.Lstat(full)
	if errors.Join(readErr, statErr, closeErr, afterErr) != nil || !os.SameFile(info, opened) || !os.SameFile(info, after) || !info.ModTime().Equal(after.ModTime()) || after.Size() != int64(len(raw)) || len(raw) > 4<<20 || planner.DecodeStrictJSON(raw, dest) != nil {
		return minutes.FileBinding{}, errors.New("operation state is invalid or changed while reading")
	}
	return minutes.FileBinding{Path: full, SHA256: minutesHash(raw)}, nil
}

func preflightBlockers(p MinutesUploadPlan, implemented bool) []string {
	result := []string{}
	for _, b := range p.Blockers {
		if b != "authenticated_permissions_and_actor_not_checked" && (b != "minutes_upload_not_implemented" || !implemented) {
			result = append(result, b)
		}
	}
	return result
}

func minutesPreflightBlockers(p MinutesUploadPlan, preflight MinutesPreflight) []string {
	blockers := preflightBlockers(p, preflight.UploadImplemented)
	if preflight.FormatTransition != "" {
		blockers = append(blockers, "native_v2_transition_preview_and_confirmation_required")
	}
	if preflight.SharedRevision {
		blockers = append(blockers, "native_shared_revision_preview_and_confirmation_required")
	}
	if preflight.ReplacementPeer != "" {
		blockers = append(blockers, "native_v4_replacement_preview_and_confirmation_required")
	}
	return blockers
}

func (r MinutesPreflight) guardedScope() MinutesPreflightOptions {
	return MinutesPreflightOptions{FormatTransition: r.FormatTransition, SharedRevision: r.SharedRevision, ReplacementPeer: r.ReplacementPeer}
}

func (r MinutesPreflight) requiresGuardedOperation() bool {
	return r.FormatTransition != "" || r.SharedRevision || r.ReplacementPeer != ""
}

func readSubmitPreflight(path string) (MinutesPreflight, minutes.FileBinding, MinutesUploadPlan, error) {
	var r MinutesPreflight
	binding, err := readPrivateMinutesJSON(path, &r)
	if err != nil {
		return r, binding, MinutesUploadPlan{}, err
	}
	p, planBinding, _, _, err := readMinutesUploadPlan(r.Plan.Path)
	if err != nil {
		return r, binding, p, err
	}
	if _, err = time.Parse(time.RFC3339Nano, r.CheckedAt); err != nil {
		return r, binding, p, errors.New("invalid preflight timestamp")
	}
	if r.requiresGuardedOperation() {
		if err = minutesPreflightWriteScope(p, r.guardedScope()); err != nil || r.UploadImplemented {
			return r, binding, p, errors.New("preflight does not carry a supported guarded Minutes operation")
		}
	}
	expected := MinutesPreflight{SchemaVersion: 1, Operation: "minutes-authenticated-preflight", FormatTransition: r.FormatTransition, SharedRevision: r.SharedRevision, ReplacementPeer: r.ReplacementPeer, Plan: planBinding, Input: p.Input, Current: p.Current,
		Actor: r.Actor, Form: r.Form, Authenticated: true, ActorVerified: true, PermissionsChecked: true, UploadImplemented: r.UploadImplemented,
		CheckedAt: r.CheckedAt, Blockers: minutesPreflightBlockers(p, r)}
	if !reflect.DeepEqual(r, expected) || !positiveID.MatchString(r.Actor.PersonID.String()) || !validActorText(r.Actor.Name) || !validActorText(r.Actor.Username) || r.Form.Route != p.FormRoute || r.Form.FileField != "file" || !r.Form.CSRFPresent || len(r.Form.ProposedAdditionalSessions) != 0 || r.Form.SharedScopeAvailable != (p.Current != nil && len(p.Current.Links) > 1) {
		return r, binding, p, errors.New("preflight does not match the unchanged upload plan and supported intent")
	}
	seen := map[string]bool{}
	for _, id := range r.Form.AdditionalSessionOptions {
		if !positiveID.MatchString(id) || seen[id] {
			return r, binding, p, errors.New("invalid preflight session choices")
		}
		seen[id] = true
	}
	return r, binding, p, nil
}

func openMinutesSession(p MinutesUploadPlan, cookies string) (*materialSession, func(), error) {
	var err error
	if cookies == "" {
		cookies, err = SavedCookieJar(p.Input.Target.BaseURL)
		if err != nil {
			return nil, nil, err
		}
	}
	u, _ := url.Parse(p.Input.Target.BaseURL)
	jar, err := readCookies(cookies, u)
	if err != nil {
		return nil, nil, err
	}
	c, t := localClient(jar)
	s := &materialSession{client: c, source: planner.Plan{Target: planner.Target{BaseURL: p.Input.Target.BaseURL, Meeting: p.Input.Target.Meeting, Session: p.Input.Target.Session}, TargetMap: &planner.TargetBinding{Record: planner.TargetRecord{SourceName: p.Input.Source.Name, Target: p.Input.Target}}}}
	return s, t.CloseIdleConnections, nil
}

func checkedSubmit(s *materialSession, r MinutesPreflight, p MinutesUploadPlan, binding minutes.FileBinding) ([]byte, string, error) {
	scopeErr := minutesWriteScope(p)
	if r.requiresGuardedOperation() {
		scopeErr = minutesPreflightWriteScope(p, r.guardedScope())
	}
	if scopeErr != nil {
		return nil, "", scopeErr
	}
	actor, err := s.minutesActor()
	if err != nil {
		return nil, "", err
	}
	if actor != r.Actor {
		return nil, "", errors.New("signed-in actor differs from reviewed preflight")
	}
	if _, err = s.checkTarget(); err != nil {
		return nil, "", err
	}
	current, err := s.observeMinutes(p.Input.Target)
	if err != nil || !reflect.DeepEqual(current, p.Current) {
		return nil, "", errors.New("Minutes changed; review a new plan before submission")
	}
	raw, err := s.authenticatedGET(p.FormRoute, 8<<20)
	if err != nil {
		return nil, "", err
	}
	form, err := minutesUploadForm(raw, p.FormRoute)
	if err != nil || !reflect.DeepEqual(form, r.Form) || form.SharedScopeAvailable != (r.SharedRevision || r.ReplacementPeer != "") {
		return nil, "", errors.New("Minutes upload form or scope changed after preflight")
	}
	actorAfter, err := s.minutesActor()
	if err != nil || actorAfter != actor {
		return nil, "", errors.New("actor changed before submission")
	}
	if _, err = s.checkTarget(); err != nil {
		return nil, "", err
	}
	current, err = s.observeMinutes(p.Input.Target)
	if err != nil || !reflect.DeepEqual(current, p.Current) {
		return nil, "", errors.New("Minutes changed during submission checks")
	}
	fresh, freshBinding, opts, _, err := readMinutesUploadPlan(r.Plan.Path)
	if err != nil || freshBinding != binding || !reflect.DeepEqual(fresh, p) {
		return nil, "", errors.New("Minutes plan or source changed before submission")
	}
	input, content, _, err := loadMinutesUploadInput(opts)
	if err != nil {
		return nil, "", err
	}
	if !reflect.DeepEqual(input, p.Input) {
		return nil, "", errors.New("selected Minutes input changed before submission")
	}
	// Reuse the validated form bytes, keeping the CSRF token transient. Other
	// forms on the page (including logout) must not supply this token.
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, "", err
	}
	token := ""
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && strings.EqualFold(attr(n, "method"), "post") && strings.EqualFold(attr(n, "enctype"), "multipart/form-data") && (attr(n, "action") == "" || attr(n, "action") == p.FormRoute) {
			walk(n, func(v *html.Node) {
				if v.Type == html.ElementNode && v.Data == "input" && attr(v, "name") == "csrfmiddlewaretoken" {
					token = attr(v, "value")
				}
			})
		}
	})
	if token == "" {
		return nil, "", errors.New("validated Minutes CSRF token is absent")
	}
	return content, token, nil
}

// A partial initial file still blocks any repeat POST. Updates use rename;
// both the file and directory must be durable before proceeding.
func saveMinutesState(path string, value any, initial bool) (err error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if initial {
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return errors.New("an upload attempt already exists or cannot be recorded; no repeat POST allowed")
		}
		_, e = f.Write(raw)
		err = errors.Join(e, f.Sync(), f.Close())
		if err != nil {
			return err
		}
	} else {
		if info, e := os.Lstat(path); e == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0) {
			return errors.New("operation state is not a private regular file")
		} else if e != nil && !os.IsNotExist(e) {
			return e
		}
		f, e := os.CreateTemp(filepath.Dir(path), ".dtmap-minutes-state-")
		if e != nil {
			return e
		}
		temp := f.Name()
		defer os.Remove(temp)
		_, e = f.Write(raw)
		if err = errors.Join(e, f.Sync(), f.Close()); err != nil {
			return err
		}
		if err = os.Rename(temp, path); err != nil {
			return err
		}
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func minutesReceipt(dir string, a MinutesAttempt) (MinutesSubmitResult, error) {
	r := MinutesSubmitResult{AttemptPath: filepath.Join(dir, minutesAttemptFile), ReceiptPath: filepath.Join(dir, "minutes-upload-result.json"), ReportPath: filepath.Join(dir, "minutes-upload-result.md"), State: a.State, Verified: a.State == "verified"}
	if err := saveMinutesState(r.ReceiptPath, a, false); err != nil {
		return r, err
	}
	report := fmt.Sprintf("# Minutes upload evidence\n\nState: %s\n\nAccount: %s\n\nPerson: %s (ID %s)\n\nSelected SHA-256: `%s`\n\nExpected revision: %s\n\n", a.State, snapshotSafe(a.Actor.Username), snapshotSafe(a.Actor.Name), a.Actor.PersonID, a.Before.Input.Artifact.SHA256, a.Before.NextRevision)
	if a.Outcome != nil {
		report += "Observation: " + snapshotSafe(a.Outcome.Classification) + ". " + snapshotSafe(a.Outcome.Message) + "\n\n"
		if a.Outcome.Current != nil {
			report += "Document: [" + a.Outcome.Current.Name + "](" + a.Outcome.Current.DocumentURL + "). Revision " + a.Outcome.Current.Revision + ".\n\n"
		}
	}
	if a.VerifiedOutcome != nil {
		report += "The first matching verification remains preserved in verified_outcome even if a later observation differs.\n\n"
	}
	report += "The private attempt marker is written before POST. A crash can leave uncertainty even if no request reached the server. Never delete this marker to retry: use GET-only reconciliation. Matching revision, bytes and actor are observed evidence, not a server idempotency receipt or proof against concurrent activity by the same account. Team approval and MCP numbering were not performed.\n"
	// The attempt JSON is authoritative if writing this convenience report fails.
	f, err := os.CreateTemp(dir, ".dtmap-minutes-report-")
	if err != nil {
		return r, err
	}
	temp := f.Name()
	defer os.Remove(temp)
	_, writeErr := f.WriteString(report)
	if err = errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		return r, err
	}
	if err = os.Rename(temp, r.ReportPath); err != nil {
		return r, err
	}
	return r, nil
}

func (s *materialSession) minutesOutcome(a MinutesAttempt) MinutesOutcome {
	p := a.Before
	o := MinutesOutcome{Classification: "unavailable", OldFileRequired: p.Current != nil}
	if _, err := s.checkTarget(); err != nil {
		o.Message = "Target could not be reverified."
		return o
	}
	current, err := s.observeMinutes(p.Input.Target)
	if err != nil {
		o.Message = "Current Minutes could not be read completely."
		return o
	}
	o.Current = current
	if reflect.DeepEqual(current, p.Current) {
		o.Classification = "not-observed"
		o.Message = "The expected revision is not visible. It may still complete; no repeat POST is permitted."
		return o
	}
	o.Classification = "needs-review"
	extension, _ := minutesUploadFile(p.PublishFormat)
	if current == nil || current.Revision != p.NextRevision || current.SHA256 != p.Input.Artifact.SHA256 || current.Bytes != p.Input.Artifact.Bytes || filepath.Ext(current.UploadedFilename) != extension || len(current.Links) != 1 || current.Links[0].Session != p.Input.Target.Session {
		o.Message = "Observed revision, bytes or links do not match the one intended change."
		return o
	}
	if p.Current != nil {
		if current.ID != p.Current.ID || current.Name != p.Current.Name {
			o.Message = "Existing Minutes document identity changed."
			return o
		}
		if p.PublishFormat != "markdown" && (len(p.Current.Links) != 1 || current.Links[0].ID != p.Current.Links[0].ID) {
			o.Message = "The original Minutes association changed."
			return o
		}
		old, e := s.get("/meeting/"+p.Input.Target.Meeting+"/materials/"+p.Current.UploadedFilename, 64<<20)
		if e != nil || int64(len(old)) != p.Current.Bytes || minutesHash(old) != p.Current.SHA256 {
			o.Message = "The previous revision could not be verified unchanged."
			return o
		}
		o.OldFileVerified = true
	}
	var state struct {
		Name  string `json:"name"`
		Rev   string `json:"rev"`
		State string `json:"state"`
	}
	if err = s.readJSON("/doc/"+current.Name+"/doc.json", &state); err != nil || state.Name != current.Name || state.Rev != current.Revision || !strings.EqualFold(state.State, "Active") {
		o.Message = "Active current-revision state could not be verified."
		return o
	}
	o.ActiveStateVerified = true
	events, err := currentList[MinutesRevisionEvent](s, "/api/v1/doc/newrevisiondocevent/?doc__name="+current.Name+"&rev="+current.Revision+"&type=new_revision&limit=2")
	if err != nil || len(events) != 1 {
		o.Message = "The revision event is absent or ambiguous."
		return o
	}
	e := events[0]
	if !positiveID.MatchString(e.ID.String()) || e.By != "/api/v1/person/person/"+a.Actor.PersonID.String()+"/" || e.Doc != "/api/v1/doc/document/"+current.Name+"/" || e.Rev != current.Revision || e.Type != "new_revision" {
		o.Message = "The revision event does not identify the intended actor/document."
		return o
	}
	if _, err = time.Parse(time.RFC3339Nano, e.Time); err != nil {
		o.Message = "The revision event timestamp is incompatible."
		return o
	}
	o.Event = &e
	o.Classification = "verified"
	o.Message = "The expected active revision, exact bytes, single session link and actual revision actor are verified."
	return o
}

// SubmitMinutes performs at most one POST for a saved upload-plan directory.
// Repeated invocation cannot resubmit, including after a lost response/crash.
func SubmitMinutes(o MinutesSubmitOptions) (MinutesSubmitResult, error) {
	if !o.Confirm || o.Preflight == "" {
		return MinutesSubmitResult{}, errors.New("Minutes upload requires --preflight and --confirm-upload")
	}
	r, rBinding, p, err := readSubmitPreflight(o.Preflight)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	if guardedOnlyFormat(p.PublishFormat) || r.requiresGuardedOperation() {
		return MinutesSubmitResult{}, errors.New("this Minutes format requires guarded-preview and guarded-upload")
	}
	dir := filepath.Dir(r.Plan.Path)
	lock, err := lockMinutesIntent(dir)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	defer lock.Close()
	attemptPath := filepath.Join(dir, minutesAttemptFile)
	if _, err = os.Lstat(attemptPath); !os.IsNotExist(err) {
		return MinutesSubmitResult{}, errors.New("this upload plan already has an attempt; use minutes reconcile --plan and never repeat the POST")
	}
	s, closeSession, err := openMinutesSession(p, o.CookieJar)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	defer closeSession()
	content, token, err := checkedSubmit(s, r, p, r.Plan)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	_, freshBinding, _, err := readSubmitPreflight(o.Preflight)
	if err != nil || freshBinding != rBinding {
		return MinutesSubmitResult{}, errors.New("reviewed preflight changed before submission")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err = writer.WriteField("csrfmiddlewaretoken", token); err != nil {
		return MinutesSubmitResult{}, err
	}
	partHeader := make(textproto.MIMEHeader)
	extension, contentType := minutesUploadFile(p.PublishFormat)
	partHeader.Set("Content-Disposition", `form-data; name="file"; filename="minutes`+extension+`"`)
	partHeader.Set("Content-Type", contentType)
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	if _, err = part.Write(content); err != nil {
		return MinutesSubmitResult{}, err
	}
	if err = writer.Close(); err != nil {
		return MinutesSubmitResult{}, err
	}
	request, err := http.NewRequest(http.MethodPost, p.Input.Target.BaseURL+p.FormRoute, &body)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Origin", p.Input.Target.BaseURL)
	request.Header.Set("Referer", p.Input.Target.BaseURL+p.FormRoute)
	a := MinutesAttempt{SchemaVersion: 1, Operation: "minutes-upload-attempt", Plan: r.Plan, Preflight: rBinding, Before: p, Actor: r.Actor, StartedAt: time.Now().UTC().Format(time.RFC3339Nano), State: "uncertain", PostMayHaveOccurred: true}
	if err = saveMinutesState(attemptPath, a, true); err != nil {
		return MinutesSubmitResult{}, err
	}
	// NewRequest supplies GetBody for bytes.Buffer. Clear it so transport
	// recovery cannot replay this non-idempotent multipart submission.
	request.GetBody = nil
	response, postErr := s.client.Do(request)
	if postErr == nil {
		a.HTTPStatus = response.StatusCode
		if p.PublishFormat != "markdown" && (a.HTTPStatus == 302 || a.HTTPStatus == 303) {
			redirect, locationErr := response.Location()
			expected := p.Input.Target.BaseURL + "/meeting/" + p.Input.Target.Meeting + "/session/" + p.Input.Target.Group
			if locationErr != nil || redirect.String() != expected {
				postErr = errors.New("Minutes submission did not redirect to the intended session")
			}
		}
		_, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		closeErr := response.Body.Close()
		if readErr != nil || closeErr != nil {
			postErr = errors.New("response body could not be completed")
		}
	}
	if postErr == nil && (a.HTTPStatus == 302 || a.HTTPStatus == 303) {
		outcome := s.minutesOutcome(a)
		a.Outcome = &outcome
		if outcome.Classification == "verified" {
			a.State = "verified"
			if a.VerifiedOutcome == nil {
				a.VerifiedOutcome = &outcome
			}
		}
	}
	if err = saveMinutesState(attemptPath, a, false); err != nil {
		return MinutesSubmitResult{AttemptPath: attemptPath, State: "uncertain"}, errors.New("POST outcome must be reconciled; attempt update failed")
	}
	result, err := minutesReceipt(dir, a)
	if err != nil {
		return result, err
	}
	if a.State != "verified" {
		return result, errors.New("Minutes POST outcome is uncertain; use GET-only minutes reconcile --plan, do not upload again")
	}
	return result, nil
}

// ReconcileMinutes never posts. Unchanged or unavailable state is uncertainty,
// not evidence that an earlier request is safe to repeat.
func ReconcileMinutes(planPath string) (MinutesSubmitResult, error) {
	p, binding, _, _, err := readMinutesUploadPlan(planPath)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	dir := filepath.Dir(binding.Path)
	lock, err := lockMinutesIntent(dir)
	if err != nil {
		return MinutesSubmitResult{}, err
	}
	defer lock.Close()
	path := filepath.Join(dir, minutesAttemptFile)
	var a MinutesAttempt
	if _, err = readPrivateMinutesJSON(path, &a); err != nil {
		return MinutesSubmitResult{}, err
	}
	r, rBinding, before, err := readSubmitPreflight(a.Preflight.Path)
	if err != nil || a.SchemaVersion != 1 || a.Operation != "minutes-upload-attempt" || a.Plan != binding || a.Preflight != rBinding || !reflect.DeepEqual(a.Before, p) || !reflect.DeepEqual(before, p) || a.Actor != r.Actor || !a.PostMayHaveOccurred || a.TeamApprovalVerified || (a.State != "uncertain" && a.State != "verified") {
		return MinutesSubmitResult{}, errors.New("attempt does not match its original retained plan/preflight")
	}
	if _, err = time.Parse(time.RFC3339Nano, a.StartedAt); err != nil {
		return MinutesSubmitResult{}, errors.New("invalid attempt timestamp")
	}
	client, transport := localClient(nil)
	defer transport.CloseIdleConnections()
	s := &materialSession{client: client, source: planner.Plan{Target: planner.Target{BaseURL: p.Input.Target.BaseURL, Meeting: p.Input.Target.Meeting, Session: p.Input.Target.Session}, TargetMap: &planner.TargetBinding{Record: planner.TargetRecord{SourceName: p.Input.Source.Name, Target: p.Input.Target}}}}
	outcome := s.minutesOutcome(a)
	a.Outcome = &outcome
	if outcome.Classification == "verified" {
		a.State = "verified"
		if a.VerifiedOutcome == nil {
			a.VerifiedOutcome = &outcome
		}
	} else {
		a.State = "uncertain"
	}
	if err = saveMinutesState(path, a, false); err != nil {
		return MinutesSubmitResult{}, err
	}
	result, err := minutesReceipt(dir, a)
	if err != nil {
		return result, err
	}
	if a.State != "verified" {
		return result, errors.New("outcome remains unresolved; no POST was sent and another upload is not safe")
	}
	return result, nil
}
