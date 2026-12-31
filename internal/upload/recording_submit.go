package upload

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/recording"
)

type RecordingCreateOptions struct {
	Preflight, CookieJar string
	Confirm              bool
}
type RecordingOutcome struct {
	Classification      string                `json:"classification"`
	Record              *RecordingReference   `json:"record,omitempty"`
	Event               *MinutesRevisionEvent `json:"creation_event,omitempty"`
	ActiveStateVerified bool                  `json:"active_state_verified"`
	Message             string                `json:"message"`
}
type RecordingAttempt struct {
	SchemaVersion        int                      `json:"schema_version"`
	Operation            string                   `json:"operation"`
	Plan                 recording.Source         `json:"recording_plan"`
	Preflight            minutes.FileBinding      `json:"preflight"`
	Before               RecordingPreflightResult `json:"before"`
	StartedAt            string                   `json:"started_at"`
	State                string                   `json:"state"`
	ConfirmationSupplied bool                     `json:"confirmation_supplied"`
	PostMayHaveOccurred  bool                     `json:"post_may_have_occurred"`
	HTTPStatus           int                      `json:"http_status,omitempty"`
	Outcome              *RecordingOutcome        `json:"outcome,omitempty"`
	VerifiedOutcome      *RecordingOutcome        `json:"verified_outcome,omitempty"`
	TeamApprovalVerified bool                     `json:"team_approval_verified"`
	MediaVerified        bool                     `json:"media_verified"`
}
type RecordingCreateResult struct {
	AttemptPath string `json:"attempt_json"`
	ReceiptPath string `json:"receipt_json"`
	ReportPath  string `json:"receipt_markdown"`
	State       string `json:"state"`
	Verified    bool   `json:"verified"`
}

func readRecordingPreflight(path string) (r RecordingPreflightResult, binding minutes.FileBinding, p recording.Plan, err error) {
	binding, err = readPrivateMinutesJSON(path, &r)
	if err != nil {
		return
	}
	var planBinding recording.Source
	p, planBinding, err = recording.ReadSavedPlan(r.Plan.Path)
	if err != nil {
		return
	}
	if _, e := time.Parse(time.RFC3339Nano, r.CheckedAt); e != nil {
		err = errors.New("invalid recording preflight timestamp")
		return
	}
	if r.SchemaVersion != 1 || r.Operation != "recording-preflight" || r.Status != "access-observed" || r.Plan != planBinding || r.Input != p.Source || r.Target != p.Target || r.Proposed != p.Mapping ||
		!r.Authenticated || !r.ActorVerified || !r.PermissionsChecked || !r.LifecycleChecked || !r.TargetVerifiedOnline || !r.RecordingsComplete ||
		r.CreationImplemented || r.EligibleForSubmission || r.MediaVerified || r.TeamApprovalVerified || r.ServerMutationAttempted || r.SnapshotAtomic ||
		!recordingID(r.Actor.PersonID.String()) || !validActorText(r.Actor.Name) || !validActorText(r.Actor.Username) || r.Form != (RecordingFormObservation{Route: p.FormRoute, Method: "post", TitleField: "title", URLField: "url", CSRFPresent: true}) || r.Recordings == nil {
		err = errors.New("recording preflight does not bind a supported reviewed intent; rerun recording preflight")
	}
	return
}

func openRecordingSession(p recording.Plan, cookies string) (*materialSession, func(), error) {
	var err error
	if cookies == "" {
		cookies, err = SavedCookieJar(p.Target.BaseURL)
		if err != nil {
			return nil, nil, err
		}
	}
	base, _ := url.Parse(p.Target.BaseURL)
	jar, err := readCookies(cookies, base)
	if err != nil {
		return nil, nil, err
	}
	client, transport := localClient(jar)
	s := &materialSession{client: client, source: planner.Plan{Target: planner.Target{BaseURL: p.Target.BaseURL, Meeting: p.Target.Meeting, Session: p.Target.Session}}}
	return s, transport.CloseIdleConnections, nil
}

