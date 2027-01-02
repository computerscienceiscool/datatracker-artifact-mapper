package minutesguard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"reflect"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

const TXTToPDF = "txt_to_pdf"

type TransitionEffects struct {
	DocumentID            string `json:"document_id"`
	LinkID                string `json:"link_id"`
	NextRevision          string `json:"next_revision"`
	RevisionEventType     string `json:"revision_event_type"`
	ActorID               string `json:"actor_id"`
	PreviousDownloadRoute string `json:"previous_download_route"`
	NewDownloadRoute      string `json:"new_download_route"`
	CurrentDownloadRoute  string `json:"current_download_route"`
	StorageProfile        string `json:"storage_profile"`
	DestinationAbsent     bool   `json:"destination_absent"`
	SessionStatus         string `json:"session_status"`
}

type TransitionReview struct {
	Review
	Effects TransitionEffects `json:"effects"`
}

type transitionPreviewResponse struct {
	envelope
	TransitionReview
	ExpiresAt string `json:"expires_at"`
	Binding   string `json:"binding"`
}

type transitionReceipt struct {
	envelope
	State     State             `json:"state"`
	Operation string            `json:"operation"`
	Effects   TransitionEffects `json:"effects"`
}

func validTransitionInput(before State, source Source) bool {
	if !validState(before) || before.Kind != "current" || !supportedStandalone(before) ||
		before.Document.Output.Extension != ".txt" || !validSource(source) || path.Ext(source.Filename) != ".pdf" {
		return false
	}
	n, _ := revisionNumber(before.Document.Revision)
	return n < 99
}

func ValidateTransitionReview(r TransitionReview) error {
	if r.Operation != TXTToPDF || !validTransitionInput(r.State, r.Source) ||
		r.Normalized != (Representation{Extension: ".pdf", MediaType: "application/pdf", Fingerprint: r.Source.Fingerprint}) ||
		(r.Effects.StorageProfile != "local-filesystem" && r.Effects.StorageProfile != "local-filesystem+blobdb") {
		return errors.New("invalid standalone TXT-to-PDF preview evidence")
	}
	before := *r.State.Document
	n, _ := revisionNumber(before.Revision)
	after := before
	after.Revision = fmt.Sprintf("%02d", n+1)
	after.Output = r.Normalized
	expected := TransitionEffects{DocumentID: before.ID, LinkID: r.State.Links[0].ID,
		NextRevision: after.Revision, RevisionEventType: "new_revision", ActorID: r.State.ActorID,
		PreviousDownloadRoute: before.DownloadRoute, NewDownloadRoute: safeDownloadRoute(r.State.Target, after),
		CurrentDownloadRoute: currentMaterialRoute(r.State.Target, before), StorageProfile: r.Effects.StorageProfile,
		DestinationAbsent: true, SessionStatus: "sched"}
	if r.Effects != expected {
		return errors.New("native transition effects differ from the expected canonical document, link, and download routes")
	}
	return nil
}

func TransitionPreviewRequest(ctx context.Context, before State, source Source, content []byte, csrf string) (*http.Request, error) {
	if !validTransitionInput(before, source) {
		return nil, errors.New("transition preview requires a standalone TXT revision and prepared PDF")
	}
	return minutesMultipartRequest(ctx, before.Target, source, content, csrf, "/transition/preview")
}

func ReadTransitionPreview(response *http.Response, before State, source Source, now time.Time) (TransitionReview, error) {
	preview, err := readTransitionPreview(response, before, source, now)
	return preview.TransitionReview, err
}

func readTransitionPreview(response *http.Response, before State, source Source, now time.Time) (transitionPreviewResponse, error) {
	raw, err := boundedJSON(response)
	if err != nil {
		return transitionPreviewResponse{}, err
	}
	var preview transitionPreviewResponse
	if response.StatusCode != http.StatusOK || planner.DecodeStrictJSON(raw, &preview) != nil ||
		preview.Version != 2 || preview.Code != "preview_ready" || preview.Source != source ||
		!reflect.DeepEqual(preview.State, before) || ValidateTransitionReview(preview.TransitionReview) != nil ||
		!acceptableText(preview.Binding, 4096) {
		return transitionPreviewResponse{}, errors.New("native preview does not match the requested v2 TXT-to-PDF transition")
	}
	expiry, err := time.Parse(time.RFC3339Nano, preview.ExpiresAt)
	if err != nil || !strings.HasSuffix(preview.ExpiresAt, "Z") || !expiry.After(now) {
		return transitionPreviewResponse{}, errors.New("native transition preview binding is expired or has an invalid UTC expiry")
	}
	return preview, nil
}

func TransitionSubmissionRequest(ctx context.Context, reviewed TransitionReview, fresh *http.Response, content []byte, csrf string, now time.Time) (*http.Request, error) {
	preview, err := readTransitionPreview(fresh, reviewed.State, reviewed.Source, now)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(reviewed, preview.TransitionReview) {
		return nil, errors.New("fresh native preview changed the reviewed transition or its effects")
	}
	request, err := minutesMultipartRequest(ctx, reviewed.State.Target, reviewed.Source, content, csrf, "/transition")
	if err != nil {
		return nil, err
	}
	request.Header.Set("Datatracker-Minutes-Preview", preview.Binding)
	return request, nil
}

func ClassifyTransitionSubmission(response *http.Response, reviewed TransitionReview) SubmissionObservation {
	unknown := SubmissionObservation{Classification: "uncertain"}
	if response != nil {
		unknown.HTTPStatus = response.StatusCode
	}
	raw, err := boundedJSON(response)
	if err != nil {
		return unknown
	}
	if code := refusalCode(raw, response.StatusCode, 2); code != "" {
		return SubmissionObservation{Classification: "pre_mutation_refusal", HTTPStatus: response.StatusCode, Code: code}
	}
	var receipt transitionReceipt
	if err = planner.DecodeStrictJSON(raw, &receipt); err != nil || response.StatusCode != http.StatusOK ||
		receipt.Version != 2 || receipt.Code != "revised" || receipt.Operation != TXTToPDF ||
		receipt.Effects != reviewed.Effects || ValidateTransitionReview(reviewed) != nil ||
		!matchesReviewedCommit(reviewed.Review, receipt.State) {
		return unknown
	}
	return SubmissionObservation{Classification: "commit_reported", HTTPStatus: response.StatusCode, Code: receipt.Code, Reported: &receipt.State}
}

func VerifyTransitionReconciliation(reviewed TransitionReview, state State, pdf, oldTXT *http.Response) error {
	matches := ValidateTransitionReview(reviewed) == nil && matchesReviewedCommit(reviewed.Review, state)
	return verifyDownloads(matches, reviewed.State, state, pdf, oldTXT)
}
