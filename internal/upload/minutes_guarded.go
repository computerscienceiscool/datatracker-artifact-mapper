package upload

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutesguard"
)

type GuardedMinutesOptions struct {
	Preflight, Preview, Plan, CookieJar, OutputDir                        string
	Confirm, ConfirmTransition, ConfirmSharedRevision, ConfirmReplacement bool
}

type guardedMinutesPreview struct {
	SchemaVersion      int                              `json:"schema_version"`
	Operation          string                           `json:"operation"`
	Plan               minutes.FileBinding              `json:"plan"`
	Preflight          minutes.FileBinding              `json:"preflight"`
	Review             minutesguard.Review              `json:"review"`
	Effects            *minutesguard.TransitionEffects  `json:"effects,omitempty"`
	SharedEffects      *minutesguard.SharedEffects      `json:"shared_effects,omitempty"`
	ReplacementPeer    *minutesguard.State              `json:"replacement_peer_state,omitempty"`
	ReplacementEffects *minutesguard.ReplacementEffects `json:"replacement_effects,omitempty"`
	TeamApproved       bool                             `json:"team_approval_verified"`
}

func (p guardedMinutesPreview) transitionReview() minutesguard.TransitionReview {
	return minutesguard.TransitionReview{Review: p.Review, Effects: *p.Effects}
}

func (p guardedMinutesPreview) sharedReview() minutesguard.SharedReview {
	return minutesguard.SharedReview{Review: p.Review, Effects: *p.SharedEffects}
}

func (p guardedMinutesPreview) replacementReview() minutesguard.ReplacementReview {
	return minutesguard.ReplacementReview{Review: p.Review, PeerState: *p.ReplacementPeer, Effects: *p.ReplacementEffects}
}

type guardedMinutesAttempt struct {
	SchemaVersion       int                            `json:"schema_version"`
	Operation           string                         `json:"operation"`
	Plan                minutes.FileBinding            `json:"plan"`
	Preview             minutes.FileBinding            `json:"preview"`
	StartedAt           string                         `json:"started_at"`
	State               string                         `json:"state"`
	PostMayHaveOccurred bool                           `json:"post_may_have_occurred"`
	HTTPStatus          int                            `json:"http_status,omitempty"`
	Code                string                         `json:"code,omitempty"`
	Reported            *minutesguard.State            `json:"reported_state,omitempty"`
	Verified            *minutesguard.State            `json:"verified_state,omitempty"`
	ReplacementReported *minutesguard.ReplacementState `json:"replacement_reported,omitempty"`
	ReplacementVerified *minutesguard.ReplacementState `json:"replacement_verified,omitempty"`
}

type GuardedMinutesResult struct {
	AttemptPath string `json:"attempt_json"`
	State       string `json:"state"`
	Verified    bool   `json:"verified"`
}

func guardedMinutesSource(p MinutesUploadPlan) minutesguard.Source {
	extension, mediaType := minutesUploadFile(p.PublishFormat)
	return minutesguard.Source{Filename: "minutes" + extension, DeclaredMIME: mediaType,
		Fingerprint: minutesguard.Fingerprint{Bytes: p.Input.Artifact.Bytes, SHA256: p.Input.Artifact.SHA256}}
}

func guardedStateMatchesPlan(state minutesguard.State, p MinutesUploadPlan, actor MinutesActor) bool {
	t := p.Input.Target
	if state.Target.Origin != t.BaseURL || state.Target.Meeting != t.Meeting || state.Target.Group != t.Group ||
		state.Target.SessionID != t.Session || state.ActorID != actor.PersonID.String() {
		return false
	}
	if p.Current == nil {
		return state.Kind == "absent" && state.Document == nil && len(state.Links) == 0
	}
	current := p.Current
	doc := state.Document
	if state.Kind != "current" || doc == nil || len(state.Links) == 0 || len(state.Links) != len(current.Links) ||
		doc.ID != current.ID.String() || doc.Name != current.Name || doc.Revision != current.Revision || doc.OwnerGroupID != state.Target.GroupID ||
		doc.Output.Extension != filepath.Ext(current.UploadedFilename) || doc.Output.SHA256 != current.SHA256 || doc.Output.Bytes != current.Bytes {
		return false
	}
	planned := make(map[string]MinutesLink, len(current.Links))
	for _, link := range current.Links {
		planned[link.ID.String()] = link
	}
	for _, link := range state.Links {
		expected, ok := planned[link.ID]
		if !ok || link.SessionID != expected.Session || link.Revision != expected.Revision ||
			link.OwnerGroupID != state.Target.GroupID || expected.Group != t.Group || expected.Meeting != t.Meeting {
			return false
		}
		delete(planned, link.ID)
	}
	return len(planned) == 0
}