func matchingRecordingReview(a, b RecordingPreflightResult) bool {
	return a.Plan == b.Plan && a.Input == b.Input && a.Target == b.Target && a.Proposed == b.Proposed && a.Actor == b.Actor && a.Observed == b.Observed && a.Form == b.Form && reflect.DeepEqual(a.Recordings, b.Recordings)
}

func recordingReceipt(dir string, a RecordingAttempt) (RecordingCreateResult, error) {
	r := RecordingCreateResult{AttemptPath: filepath.Join(dir, "recording-create-attempt.json"), ReceiptPath: filepath.Join(dir, "recording-create-result.json"), ReportPath: filepath.Join(dir, "recording-create-result.md"), State: a.State, Verified: a.State == "verified"}
	if err := saveMinutesState(r.ReceiptPath, a, false); err != nil {
		return r, err
	}
	var b strings.Builder
	b.WriteString("# Recording-reference creation evidence\n\n")
	field := func(label, value string) {
		raw, _ := json.Marshal(value)
		fmt.Fprintf(&b, "%s:\n\n    %s\n\n", label, raw)
	}
	field("State", a.State)
	field("Title", a.Before.Proposed.Title)
	field("URL — metadata only", a.Before.Proposed.URL)
	field("Origin", a.Before.Target.BaseURL)
	field("Group", a.Before.Target.Group)
	field("Meeting", a.Before.Target.Meeting)
	field("Session", a.Before.Target.Session)
	field("Actual account", a.Before.Actor.Username)
	field("Actual Person ID", a.Before.Actor.PersonID.String())
	if a.Outcome != nil {
		field("Observation", a.Outcome.Classification)
		field("Explanation", a.Outcome.Message)
		if a.Outcome.Record != nil {
			field("Document name", a.Outcome.Record.Name)
			field("Document ID", a.Outcome.Record.DocumentID)
			field("Association ID", a.Outcome.Record.AssociationID)
		}
	}
	b.WriteString("The attempt is durable before POST. Never remove it to retry: use recording reconcile. A crash can leave uncertainty even before sending. A matching record and creation actor are observed evidence, not a server idempotency receipt or proof against concurrent same-account activity. The first verified observation is retained separately. No media fetch, team policy, publication approval or presenter credit is inferred.\n")
	// The durable attempt remains authoritative if writing a derived report fails.
	if err := saveRecordingReport(r.ReportPath, []byte(b.String())); err != nil {
		return r, err
	}
	return r, nil
}

