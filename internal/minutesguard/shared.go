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

const SharedPDFRevision = "shared_pdf_revision"

type SharedEffects struct {
	DocumentID            string `json:"document_id"`
	NextRevision          string `json:"next_revision"`
	RevisionEventType     string `json:"revision_event_type"`
	ActorID               string `json:"actor_id"`
	PreviousDownloadRoute string `json:"previous_download_route"`
	NewDownloadRoute      string `json:"new_download_route"`
	CurrentDownloadRoute  string `json:"current_download_route"`
	StorageProfile        string `json:"storage_profile"`
	ScheduleFingerprint   string `json:"schedule_fingerprint"`
	DestinationAbsent     bool   `json:"destination_absent"`
	PreviousLinks         []Link `json:"previous_links"`
	NextLinks             []Link `json:"next_links"`
}

type SharedReview struct {
	Review
	Effects SharedEffects `json:"effects"`
}

type sharedPreviewResponse struct {
	envelope
	SharedReview
	ExpiresAt string `json:"expires_at"`
	Binding   string `json:"binding"`
}

type sharedReceipt struct {
	envelope
	State     State         `json:"state"`
	Operation string        `json:"operation"`
	Effects   SharedEffects `json:"effects"`
}

func validSharedPDFState(state State) bool {
	if !validState(state) || state.Kind != "current" || state.Document.Output.Extension != ".pdf" ||
		state.Document.OwnerGroupID != state.Target.GroupID || len(state.Links) < 2 {
		return false
	}
	for _, link := range state.Links {
		if link.OwnerGroupID != state.Target.GroupID {
			return false
		}
	}
	return true
}

func validSharedPDFInput(before State, source Source) bool {
	if !validSharedPDFState(before) || !validSource(source) || path.Ext(source.Filename) != ".pdf" {
		return false
	}
	n, _ := revisionNumber(before.Document.Revision)
	return n < 99
}

func ValidateSharedReview(r SharedReview) error {
	if r.Operation != SharedPDFRevision || !validSharedPDFInput(r.State, r.Source) ||
		r.Normalized != (Representation{Extension: ".pdf", MediaType: "application/pdf", Fingerprint: r.Source.Fingerprint}) ||
		(r.Effects.StorageProfile != "local-filesystem" && r.Effects.StorageProfile != "local-filesystem+blobdb") ||
		!digestShape.MatchString(r.Effects.ScheduleFingerprint) {
		return errors.New("invalid shared PDF revision preview evidence")
	}
	before := *r.State.Document
	n, _ := revisionNumber(before.Revision)
	after := before
	after.Revision = fmt.Sprintf("%02d", n+1)
	after.Output = r.Normalized
	links := append([]Link(nil), r.State.Links...)
	for i := range links {
		links[i].Revision = after.Revision
	}
	expected := SharedEffects{DocumentID: before.ID, NextRevision: after.Revision, RevisionEventType: "new_revision", ActorID: r.State.ActorID,
		PreviousDownloadRoute: before.DownloadRoute, NewDownloadRoute: safeDownloadRoute(r.State.Target, after),
		CurrentDownloadRoute: currentMaterialRoute(r.State.Target, before), StorageProfile: r.Effects.StorageProfile,
		ScheduleFingerprint: r.Effects.ScheduleFingerprint,
		DestinationAbsent:   true, PreviousLinks: r.State.Links, NextLinks: links}
	if !reflect.DeepEqual(r.Effects, expected) {
		return errors.New("native shared revision effects differ from the expected document, complete association set or download routes")
	}
	return nil
}

func SharedPreviewRequest(ctx context.Context, before State, source Source, content []byte, csrf string) (*http.Request, error) {
	if !validSharedPDFInput(before, source) {
		return nil, errors.New("shared preview requires an existing same-group shared PDF and a prepared PDF")
	}
	return minutesMultipartRequest(ctx, before.Target, source, content, csrf, "/shared-revision/preview")
}

func ReadSharedPreview(response *http.Response, before State, source Source, now time.Time) (SharedReview, error) {
	preview, err := readSharedPreview(response, before, source, now)
	return preview.SharedReview, err
}