func (s *materialSession) guardedState(p MinutesUploadPlan, actor MinutesActor) (minutesguard.State, error) {
	identity, err := s.checkTarget()
	if err != nil {
		return minutesguard.State{}, err
	}
	target := minutesguard.Target{Origin: identity.BaseURL, GroupID: identity.groupID, Group: identity.Group,
		MeetingID: identity.meetingID, Meeting: identity.Meeting, SessionID: identity.Session}
	request, err := minutesguard.StateRequest(context.Background(), target)
	if err != nil {
		return minutesguard.State{}, err
	}
	response, err := s.client.Do(request)
	if err != nil {
		return minutesguard.State{}, errors.New("guarded Minutes state request failed")
	}
	return minutesguard.ReadState(response, target, actor.PersonID.String())
}

func (s *materialSession) guardedPreview(state minutesguard.State, source minutesguard.Source, content []byte, csrf, operation string) (*http.Response, error) {
	build := minutesguard.PreviewRequest
	switch operation {
	case minutesguard.TXTToPDF:
		build = minutesguard.TransitionPreviewRequest
	case minutesguard.SharedPDFRevision:
		build = minutesguard.SharedPreviewRequest
	case minutesguard.PDFOnePeerReplacement:
		build = minutesguard.ReplacementPreviewRequest
	}
	request, err := build(context.Background(), state, source, content, csrf)
	if err != nil {
		return nil, err
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, errors.New("guarded Minutes preview request failed")
	}
	return response, nil
}

// PreviewGuardedMinutes sends the reviewed input to the native preview only.
// The private receipt retains evidence and discards the transient binding.
func PreviewGuardedMinutes(o GuardedMinutesOptions) (path string, err error) {
	if !o.Confirm {
		return "", errors.New("guarded preview requires --confirm-preview to send the original artifact to Datatracker")
	}
	r, binding, p, err := readSubmitPreflight(o.Preflight)
	if err != nil {
		return "", err
	}
	_, _, _, roots, err := readMinutesUploadPlan(r.Plan.Path)
	if err != nil {
		return "", err
	}
	dir, err := reserveMinutesOutput(p.Input.SourceRoot, o.OutputDir, append(roots, filepath.Dir(binding.Path)))
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	s, closeSession, err := openMinutesSession(p, o.CookieJar)
	if err != nil {
		return "", err
	}
	defer closeSession()
	content, csrf, err := checkedSubmit(s, r, p, r.Plan)
	if err != nil {
		return "", err
	}
	state, err := s.guardedState(p, r.Actor)
	if err != nil {
		return "", err
	}
	if !guardedStateMatchesPlan(state, p, r.Actor) {
		return "", errors.New("guarded Minutes state differs from the reviewed upload plan")
	}
	source := guardedMinutesSource(p)
	operation := p.ProposedAction
	if r.FormatTransition != "" {
		operation = minutesguard.TXTToPDF
	} else if r.SharedRevision {
		operation = minutesguard.SharedPDFRevision
	} else if r.ReplacementPeer != "" {
		operation = minutesguard.PDFOnePeerReplacement
	}
	response, err := s.guardedPreview(state, source, content, csrf, operation)
	if err != nil {
		return "", err
	}
	preview := guardedMinutesPreview{SchemaVersion: 1, Operation: "minutes-guarded-preview", Plan: r.Plan, Preflight: binding}
	switch operation {
	case minutesguard.TXTToPDF:
		review, err := minutesguard.ReadTransitionPreview(response, state, source, time.Now().UTC())
		if err != nil {
			return "", err
		}
		preview.Review, preview.Effects = review.Review, &review.Effects
	case minutesguard.SharedPDFRevision:
		review, err := minutesguard.ReadSharedPreview(response, state, source, time.Now().UTC())
		if err != nil {
			return "", err
		}
		preview.Review, preview.SharedEffects = review.Review, &review.Effects
	case minutesguard.PDFOnePeerReplacement:
		review, err := minutesguard.ReadReplacementPreview(response, state, source, r.ReplacementPeer, time.Now().UTC())
		if err != nil {
			return "", err
		}
		preview.Review, preview.ReplacementPeer, preview.ReplacementEffects = review.Review, &review.PeerState, &review.Effects
	default:
		preview.Review, err = minutesguard.ReadPreview(response, state, source, p.ProposedAction, time.Now().UTC())
		if err != nil {
			return "", err
		}
	}
	_, unchanged, _, err := readSubmitPreflight(binding.Path)
	if err != nil || unchanged != binding {
		return "", errors.New("preflight or input changed during guarded preview")
	}
	path = filepath.Join(dir, "minutes-guarded-preview.json")
	err = saveMinutesState(path, preview, true)
	return path, err
}

