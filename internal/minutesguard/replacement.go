package minutesguard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

const PDFOnePeerReplacement = "pdf_one_peer_replacement"

type ReplacementEffects struct {
	DocumentID               string `json:"document_id"`
	NextRevision             string `json:"next_revision"`
	RevisionEventType        string `json:"revision_event_type"`
	ActorID                  string `json:"actor_id"`
	PreviousDownloadRoute    string `json:"previous_download_route"`
	NewDownloadRoute         string `json:"new_download_route"`
	CurrentDownloadRoute     string `json:"current_download_route"`
	StorageProfile           string `json:"storage_profile"`
	DestinationAbsent        bool   `json:"destination_absent"`
	ScheduleFingerprint      string `json:"schedule_fingerprint"`
	PreviousLinks            []Link `json:"previous_links"`
	OwnerLink                Link   `json:"owner_link"`
	PeerLink                 Link   `json:"peer_link"`
	PeerName                 string `json:"peer_name"`
	PeerDownloadRoute        string `json:"peer_download_route"`
	PeerCurrentDownloadRoute string `json:"peer_current_download_route"`
}

type CopyProvenance struct {
	EventID          string `json:"event_id"`
	ActorID          string `json:"actor_id"`
	DocumentID       string `json:"document_id"`
	Revision         string `json:"revision"`
	SourceDocumentID string `json:"source_document_id"`
	SourceRevision   string `json:"source_revision"`
}

type ReplacementReview struct {
	Review
	PeerState State              `json:"peer_state"`
	Effects   ReplacementEffects `json:"effects"`
}

type ReplacementState struct {
	State     State           `json:"state"`
	PeerState State           `json:"peer_state"`
	Copy      *CopyProvenance `json:"copy"`
}

type replacementPreviewResponse struct {
	envelope
	ReplacementReview
	ExpiresAt string `json:"expires_at"`
	Binding   string `json:"binding"`
}

type replacementStateResponse struct {
	envelope
	ReplacementState
}

type replacementReceipt struct {
	envelope
	ReplacementState
	Operation string             `json:"operation"`
	Effects   ReplacementEffects `json:"effects"`
}

type ReplacementSubmissionObservation struct {
	SubmissionObservation
	Replacement *ReplacementState
}

func replacementPeerTarget(owner Target, peerID string) Target {
	owner.SessionID = peerID
	return owner
}

func ValidateReplacementReview(r ReplacementReview, peerID string) error {
	if r.Operation != PDFOnePeerReplacement || !validSharedPDFInput(r.State, r.Source) || len(r.State.Links) != 2 ||
		!validID(peerID) || peerID == r.State.Target.SessionID || !validState(r.PeerState) ||
		r.PeerState.Target != replacementPeerTarget(r.State.Target, peerID) ||
		r.Normalized != (Representation{Extension: ".pdf", MediaType: "application/pdf", Fingerprint: r.Source.Fingerprint}) ||
		(r.Effects.StorageProfile != "local-filesystem" && r.Effects.StorageProfile != "local-filesystem+blobdb") ||
		!digestShape.MatchString(r.Effects.ScheduleFingerprint) || !documentName.MatchString(r.Effects.PeerName) ||
		r.Effects.PeerName == r.State.CanonicalName {
		return errors.New("invalid one-peer PDF replacement preview evidence")
	}
	// Before replacement the two session views must resolve to one shared
	// document and the same complete set of associations.
	peer := r.PeerState
	peer.Target = r.State.Target
	if !reflect.DeepEqual(r.State, peer) {
		return errors.New("owner and peer do not observe the same existing Minutes document")
	}

	old := *r.State.Document
	revision, _ := revisionNumber(old.Revision)
	next := old
	next.Revision = fmt.Sprintf("%02d", revision+1)
	next.Output = r.Normalized
	copyDoc := Document{Name: r.Effects.PeerName, Revision: "00", Output: old.Output}
	ownerLink, peerLink := r.State.Links[0], r.State.Links[1]
	if ownerLink.SessionID != r.State.Target.SessionID {
		ownerLink, peerLink = peerLink, ownerLink
	}
	if peerLink.SessionID != peerID {
		return errors.New("the explicitly selected peer is not the other existing Minutes link")
	}
	ownerLink.Revision, peerLink.Revision = next.Revision, "00"
	expected := ReplacementEffects{
		DocumentID: old.ID, NextRevision: next.Revision, RevisionEventType: "new_revision", ActorID: r.State.ActorID,
		PreviousDownloadRoute: old.DownloadRoute, NewDownloadRoute: safeDownloadRoute(r.State.Target, next),
		CurrentDownloadRoute: currentMaterialRoute(r.State.Target, old), StorageProfile: r.Effects.StorageProfile,
		DestinationAbsent: true, ScheduleFingerprint: r.Effects.ScheduleFingerprint,
		PreviousLinks: r.State.Links, OwnerLink: ownerLink, PeerLink: peerLink, PeerName: copyDoc.Name,
		PeerDownloadRoute: safeDownloadRoute(r.PeerState.Target, copyDoc), PeerCurrentDownloadRoute: currentMaterialRoute(r.PeerState.Target, copyDoc),
	}
	if !reflect.DeepEqual(r.Effects, expected) {
		return errors.New("native replacement effects differ from the reviewed document, two links or download routes")
	}
	return nil
}

