package upload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/recording"
	"golang.org/x/net/html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

const recordingCorrectionPrefix = "Recording reference corrected: "

type RecordingCorrectionOptions struct{ Input, OutputDir, CookieJar string }
type RecordingCorrectionState struct {
	Title    string `json:"title"`
	URL      string `json:"url"`
	Revision string `json:"revision"`
	EventID  string `json:"event_id"`
}
type RecordingCorrectionPlan struct {
	SchemaVersion           int                       `json:"schema_version"`
	Operation               string                    `json:"operation"`
	Source                  recording.Source          `json:"source_file"`
	Intent                  recording.CorrectionInput `json:"intent"`
	Actor                   MinutesActor              `json:"actor"`
	Owner                   RecordingOwner            `json:"observed_target"`
	Record                  RecordingReference        `json:"record"`
	Recordings              []RecordingReference      `json:"session_recordings"`
	Before                  RecordingCorrectionState  `json:"before"`
	FormRoute               string                    `json:"form_route"`
	CheckedAt               string                    `json:"checked_at"`
	ServerMutationAttempted bool                      `json:"server_mutation_attempted"`
	MediaVerified           bool                      `json:"media_verified"`
	TeamApprovalVerified    bool                      `json:"team_approval_verified"`
}
type RecordingCorrectionEvent struct {
	ID   json.Number `json:"id"`
	By   string      `json:"by"`
	Doc  string      `json:"doc"`
	Rev  string      `json:"rev"`
	Type string      `json:"type"`
	Time string      `json:"time"`
	Desc string      `json:"desc"`
}
type RecordingCorrectionPayload struct {
	Operation           string                   `json:"operation"`
	DocumentID          string                   `json:"document_id"`
	AssociationID       string                   `json:"association_id"`
	SessionID           string                   `json:"session_id"`
	Before              RecordingCorrectionState `json:"before"`
	After               recording.Form           `json:"after"`
	AssociationRevision *string                  `json:"association_revision"`
}
type RecordingCorrectionOutcome struct {
	Classification string                    `json:"classification"`
	Record         *RecordingReference       `json:"record,omitempty"`
	Event          *RecordingCorrectionEvent `json:"correction_event,omitempty"`
	Message        string                    `json:"message"`
}
type RecordingCorrectionAttempt struct {
	SchemaVersion        int                         `json:"schema_version"`
	Operation            string                      `json:"operation"`
	Plan                 minutes.FileBinding         `json:"plan"`
	Before               RecordingCorrectionPlan     `json:"before"`
	StartedAt            string                      `json:"started_at"`
	State                string                      `json:"state"`
	PostMayHaveOccurred  bool                        `json:"post_may_have_occurred"`
	ConfirmationSupplied bool                        `json:"confirmation_supplied"`
	HTTPStatus           int                         `json:"http_status,omitempty"`
	Outcome              *RecordingCorrectionOutcome `json:"outcome,omitempty"`
	VerifiedOutcome      *RecordingCorrectionOutcome `json:"verified_outcome,omitempty"`
	TeamApprovalVerified bool                        `json:"team_approval_verified"`
	MediaVerified        bool                        `json:"media_verified"`
}

func correctionRoute(i recording.CorrectionInput) string {
	return "/meeting/" + i.Target.Meeting + "/session/" + i.Target.Session + "/recordings/" + i.DocumentID + "/edit"
}
func correctionSession(i recording.CorrectionInput, cookies string) (*materialSession, func(), error) {
	return openRecordingSession(recording.Plan{Target: i.Target}, cookies)
}
func correctionFields(p RecordingCorrectionPlan) url.Values {
	return url.Values{
		"title": {p.Intent.Title}, "url": {p.Intent.URL}, "expected_title": {p.Before.Title}, "expected_url": {p.Before.URL}, "expected_revision": {p.Before.Revision}, "expected_event_id": {p.Before.EventID}, "expected_association_id": {p.Record.AssociationID},
		"expected_association_revision": {correctionAssociationRevision(p.Record)},
	}
}