func readGuardedMinutesPreview(path string) (guardedMinutesPreview, minutes.FileBinding, MinutesPreflight, MinutesUploadPlan, error) {
	var preview guardedMinutesPreview
	binding, err := readPrivateMinutesJSON(path, &preview)
	if err != nil {
		return preview, binding, MinutesPreflight{}, MinutesUploadPlan{}, err
	}
	r, preflight, p, err := readSubmitPreflight(preview.Preflight.Path)
	if err != nil || preview.SchemaVersion != 1 || preview.Operation != "minutes-guarded-preview" || preview.TeamApproved ||
		preview.Preflight != preflight || preview.Plan != r.Plan || preview.Review.Source != guardedMinutesSource(p) ||
		!guardedStateMatchesPlan(preview.Review.State, p, r.Actor) {
		return preview, binding, r, p, errors.New("guarded preview does not match its retained preflight and upload plan")
	}
	hasReplacement := preview.ReplacementPeer != nil || preview.ReplacementEffects != nil
	if r.ReplacementPeer != "" {
		if preview.ReplacementPeer == nil || preview.ReplacementEffects == nil || preview.Effects != nil || preview.SharedEffects != nil ||
			minutesguard.ValidateReplacementReview(preview.replacementReview(), r.ReplacementPeer) != nil {
			return preview, binding, r, p, errors.New("guarded preview lacks the complete reviewed one-peer PDF replacement effects")
		}
	} else if hasReplacement {
		return preview, binding, r, p, errors.New("guarded preview contains unrequested replacement effects")
	} else if r.FormatTransition != "" {
		if preview.Effects == nil || preview.SharedEffects != nil || minutesguard.ValidateTransitionReview(preview.transitionReview()) != nil {
			return preview, binding, r, p, errors.New("guarded preview lacks the reviewed TXT-to-PDF transition effects")
		}
	} else if r.SharedRevision {
		if preview.SharedEffects == nil || preview.Effects != nil || minutesguard.ValidateSharedReview(preview.sharedReview()) != nil {
			return preview, binding, r, p, errors.New("guarded preview lacks the complete reviewed shared PDF revision effects")
		}
	} else if preview.Effects != nil || preview.SharedEffects != nil || preview.Review.Operation != p.ProposedAction ||
		minutesguard.RequireEquivalentPreview(preview.Review, preview.Review) != nil {
		return preview, binding, r, p, errors.New("invalid standalone guarded preview")
	}
	return preview, binding, r, p, nil
}

