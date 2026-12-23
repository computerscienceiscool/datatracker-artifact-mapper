package upload

import (
	"encoding/json"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

type linksState struct {
	mode  string
	rows  []RelatedResource
	posts int
}

func mockLinks(t *testing.T) (*httptest.Server, *linksState) {
	t.Helper()
	server, _ := mockAttribution(t)
	original := server.Config.Handler
	state := &linksState{rows: []RelatedResource{{Tag: "webpage", Value: "https://example.test/existing", Description: "JJ existing  description"}, {Tag: "github_repo", Value: "https://github.com/example/project", Description: "JJ source"}}}
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("sessionid")
		if err != nil || cookie.Value != fakeSession {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		switch r.URL.Path {
		case "/api/v1/name/extresourcename/webpage/":
			kind := "url"
			if state.mode == "tag" {
				kind = "string"
			}
			fmt.Fprintf(w, `{"slug":"webpage","type":"/api/v1/name/extresourcetypename/%s/","used":true}`, kind)
		case "/api/v1/meeting/sessionpresentation/":
			if r.URL.Query().Get("session") != "" {
				original.ServeHTTP(w, r)
				return
			}
			fmt.Fprintf(w, `{"meta":{"total_count":1,"next":null},"objects":[{"id":9,"document":"/api/v1/doc/document/%s/","session":"/api/v1/meeting/session/41/","rev":"00","order":1}]}`, abstractName)
		case "/api/v1/doc/docextresource/":
			if r.URL.Query().Get("doc__name") != abstractName {
				t.Error("incorrect resource query")
			}
			rows := []map[string]string{}
			for _, row := range state.rows {
				rows = append(rows, map[string]string{"doc": "/api/v1/doc/document/" + abstractName + "/", "name": "/api/v1/name/extresourcename/" + row.Tag + "/", "value": row.Value, "display_name": row.Description})
			}
			if state.mode == "api-disagrees" {
				rows = rows[:0]
			}
			json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": len(rows), "next": nil}, "objects": rows})
		case linksRoute(abstractName):
			if state.mode == "forbidden" {
				w.WriteHeader(403)
				return
			}
			if r.Method == "GET" {
				field := "resources"
				if state.mode == "bad-form" {
					field = "unknown"
				}
				fmt.Fprintf(w, `<form method="post" enctype="multipart/form-data"><input type="hidden" name="csrfmiddlewaretoken" value="%s"><textarea name="%s">%s</textarea><button name="submit" value="Save">Submit</button></form>`, fakeCSRF, field, stdhtml.EscapeString(resourceText(state.rows)))
				return
			}
			state.posts++
			if r.Method != "POST" {
				t.Error("unexpected mutation method")
			}
			if err := r.ParseMultipartForm(2 << 20); err != nil {
				t.Error(err)
			}
			if r.FormValue("csrfmiddlewaretoken") != fakeCSRF || r.Header.Get("Origin") != server.URL || r.Header.Get("Referer") != server.URL+linksRoute(abstractName) {
				t.Error("missing CSRF/origin context")
			}
			rows, err := parseResourceText(r.FormValue("resources"))
			if err != nil {
				t.Fatal(err)
			}
			if state.mode != "not-saved" {
				state.rows = rows
			}
			if state.mode == "response-error" {
				w.WriteHeader(500)
				return
			}
			if state.mode == "bad-redirect" {
				http.Redirect(w, r, "https://example.test/elsewhere", 302)
				return
			}
			http.Redirect(w, r, "/doc/"+abstractName+"/", 302)
		default:
			original.ServeHTTP(w, r)
		}
	})
	return server, state
}
func linksFixture(t *testing.T, base string) LinksOptions {
	t.Helper()
	o, p := fixture(t, base)
	var m map[string]any
	raw, _ := os.ReadFile(p.Manifest)
	if json.Unmarshal(raw, &m) != nil {
		t.Fatal("fixture JSON")
	}
	m["links"] = []string{"https://example.test/first?x=1&y=2", "https://example.test/second", "https://example.test/first?x=1&y=2"}
	raw, _ = json.Marshal(m)
	if err := os.WriteFile(p.Manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := planner.Build(planner.Options{Manifest: p.Manifest, ArtifactDir: p.ArtifactRoot, Artifact: "pdf", Kind: "slides", Meeting: p.Target.Meeting, Session: p.Target.Session, BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	path, _, err := planner.WriteFiles(p, filepath.Join(filepath.Dir(o.Plan), "links-source"))
	if err != nil {
		t.Fatal(err)
	}
	return LinksOptions{Plan: path, CookieJar: o.CookieJar, Document: abstractName, OutputDir: filepath.Join(filepath.Dir(o.Plan), "links-plan"), Confirm: true}
}
func TestRelatedLinksRoundTrip(t *testing.T) {
	server, state := mockLinks(t)
	defer server.Close()
	o := linksFixture(t, server.URL)
	original := append([]RelatedResource{}, state.rows...)
	path, _, err := PlanLinks(o)
	if err != nil {
		t.Fatal(err)
	}
	if state.posts != 0 || !reflect.DeepEqual(original, state.rows) {
		t.Fatal("planning mutated resources")
	}
	var p LinksPlan
	if planner.ReadStructured(path, &p) != nil {
		t.Fatal("plan invalid")
	}
	if len(p.After) != 4 || !reflect.DeepEqual(p.After[:2], original) || p.After[2].Value != p.SourceLinks[0] || p.After[3].Value != p.SourceLinks[1] {
		t.Fatal("incorrect merge", p.After)
	}
	o.Plan = path
	o.Confirm = false
	if _, err = UpdateLinks(o); err == nil || state.posts != 0 {
		t.Fatal("missing confirmation accepted")
	}
	o.Confirm = true
	r, err := UpdateLinks(o)
	if err != nil || !r.Verified || r.Classification != "links-updated" || state.posts != 1 || !reflect.DeepEqual(state.rows, p.After) {
		t.Fatal(r, err)
	}
	if _, err = UpdateLinks(o); err == nil || state.posts != 1 {
		t.Fatal("repeat attempted POST")
	}
	for _, name := range []string{"links-plan.json", "links-plan.md", "links-result.json", "links-result.md"} {
		path := filepath.Join(o.OutputDir, name)
		assertRedacted(t, path)
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != 0600 {
			t.Fatal("private output mode")
		}
	}
	// A fresh plan of the same sources is a no-op, not another collection write.
	o.Plan = filepath.Join(filepath.Dir(filepath.Dir(path)), "links-source", "submission-plan.json")
	o.OutputDir = filepath.Join(filepath.Dir(o.OutputDir), "already-there")
	if _, _, err = PlanLinks(o); err == nil || state.posts != 1 {
		t.Fatal("no-op planned mutation")
	}
}
func TestRelatedLinksRefusals(t *testing.T) {
	for _, mode := range []string{"forbidden", "bad-form", "api-disagrees", "tag", "stale", "actor", "tampered", "source-changed", "tag-changed", "not-saved", "response-error", "bad-redirect"} {
		t.Run(mode, func(t *testing.T) {
			server, state := mockLinks(t)
			defer server.Close()
			o := linksFixture(t, server.URL)
			if mode == "forbidden" || mode == "bad-form" || mode == "api-disagrees" || mode == "tag" {
				state.mode = mode
				if _, _, err := PlanLinks(o); err == nil || state.posts != 0 {
					t.Fatal("invalid preflight accepted")
				}
				return
			}
			path, _, err := PlanLinks(o)
			if err != nil {
				t.Fatal(err)
			}
			var p LinksPlan
			if planner.ReadStructured(path, &p) != nil {
				t.Fatal("plan invalid")
			}
			o.Plan = path
			state.mode = mode
			switch mode {
			case "tag-changed":
				state.mode = "tag"
			case "stale":
				state.rows = append(state.rows, RelatedResource{Tag: "webpage", Value: "https://example.test/other-editor"})
			case "actor":
				p.Actor.Account = "different"
				writeOperationFiles(filepath.Dir(path), "links-plan", p, "fixture")
			case "tampered":
				p.After[0].Value = "https://example.test/altered"
				writeOperationFiles(filepath.Dir(path), "links-plan", p, "fixture")
			case "source-changed":
				raw, _ := os.ReadFile(p.Source.Manifest)
				os.WriteFile(p.Source.Manifest, append(raw, ' '), 0600)
			}
			r, err := UpdateLinks(o)
			if err == nil {
				t.Fatal("invalid update accepted")
			}
			posted := mode == "not-saved" || mode == "response-error" || mode == "bad-redirect"
			if posted {
				if state.posts != 1 || r.Classification != "outcome-unknown" || !r.PostAttempted {
					t.Fatal("uncertainty not retained", r)
				}
				if _, err = UpdateLinks(o); err == nil || state.posts != 1 {
					t.Fatal("uncertain POST retried")
				}
			} else if state.posts != 0 {
				t.Fatal("refused update sent POST")
			}
		})
	}
}
func TestRelatedLinkValuesAndForms(t *testing.T) {
	for _, value := range []string{"javascript:alert(1)", "ftp://example.test/file", "https://user:password@example.test/", "https://example.test/ has-space", "https://[broken"} {
		t.Run(value, func(t *testing.T) {
			p := planner.Plan{RetainedMetadata: map[string]json.RawMessage{}}
			raw, _ := json.Marshal([]string{value})
			p.RetainedMetadata["links"] = raw
			if _, err := sourceLinks(p); err == nil {
				t.Fatal("unsafe URL accepted")
			}
		})
	}
	raw := []byte(`<form method="post" enctype="multipart/form-data"><input type="hidden" name="csrfmiddlewaretoken" value="12345678"><textarea name="resources">webpage https://example.test/one (JJ first  label)
webpage https://example.test/two (JJ &lt;script&gt; literal)</textarea><button name="submit">Save</button></form>`)
	rows, _, err := parseResources(raw, "/doc/slides-example/edit/resources/")
	if err != nil || len(rows) != 2 || rows[0].Description != "JJ first  label" || rows[1].Description != "JJ <script> literal" {
		t.Fatal("resource text changed", rows, err)
	}
	if !strings.Contains(resourceText(rows), "first  label") {
		t.Fatal("description whitespace lost")
	}
}
