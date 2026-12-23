package upload

import (
	"encoding/json"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

type attributionState struct {
	mode    string
	authors []AuthorEntry
	posts   int
	actor   string
}

func mockAttribution(t *testing.T) (*httptest.Server, *attributionState) {
	t.Helper()
	server, _ := mockAbstract(t)
	original := server.Config.Handler
	s := &attributionState{actor: "secretary", authors: []AuthorEntry{}}
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, e := r.Cookie("sessionid"); e != nil || cookie.Value != fakeSession {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		switch r.URL.Path {
		case profileRoute:
			fmt.Fprintf(w, `<div class="row"><label>User name</label><div><p class="form-control-plaintext">%s</p></div></div><input name="name" value="JJ Operator">`, stdhtml.EscapeString(s.actor))
		case "/api/v1/person/person/":
			if r.URL.Query().Get("name") != "JJ Operator" {
				t.Error("not an exact current account name lookup")
			}
			count := 1
			if s.mode == "ambiguous" {
				count = 2
			}
			fmt.Fprintf(w, `{"meta":{"total_count":%d,"next":null},"objects":[{"id":101,"name":"JJ Operator"}]}`, count)
		case "/api/v1/person/person/101/":
			fmt.Fprint(w, `{"id":101,"name":"JJ Operator"}`)
		case "/api/v1/person/person/202/":
			id := 202
			if s.mode == "wrong-person" {
				id = 999
			}
			fmt.Fprintf(w, `{"id":%d,"name":"Original Presenter"}`, id)
		case "/api/v1/person/person/303/":
			fmt.Fprint(w, `{"id":303,"name":"Second Presenter"}`)
		case authorRoute(abstractName):
			if s.mode == "forbidden" {
				w.WriteHeader(403)
				return
			}
			if r.Method == "GET" {
				http.SetCookie(w, &http.Cookie{Name: "csrftoken", Value: fakeCookie, Path: "/"})
				fmt.Fprint(w, `<form id="authors-form" method="post" enctype="multipart/form-data"><input type="hidden" name="csrfmiddlewaretoken" value="`+fakeCSRF+`"><input name="basis">`)
				for k, v := range map[string]string{"TOTAL_FORMS": strconv.Itoa(len(s.authors)), "INITIAL_FORMS": strconv.Itoa(len(s.authors)), "MIN_NUM_FORMS": "0", "MAX_NUM_FORMS": "1000"} {
					fmt.Fprintf(w, `<input name="author-%s" value="%s">`, k, v)
				}
				for i, a := range s.authors {
					pre, _ := json.Marshal([]map[string]any{{"id": a.Person, "text": "Existing", "selected": true}})
					fmt.Fprintf(w, `<select name="author-%d-person" class="select2-field" data-max-entries="1" data-pre="%s" multiple></select>`, i, stdhtml.EscapeString(string(pre)))
					fmt.Fprintf(w, `<select name="author-%d-email"><option selected value="%s">Existing</option></select>`, i, stdhtml.EscapeString(a.Email))
					for k, v := range map[string]string{"affiliation": a.Affiliation, "country": a.Country, "ORDER": strconv.Itoa(i + 1)} {
						fmt.Fprintf(w, `<input name="author-%d-%s" value="%s">`, i, k, stdhtml.EscapeString(v))
					}
					fmt.Fprintf(w, `<input type="checkbox" name="author-%d-DELETE">`, i)
				}
				if s.mode == "shape" {
					fmt.Fprint(w, `<input name="unexpected" value="field">`)
				}
				fmt.Fprint(w, `<div id="empty-author-form"><select name="author-__prefix__-person"></select></div><button>Submit</button></form>`)
				return
			}
			s.posts++
			if err := r.ParseMultipartForm(1024 * 1024); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if r.FormValue("csrfmiddlewaretoken") != fakeCSRF || r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" {
				t.Error("missing CSRF/origin/referer")
			}
			if r.FormValue("actor") != "" || r.FormValue("submitter") != "" {
				t.Error("actor spoofing field submitted")
			}
			if s.mode == "post-forbidden" {
				w.WriteHeader(403)
				return
			}
			n, _ := strconv.Atoi(r.FormValue("author-TOTAL_FORMS"))
			if s.mode != "not-saved" {
				s.authors = []AuthorEntry{}
				for i := 0; i < n; i++ {
					prefix := fmt.Sprintf("author-%d-", i)
					s.authors = append(s.authors, AuthorEntry{r.FormValue(prefix + "person"), r.FormValue(prefix + "email"), r.FormValue(prefix + "affiliation"), r.FormValue(prefix + "country")})
				}
			}
			if s.mode == "bad-redirect" {
				http.Redirect(w, r, "https://example.test/", 302)
				return
			}
			http.Redirect(w, r, "/doc/"+abstractName+"/", 302)
		default:
			original.ServeHTTP(w, r)
		}
	})
	return server, s
}