// SubmitGuardedMinutes obtains a fresh equivalent preview, then durably
// records one attempt before the native conditional POST.
func SubmitGuardedMinutes(o GuardedMinutesOptions) (GuardedMinutesResult, error) {
	if !o.Confirm {
		return GuardedMinutesResult{}, errors.New("guarded upload requires --confirm-upload")
	}
	preview, binding, r, p, err := readGuardedMinutesPreview(o.Preview)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	transition := preview.Effects != nil
	if transition != o.ConfirmTransition {
		return GuardedMinutesResult{}, errors.New("--confirm-format-transition is required for a TXT-to-PDF preview and applies only to that operation")
	}
	shared := preview.SharedEffects != nil
	if shared != o.ConfirmSharedRevision {
		return GuardedMinutesResult{}, errors.New("--confirm-shared-revision is required for a shared PDF preview and applies only to that operation")
	}
	replacement := preview.ReplacementEffects != nil
	if replacement != o.ConfirmReplacement {
		return GuardedMinutesResult{}, errors.New("--confirm-replacement is required for a one-peer PDF replacement and applies only to that operation")
	}
	dir := filepath.Dir(preview.Plan.Path)
	lock, err := lockMinutesIntent(dir)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	defer lock.Close()
	attemptPath := filepath.Join(dir, minutesAttemptFile)
	if _, err = os.Lstat(attemptPath); !os.IsNotExist(err) {
		return GuardedMinutesResult{}, errors.New("this upload plan already has an attempt; use the matching reconcile command")
	}
	s, closeSession, err := openMinutesSession(p, o.CookieJar)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	defer closeSession()
	content, csrf, err := checkedSubmit(s, r, p, preview.Plan)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	state, err := s.guardedState(p, r.Actor)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	if !reflect.DeepEqual(state, preview.Review.State) {
		return GuardedMinutesResult{}, errors.New("native state changed after preview; review a new plan")
	}
	response, err := s.guardedPreview(state, preview.Review.Source, content, csrf, preview.Review.Operation)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	var request *http.Request
	switch {
	case transition:
		request, err = minutesguard.TransitionSubmissionRequest(context.Background(), preview.transitionReview(), response, content, csrf, time.Now().UTC())
	case shared:
		request, err = minutesguard.SharedSubmissionRequest(context.Background(), preview.sharedReview(), response, content, csrf, time.Now().UTC())
	case replacement:
		request, err = minutesguard.ReplacementSubmissionRequest(context.Background(), preview.replacementReview(), response, content, csrf, time.Now().UTC())
	default:
		request, err = minutesguard.SubmissionRequest(context.Background(), preview.Review, response, content, csrf, time.Now().UTC())
	}
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	defer request.Body.Close()
	_, freshBinding, _, _, err := readGuardedMinutesPreview(binding.Path)
	if err != nil || freshBinding != binding {
		return GuardedMinutesResult{}, errors.New("the reviewed preview, preflight or input changed before submission")
	}
	attempt := guardedMinutesAttempt{SchemaVersion: 1, Operation: "minutes-guarded-attempt", Plan: preview.Plan, Preview: binding,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano), State: "uncertain", PostMayHaveOccurred: true}
	if err = saveMinutesState(attemptPath, attempt, true); err != nil {
		return GuardedMinutesResult{}, err
	}
	response, err = s.client.Do(request)
	if err == nil {
		var observed minutesguard.SubmissionObservation
		switch {
		case transition:
			observed = minutesguard.ClassifyTransitionSubmission(response, preview.transitionReview())
		case shared:
			observed = minutesguard.ClassifySharedSubmission(response, preview.sharedReview())
		case replacement:
			result := minutesguard.ClassifyReplacementSubmission(response, preview.replacementReview())
			observed, attempt.ReplacementReported = result.SubmissionObservation, result.Replacement
		default:
			observed = minutesguard.ClassifySubmission(response, preview.Review)
		}
		attempt.HTTPStatus, attempt.Code, attempt.Reported = observed.HTTPStatus, observed.Code, observed.Reported
		if observed.Classification == "pre_mutation_refusal" {
			attempt.State = "pre_mutation_refusal"
		}
	}
	return finishGuardedMinutes(s, p, r.Actor, preview, attemptPath, attempt)
}

