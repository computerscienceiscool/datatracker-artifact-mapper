package minutesguard

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func transitionFixture() (TransitionReview, State, []byte) {
	review, after, payload := reviewFixture(".pdf", "revise")
	review.Operation = TXTToPDF
	review.State.Document.Output.Extension = ".txt"
	review.State.Document.Output.MediaType = "text/plain; charset=utf-8"
	review.State.Document.DownloadRoute = safeDownloadRoute(review.State.Target, *review.State.Document)
	effects := TransitionEffects{DocumentID: "301", LinkID: "7", NextRevision: "01", RevisionEventType: "new_revision", ActorID: "19",
		PreviousDownloadRoute: review.State.Document.DownloadRoute, NewDownloadRoute: after.Document.DownloadRoute,
		CurrentDownloadRoute: currentMaterialRoute(after.Target, *after.Document), StorageProfile: "local-filesystem+blobdb",
		DestinationAbsent: true, SessionStatus: "sched"}
	return TransitionReview{Review: review, Effects: effects}, after, payload
}

func TestTransitionProtocolRequiresExactV2Evidence(t *testing.T) {
	review, after, payload := transitionFixture()
	preview := transitionPreviewResponse{envelope{2, "preview_ready"}, review, fixtureTime.Add(time.Minute).Format(time.RFC3339), "native-fixture-binding"}
	checked, err := ReadTransitionPreview(jsonResponse(t, http.StatusOK, preview), review.State, review.Source, fixtureTime)
	if err != nil || checked.Effects != review.Effects {
		t.Fatalf("valid native preview rejected: %v", err)
	}
	saved, err := json.Marshal(checked)
	if err != nil || strings.Contains(string(saved), preview.Binding) || strings.Contains(string(saved), "expires_at") {
		t.Fatal("transition preview persisted a transient binding")
	}
	request, err := TransitionSubmissionRequest(t.Context(), checked, jsonResponse(t, http.StatusOK, preview), payload, "csrf", fixtureTime)
	if err != nil {
		t.Fatal(err)
	}
	defer request.Body.Close()
	if request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/minutes/transition") || request.GetBody != nil ||
		request.Header.Get("Datatracker-Minutes-Preview") != preview.Binding {
		t.Fatal("wrong native transition request")
	}
	receipt := transitionReceipt{envelope{2, "revised"}, after, TXTToPDF, review.Effects}
	if got := ClassifyTransitionSubmission(jsonResponse(t, http.StatusOK, receipt), review); got.Classification != "commit_reported" {
		t.Fatal("valid native receipt was not recognized")
	}
	receipt.Effects.CurrentDownloadRoute = review.Effects.NewDownloadRoute
	if got := ClassifyTransitionSubmission(jsonResponse(t, http.StatusOK, receipt), review); got.Classification != "uncertain" {
		t.Fatal("a changed transition receipt was accepted")
	}
	if _, err := PreviewRequest(t.Context(), review.State, review.Source, payload, "csrf"); err == nil {
		t.Fatal("v1 request accepted the cross-format input")
	}
	for _, test := range []struct {
		name   string
		change func(*transitionPreviewResponse)
	}{
		{"v1", func(p *transitionPreviewResponse) { p.Version = 1 }},
		{"destination occupied", func(p *transitionPreviewResponse) { p.Effects.DestinationAbsent = false }},
		{"other association", func(p *transitionPreviewResponse) { p.Effects.LinkID = "8" }},
		{"inactive", func(p *transitionPreviewResponse) { p.Effects.SessionStatus = "resched" }},
		{"unrecognized storage", func(p *transitionPreviewResponse) { p.Effects.StorageProfile = "remote" }},
		{"transformed PDF", func(p *transitionPreviewResponse) { p.Normalized.Fingerprint = fingerprint([]byte("different bytes")) }},
		{"expired", func(p *transitionPreviewResponse) { p.ExpiresAt = fixtureTime.Format(time.RFC3339) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := preview
			test.change(&changed)
			if _, err := ReadTransitionPreview(jsonResponse(t, http.StatusOK, changed), review.State, review.Source, fixtureTime); err == nil {
				t.Fatal("accepted invalid transition preview")
			}
		})
	}
}