func attributionFixture(t *testing.T, base string) AttributionOptions {
	t.Helper()
	o, _ := fixture(t, base)
	return AttributionOptions{Plan: o.Plan, CookieJar: o.CookieJar, Document: abstractName, OutputDir: filepath.Join(filepath.Dir(filepath.Dir(o.Plan)), "author-plan"), Confirm: true}
}
func planAttribution(t *testing.T, o AttributionOptions) AttributionOptions {
	t.Helper()
	path, _, e := PlanAttribution(o)
	if e != nil {
		t.Fatal(e)
	}
	o.Plan = path
	return o
}

func TestAttributionDefaultAndOnBehalf(t *testing.T) {
	for _, override := range []bool{false, true} {
		t.Run(strconv.FormatBool(override), func(t *testing.T) {
			server, s := mockAttribution(t)
			o := attributionFixture(t, server.URL)
			if override {
				o.OnBehalfOf = []string{"202"}
			}
			o = planAttribution(t, o)
			if s.posts != 0 {
				t.Fatal("planning mutated server")
			}
			var p AttributionPlan
			if jsonFile(o.Plan, &p) != nil {
				t.Fatal("invalid plan")
			}
			want := "101"
			if override {
				want = "202"
			}
			if p.Selected[0].ID != want || p.Actor.Account != "secretary" || len(p.After) != 1 {
				t.Fatal("incorrect attribution default or override")
			}
			r, e := UpdateAttribution(o)
			if e != nil {
				t.Fatal(e)
			}
			if !r.Verified || r.Classification != "attribution-updated" || s.posts != 1 || s.authors[0].Person != want || r.Actor.Account != "secretary" {
				t.Fatal("incorrect saved author/actor")
			}
			for _, stem := range []string{"attribution-plan", "attribution-result"} {
				for _, ext := range []string{"json", "md"} {
					path := filepath.Join(filepath.Dir(o.Plan), stem+"."+ext)
					assertRedacted(t, path)
					st, _ := os.Stat(path)
					if st.Mode().Perm() != 0600 {
						t.Fatal("non-private attribution output")
					}
				}
			}
			if _, e = UpdateAttribution(o); e == nil || s.posts != 1 {
				t.Fatal("repeat submitted")
			}
		})
	}
}

func TestAttributionPreservesExistingAuthors(t *testing.T) {
	server, s := mockAttribution(t)
	old := AuthorEntry{"303", "existing@example.test", "Example & Partners", "US"}
	s.authors = []AuthorEntry{old}
	o := attributionFixture(t, server.URL)
	o.OnBehalfOf = []string{"202"}
	o = planAttribution(t, o)
	if _, e := UpdateAttribution(o); e != nil {
		t.Fatal(e)
	}
	if len(s.authors) != 2 || s.authors[0] != old || s.authors[1].Person != "202" {
		t.Fatal("existing credit changed")
	}
}

func TestAttributionPlanningRefusals(t *testing.T) {
	for _, mode := range []string{"ambiguous", "wrong-person", "forbidden", "shape"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAttribution(t)
			o := attributionFixture(t, server.URL)
			s.mode = mode
			if mode == "wrong-person" {
				o.OnBehalfOf = []string{"202"}
			}
			if _, _, e := PlanAttribution(o); e == nil || s.posts != 0 {
				t.Fatal("invalid attribution planning accepted")
			}
			if _, e := os.Stat(o.OutputDir); !os.IsNotExist(e) {
				t.Fatal("failed preflight created output")
			}
		})
	}
}

