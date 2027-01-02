package minutesguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

var fixtureTime = time.Date(2027, 1, 2, 1, 0, 0, 0, time.UTC)

func fingerprint(body []byte) Fingerprint {
	digest := sha256.Sum256(body)
	return Fingerprint{hex.EncodeToString(digest[:]), int64(len(body))}
}

func reviewFixture(extension, operation string) (Review, State, []byte) {
	var source, normalized []byte
	switch extension {
	case ".pdf":
		source = []byte("%PDF-1.4\nfictional\x00")
		normalized = source
	case ".txt", ".md":
		source = []byte("Fictional café.\r\n")
		normalized = source
	default:
		source = []byte("<p class='discarded'>Fictional minutes.</p>")
		normalized = []byte("<p>Fictional minutes.</p>")
	}
	target := Target{"http://127.0.0.1:8081", "13", "fictional", "92", "interim-example", "41"}
	before := State{Kind: "absent", Target: target, ActorID: "19", ValidatorID: "mock-validator-v1",
		CanonicalName: "minutes-interim-example-202701020100", Links: []Link{}}
	oldOutput := Representation{extension, mediaType(extension), fingerprint([]byte("older contents"))}
	newOutput := Representation{extension, mediaType(extension), fingerprint(normalized)}
	if extension != ".pdf" {
		oldOutput.MediaType += "; charset=utf-8"
		newOutput.MediaType += "; charset=utf-8"
	}
	after := before
	after.Kind = "current"
	after.Document = &Document{ID: "301", Name: before.CanonicalName, OwnerGroupID: target.GroupID,
		Revision: "00", RevisionEventID: "90", RevisionActorID: before.ActorID, Output: newOutput}
	after.Links = []Link{{ID: "7", SessionID: target.SessionID, OwnerGroupID: target.GroupID, Revision: "00"}}
	if operation == "revise" {
		before.Kind = "current"
		before.Document = &Document{ID: "301", Name: before.CanonicalName, OwnerGroupID: target.GroupID,
			Revision: "00", RevisionEventID: "89", RevisionActorID: "18", Output: oldOutput}
		before.Document.DownloadRoute = safeDownloadRoute(target, *before.Document)
		before.Links = []Link{{ID: "7", SessionID: target.SessionID, OwnerGroupID: target.GroupID, Revision: "00"}}
		after.Document.Revision, after.Links[0].Revision = "01", "01"
	}
	after.Document.DownloadRoute = safeDownloadRoute(target, *after.Document)
	return Review{before, operation, Source{"minutes" + extension, mediaType(extension), fingerprint(source)}, newOutput}, after, normalized
}

func jsonResponse(t *testing.T, status int, payload any) *http.Response {
	t.Helper()
	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Type", "application/json; charset=utf-8")
	recorder.Header().Set("Cache-Control", "private, no-store")
	recorder.WriteHeader(status)
	if err := json.NewEncoder(recorder).Encode(payload); err != nil {
		t.Fatal(err)
	}
	return recorder.Result()
}

func materialResponse(t *testing.T, state State, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, state.Target.Origin+state.Document.DownloadRoute, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", mediaType(state.Document.Output.Extension))
	req.Header.Set("Accept-Encoding", "identity")
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {state.Document.Output.MediaType}},
		Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}
}

func TestDraftGuardedStandaloneFixtures(t *testing.T) {
	for _, extension := range []string{".html", ".htm", ".pdf", ".txt", ".md"} {
		for _, operation := range []string{"create", "revise"} {
			t.Run(extension+"/"+operation, func(t *testing.T) {
				reviewed, committed, material := reviewFixture(extension, operation)
				before, err := ReadState(jsonResponse(t, 200, stateResponse{envelope{1, "state"}, reviewed.State}),
					reviewed.State.Target, reviewed.State.ActorID)
				if err != nil || !reflect.DeepEqual(before, reviewed.State) {
					t.Fatalf("state did not round trip: %v", err)
				}
				if (extension == ".html" || extension == ".htm") && reviewed.Source.Fingerprint == reviewed.Normalized.Fingerprint {
					t.Fatal("expected a distinct source and normalized digest")
				}
				first := previewResponse{envelope{1, "preview_ready"}, reviewed, fixtureTime.Add(time.Minute).Format(time.RFC3339), "fictional-transient-binding"}
				evidence, err := ReadPreview(jsonResponse(t, 200, first), before, reviewed.Source, operation, fixtureTime)
				if err != nil || !reflect.DeepEqual(evidence, reviewed) {
					t.Fatalf("preview did not bind the reviewed input: %v", err)
				}
				saved, err := json.Marshal(evidence)
				if err != nil || bytes.Contains(saved, []byte(first.Binding)) || bytes.Contains(saved, []byte("expires_at")) {
					t.Fatal("preview binding or expiry leaked into review")
				}
				first.Binding, first.ExpiresAt = "fictional-fresh-binding", fixtureTime.Add(2*time.Minute).Format(time.RFC3339)
				fresh, err := ReadPreview(jsonResponse(t, 200, first), before, reviewed.Source, operation, fixtureTime)
				if err != nil || RequireEquivalentPreview(evidence, fresh) != nil {
					t.Fatalf("equivalent preview rejected: %v", err)
				}
				status, code := 201, "created"
				if operation == "revise" {
					status, code = 200, "revised"
				}
				observation := ClassifySubmission(jsonResponse(t, status, stateResponse{envelope{1, code}, committed}), evidence)
				if observation.Classification != "commit_reported" || !reflect.DeepEqual(observation.Reported, &committed) {
					t.Fatal("commit report not recognized", observation.Classification)
				}
				after, err := ReadState(jsonResponse(t, 200, stateResponse{envelope{1, "state"}, committed}),
					before.Target, before.ActorID)
				var previous *http.Response
				if operation == "revise" {
					previous = materialResponse(t, before, []byte("older contents"))
				}
				if err != nil || VerifyReconciliation(evidence, after, materialResponse(t, committed, material), previous) != nil {
					t.Fatalf("independent observation did not match the committed download: %v", err)
				}
			})
		}
	}
}