func (s *materialSession) recordingOutcome(a RecordingAttempt) RecordingOutcome {
	result := RecordingOutcome{Classification: "unresolved", Message: "Current recording state is unavailable or incompatible; no retry is authorized."}
	owner, err := s.recordingOwner(a.Before.Target)
	if err != nil || owner != a.Before.Observed {
		return result
	}
	refs, err := s.recordingReferences(a.Before.Target, owner)
	if err != nil {
		return result
	}
	old := map[string]RecordingReference{}
	for _, r := range a.Before.Recordings {
		old[r.AssociationID] = r
	}
	var added []RecordingReference
	for _, r := range refs {
		if previous, ok := old[r.AssociationID]; ok {
			if !reflect.DeepEqual(previous, r) {
				result.Message = "An earlier recording changed; manual review is required."
				return result
			}
			delete(old, r.AssociationID)
		} else {
			added = append(added, r)
		}
	}
	if len(old) != 0 || len(added) != 1 {
		result.Message = "Exactly one new association with all earlier references intact was not observed; do not resubmit."
		return result
	}
	r := added[0]
	if r.Title != a.Before.Proposed.Title || r.URL != a.Before.Proposed.URL || !r.OwnedByTargetGroup || r.OwnerGroupID != owner.GroupID || r.DocumentRevision != "00" || r.AssociationRevision == nil || *r.AssociationRevision != "00" {
		result.Message = "The new record does not match the exact reviewed title, URL, ownership and initial revision."
		return result
	}
	for _, previous := range a.Before.Recordings {
		if previous.DocumentID == r.DocumentID || previous.Name == r.Name {
			result.Message = "A new association to an old document is not verified creation."
			return result
		}
	}
	var state struct{ Name, Rev, State string }
	if s.readJSON("/doc/"+r.Name+"/doc.json", &state) != nil || state.Name != r.Name || state.Rev != r.DocumentRevision || !strings.EqualFold(state.State, "Active") {
		result.Message = "Active initial recording state could not be verified."
		return result
	}
	events, err := currentList[MinutesRevisionEvent](s, "/api/v1/doc/newrevisiondocevent/?doc__name="+url.QueryEscape(r.Name)+"&rev=00&type=new_revision&limit=2")
	if err != nil || len(events) != 1 {
		result.Message = "The creation event is absent or ambiguous."
		return result
	}
	e := events[0]
	if !recordingID(e.ID.String()) || e.By != "/api/v1/person/person/"+a.Before.Actor.PersonID.String()+"/" || e.Doc != "/api/v1/doc/document/"+r.Name+"/" || e.Type != "new_revision" || e.Rev != "00" {
		result.Message = "Creation history does not identify the reviewed actor and new recording."
		return result
	}
	// Datatracker serializes event timestamps with whole-second precision.
	// Ordering within that second is not evidence of request causality.
	eventTime, eventErr := time.Parse(time.RFC3339Nano, e.Time)
	started, startErr := time.Parse(time.RFC3339Nano, a.StartedAt)
	if eventErr != nil || startErr != nil || eventTime.Before(started.Truncate(time.Second)) {
		result.Message = "Creation history predates this attempt or has an incompatible timestamp; clock differences require review."
		return result
	}
	finalOwner, err := s.recordingOwner(a.Before.Target)
	if err != nil || finalOwner != owner {
		return result
	}
	finalRefs, err := s.recordingReferences(a.Before.Target, owner)
	if err != nil || !reflect.DeepEqual(refs, finalRefs) {
		result.Message = "Recording state changed during verification."
		return result
	}
	result.Classification = "verified"
	result.Record = &r
	result.Event = &e
	result.ActiveStateVerified = true
	result.Message = "One new active initial recording, exact title/URL, intact prior references and actual creation actor were observed."
	return result
}