// ReconcileGuardedMinutes reads authenticated state and exact material bytes.
// It never sends preview or submission requests, even after binding expiry.
func ReconcileGuardedMinutes(o GuardedMinutesOptions) (GuardedMinutesResult, error) {
	_, plan, _, _, err := readMinutesUploadPlan(o.Plan)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	dir := filepath.Dir(plan.Path)
	lock, err := lockMinutesIntent(dir)
	if err != nil {
		return GuardedMinutesResult{}, err
	}
	defer lock.Close()
	path := filepath.Join(dir, minutesAttemptFile)
	var attempt guardedMinutesAttempt
	if _, err = readPrivateMinutesJSON(path, &attempt); err != nil {
		return GuardedMinutesResult{}, err
	}
	preview, binding, r, p, err := readGuardedMinutesPreview(attempt.Preview.Path)
	_, timeErr := time.Parse(time.RFC3339Nano, attempt.StartedAt)
	if err != nil || timeErr != nil || attempt.SchemaVersion != 1 || attempt.Operation != "minutes-guarded-attempt" ||
		attempt.Plan != plan || preview.Plan != plan || attempt.Preview != binding || !attempt.PostMayHaveOccurred ||
		(preview.ReplacementEffects == nil && (attempt.ReplacementReported != nil || attempt.ReplacementVerified != nil)) ||
		(preview.ReplacementEffects != nil && (attempt.Reported != nil || attempt.Verified != nil)) ||
		(attempt.State != "uncertain" && attempt.State != "verified" && attempt.State != "pre_mutation_refusal") {
		return GuardedMinutesResult{}, errors.New("guarded attempt does not match its original plan and preview")
	}
	s, closeSession, err := openMinutesSession(p, o.CookieJar)
	if err != nil {
		return GuardedMinutesResult{AttemptPath: path, State: attempt.State}, err
	}
	defer closeSession()
	return finishGuardedMinutes(s, p, r.Actor, preview, path, attempt)
}

func finishGuardedMinutes(s *materialSession, p MinutesUploadPlan, actor MinutesActor, preview guardedMinutesPreview, path string, attempt guardedMinutesAttempt) (GuardedMinutesResult, error) {
	var verificationErr error
	if attempt.State != "pre_mutation_refusal" {
		attempt.State = "uncertain"
		if preview.ReplacementEffects != nil {
			state, err := s.verifyGuardedReplacement(actor, preview.replacementReview(), attempt.ReplacementReported)
			verificationErr = err
			if err == nil && attempt.ReplacementVerified == nil {
				attempt.ReplacementVerified = &state
			}
		} else {
			state, err := s.verifyGuardedMinutes(p, actor, preview, attempt.Reported)
			verificationErr = err
			if err == nil && attempt.Verified == nil {
				attempt.Verified = &state
			}
		}
		if verificationErr == nil {
			attempt.State = "verified"
		}
	}
	result := GuardedMinutesResult{AttemptPath: path, State: attempt.State}
	if err := saveMinutesState(path, attempt, false); err != nil {
		return result, err
	}
	switch attempt.State {
	case "verified":
		result.Verified = true
		return result, nil
	case "pre_mutation_refusal":
		return result, errors.New("Datatracker reported a pre-mutation refusal; this attempt cannot be repeated")
	default:
		return result, fmt.Errorf("guarded Minutes outcome remains uncertain; use guarded-reconcile and never repeat the POST: %w", verificationErr)
	}
}

