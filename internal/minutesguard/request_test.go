package minutesguard

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGuardedRequestCoordinates(t *testing.T) {
	review, committed, _ := reviewFixture(".htm", "revise")
	state, err := StateRequest(t.Context(), review.State.Target)
	if err != nil {
		t.Fatal(err)
	}
	if state.Method != http.MethodGet || state.URL.String() != "http://127.0.0.1:8081/meeting/interim-example/session/41/minutes/state" || state.Header.Get("Accept") != "application/json" || state.Body != nil {
		t.Fatal("incorrect guarded state request")
	}
	for _, fixture := range []struct {
		state    State
		revision string
	}{{review.State, "00"}, {committed, "01"}} {
		request, err := MaterialRequest(t.Context(), fixture.state)
		if err != nil {
			t.Fatal(err)
		}
		want := "http://127.0.0.1:8081/meeting/interim-example/materials/minutes-interim-example-202701020100-" + fixture.revision + ".htm"
		if request.Method != http.MethodGet || request.URL.String() != want || request.Body != nil || request.Header.Get("Accept") != "text/html" || request.Header.Get("Accept-Encoding") != "identity" {
			t.Fatalf("incorrect revision %s material request", fixture.revision)
		}
	}
	nonlocal := review.State.Target
	nonlocal.Origin = "https://external.invalid"
	if _, err := StateRequest(t.Context(), nonlocal); err == nil {
		t.Fatal("nonlocal target accepted")
	}
	committed.Document.DownloadRoute = "/meeting/interim-example/materials/other.htm"
	if _, err := MaterialRequest(t.Context(), committed); err == nil {
		t.Fatal("unbound download route accepted")
	}
}

func TestGuardedPreviewMultipart(t *testing.T) {
	for _, operation := range []string{"create", "revise"} {
		t.Run(operation, func(t *testing.T) {
			review, _, _ := reviewFixture(".html", operation)
			content := []byte("<p class='discarded'>Fictional minutes.</p>")
			review.Source.Filename = `café "workshop".html`
			request, err := PreviewRequest(t.Context(), review.State, review.Source, content, "fictional-csrf")
			if err != nil {
				t.Fatal(err)
			}
			defer request.Body.Close()
			form := "http://127.0.0.1:8081/meeting/interim-example/session/41/minutes"
			if request.Method != http.MethodPost || request.URL.String() != form+"/preview" || request.GetBody != nil ||
				request.Header.Get("Origin") != review.State.Target.Origin || request.Header.Get("Referer") != form ||
				request.Header.Get("Accept") != "application/json" || request.Header.Get("Datatracker-Minutes-Preview") != "" {
				t.Fatal("incorrect guarded preview request")
			}
			parts, err := request.MultipartReader()
			if err != nil {
				t.Fatal(err)
			}
			csrf, err := parts.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			token, err := io.ReadAll(csrf)
			if err != nil || csrf.FormName() != "csrfmiddlewaretoken" || string(token) != "fictional-csrf" {
				t.Fatal("incorrect CSRF form field")
			}
			file, err := parts.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			actual, err := io.ReadAll(file)
			if err != nil || file.FormName() != "file" || file.FileName() != review.Source.Filename ||
				file.Header.Get("Content-Type") != review.Source.DeclaredMIME || !bytes.Equal(actual, content) {
				t.Fatal("preview file did not keep the fingerprinted source and metadata")
			}
			if _, err := parts.NextPart(); err != io.EOF {
				t.Fatal("preview unexpectedly supplied additional fields")
			}
		})
	}
}

func TestGuardedPreviewRejectsIneligibleRequests(t *testing.T) {
	content := []byte("<p class='discarded'>Fictional minutes.</p>")
	for name, mutate := range map[string]func(*Review, *[]byte, *string){
		"stale size":      func(_ *Review, content *[]byte, _ *string) { *content = (*content)[:1] },
		"stale digest":    func(r *Review, _ *[]byte, _ *string) { r.Source.SHA256 = strings.Repeat("0", 64) },
		"cross format":    func(r *Review, _ *[]byte, _ *string) { r.Source.Filename = "minutes.htm" },
		"missing CSRF":    func(_ *Review, _ *[]byte, csrf *string) { *csrf = "" },
		"unbound target":  func(r *Review, _ *[]byte, _ *string) { r.State.Target.Meeting = "../unbound" },
		"unsafe filename": func(r *Review, _ *[]byte, _ *string) { r.Source.Filename = "nested/minutes.html" },
		"shared state": func(r *Review, _ *[]byte, _ *string) {
			r.State.Links = append(r.State.Links, Link{ID: "8", SessionID: "42", OwnerGroupID: "13", Revision: "00"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			review, _, _ := reviewFixture(".html", "revise")
			input, token := content, "fictional-csrf"
			mutate(&review, &input, &token)
			if request, err := PreviewRequest(t.Context(), review.State, review.Source, input, token); err == nil || request != nil {
				t.Fatal("ineligible guarded preview request was constructed")
			}
		})
	}
}