// CreateRecording performs at most one POST for the retained offline-plan directory.
func CreateRecording(o RecordingCreateOptions) (RecordingCreateResult, error) {
	if !o.Confirm || o.Preflight == "" {
		return RecordingCreateResult{}, errors.New("recording create requires --preflight and --confirm-create")
	}
	reviewed, binding, p, err := readRecordingPreflight(o.Preflight)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	dir := filepath.Dir(reviewed.Plan.Path)
	lock, err := lockRecordingIntent(dir)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer lock.Close()
	attemptPath := filepath.Join(dir, "recording-create-attempt.json")
	if _, err = os.Lstat(attemptPath); !os.IsNotExist(err) {
		return RecordingCreateResult{}, errors.New("this recording plan already has an attempt; use GET-only recording reconcile, never repeat creation")
	}
	s, closeSession, err := openRecordingSession(p, o.CookieJar)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer closeSession()
	fresh, token, err := observeRecordingAccess(s, p, reviewed.Plan)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	if !matchingRecordingReview(reviewed, fresh) {
		return RecordingCreateResult{}, errors.New("recording account, target, form or references changed; make and review a new preflight")
	}
	for _, r := range fresh.Recordings {
		if r.Title == p.Mapping.Title && r.URL == p.Mapping.URL {
			return RecordingCreateResult{}, errors.New("an exact title/URL reference already exists; creation refused")
		}
	}
	_, after, _, err := readRecordingPreflight(binding.Path)
	if err != nil || after != binding {
		return RecordingCreateResult{}, errors.New("recording preflight, source or plan changed before submission")
	}
	values := url.Values{"title": {p.Mapping.Title}, "url": {p.Mapping.URL}, "csrfmiddlewaretoken": {token}}
	request, err := http.NewRequest(http.MethodPost, p.Target.BaseURL+p.FormRoute, strings.NewReader(values.Encode()))
	if err != nil {
		return RecordingCreateResult{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", p.Target.BaseURL)
	request.Header.Set("Referer", p.Target.BaseURL+p.FormRoute)
	// Prevent transparent transport retries of this non-idempotent form.
	request.GetBody = nil
	a := RecordingAttempt{SchemaVersion: 1, Operation: "recording-create-attempt", Plan: reviewed.Plan, Preflight: binding, Before: reviewed, StartedAt: time.Now().UTC().Format(time.RFC3339Nano), State: "uncertain", ConfirmationSupplied: true, PostMayHaveOccurred: true}
	if err = saveMinutesState(attemptPath, a, true); err != nil {
		return RecordingCreateResult{}, err
	}
	response, postErr := s.client.Do(request)
	if postErr == nil {
		a.HTTPStatus = response.StatusCode
		_, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		closeErr := response.Body.Close()
		if readErr != nil || closeErr != nil {
			postErr = errors.New("recording response incomplete")
		}
	}
	if postErr == nil && (a.HTTPStatus == 302 || a.HTTPStatus == 303) {
		outcome := s.recordingOutcome(a)
		a.Outcome = &outcome
		if outcome.Classification == "verified" {
			a.State = "verified"
			a.VerifiedOutcome = &outcome
		}
	}
	if err = saveMinutesState(attemptPath, a, false); err != nil {
		return RecordingCreateResult{AttemptPath: attemptPath, State: "uncertain"}, errors.New("recording POST outcome requires reconciliation; attempt update failed")
	}
	result, err := recordingReceipt(dir, a)
	if err != nil {
		return result, err
	}
	if a.State != "verified" {
		return result, errors.New("recording outcome is uncertain; use GET-only recording reconcile --plan; never repeat creation")
	}
	return result, nil
}

// ReconcileRecording issues GETs only, including when no matching record exists.
func ReconcileRecording(planPath, cookies string) (RecordingCreateResult, error) {
	p, planBinding, err := recording.ReadSavedPlan(planPath)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	dir := filepath.Dir(planBinding.Path)
	lock, err := lockRecordingIntent(dir)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer lock.Close()
	path := filepath.Join(dir, "recording-create-attempt.json")
	var a RecordingAttempt
	if _, err = readPrivateMinutesJSON(path, &a); err != nil {
		return RecordingCreateResult{}, err
	}
	r, binding, before, err := readRecordingPreflight(a.Preflight.Path)
	if err != nil || a.SchemaVersion != 1 || a.Operation != "recording-create-attempt" || a.Plan != planBinding || a.Preflight != binding || !reflect.DeepEqual(a.Before, r) || !reflect.DeepEqual(p, before) || !a.ConfirmationSupplied || !a.PostMayHaveOccurred || a.TeamApprovalVerified || a.MediaVerified || (a.State != "uncertain" && a.State != "verified") || a.HTTPStatus < 0 || a.HTTPStatus > 599 {
		return RecordingCreateResult{}, errors.New("recording attempt does not match its retained reviewed preflight and plan")
	}
	if _, err = time.Parse(time.RFC3339Nano, a.StartedAt); err != nil {
		return RecordingCreateResult{}, errors.New("invalid recording attempt timestamp")
	}
	s, closeSession, err := openRecordingSession(p, cookies)
	if err != nil {
		return RecordingCreateResult{}, err
	}
	defer closeSession()
	actor, err := s.minutesActor()
	if err != nil || actor != a.Before.Actor {
		return RecordingCreateResult{}, errors.New("reconciliation requires the original signed-in account")
	}
	outcome := s.recordingOutcome(a)
	a.Outcome = &outcome
	a.State = "uncertain"
	if outcome.Classification == "verified" {
		a.State = "verified"
		if a.VerifiedOutcome == nil {
			a.VerifiedOutcome = &outcome
		}
	}
	if err = saveMinutesState(path, a, false); err != nil {
		return RecordingCreateResult{AttemptPath: path, State: "uncertain"}, err
	}
	result, err := recordingReceipt(dir, a)
	if err != nil {
		return result, err
	}
	if a.State != "verified" {
		return result, errors.New("recording outcome remains unresolved; no POST was sent and another create is not safe")
	}
	return result, nil
}

func saveRecordingReport(path string, raw []byte) (err error) {
	if st, e := os.Lstat(path); e == nil {
		if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
			return errors.New("recording report is not a private regular file")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".dtmap-recording-report-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(raw)
	if err = errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