func TestAttributionChangedPlanAndActorRefused(t *testing.T) {
	for _, mode := range []string{"actor", "authors", "selected", "after", "source", "confirmation"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAttribution(t)
			o := attributionFixture(t, server.URL)
			o = planAttribution(t, o)
			var p AttributionPlan
			if jsonFile(o.Plan, &p) != nil {
				t.Fatal("plan")
			}
			switch mode {
			case "actor":
				s.actor = "other-account"
			case "authors":
				s.authors = []AuthorEntry{{Person: "303"}}
			case "selected":
				p.Selected[0].ID = "202"
			case "after":
				p.After[0].Person = "202"
			case "source":
				p.Source.Mapping["title"] = "Changed title"
			case "confirmation":
				o.Confirm = false
			}
			b, _ := json.Marshal(p)
			if os.WriteFile(o.Plan, b, 0600) != nil {
				t.Fatal("write plan")
			}
			if _, e := UpdateAttribution(o); e == nil || s.posts != 0 {
				t.Fatal("changed attribution submitted")
			}
		})
	}
}

func TestAttributionUncertainPOST(t *testing.T) {
	for _, mode := range []string{"post-forbidden", "not-saved", "bad-redirect"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAttribution(t)
			o := planAttribution(t, attributionFixture(t, server.URL))
			s.mode = mode
			r, e := UpdateAttribution(o)
			if e == nil || !r.PostAttempted || r.Verified || r.Classification != "outcome-unknown" || s.posts != 1 {
				t.Fatal("uncertain mutation reported successful")
			}
			if _, e = UpdateAttribution(o); e == nil || s.posts != 1 {
				t.Fatal("uncertain mutation repeated")
			}
		})
	}
}

func TestAttributionSourceCreditPreserved(t *testing.T) {
	server, _ := mockAttribution(t)
	o := attributionFixture(t, server.URL)
	var source planner.Plan
	if jsonFile(o.Plan, &source) != nil {
		t.Fatal("source plan")
	}
	var manifest map[string]any
	if jsonFile(source.Manifest, &manifest) != nil {
		t.Fatal("manifest")
	}
	manifest["presenters"] = []string{"Original Presenter"}
	raw, _ := json.Marshal(manifest)
	os.WriteFile(source.Manifest, raw, 0600)
	p, e := planner.Build(planner.Options{Manifest: source.Manifest, ArtifactDir: source.ArtifactRoot, Kind: "slides", Meeting: source.Target.Meeting, Session: source.Target.Session, BaseURL: source.Target.BaseURL})
	if e != nil {
		t.Fatal(e)
	}
	raw, _ = planner.JSON(p)
	os.WriteFile(o.Plan, raw, 0600)
	if _, _, e = PlanAttribution(o); e == nil || !strings.Contains(e.Error(), "source presenter differs") {
		t.Fatal("default overwrote explicit source credit")
	}
	o.OnBehalfOf = []string{"202"}
	o = planAttribution(t, o)
	if _, e = UpdateAttribution(o); e != nil {
		t.Fatal(e)
	}
	after, _ := os.ReadFile(source.Manifest)
	if string(after) != string(rawManifest(t, manifest)) {
		t.Fatal("source metadata modified")
	}
}

func rawManifest(t *testing.T, manifest map[string]any) []byte {
	t.Helper()
	b, e := json.Marshal(manifest)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestAttributionBadSelections(t *testing.T) {
	for _, ids := range [][]string{{"0"}, {"../202"}, {"202", "202"}} {
		t.Run(strings.Join(ids, "-"), func(t *testing.T) {
			server, s := mockAttribution(t)
			o := attributionFixture(t, server.URL)
			o.OnBehalfOf = ids
			if _, _, e := PlanAttribution(o); e == nil || s.posts != 0 {
				t.Fatal("invalid selection accepted")
			}
		})
	}
}

func TestAttributionCombinedAuthorLimitBeforeMutation(t *testing.T) {
	server, state := mockAttribution(t)
	for index := 0; index < 50; index++ {
		state.authors = append(state.authors, AuthorEntry{Person: strconv.Itoa(1000 + index)})
	}
	options := attributionFixture(t, server.URL)
	if _, _, err := PlanAttribution(options); err == nil || state.posts != 0 {
		t.Fatal("unsupported combined author count reached mutation")
	}
}