func TestDraftPreviewsRejectDriftAndExpiredBindings(t *testing.T) {
	for label, change := range map[string]func(*previewResponse){
		"stale_expiry":    func(p *previewResponse) { p.ExpiresAt = fixtureTime.Format(time.RFC3339) },
		"not_utc":         func(p *previewResponse) { p.ExpiresAt = "2027-01-02T01:01:00+00:00" },
		"changed_actor":   func(p *previewResponse) { p.State.ActorID = "20" },
		"changed_group":   func(p *previewResponse) { p.State.Target.GroupID = "20" },
		"changed_state":   func(p *previewResponse) { p.State.Document.Revision = "01" },
		"changed_source":  func(p *previewResponse) { p.Source.Fingerprint = fingerprint([]byte("different bytes")) },
		"wrong_extension": func(p *previewResponse) { p.Normalized.Extension = ".htm" },
		"invalid_hash":    func(p *previewResponse) { p.Normalized.SHA256 = strings.Repeat("A", 64) },
		"too_large":       func(p *previewResponse) { p.Normalized.Bytes = maxMaterialBytes + 1 },
		"empty_binding":   func(p *previewResponse) { p.Binding = "" },
		"wrong_schema":    func(p *previewResponse) { p.Version = 2 },
	} {
		t.Run(label, func(t *testing.T) {
			review, _, _ := reviewFixture(".html", "revise")
			original, _, _ := reviewFixture(".html", "revise")
			preview := previewResponse{envelope{1, "preview_ready"}, review, fixtureTime.Add(time.Minute).Format(time.RFC3339), "secret"}
			change(&preview)
			if _, err := ReadPreview(jsonResponse(t, 200, preview), original.State, original.Source, original.Operation, fixtureTime); err == nil {
				t.Fatal("wrong, stale or malformed preview was accepted")
			}
		})
	}
	review, _, _ := reviewFixture(".html", "create")
	changed := review
	changed.Normalized.Fingerprint = fingerprint([]byte("distinct native normalization"))
	if RequireEquivalentPreview(review, changed) == nil {
		t.Fatal("a different expected stored representation reused review")
	}
}

func TestDraftStateDistinguishesBlockedScopesAndTruncation(t *testing.T) {
	for _, kind := range []string{"deleted", "name_collision", "ambiguous", "shared"} {
		t.Run(kind, func(t *testing.T) {
			review, _, _ := reviewFixture(".pdf", "revise")
			if kind == "shared" {
				other := Link{ID: "31", SessionID: "92", OwnerGroupID: "13", Revision: "00"}
				review.State.Links = append(review.State.Links, other)
			} else {
				review.State.Kind = kind
			}
			before, err := ReadState(jsonResponse(t, 200, stateResponse{envelope{1, "state"}, review.State}),
				review.State.Target, review.State.ActorID)
			if err != nil || supportedStandalone(before) {
				t.Fatalf("blocked state was not recognized: %v", err)
			}
			preview := previewResponse{envelope{1, "preview_ready"}, review, fixtureTime.Add(time.Minute).Format(time.RFC3339), "secret"}
			if _, err = ReadPreview(jsonResponse(t, 200, preview), review.State, review.Source, review.Operation, fixtureTime); err == nil {
				t.Fatal("blocked state acquired a preview")
			}
		})
	}
	review, _, _ := reviewFixture(".pdf", "revise")
	review.State.Links = append([]Link{{ID: "31", SessionID: "92", OwnerGroupID: "13", Revision: "00"}}, review.State.Links...)
	if _, err := ReadState(jsonResponse(t, 200, stateResponse{envelope{1, "state"}, review.State}),
		review.State.Target, review.State.ActorID); err == nil {
		t.Fatal("unordered affected association list accepted")
	}
	empty, _, _ := reviewFixture(".pdf", "create")
	empty.State.Links = nil
	if _, err := ReadState(jsonResponse(t, 200, stateResponse{envelope{1, "state"}, empty.State}),
		empty.State.Target, empty.State.ActorID); err == nil {
		t.Fatal("null association set accepted as explicit absence")
	}
}

