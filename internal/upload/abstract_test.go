package upload

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const abstractName = "slides-990-jj-example"
const abstractOld = "JJ previous abstract.\nLine two & <literal>."
const abstractNext = "Fictional reviewed test summary."

type abstractState struct {
	posts, gets int
	old, mode   string
	rev         string
}

func mockAbstract(t *testing.T) (*httptest.Server, *abstractState) {
	t.Helper()
	state := &abstractState{old: abstractOld, rev: "00"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, e := r.Cookie("sessionid")
		if e != nil || c.Value != fakeSession {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		if r.Method == "GET" {
			state.gets++
		}
		if state.mode == "login" {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		switch r.URL.Path {
		case "/api/v1/meeting/session/41/":
			fmt.Fprint(w, `{"id":41,"meeting":"/api/v1/meeting/meeting/2/","group":"/api/v1/group/group/3/"}`)
		case "/api/v1/meeting/meeting/2/":
			n := "990"
			if state.mode == "meeting" {
				n = "991"
			}
			fmt.Fprintf(w, `{"number":%q}`, n)
		case "/api/v1/group/group/3/":
			fmt.Fprint(w, `{"acronym":"jj"}`)
		case "/doc/" + abstractName + "/doc.json":
			rev := state.rev
			if state.mode == "stale-cache" {
				rev = "01"
			}
			json.NewEncoder(w).Encode(map[string]any{"name": abstractName, "title": title, "rev": rev, "abstract": state.old, "group": map[string]string{"acronym": "jj"}})
		case "/api/v1/doc/document/" + abstractName + "/":
			name, group, typ, tit := abstractName, "/api/v1/group/group/3/", "/api/v1/name/doctypename/slides/", title
			switch state.mode {
			case "name":
				name = "slides-other"
			case "group":
				group = "/api/v1/group/group/9/"
			case "type":
				typ = "/api/v1/name/doctypename/minutes/"
			case "title":
				tit = "Other deck"
			}
			json.NewEncoder(w).Encode(slideIdentity{ID: "7", Name: name, Title: tit, Rev: state.rev, Group: group, Type: typ})
		case "/api/v1/meeting/sessionpresentation/":
			if r.URL.Query().Get("session") != "41" || r.URL.Query().Get("document__name") != abstractName {
				t.Error("incorrect association filter")
			}
			if state.mode == "association" {
				fmt.Fprint(w, `{"meta":{"total_count":0,"next":null},"objects":[]}`)
				return
			}
			fmt.Fprintf(w, `{"meta":{"total_count":1,"next":null},"objects":[{"document":"/api/v1/doc/document/%s/","session":"/api/v1/meeting/session/41/","rev":%q}]}`, abstractName, state.rev)
		case "/meeting/990/materials/" + abstractName + "-" + state.rev + ".pdf":
			if state.mode == "bytes" {
				fmt.Fprint(w, "wrong PDF")
			} else {
				w.Write(pdf)
			}
		case "/doc/" + abstractName + "/material/abstract/":
			if r.Method == "GET" {
				http.SetCookie(w, &http.Cookie{Name: "csrftoken", Value: fakeCookie, Path: "/"})
				csrf := `<input type="hidden" name="csrfmiddlewaretoken" value="` + fakeCSRF + `">`
				extra := ""
				if state.mode == "csrf" {
					csrf = ""
				}
				if state.mode == "shape" {
					extra = `<input name="title" value="unexpected">`
				}
				fmt.Fprint(w, `<form method="post" enctype="multipart/form-data">`+csrf+extra+`<textarea name="abstract">`+html.EscapeString(state.old)+`</textarea><button>Save</button></form>`)
				return
			}
			state.posts++
			if e := r.ParseMultipartForm(1024 * 1024); e != nil {
				t.Error(e)
			}
			if len(r.MultipartForm.Value) != 2 || len(r.MultipartForm.File) != 0 || r.FormValue("abstract") != abstractNext || r.FormValue("csrfmiddlewaretoken") != fakeCSRF {
				t.Error("wrong abstract POST fields")
			}
			c, e := r.Cookie("csrftoken")
			if e != nil || c.Value != fakeCookie {
				t.Error("missing CSRF cookie")
			}
			if r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" {
				t.Error("missing origin/referer")
			}
			switch state.mode {
			case "forbidden":
				w.WriteHeader(403)
				fmt.Fprint(w, fakeCookie)
				return
			case "error":
				fmt.Fprint(w, fakeCSRF)
				return
			case "redirect":
				http.Redirect(w, r, "https://example.org/", 302)
				return
			case "not-saved":
			default:
				state.old = abstractNext
			}
			http.Redirect(w, r, "/doc/"+abstractName+"/", 302)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return server, state
}
func abstractFixture(t *testing.T, base string) AbstractOptions {
	t.Helper()
	o, _ := fixture(t, base)
	return AbstractOptions{Plan: o.Plan, CookieJar: o.CookieJar, Document: abstractName, OutputDir: filepath.Join(filepath.Dir(filepath.Dir(o.Plan)), "abstract-plan"), Confirm: true}
}
func buildAbstractFixture(t *testing.T, o AbstractOptions) AbstractOptions {
	t.Helper()
	jp, mp, e := PlanAbstract(o)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasSuffix(jp, "abstract-plan.json") || !strings.HasSuffix(mp, "abstract-plan.md") {
		t.Fatal("wrong plan output")
	}
	o.Plan = jp
	return o
}
func TestAbstractRoundTrip(t *testing.T) {
	server, s := mockAbstract(t)
	o := abstractFixture(t, server.URL)
	o = buildAbstractFixture(t, o)
	if s.posts != 0 {
		t.Fatal("planning sent POST")
	}
	var p AbstractPlan
	if e := jsonFile(o.Plan, &p); e != nil {
		t.Fatal(e)
	}
	if p.OldAbstract != abstractOld || p.NewAbstract != abstractNext || p.Document.Name != abstractName {
		t.Fatal("incorrect before/after plan")
	}
	r, e := UpdateAbstract(o)
	if e != nil {
		t.Fatal(e)
	}
	if r.Classification != "abstract-updated" || !r.Verified || r.Revision != "00" || s.posts != 1 {
		t.Fatalf("unexpected result: %+v", r)
	}
	for _, stem := range []string{"abstract-plan", "abstract-result"} {
		for _, ext := range []string{"json", "md"} {
			path := filepath.Join(filepath.Dir(o.Plan), stem+"."+ext)
			assertRedacted(t, path)
			st, _ := os.Stat(path)
			if st.Mode().Perm() != 0600 {
				t.Fatal("nonprivate result")
			}
		}
	}
	_, e = UpdateAbstract(o)
	if e == nil || s.posts != 1 {
		t.Fatal("repeated abstract attempt permitted")
	}
}
func jsonFile(path string, v any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func TestAbstractPreflightRefusals(t *testing.T) {
	for _, mode := range []string{"login", "meeting", "name", "group", "type", "title", "association", "bytes", "csrf", "shape", "stale-cache"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAbstract(t)
			o := abstractFixture(t, server.URL)
			s.mode = mode
			_, _, e := PlanAbstract(o)
			if e == nil || s.posts != 0 {
				t.Fatal("unsafe plan accepted")
			}
		})
	}
}
func TestAbstractStaleAndTamperedPlans(t *testing.T) {
	for _, mode := range []string{"old", "revision", "summary", "source", "duplicate", "unknown", "confirm", "input-dir"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAbstract(t)
			o := buildAbstractFixture(t, abstractFixture(t, server.URL))
			before := s.gets
			var p AbstractPlan
			if e := jsonFile(o.Plan, &p); e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "old":
				s.old = "Another editor's later change"
			case "revision":
				s.rev = "01"
			case "summary":
				p.NewAbstract = "Tampered summary"
			case "source":
				p.Source.RetainedMetadata["summary_status"] = json.RawMessage(`"ai-generated-unreviewed"`)
			case "confirm":
				o.Confirm = false
			case "input-dir":
				o.Plan = filepath.Join(p.Source.ArtifactRoot, "abstract-plan.json")
			}
			b, _ := json.Marshal(p)
			if mode == "duplicate" {
				b = bytes.Replace(b, []byte(`"schema_version":1`), []byte(`"schema_version":1,"schema_version":1`), 1)
			}
			if mode == "unknown" {
				b = append([]byte(`{"unexpected":true,`), b[1:]...)
			}
			os.WriteFile(o.Plan, b, 0600)
			_, e := UpdateAbstract(o)
			if e == nil || s.posts != 0 {
				t.Fatal("changed or invalid plan submitted")
			}
			if (mode == "summary" || mode == "source" || mode == "duplicate" || mode == "unknown" || mode == "confirm") && s.gets != before {
				t.Fatal("invalid local plan used network")
			}
		})
	}
}
func TestAbstractUncertainPost(t *testing.T) {
	for _, mode := range []string{"forbidden", "error", "redirect", "not-saved"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAbstract(t)
			o := buildAbstractFixture(t, abstractFixture(t, server.URL))
			s.mode = mode
			r, e := UpdateAbstract(o)
			if e == nil || !r.PostAttempted || r.Classification != "outcome-unknown" || s.posts != 1 {
				t.Fatal("uncertain POST misclassified")
			}
			b, e := os.ReadFile(filepath.Join(filepath.Dir(o.Plan), "abstract-result.json"))
			if e != nil || !bytes.Contains(b, []byte("outcome-unknown")) {
				t.Fatal("missing uncertainty receipt")
			}
			assertRedacted(t, filepath.Join(filepath.Dir(o.Plan), "abstract-result.json"))
			_, e = UpdateAbstract(o)
			if e == nil || s.posts != 1 {
				t.Fatal("automatic retry allowed")
			}
		})
	}
}
func TestAbstractSummaryAndFormValidation(t *testing.T) {
	server, s := mockAbstract(t)
	o := abstractFixture(t, server.URL)
	var p map[string]any
	if e := jsonFile(o.Plan, &p); e != nil {
		t.Fatal(e)
	}
	// Rebuilding a plan is necessary when a source changes; a mutated plan fails.
	p["eligible_for_upload"] = false
	b, _ := json.Marshal(p)
	os.WriteFile(o.Plan, b, 0600)
	if _, _, e := PlanAbstract(o); e == nil || s.gets != 0 {
		t.Fatal("unreviewed source accepted")
	}
	for _, raw := range []string{
		`<form method="post" enctype="multipart/form-data"><textarea name="abstract">x</textarea></form>`,
		`<form method="post" enctype="multipart/form-data"><input type="hidden" name="csrfmiddlewaretoken" value="12345678"><textarea name="abstract">x</textarea><textarea name="abstract">y</textarea></form>`,
	} {
		if _, _, e := parseAbstractForm([]byte(raw), "/expected"); e == nil {
			t.Fatal("invalid form accepted")
		}
	}
}