func readSharedPreview(response *http.Response, before State, source Source, now time.Time) (sharedPreviewResponse, error) {
	raw, err := boundedJSON(response)
	if err != nil {
		return sharedPreviewResponse{}, err
	}
	var preview sharedPreviewResponse
	if response.StatusCode != http.StatusOK || planner.DecodeStrictJSON(raw, &preview) != nil ||
		preview.Version != 3 || preview.Code != "preview_ready" || preview.Source != source ||
		!reflect.DeepEqual(preview.State, before) || ValidateSharedReview(preview.SharedReview) != nil ||
		!acceptableText(preview.Binding, 4096) {
		return sharedPreviewResponse{}, errors.New("native preview does not match the requested v3 shared PDF revision")
	}
	expiry, err := time.Parse(time.RFC3339Nano, preview.ExpiresAt)
	if err != nil || !strings.HasSuffix(preview.ExpiresAt, "Z") || !expiry.After(now) {
		return sharedPreviewResponse{}, errors.New("native shared revision preview binding is expired or has an invalid UTC expiry")
	}
	return preview, nil
}

func SharedSubmissionRequest(ctx context.Context, reviewed SharedReview, fresh *http.Response, content []byte, csrf string, now time.Time) (*http.Request, error) {
	preview, err := readSharedPreview(fresh, reviewed.State, reviewed.Source, now)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(reviewed, preview.SharedReview) {
		return nil, errors.New("fresh native preview changed the reviewed shared revision or its effects")
	}
	request, err := minutesMultipartRequest(ctx, reviewed.State.Target, reviewed.Source, content, csrf, "/shared-revision")
	if err != nil {
		return nil, err
	}
	request.Header.Set("Datatracker-Minutes-Preview", preview.Binding)
	return request, nil
}

func matchesSharedCommit(reviewed SharedReview, after State) bool {
	if ValidateSharedReview(reviewed) != nil || !validSharedPDFState(after) {
		return false
	}
	before := reviewed.State
	return after.Target == before.Target && after.ActorID == before.ActorID && after.ValidatorID == before.ValidatorID &&
		after.CanonicalName == before.CanonicalName && after.Document.ID == before.Document.ID &&
		after.Document.Revision == reviewed.Effects.NextRevision && after.Document.RevisionActorID == reviewed.Effects.ActorID &&
		after.Document.RevisionEventID != before.Document.RevisionEventID && after.Document.Output == reviewed.Normalized &&
		after.Document.DownloadRoute == reviewed.Effects.NewDownloadRoute && reflect.DeepEqual(after.Links, reviewed.Effects.NextLinks)
}

func ClassifySharedSubmission(response *http.Response, reviewed SharedReview) SubmissionObservation {
	unknown := SubmissionObservation{Classification: "uncertain"}
	if response != nil {
		unknown.HTTPStatus = response.StatusCode
	}
	raw, err := boundedJSON(response)
	if err != nil {
		return unknown
	}
	if code := refusalCode(raw, response.StatusCode, 3); code != "" {
		return SubmissionObservation{Classification: "pre_mutation_refusal", HTTPStatus: response.StatusCode, Code: code}
	}
	var receipt sharedReceipt
	if err = planner.DecodeStrictJSON(raw, &receipt); err != nil || response.StatusCode != http.StatusOK ||
		receipt.Version != 3 || receipt.Code != "revised" || receipt.Operation != SharedPDFRevision ||
		!reflect.DeepEqual(receipt.Effects, reviewed.Effects) || !matchesSharedCommit(reviewed, receipt.State) {
		return unknown
	}
	return SubmissionObservation{Classification: "commit_reported", HTTPStatus: response.StatusCode, Code: receipt.Code, Reported: &receipt.State}
}

func SharedRevisionMaterialRequest(ctx context.Context, state State) (*http.Request, error) {
	if !validSharedPDFState(state) {
		return nil, errors.New("invalid shared PDF state for revision download")
	}
	return materialGET(ctx, state.Target.Origin+state.Document.DownloadRoute, "application/pdf")
}

func SharedCurrentMaterialRequest(ctx context.Context, reviewed SharedReview, after State) (*http.Request, error) {
	if !matchesSharedCommit(reviewed, after) {
		return nil, errors.New("committed state does not match the complete reviewed shared PDF revision")
	}
	return materialGET(ctx, after.Target.Origin+reviewed.Effects.CurrentDownloadRoute, "application/pdf")
}

func VerifySharedReconciliation(reviewed SharedReview, state State, newPDF, oldPDF *http.Response) error {
	return verifyDownloads(matchesSharedCommit(reviewed, state), reviewed.State, state, newPDF, oldPDF)
}

func VerifySharedCurrentMaterial(download *http.Response, reviewed SharedReview, state State) error {
	if download != nil && download.Body != nil {
		defer download.Body.Close()
	}
	if !matchesSharedCommit(reviewed, state) {
		return errors.New("invalid committed state for the current shared PDF")
	}
	return checkMaterial(download, state.Target.Origin+reviewed.Effects.CurrentDownloadRoute, reviewed.Normalized)
}