func recordingCorrectionControls(raw []byte, route string, r RecordingReference) (RecordingCorrectionState, string, error) {
	before := RecordingCorrectionState{Title: r.Title, URL: r.URL, Revision: r.DocumentRevision}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return before, "", err
	}
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "form" {
			return
		}
		candidate := false
		walk(n, func(c *html.Node) {
			if attr(c, "name") == "expected_event_id" {
				candidate = true
			}
		})
		if candidate {
			forms = append(forms, n)
		}
	})
	if len(forms) != 1 {
		return before, "", errors.New("one supported exact-record correction form is required")
	}
	f := forms[0]
	if !strings.EqualFold(attr(f, "method"), "post") || (attr(f, "action") != "" && attr(f, "action") != route) || (attr(f, "enctype") != "" && attr(f, "enctype") != "application/x-www-form-urlencoded") || hasAttribute(f, "novalidate") {
		return before, "", errors.New("unsupported correction form destination")
	}
	fields := map[string]string{}
	valid := true
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && hasAttribute(n, "form") && attr(f, "id") != "" && attr(n, "form") == attr(f, "id") {
			valid = false
		}
	})
	walk(f, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "fieldset" && hasAttribute(n, "disabled") {
			valid = false
		}
		if n.Data != "input" && n.Data != "button" && n.Data != "select" && n.Data != "textarea" {
			return
		}
		for _, key := range []string{"disabled", "readonly", "form", "formaction", "formmethod", "formenctype", "pattern"} {
			if hasAttribute(n, key) {
				valid = false
			}
		}
		name := attr(n, "name")
		if name == "" {
			if n.Data != "button" || (attr(n, "type") != "" && attr(n, "type") != "submit") {
				valid = false
			}
			return
		}
		if _, ok := fields[name]; ok {
			valid = false
		}
		fields[name] = attr(n, "value")
		if n.Data != "input" {
			valid = false
			return
		}
		switch name {
		case "title":
			if attr(n, "type") != "text" || attr(n, "maxlength") != "255" || !hasAttribute(n, "required") {
				valid = false
			}
		case "url":
			if attr(n, "type") != "url" || attr(n, "maxlength") != "200" || !hasAttribute(n, "required") {
				valid = false
			}
		case "csrfmiddlewaretoken", "expected_title", "expected_url", "expected_revision", "expected_event_id", "expected_association_id", "expected_association_revision":
			if attr(n, "type") != "hidden" {
				valid = false
			}
		default:
			valid = false
		}
	})
	if !valid || len(fields) != 9 || !recordingCSRF.MatchString(fields["csrfmiddlewaretoken"]) || !recordingID(fields["expected_event_id"]) || fields["title"] != r.Title || fields["url"] != r.URL || fields["expected_title"] != r.Title || fields["expected_url"] != r.URL || fields["expected_revision"] != r.DocumentRevision || fields["expected_association_id"] != r.AssociationID || fields["expected_association_revision"] != correctionAssociationRevision(r) {
		return before, "", errors.New("correction form controls disagree with the exact recording")
	}
	before.EventID = fields["expected_event_id"]
	return before, fields["csrfmiddlewaretoken"], nil
}