func ReplacementPreviewRequest(ctx context.Context, before State, source Source, content []byte, csrf string) (*http.Request, error) {
	if !validSharedPDFInput(before, source) || len(before.Links) != 2 {
		return nil, errors.New("replacement preview requires an existing two-link shared PDF and a prepared PDF")
	}
	return minutesMultipartRequest(ctx, before.Target, source, content, csrf, "/replacement/preview")
}

func ReadReplacementPreview(response *http.Response, before State, source Source, peerID string, now time.Time) (ReplacementReview, error) {
	preview, err := readReplacementPreview(response, before, source, peerID, now)
	return preview.ReplacementReview, err
}

func readReplacementPreview(response *http.Response, before State, source Source, peerID string, now time.Time) (replacementPreviewResponse, error) {
	raw, err := boundedJSON(response)
	if err != nil {
		return replacementPreviewResponse{}, err
	}
	var preview replacementPreviewResponse
	if response.StatusCode != http.StatusOK || planner.DecodeStrictJSON(raw, &preview) != nil ||
		preview.Version != 4 || preview.Code != "preview_ready" || preview.Source != source ||
		!reflect.DeepEqual(preview.State, before) || ValidateReplacementReview(preview.ReplacementReview, peerID) != nil ||
		!acceptableText(preview.Binding, 4096) {
		return replacementPreviewResponse{}, errors.New("native preview does not match the requested v4 one-peer PDF replacement")
	}
	expiry, err := time.Parse(time.RFC3339Nano, preview.ExpiresAt)
	if err != nil || !strings.HasSuffix(preview.ExpiresAt, "Z") || !expiry.After(now) {
		return replacementPreviewResponse{}, errors.New("native replacement preview binding is expired or has an invalid UTC expiry")
	}
	return preview, nil
}

func ReplacementSubmissionRequest(ctx context.Context, reviewed ReplacementReview, fresh *http.Response, content []byte, csrf string, now time.Time) (*http.Request, error) {
	preview, err := readReplacementPreview(fresh, reviewed.State, reviewed.Source, reviewed.PeerState.Target.SessionID, now)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(reviewed, preview.ReplacementReview) {
		return nil, errors.New("fresh native preview changed the reviewed replacement or its effects")
	}
	request, err := minutesMultipartRequest(ctx, reviewed.State.Target, reviewed.Source, content, csrf, "/replacement")
	if err != nil {
		return nil, err
	}
	request.Header.Set("Datatracker-Minutes-Preview", preview.Binding)
	return request, nil
}

func matchesReplacementCommit(reviewed ReplacementReview, observed ReplacementState) bool {
	if ValidateReplacementReview(reviewed, reviewed.PeerState.Target.SessionID) != nil ||
		!validState(observed.State) || !validState(observed.PeerState) ||
		observed.State.Kind != "current" || observed.PeerState.Kind != "current" ||
		!supportedStandalone(observed.State) || !supportedStandalone(observed.PeerState) || observed.Copy == nil {
		return false
	}
	owner, peer := observed.State, observed.PeerState
	before, effects := reviewed.State, reviewed.Effects
	if owner.Target != before.Target || peer.Target != reviewed.PeerState.Target ||
		owner.ActorID != effects.ActorID || peer.ActorID != effects.ActorID ||
		owner.ValidatorID != before.ValidatorID || peer.ValidatorID != before.ValidatorID ||
		owner.CanonicalName != before.CanonicalName || peer.CanonicalName != effects.PeerName ||
		owner.Links[0] != effects.OwnerLink || peer.Links[0] != effects.PeerLink {
		return false
	}
	newOwner, newPeer := owner.Document, peer.Document
	if newOwner.ID != before.Document.ID || newOwner.Revision != effects.NextRevision ||
		newOwner.DownloadRoute != effects.NewDownloadRoute || newOwner.Output != reviewed.Normalized ||
		newOwner.RevisionActorID != effects.ActorID || newOwner.RevisionEventID == before.Document.RevisionEventID ||
		newPeer.ID == newOwner.ID || newPeer.Revision != "00" || newPeer.DownloadRoute != effects.PeerDownloadRoute ||
		newPeer.Output != before.Document.Output || newPeer.RevisionActorID != effects.ActorID ||
		newPeer.RevisionEventID == before.Document.RevisionEventID || newPeer.RevisionEventID == newOwner.RevisionEventID {
		return false
	}
	copy := observed.Copy
	return validID(copy.EventID) && copy.EventID != newOwner.RevisionEventID && copy.EventID != newPeer.RevisionEventID &&
		copy.EventID != before.Document.RevisionEventID && copy.ActorID == effects.ActorID &&
		copy.DocumentID == newPeer.ID && copy.Revision == "00" && copy.SourceDocumentID == before.Document.ID &&
		copy.SourceRevision == before.Document.Revision
}

