package minutesguard

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func sharedFixture() (SharedReview, State, []byte) {
	review, after, content := reviewFixture(".pdf", "revise")
	review.Operation = SharedPDFRevision
	peer := Link{ID: "8", SessionID: "42", OwnerGroupID: review.State.Target.GroupID, Revision: "00"}
	review.State.Links = append(review.State.Links, peer)
	peer.Revision = "01"
	after.Links = append(after.Links, peer)
	return SharedReview{Review: review, Effects: SharedEffects{
		DocumentID: review.State.Document.ID, NextRevision: "01", RevisionEventType: "new_revision",
		ActorID: review.State.ActorID, PreviousDownloadRoute: review.State.Document.DownloadRoute,
		NewDownloadRoute: after.Document.DownloadRoute, CurrentDownloadRoute: currentMaterialRoute(after.Target, *after.Document),
		StorageProfile: "local-filesystem+blobdb", DestinationAbsent: true,
		ScheduleFingerprint: strings.Repeat("a", 64),
		PreviousLinks:       append([]Link(nil), review.State.Links...), NextLinks: append([]Link(nil), after.Links...),
	}}, after, content
}

func TestSharedPDFProtocolPinsCompleteEffects(t *testing.T) {
	review, committed, content := sharedFixture()
	preview := sharedPreviewResponse{envelope{3, "preview_ready"}, review, fixtureTime.Add(time.Minute).Format(time.RFC3339), "fictional-v3-binding"}
	checked, err := ReadSharedPreview(jsonResponse(t, 200, preview), review.State, review.Source, fixtureTime)
	if err != nil || len(checked.Effects.NextLinks) != 2 {
		t.Fatalf("review preview failed: %v", err)
	}
	request, err := SharedSubmissionRequest(t.Context(), checked, jsonResponse(t, 200, preview), content, "csrf", fixtureTime)
	if err != nil {
		t.Fatal(err)
	}
	defer request.Body.Close()
	if !strings.HasSuffix(request.URL.Path, "/minutes/shared-revision") || request.GetBody != nil ||
		request.Header.Get("Datatracker-Minutes-Preview") != preview.Binding {
		t.Fatal("wrong guarded shared revision route or binding")
	}
	if _, err := PreviewRequest(t.Context(), review.State, review.Source, content, "csrf"); err == nil {
		t.Fatal("v1 unexpectedly accepted shared PDF revision")
	}
	for _, test := range []struct {
		name   string
		mutate func(*SharedEffects)
	}{
		{"omitted peer", func(e *SharedEffects) { e.NextLinks = e.NextLinks[:1] }},
		{"added association", func(e *SharedEffects) {
			e.NextLinks = append(e.NextLinks, Link{ID: "9", SessionID: "43", OwnerGroupID: "13", Revision: "01"})
		}},
		{"changed peer", func(e *SharedEffects) { e.NextLinks[1].SessionID = "43" }},
		{"wrong owner", func(e *SharedEffects) { e.NextLinks[1].OwnerGroupID = "14" }},
		{"occupied destination", func(e *SharedEffects) { e.DestinationAbsent = false }},
		{"missing schedule", func(e *SharedEffects) { e.ScheduleFingerprint = "" }},
		{"different prior route", func(e *SharedEffects) { e.PreviousDownloadRoute = e.CurrentDownloadRoute }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := preview
			changed.Effects.NextLinks = append([]Link(nil), checked.Effects.NextLinks...)
			test.mutate(&changed.Effects)
			if _, err := ReadSharedPreview(jsonResponse(t, 200, changed), review.State, review.Source, fixtureTime); err == nil {
				t.Fatal("accepted changed native shared effects")
			}
		})
	}
	receipt := sharedReceipt{envelope{3, "revised"}, committed, SharedPDFRevision, review.Effects}
	if got := ClassifySharedSubmission(jsonResponse(t, http.StatusOK, receipt), checked); got.Classification != "commit_reported" {
		t.Fatal("matching v3 commit receipt not accepted")
	}
	receipt.State.Links[1].Revision = "00"
	if got := ClassifySharedSubmission(jsonResponse(t, http.StatusOK, receipt), checked); got.Classification != "uncertain" {
		t.Fatal("partially advanced links counted as a guarded commit")
	}
	if got := ClassifySharedSubmission(jsonResponse(t, 409, envelope{3, "state_changed"}), checked); got.Classification != "pre_mutation_refusal" {
		t.Fatal("known v3 refusal was not recognized")
	}
}

func TestSharedPDFRecoveryRequiresExactLinksAndDownloads(t *testing.T) {
	review, after, content := sharedFixture()
	current := materialResponse(t, after, content)
	previous := materialResponse(t, review.State, []byte("older contents"))
	if err := VerifySharedReconciliation(review, after, current, previous); err != nil {
		t.Fatal(err)
	}
	latest := materialResponse(t, after, content)
	var err error
	latest.Request, err = SharedCurrentMaterialRequest(t.Context(), review, after)
	if err != nil {
		t.Fatal(err)
	}
	if err = VerifySharedCurrentMaterial(latest, review, after); err != nil {
		t.Fatal(err)
	}
	after.Links = after.Links[:1]
	if _, err = SharedCurrentMaterialRequest(t.Context(), review, after); err == nil {
		t.Fatal("recovery accepted a missing peer link")
	}
}