func (s *materialSession) unsharedRecording(r RecordingReference, target planner.MappedTarget) error {
	rows, err := currentList[recordingPresentation](s, "/api/v1/meeting/sessionpresentation/?document__name="+url.QueryEscape(r.Name)+"&limit=100")
	if err != nil || len(rows) != 1 || rows[0].ID.String() != r.AssociationID || rows[0].Session != "/api/v1/meeting/session/"+target.Session+"/" || rows[0].Document != "/api/v1/doc/document/"+r.Name+"/" {
		return errors.New("correction requires a complete single-session association; shared/foreign records are unsupported")
	}
	rev, ok := recordingAssociationRevision(rows[0].Revision)
	if !ok || !reflect.DeepEqual(rev, r.AssociationRevision) {
		return errors.New("recording association changed")
	}
	return nil
}
func (s *materialSession) activeRecording(r RecordingReference) error {
	var state struct{ Name, Rev, State string }
	if s.readJSON("/doc/"+r.Name+"/doc.json", &state) != nil || state.Name != r.Name || state.Rev != r.DocumentRevision || !strings.EqualFold(state.State, "Active") {
		return errors.New("an active exact recording revision is required")
	}
	return nil
}
func observeRecordingCorrection(s *materialSession, i recording.CorrectionInput) (p RecordingCorrectionPlan, token string, err error) {
	actor, err := s.minutesActor()
	if err != nil {
		return p, "", err
	}
	owner, err := s.recordingOwner(i.Target)
	if err != nil {
		return p, "", err
	}
	refs, err := s.recordingReferences(i.Target, owner)
	if err != nil {
		return p, "", err
	}
	var record *RecordingReference
	for n := range refs {
		if refs[n].DocumentID == i.DocumentID {
			record = &refs[n]
		}
	}
	if record == nil || !record.OwnedByTargetGroup {
		return p, "", errors.New("document_id must identify one owned recording in the exact selected session")
	}
	if record.Title == i.Title && record.URL == i.URL {
		return p, "", errors.New("correction would not change title or URL")
	}
	if err = s.unsharedRecording(*record, i.Target); err != nil {
		return p, "", err
	}
	if err = s.activeRecording(*record); err != nil {
		return p, "", err
	}
	route := correctionRoute(i)
	readForm := func() (RecordingCorrectionState, string, error) {
		raw, e := s.authenticatedGET(route, 2<<20)
		if e != nil {
			return RecordingCorrectionState{}, "", e
		}
		return recordingCorrectionControls(raw, route, *record)
	}
	before, _, err := readForm()
	if err != nil {
		return p, "", err
	}
	events, err := currentList[RecordingCorrectionEvent](s, "/api/v1/doc/docevent/?id="+before.EventID+"&limit=2")
	if err != nil || len(events) != 1 || events[0].ID.String() != before.EventID || events[0].Doc != "/api/v1/doc/document/"+record.Name+"/" {
		return p, "", errors.New("correction history head is unavailable or incompatible")
	}
	finalActor, err := s.minutesActor()
	if err != nil || finalActor != actor {
		return p, "", errors.New("correction actor changed")
	}
	finalOwner, err := s.recordingOwner(i.Target)
	if err != nil || finalOwner != owner {
		return p, "", errors.New("correction target changed")
	}
	finalRefs, err := s.recordingReferences(i.Target, owner)
	if err != nil || !reflect.DeepEqual(refs, finalRefs) {
		return p, "", errors.New("session recording metadata changed")
	}
	if err = s.unsharedRecording(*record, i.Target); err != nil {
		return p, "", err
	}
	finalBefore, token, err := readForm()
	if err != nil || finalBefore != before {
		return p, "", errors.New("correction form or history changed")
	}
	p = RecordingCorrectionPlan{SchemaVersion: 1, Operation: "recording-correction-plan", Intent: i, Actor: actor, Owner: owner, Record: *record, Recordings: refs, Before: before, FormRoute: route, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	return p, token, nil
}

func PlanRecordingCorrection(o RecordingCorrectionOptions) (planPath, reportPath string, err error) {
	i, source, err := recording.ReadCorrectionInput(o.Input)
	if err != nil {
		return "", "", err
	}
	if _, err = recordingTargetDirectory(recording.Plan{Source: source}, source, o.OutputDir); err != nil {
		return "", "", err
	}
	s, closeSession, err := correctionSession(i, o.CookieJar)
	if err != nil {
		return "", "", err
	}
	defer closeSession()
	p, _, err := observeRecordingCorrection(s, i)
	if err != nil {
		return "", "", err
	}
	p.Source = source
	after, binding, err := recording.ReadCorrectionInput(source.Path)
	if err != nil || after != i || binding != source {
		return "", "", errors.New("correction input changed")
	}
	dir, err := planner.ReserveOutputDir(filepath.Dir(source.Path), o.OutputDir)
	if err != nil {
		return "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	planPath = filepath.Join(dir, "recording-correction-plan.json")
	reportPath = filepath.Join(dir, "recording-correction-plan.md")
	if err = saveMinutesState(planPath, p, true); err != nil {
		return "", "", err
	}
	if err = saveRecordingReport(reportPath, []byte(recordingCorrectionReview(p))); err != nil {
		return "", "", err
	}
	success = true
	return planPath, reportPath, nil
}
func recordingCorrectionReview(p RecordingCorrectionPlan) string {
	var b strings.Builder
	b.WriteString("# Review recording-reference correction\n\nGET-only plan. Confirming changes the existing reference immediately. No media is fetched or uploaded.\n\n")
	field := func(label, value string) {
		raw, _ := json.Marshal(value)
		fmt.Fprintf(&b, "%s:\n\n    %s\n\n", label, raw)
	}
	for _, v := range [][2]string{{"Origin", p.Intent.Target.BaseURL}, {"Group", p.Intent.Target.Group}, {"Meeting", p.Intent.Target.Meeting}, {"Session", p.Intent.Target.Session}, {"Exact document ID", p.Record.DocumentID}, {"Document name", p.Record.Name}, {"Association ID", p.Record.AssociationID}, {"Actual account", p.Actor.Username}, {"Actual Person ID", p.Actor.PersonID.String()}, {"Before title", p.Before.Title}, {"After title", p.Intent.Title}, {"Before URL", p.Before.URL}, {"After URL", p.Intent.URL}, {"Unchanged revision", p.Before.Revision}, {"Expected history event", p.Before.EventID}} {
		field(v[0], v[1])
	}
	b.WriteString("Only the owned, unshared exact record may change. Other session recordings stay unchanged. Confirm with recording correct --plan PATH --confirm-correction. If uncertain, use recording correction-reconcile --plan PATH; never resubmit or copy a plan to bypass its attempt marker. Media verification and team approval remain false.\n")
	return b.String()
}
func readRecordingCorrectionPlan(path string) (p RecordingCorrectionPlan, binding minutes.FileBinding, err error) {
	binding, err = readPrivateMinutesJSON(path, &p)
	if err != nil {
		return
	}
	i, source, e := recording.ReadCorrectionInput(p.Source.Path)
	if e != nil {
		err = e
		return
	}
	if p.SchemaVersion != 1 || p.Operation != "recording-correction-plan" || p.Intent != i || p.Source != source || p.FormRoute != correctionRoute(i) || p.Record.DocumentID != i.DocumentID || p.Recordings == nil || !recordingID(p.Before.EventID) || p.Before.Title != p.Record.Title || p.Before.URL != p.Record.URL || p.Before.Revision != p.Record.DocumentRevision || !p.Record.OwnedByTargetGroup || p.ServerMutationAttempted || p.TeamApprovalVerified || p.MediaVerified || !recordingID(p.Actor.PersonID.String()) {
		err = errors.New("unsupported or changed correction plan")
		return
	}
	if _, e = time.Parse(time.RFC3339Nano, p.CheckedAt); e != nil {
		err = e
	}
	return
}
func correctionEquivalent(a, b RecordingCorrectionPlan) bool {
	return a.Intent == b.Intent && a.Actor == b.Actor && a.Owner == b.Owner && reflect.DeepEqual(a.Record, b.Record) && reflect.DeepEqual(a.Recordings, b.Recordings) && a.Before == b.Before && a.FormRoute == b.FormRoute
}
func correctionPayload(p RecordingCorrectionPlan) RecordingCorrectionPayload {
	return RecordingCorrectionPayload{Operation: "recording-reference-correction", DocumentID: p.Record.DocumentID, AssociationID: p.Record.AssociationID, AssociationRevision: p.Record.AssociationRevision, SessionID: p.Intent.Target.Session, Before: p.Before, After: recording.Form{Title: p.Intent.Title, URL: p.Intent.URL}}
}
func (s *materialSession) recordingCorrectionOutcome(p RecordingCorrectionPlan) RecordingCorrectionOutcome {
	out := RecordingCorrectionOutcome{Classification: "unresolved", Message: "Correction state is unavailable, changed or ambiguous; no repeat POST is authorized."}
	owner, err := s.recordingOwner(p.Intent.Target)
	if err != nil || owner != p.Owner {
		return out
	}
	refs, err := s.recordingReferences(p.Intent.Target, owner)
	if err != nil || len(refs) != len(p.Recordings) {
		return out
	}
	var corrected *RecordingReference
	for n := range refs {
		r := refs[n]
		found := false
		for _, old := range p.Recordings {
			if old.AssociationID == r.AssociationID {
				expected := old
				if old.DocumentID == p.Record.DocumentID {
					expected.Title = p.Intent.Title
					expected.URL = p.Intent.URL
					corrected = &refs[n]
				}
				if !reflect.DeepEqual(expected, r) {
					return out
				}
				found = true
				break
			}
		}
		if !found {
			return out
		}
	}
	if corrected == nil || s.unsharedRecording(*corrected, p.Intent.Target) != nil || s.activeRecording(*corrected) != nil {
		return out
	}
	events, err := currentList[RecordingCorrectionEvent](s, "/api/v1/doc/docevent/?doc__name="+url.QueryEscape(p.Record.Name)+"&type=changed_document&limit=100")
	if err != nil {
		return out
	}
	expected := correctionPayload(p)
	var matched *RecordingCorrectionEvent
	for n, e := range events {
		if !strings.HasPrefix(e.Desc, recordingCorrectionPrefix) {
			continue
		}
		var payload RecordingCorrectionPayload
		if planner.DecodeStrictJSON([]byte(strings.TrimPrefix(e.Desc, recordingCorrectionPrefix)), &payload) != nil || !reflect.DeepEqual(payload, expected) {
			continue
		}
		if !recordingID(e.ID.String()) || !(len(e.ID.String()) > len(p.Before.EventID) || len(e.ID.String()) == len(p.Before.EventID) && e.ID.String() > p.Before.EventID) || e.By != "/api/v1/person/person/"+p.Actor.PersonID.String()+"/" || e.Doc != "/api/v1/doc/document/"+p.Record.Name+"/" || e.Rev != p.Record.DocumentRevision || e.Type != "changed_document" || matched != nil {
			return out
		}
		if _, err = time.Parse(time.RFC3339Nano, e.Time); err != nil {
			return out
		}
		matched = &events[n]
	}
	if matched == nil {
		return out
	}
	finalOwner, ownerErr := s.recordingOwner(p.Intent.Target)
	if ownerErr != nil || finalOwner != owner {
		return out
	}
	final, err := s.recordingReferences(p.Intent.Target, owner)
	if err != nil || !reflect.DeepEqual(final, refs) {
		return out
	}
	out.Classification = "verified"
	out.Record = corrected
	out.Event = matched
	out.Message = "The same recording ID, revision and association contain the exact correction; the actual actor and retained before/after history match, with other references unchanged."
	return out
}
func correctionReceipt(dir string, a RecordingCorrectionAttempt) (RecordingCreateResult, error) {
	r := RecordingCreateResult{AttemptPath: filepath.Join(dir, "recording-correction-attempt.json"), ReceiptPath: filepath.Join(dir, "recording-correction-result.json"), ReportPath: filepath.Join(dir, "recording-correction-result.md"), State: a.State, Verified: a.State == "verified"}
	if err := saveMinutesState(r.ReceiptPath, a, false); err != nil {
		return r, err
	}
	report := recordingCorrectionReview(a.Before) + "\nCurrent outcome: " + a.State + ". This attempt is retained; correction-reconcile makes GETs only.\n"
	if a.Outcome != nil {
		report += "\n" + a.Outcome.Message + "\n"
	}
	if err := saveRecordingReport(r.ReportPath, []byte(report)); err != nil {
		return r, err
	}
	return r, nil
}
func CorrectRecording(planPath, cookies string, confirm bool) (RecordingCreateResult, error) {
	if !confirm {
		return RecordingCreateResult{}, errors.New("recording correct requires --confirm-correction")
	}
	p, binding, err := readRecordingCorrectionPlan(planPath)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	dir := filepath.Dir(binding.Path)
	lock, err := lockRecordingCorrection(dir)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer lock.Close()
	path := filepath.Join(dir, "recording-correction-attempt.json")
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		return RecordingCreateResult{}, errors.New("correction attempt already exists; use GET-only correction-reconcile")
	}
	s, closeSession, err := correctionSession(p.Intent, cookies)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer closeSession()
	fresh, token, err := observeRecordingCorrection(s, p.Intent)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	if !correctionEquivalent(p, fresh) {
		return RecordingCreateResult{}, errors.New("correction target, account or history changed; review a new plan")
	}
	_, after, err := readRecordingCorrectionPlan(binding.Path)
	if err != nil || after != binding {
		return RecordingCreateResult{}, errors.New("reviewed correction plan or source changed")
	}
	values := correctionFields(p)
	values.Set("csrfmiddlewaretoken", token)
	request, err := http.NewRequest(http.MethodPost, p.Intent.Target.BaseURL+p.FormRoute, strings.NewReader(values.Encode()))
	if err != nil {
		return RecordingCreateResult{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", p.Intent.Target.BaseURL)
	request.Header.Set("Referer", p.Intent.Target.BaseURL+p.FormRoute)
	request.GetBody = nil
	a := RecordingCorrectionAttempt{SchemaVersion: 1, Operation: "recording-correction-attempt", Plan: binding, Before: p, StartedAt: time.Now().UTC().Format(time.RFC3339Nano), State: "uncertain", PostMayHaveOccurred: true, ConfirmationSupplied: true}
	if err = saveMinutesState(path, a, true); err != nil {
		return RecordingCreateResult{}, err
	}
	response, postErr := s.client.Do(request)
	if postErr == nil {
		a.HTTPStatus = response.StatusCode
		_, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		closeErr := response.Body.Close()
		if errors.Join(readErr, closeErr) != nil {
			postErr = errors.New("correction response incomplete")
		}
	}
	if postErr == nil && (a.HTTPStatus == 302 || a.HTTPStatus == 303) {
		o := s.recordingCorrectionOutcome(p)
		a.Outcome = &o
		if o.Classification == "verified" {
			a.State = "verified"
			a.VerifiedOutcome = &o
		}
	}
	if err = saveMinutesState(path, a, false); err != nil {
		return RecordingCreateResult{AttemptPath: path, State: "uncertain"}, err
	}
	result, err := correctionReceipt(dir, a)
	if err != nil {
		return result, err
	}
	if a.State != "verified" {
		return result, errors.New("correction outcome uncertain; use GET-only correction-reconcile, never resubmit")
	}
	return result, nil
}
func ReconcileRecordingCorrection(planPath, cookies string) (RecordingCreateResult, error) {
	p, binding, err := readRecordingCorrectionPlan(planPath)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	dir := filepath.Dir(binding.Path)
	lock, err := lockRecordingCorrection(dir)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer lock.Close()
	path := filepath.Join(dir, "recording-correction-attempt.json")
	var a RecordingCorrectionAttempt
	if _, err = readPrivateMinutesJSON(path, &a); err != nil {
		return RecordingCreateResult{}, err
	}
	if a.SchemaVersion != 1 || a.Operation != "recording-correction-attempt" || a.Plan != binding || !reflect.DeepEqual(a.Before, p) || !a.PostMayHaveOccurred || !a.ConfirmationSupplied || a.TeamApprovalVerified || a.MediaVerified || a.HTTPStatus < 0 || a.HTTPStatus > 599 || (a.State != "uncertain" && a.State != "verified") {
		return RecordingCreateResult{}, errors.New("correction attempt and retained plan disagree")
	}
	if _, err = time.Parse(time.RFC3339Nano, a.StartedAt); err != nil {
		return RecordingCreateResult{}, err
	}
	s, closeSession, err := correctionSession(p.Intent, cookies)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer closeSession()
	actor, err := s.minutesActor()
	if err != nil || actor != p.Actor {
		return RecordingCreateResult{}, errors.New("correction reconciliation requires the original signed-in account")
	}
	o := s.recordingCorrectionOutcome(p)
	a.Outcome = &o
	a.State = "uncertain"
	if o.Classification == "verified" {
		a.State = "verified"
		if a.VerifiedOutcome == nil {
			a.VerifiedOutcome = &o
		}
	}
	if err = saveMinutesState(path, a, false); err != nil {
		return RecordingCreateResult{AttemptPath: path, State: "uncertain"}, err
	}
	result, err := correctionReceipt(dir, a)
	if err != nil {
		return result, err
	}
	if a.State != "verified" {
		return result, errors.New("correction remains unresolved; no POST sent and another correction is not authorized")
	}
	return result, nil
}

func correctionAssociationRevision(r RecordingReference) string {
	raw, _ := json.Marshal(r.AssociationRevision)
	return string(raw)
}