func TestDraftSubmissionClassifiesOnlyExactPreMutationRefusals(t *testing.T) {
	r, _, _ := reviewFixture(".html", "create")
	for _, tc := range []struct {
		status int
		code   string
		want   string
	}{
		{409, "state_changed", "pre_mutation_refusal"},
		{409, "unsupported_scope", "pre_mutation_refusal"},
		{403, "forbidden", "pre_mutation_refusal"},
		{422, "invalid_input", "pre_mutation_refusal"},
		{422, "preview_expired", "pre_mutation_refusal"},
		{503, "state_changed", "uncertain"},
		{409, "unknown", "uncertain"},
		{403, "login_redirect", "uncertain"},
		{302, "created", "uncertain"},
		{200, "created", "uncertain"},
		{201, "created", "uncertain"}, // Missing committed state.
	} {
		t.Run(fmt.Sprintf("%d_%s", tc.status, tc.code), func(t *testing.T) {
			got := ClassifySubmission(jsonResponse(t, tc.status, envelope{1, tc.code}), r)
			if got.Classification != tc.want || got.Reported != nil || got.HTTPStatus != tc.status {
				t.Fatalf("unexpected classification: %+v", got)
			}
		})
	}
	if got := ClassifySubmission(nil, r); got.Classification != "uncertain" {
		t.Fatal("missing response does not preserve uncertainty")
	}
	for label, body := range map[string]string{
		"duplicate_keys": `{"schema_version":1,"code":"invalid_input","code":"preview_expired"}`,
		"oversized":      strings.Repeat(" ", maxJSONBytes+1),
		"html_denial":    "<html>fixture login or CSRF denial</html>",
		"trailing":       `{"schema_version":1,"code":"invalid_input"}{}`,
	} {
		t.Run(label, func(t *testing.T) {
			response := jsonResponse(t, 422, nil)
			response.Body = io.NopCloser(strings.NewReader(body))
			if got := ClassifySubmission(response, r); got.Classification != "uncertain" {
				t.Fatal("non-contract response treated as pre-mutation guarantee")
			}
		})
	}
}

func TestDraftGETRecoveryRefusesWrongStateOrBytes(t *testing.T) {
	reviewed, committed, material := reviewFixture(".htm", "revise")
	for label, mutate := range map[string]func(*State, *http.Response){
		"wrong_id":      func(s *State, _ *http.Response) { s.Document.ID = "302" },
		"actor":         func(s *State, _ *http.Response) { s.Document.RevisionActorID = "20" },
		"event":         func(s *State, _ *http.Response) { s.Document.RevisionEventID = "89" },
		"link":          func(s *State, _ *http.Response) { s.Links[0].ID = "9" },
		"old_revision":  func(s *State, _ *http.Response) { s.Document.Revision = "00" },
		"wrong_route":   func(_ *State, d *http.Response) { d.Request.URL.Path += ".html" },
		"changed_bytes": func(_ *State, d *http.Response) { d.Body = io.NopCloser(strings.NewReader("different bytes")) },
		"trailing": func(_ *State, d *http.Response) {
			d.Body = io.NopCloser(bytes.NewReader(append(bytes.Clone(material), ' ')))
		},
		"mime":          func(_ *State, d *http.Response) { d.Header.Set("Content-Type", "text/plain") },
		"gzip":          func(_ *State, d *http.Response) { d.Header.Set("Content-Encoding", "gzip") },
		"auto_decode":   func(_ *State, d *http.Response) { d.Uncompressed = true },
		"implicit_mime": func(_ *State, d *http.Response) { d.Request.Header.Del("Accept") },
		"implicit_gzip": func(_ *State, d *http.Response) { d.Request.Header.Del("Accept-Encoding") },
	} {
		t.Run(label, func(t *testing.T) {
			_, changed, _ := reviewFixture(".htm", "revise")
			download := materialResponse(t, committed, material)
			mutate(&changed, download)
			previous := materialResponse(t, reviewed.State, []byte("older contents"))
			if VerifyReconciliation(reviewed, changed, download, previous) == nil {
				t.Fatal("unexpected recovered state or downloaded bytes accepted")
			}
		})
	}
	if VerifyReconciliation(reviewed, committed, materialResponse(t, committed, material), nil) == nil {
		t.Fatal("revision reconciliation accepted without prior bytes")
	}
	if VerifyReconciliation(reviewed, committed, materialResponse(t, committed, material),
		materialResponse(t, reviewed.State, []byte("altered contents"))) == nil {
		t.Fatal("revision reconciliation accepted altered prior bytes")
	}
	response := jsonResponse(t, 200, stateResponse{envelope{1, "state"}, committed})
	response.Header.Del("Cache-Control")
	if _, err := ReadState(response, committed.Target, committed.ActorID); err == nil {
		t.Fatal("cacheable state response accepted")
	}
}