func (s *materialSession) verifyGuardedReplacement(actor MinutesActor, review minutesguard.ReplacementReview, reported *minutesguard.ReplacementState) (minutesguard.ReplacementState, error) {
	var empty minutesguard.ReplacementState
	actual, err := s.minutesActor()
	if err != nil || actual != actor {
		return empty, errors.New("signed-in actor differs from the reviewed replacement actor")
	}
	identity, err := s.checkTarget()
	if err != nil {
		return empty, err
	}
	target := minutesguard.Target{Origin: identity.BaseURL, GroupID: identity.groupID, Group: identity.Group,
		MeetingID: identity.meetingID, Meeting: identity.Meeting, SessionID: identity.Session}
	if target != review.State.Target {
		return empty, errors.New("replacement target differs from the reviewed owner session")
	}
	observe := func() (minutesguard.ReplacementState, error) {
		request, err := minutesguard.ReplacementStateRequest(context.Background(), target, review.PeerState.Target.SessionID)
		if err != nil {
			return empty, err
		}
		response, err := s.client.Do(request)
		if err != nil {
			return empty, errors.New("joint Minutes replacement state request failed")
		}
		return minutesguard.ReadReplacementCommit(response, review)
	}
	state, err := observe()
	if err != nil {
		return empty, err
	}
	if reported != nil && !reflect.DeepEqual(*reported, state) {
		return empty, errors.New("observed replacement disagrees with the native commit receipt")
	}
	materials, err := minutesguard.ReplacementMaterials(review, state)
	if err != nil {
		return empty, err
	}
	for _, material := range materials {
		request, err := material.Request(context.Background())
		if err != nil {
			return empty, err
		}
		response, err := s.client.Do(request)
		if err != nil {
			return empty, errors.New("reviewed replacement PDF download failed")
		}
		if err = material.Verify(response); err != nil {
			return empty, err
		}
	}
	after, err := observe()
	if err != nil || !reflect.DeepEqual(after, state) {
		return empty, errors.New("joint replacement state changed while verifying the PDF downloads")
	}
	return state, nil
}

func (s *materialSession) verifyGuardedMinutes(p MinutesUploadPlan, actor MinutesActor, preview guardedMinutesPreview, reported *minutesguard.State) (minutesguard.State, error) {
	actual, err := s.minutesActor()
	if err != nil || actual != actor {
		return minutesguard.State{}, errors.New("signed-in actor differs from the reviewed actor")
	}
	state, err := s.guardedState(p, actor)
	if err != nil {
		return state, err
	}
	if reported != nil && !reflect.DeepEqual(state, *reported) {
		return state, errors.New("observed state disagrees with the native commit receipt")
	}
	shared := preview.SharedEffects != nil
	current, err := s.guardedDownload(state, shared)
	if err != nil {
		return state, err
	}
	var previous *http.Response
	if preview.Review.State.Document != nil {
		previous, err = s.guardedDownload(preview.Review.State, shared)
		if err != nil {
			current.Body.Close()
			return state, err
		}
	}
	if shared {
		review := preview.sharedReview()
		if err = minutesguard.VerifySharedReconciliation(review, state, current, previous); err != nil {
			return state, err
		}
		request, err := minutesguard.SharedCurrentMaterialRequest(context.Background(), review, state)
		if err != nil {
			return state, err
		}
		response, err := s.client.Do(request)
		if err != nil {
			return state, errors.New("current Minutes download failed after the shared revision")
		}
		return state, minutesguard.VerifySharedCurrentMaterial(response, review, state)
	}
	if preview.Effects == nil {
		return state, minutesguard.VerifyReconciliation(preview.Review, state, current, previous)
	}
	if err = minutesguard.VerifyTransitionReconciliation(preview.transitionReview(), state, current, previous); err != nil {
		return state, err
	}
	request, err := minutesguard.CurrentMaterialRequest(context.Background(), state)
	if err != nil {
		return state, err
	}
	response, err := s.client.Do(request)
	if err != nil {
		return state, errors.New("current Minutes download failed after the format transition")
	}
	return state, minutesguard.VerifyCurrentMaterial(response, state)
}

func (s *materialSession) guardedDownload(state minutesguard.State, shared bool) (*http.Response, error) {
	build := minutesguard.MaterialRequest
	if shared {
		build = minutesguard.SharedRevisionMaterialRequest
	}
	request, err := build(context.Background(), state)
	if err != nil {
		return nil, err
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, errors.New("guarded Minutes revision download failed")
	}
	return response, nil
}