func ClassifyReplacementSubmission(response *http.Response, reviewed ReplacementReview) ReplacementSubmissionObservation {
	unknown := ReplacementSubmissionObservation{SubmissionObservation: SubmissionObservation{Classification: "uncertain"}}
	if response != nil {
		unknown.HTTPStatus = response.StatusCode
	}
	raw, err := boundedJSON(response)
	if err != nil {
		return unknown
	}
	if code := refusalCode(raw, response.StatusCode, 4); code != "" {
		return ReplacementSubmissionObservation{SubmissionObservation: SubmissionObservation{Classification: "pre_mutation_refusal", HTTPStatus: response.StatusCode, Code: code}}
	}
	var receipt replacementReceipt
	if planner.DecodeStrictJSON(raw, &receipt) != nil || response.StatusCode != http.StatusOK || receipt.Version != 4 ||
		receipt.Code != "replaced" || receipt.Operation != PDFOnePeerReplacement ||
		!reflect.DeepEqual(receipt.Effects, reviewed.Effects) || !matchesReplacementCommit(reviewed, receipt.ReplacementState) {
		return unknown
	}
	return ReplacementSubmissionObservation{
		SubmissionObservation: SubmissionObservation{Classification: "commit_reported", HTTPStatus: response.StatusCode, Code: receipt.Code},
		Replacement:           &receipt.ReplacementState,
	}
}

func ReplacementStateRequest(ctx context.Context, owner Target, peerID string) (*http.Request, error) {
	if !validTarget(owner) || !validID(peerID) || peerID == owner.SessionID {
		return nil, errors.New("invalid owner or peer for replacement state")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		owner.Origin+minutesRoute(owner)+"/replacement/state?peer_session_id="+peerID, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	return request, nil
}

func ReadReplacementCommit(response *http.Response, reviewed ReplacementReview) (ReplacementState, error) {
	raw, err := boundedJSON(response)
	if err != nil {
		return ReplacementState{}, err
	}
	var state replacementStateResponse
	if response.StatusCode != http.StatusOK || planner.DecodeStrictJSON(raw, &state) != nil || state.Version != 4 ||
		state.Code != "state" || !matchesReplacementCommit(reviewed, state.ReplacementState) {
		return ReplacementState{}, errors.New("joint replacement state does not match the two reviewed document effects")
	}
	return state.ReplacementState, nil
}

type ReplacementMaterial struct {
	url      string
	expected Representation
}

func ReplacementMaterials(reviewed ReplacementReview, observed ReplacementState) ([]ReplacementMaterial, error) {
	if !matchesReplacementCommit(reviewed, observed) {
		return nil, errors.New("joint replacement state does not match the reviewed material routes")
	}
	origin, effects := reviewed.State.Target.Origin, reviewed.Effects
	prior, updated := reviewed.State.Document.Output, reviewed.Normalized
	return []ReplacementMaterial{
		{origin + effects.PreviousDownloadRoute, prior}, {origin + effects.NewDownloadRoute, updated},
		{origin + effects.CurrentDownloadRoute, updated}, {origin + effects.PeerDownloadRoute, prior},
		{origin + effects.PeerCurrentDownloadRoute, prior},
	}, nil
}

func (m ReplacementMaterial) Request(ctx context.Context) (*http.Request, error) {
	return materialGET(ctx, m.url, "application/pdf")
}

func (m ReplacementMaterial) Verify(response *http.Response) error {
	if response != nil && response.Body != nil {
		defer response.Body.Close()
	}
	return checkMaterial(response, m.url, m.expected)
}
