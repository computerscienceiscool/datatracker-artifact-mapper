package minutesguard

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func replacementFixture() (ReplacementReview, ReplacementState, []byte) {
	shared, after, newPDF := sharedFixture()
	before := shared.State
	peerBefore := before
	peerBefore.Target.SessionID = "42"
	ownerLink, peerLink := after.Links[0], before.Links[1]
	peerLink.Revision = "00"
	peerDoc := *before.Document
	peerDoc.ID, peerDoc.Name, peerDoc.Revision, peerDoc.RevisionEventID = "302", "minutes-interim-example-202701020300", "00", "91"
	peerDoc.RevisionActorID = before.ActorID
	peerDoc.DownloadRoute = safeDownloadRoute(peerBefore.Target, peerDoc)
	peerAfter := peerBefore
	peerAfter.Document, peerAfter.CanonicalName, peerAfter.Links = &peerDoc, peerDoc.Name, []Link{peerLink}
	after.Links = []Link{ownerLink}
	shared.Review.Operation = PDFOnePeerReplacement
	review := ReplacementReview{Review: shared.Review, PeerState: peerBefore, Effects: ReplacementEffects{
		DocumentID: before.Document.ID, NextRevision: "01", RevisionEventType: "new_revision", ActorID: before.ActorID,
		PreviousDownloadRoute: before.Document.DownloadRoute, NewDownloadRoute: after.Document.DownloadRoute,
		CurrentDownloadRoute: currentMaterialRoute(before.Target, *before.Document), StorageProfile: "local-filesystem+blobdb",
		DestinationAbsent: true, ScheduleFingerprint: strings.Repeat("a", 64), PreviousLinks: before.Links,
		OwnerLink: ownerLink, PeerLink: peerLink, PeerName: peerDoc.Name, PeerDownloadRoute: peerDoc.DownloadRoute,
		PeerCurrentDownloadRoute: currentMaterialRoute(peerBefore.Target, peerDoc),
	}}
	result := ReplacementState{State: after, PeerState: peerAfter, Copy: &CopyProvenance{
		EventID: "92", ActorID: before.ActorID, DocumentID: peerDoc.ID, Revision: "00",
		SourceDocumentID: before.Document.ID, SourceRevision: before.Document.Revision,
	}}
	return review, result, newPDF
}

func TestReplacementV4RequiresExactOwnerAndPeerEffects(t *testing.T) {
	review, after, content := replacementFixture()
	preview := replacementPreviewResponse{envelope{4, "preview_ready"}, review, fixtureTime.Add(time.Minute).Format(time.RFC3339), "fictional-v4-binding"}
	checked, err := ReadReplacementPreview(jsonResponse(t, 200, preview), review.State, review.Source, "42", fixtureTime)
	if err != nil {
		t.Fatal(err)
	}
	request, err := ReplacementSubmissionRequest(t.Context(), checked, jsonResponse(t, 200, preview), content, "csrf", fixtureTime)
	if err != nil {
		t.Fatal(err)
	}
	defer request.Body.Close()
	if request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/minutes/replacement") || request.GetBody != nil ||
		request.Header.Get("Datatracker-Minutes-Preview") != preview.Binding {
		t.Fatal("wrong v4 replacement request")
	}
	for _, test := range []struct {
		name   string
		mutate func(*replacementPreviewResponse)
	}{
		{"wrong version", func(p *replacementPreviewResponse) { p.Version = 3 }},
		{"peer points away", func(p *replacementPreviewResponse) { p.PeerState.Target.SessionID = "43" }},
		{"colliding document", func(p *replacementPreviewResponse) { p.Effects.PeerName = p.State.CanonicalName }},
		{"occupied destination", func(p *replacementPreviewResponse) { p.Effects.DestinationAbsent = false }},
		{"new peer link", func(p *replacementPreviewResponse) { p.Effects.PeerLink.ID = "9" }},
		{"wrong peer route", func(p *replacementPreviewResponse) { p.Effects.PeerDownloadRoute = p.Effects.NewDownloadRoute }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := preview
			test.mutate(&changed)
			if _, err := ReadReplacementPreview(jsonResponse(t, 200, changed), review.State, review.Source, "42", fixtureTime); err == nil {
				t.Fatal("accepted invalid replacement preview")
			}
		})
	}
	receipt := replacementReceipt{envelope{4, "replaced"}, after, PDFOnePeerReplacement, review.Effects}
	if result := ClassifyReplacementSubmission(jsonResponse(t, 200, receipt), review); result.Classification != "commit_reported" || result.Replacement == nil {
		t.Fatal("valid v4 receipt rejected")
	}
	receipt.Copy.SourceRevision = "01"
	if result := ClassifyReplacementSubmission(jsonResponse(t, 200, receipt), review); result.Classification != "uncertain" {
		t.Fatal("wrong copy provenance was considered a valid receipt")
	}
	if result := ClassifyReplacementSubmission(jsonResponse(t, 409, envelope{4, "state_changed"}), review); result.Classification != "pre_mutation_refusal" {
		t.Fatal("known v4 refusal not recognized")
	}
}

func TestReplacementRequiresJointStateAndFiveExactPDFs(t *testing.T) {
	review, after, content := replacementFixture()
	request, err := ReplacementStateRequest(t.Context(), review.State.Target, "42")
	if err != nil || request.Method != http.MethodGet || request.URL.RawQuery != "peer_session_id=42" {
		t.Fatalf("incorrect joint state request: %v", err)
	}
	state, err := ReadReplacementCommit(jsonResponse(t, 200, replacementStateResponse{envelope{4, "state"}, after}), review)
	if err != nil {
		t.Fatal(err)
	}
	materials, err := ReplacementMaterials(review, state)
	if err != nil || len(materials) != 5 {
		t.Fatalf("missing replacement downloads: %v", err)
	}
	for i, material := range materials {
		request, err := material.Request(t.Context())
		if err != nil || request.Method != http.MethodGet || request.Header.Get("Accept-Encoding") != "identity" {
			t.Fatalf("invalid material request %d: %v", i, err)
		}
		payload := []byte("older contents")
		if i == 1 || i == 2 {
			payload = content
		}
		response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/pdf"}},
			Body: io.NopCloser(bytes.NewReader(payload)), ContentLength: int64(len(payload)), Request: request}
		if err := material.Verify(response); err != nil {
			t.Fatalf("material %d did not verify: %v", i, err)
		}
	}
	copy := *after.PeerState.Document
	copy.ID = after.State.Document.ID
	after.PeerState.Document = &copy
	if _, err = ReadReplacementCommit(jsonResponse(t, 200, replacementStateResponse{envelope{4, "state"}, after}), review); err == nil {
		t.Fatal("two links to the original document were accepted as an independent copy")
	}
}
