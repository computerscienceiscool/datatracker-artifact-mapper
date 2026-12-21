package upload

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const revisionName = "slides-990-jj-shared-example"
const unchangedAbstract = "JJ original slide abstract."

var originalPDF = []byte("%PDF-1.4\nJJ original revision fixture\n")

type revisionState struct {
	mode        atomic.Value
	published   atomic.Bool
	gets, posts atomic.Int64
}

func mockRevision(t *testing.T) (*httptest.Server, *revisionState) {
	t.Helper()
	s := &revisionState{}
	s.mode.Store("")
	list := func(w http.ResponseWriter, objects any, total int) {
		json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": total, "next": nil}, "objects": objects})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mode := s.mode.Load().(string)
		published := s.published.Load()
		rev := "00"
		if published || mode == "advanced" {
			rev = "01"
		}
		if published && mode == "unexpected-revision" {
			rev = "02"
		}
		abstract := unchangedAbstract
		if mode == "abstract-changed" {
			abstract = "Another editor's abstract"
		}
		if strings.HasPrefix(r.URL.Path, "/meeting/990/materials/") {
			if r.Method != "GET" {
				t.Error("unexpected file mutation")
				w.WriteHeader(405)
				return
			}
			anonymous := false
			if _, e := r.Cookie("sessionid"); e != nil {
				anonymous = true
			}
			filename := strings.TrimPrefix(r.URL.Path, "/meeting/990/materials/")
			switch filename {
			case revisionName + "-00.pdf":
				if published && mode == "old-missing" {
					w.WriteHeader(404)
					return
				}
				if published && mode == "old-private" && anonymous {
					http.Redirect(w, r, "/accounts/login/", 302)
					return
				}
				if mode == "old-drift" || (published && mode == "old-corrupt") {
					fmt.Fprint(w, "wrong historical bytes")
					return
				}
				if mode == "identical" {
					w.Write(pdf)
				} else {
					w.Write(originalPDF)
				}
			case revisionName + "-01.pdf", revisionName + "-02.pdf":
				if !published && mode != "advanced" {
					w.WriteHeader(404)
					return
				}
				if published && mode == "new-private" && anonymous {
					http.Redirect(w, r, "/accounts/login/", 302)
					return
				}
				if mode == "new-corrupt" {
					fmt.Fprint(w, "wrong revised bytes")
				} else {
					w.Write(pdf)
				}
			default:
				t.Errorf("unexpected material filename %s", filename)
				w.WriteHeader(404)
			}
			return
		}
		c, e := r.Cookie("sessionid")
		if e != nil || c.Value != fakeSession {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		if r.Method == "GET" {
			s.gets.Add(1)
		}
		if mode == "login" {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		switch r.URL.Path {
		case "/api/v1/meeting/session/":
			id := r.URL.Query().Get("id")
			if id != "41" && id != "42" && id != "43" {
				t.Error("invalid session query")
			}
			group, meeting, name := "/api/v1/group/group/3/", "/api/v1/meeting/meeting/2/", "JJ owner session"
			if id != "41" {
				group = "/api/v1/group/group/4/"
				name = "JJ recipient session"
			}
			if mode == "cross-meeting" && id == "42" {
				meeting = "/api/v1/meeting/meeting/9/"
			}
			if mode == "session-renamed" && id == "42" {
				name = "Renamed recipient"
			}
			list(w, []map[string]any{{"id": json.Number(id), "group": group, "meeting": meeting, "name": name}}, 1)
		case "/api/v1/meeting/meeting/2/":
			number := "990"
			if mode == "meeting" {
				number = "991"
			}
			fmt.Fprintf(w, `{"number":%q}`, number)
		case "/api/v1/group/group/3/":
			fmt.Fprint(w, `{"acronym":"jj"}`)
		case "/api/v1/group/group/4/":
			fmt.Fprint(w, `{"acronym":"peer"}`)
		case "/api/v1/doc/document/":
			if r.URL.Query().Get("name") != revisionName {
				t.Error("missing explicit document query")
			}
			typ, group, tit, filename := "/api/v1/name/doctypename/slides/", "/api/v1/group/group/3/", title, revisionName+"-"+rev+".pdf"
			switch mode {
			case "type":
				typ = "/api/v1/name/doctypename/minutes/"
			case "owner":
				group = "/api/v1/group/group/4/"
			case "title":
				tit = "Other deck"
			case "filename":
				filename = "../other.pdf"
			}
			list(w, []map[string]any{{"id": 7, "name": revisionName, "title": tit, "rev": rev, "type": typ, "group": group, "abstract": abstract, "uploaded_filename": filename}}, 1)
		case "/doc/" + revisionName + "/doc.json":
			state := "Active"
			if mode == "inactive" {
				state = "Deleted"
			}
			freshRev := rev
			if mode == "fresh-disagree" {
				freshRev = "09"
			}
			json.NewEncoder(w).Encode(map[string]any{"name": revisionName, "title": title, "rev": freshRev, "abstract": abstract, "state": state, "group": map[string]string{"acronym": "jj"}})
		case "/api/v1/meeting/sessionpresentation/":
			if r.URL.Query().Get("document__name") != revisionName {
				t.Error("incorrect association query")
			}
			rows := []map[string]any{{"id": 12, "document": "/api/v1/doc/document/" + revisionName + "/", "session": "/api/v1/meeting/session/42/", "rev": rev, "order": 2}, {"id": 11, "document": "/api/v1/doc/document/" + revisionName + "/", "session": "/api/v1/meeting/session/41/", "rev": rev, "order": 1}}
			if mode == "stale-link" || (published && mode == "link-not-updated") {
				rows[0]["rev"] = "99"
			}
			if mode == "order" {
				rows[0]["order"] = 8
			}
			if mode == "duplicate-link" {
				rows[0]["id"] = 11
			}
			if mode == "missing-owner" {
				rows = rows[:1]
			}
			if mode == "extra-link" || (published && mode == "extra-after") {
				rows = append(rows, map[string]any{"id": 13, "document": "/api/v1/doc/document/" + revisionName + "/", "session": "/api/v1/meeting/session/43/", "rev": rev, "order": 3})
			}
			if mode == "page" {
				fmt.Fprint(w, `{"meta":{"total_count":3,"next":"/next/"},"objects":[]}`)
				return
			}
			list(w, rows, len(rows))
		case "/api/v1/meeting/schedulingevent/":
			if mode == "missing-history-shape" {
				fmt.Fprint(w, `{}`)
				return
			}
			if mode == "null-history-objects" {
				fmt.Fprint(w, `{"meta":{"total_count":0,"next":null},"objects":null}`)
				return
			}
			id := r.URL.Query().Get("session")
			if mode == "deleted" && id == "42" {
				list(w, []map[string]any{{"id": 1, "time": "2026-12-20T10:00:00Z", "status": "/api/v1/name/sessionstatusname/deleted/", "session": "/api/v1/meeting/session/42/"}}, 1)
			} else {
				list(w, []any{}, 0)
			}
		case "/meeting/990/session/41/slides/" + revisionName:
			if r.Method == "GET" {
				http.SetCookie(w, &http.Cookie{Name: "csrftoken", Value: fakeCookie, Path: "/"})
				approved := `<input type="checkbox" name="approved" checked>`
				if mode == "participant" {
					approved = ""
				}
				token := fakeCSRF
				if mode == "csrf" {
					token = ""
				}
				extra := ""
				if mode == "scope" {
					extra = `<input name="apply_to_sessions" type="checkbox" value="43">`
				}
				if mode == "unknown" {
					extra = `<input name="unexpected" value="x">`
				}
				fmt.Fprint(w, `<form method="post" enctype="multipart/form-data"><input type="hidden" name="csrfmiddlewaretoken" value="`+token+`"><input type="text" name="title" value="`+html.EscapeString(title)+`"><input name="file" type="file">`+approved+extra+`<button>Upload</button></form>`)
				return
			}
			s.posts.Add(1)
			if e := r.ParseMultipartForm(1024 * 1024); e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			if len(r.MultipartForm.Value) != 3 || len(r.MultipartForm.File) != 1 || r.FormValue("title") != title || r.FormValue("approved") != "on" || r.FormValue("csrfmiddlewaretoken") != fakeCSRF {
				t.Error("incorrect revision fields")
			}
			f, h, e := r.FormFile("file")
			if e != nil {
				t.Error(e)
			} else {
				data, _ := io.ReadAll(f)
				f.Close()
				if h.Filename != "revision.pdf" || !bytes.Equal(data, pdf) {
					t.Error("incorrect replacement file")
				}
			}
			c, e := r.Cookie("csrftoken")
			if e != nil || c.Value != fakeCookie {
				t.Error("missing CSRF cookie")
			}
			if r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" {
				t.Error("missing origin/referer")
			}
			switch mode {
			case "forbidden":
				w.WriteHeader(403)
				fmt.Fprint(w, fakeSession)
				return
			case "html-error":
				fmt.Fprint(w, fakeCSRF)
				return
			case "redirect":
				http.Redirect(w, r, "https://example.org/", 302)
				return
			case "lost-response":
				conn, _, _ := w.(http.Hijacker).Hijack()
				conn.Close()
				return
			}
			s.published.Store(true)
			http.Redirect(w, r, "/meeting/990/session/jj", 302)
		default:
			t.Errorf("unexpected revision request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return server, s
}
func revisionFixture(t *testing.T, base string) RevisionOptions {
	t.Helper()
	o, _ := fixture(t, base)
	return RevisionOptions{Plan: o.Plan, Document: revisionName, CookieJar: o.CookieJar, OutputDir: filepath.Join(filepath.Dir(filepath.Dir(o.Plan)), "revision"), Confirm: true}
}
func buildRevision(t *testing.T, o RevisionOptions) RevisionOptions {
	t.Helper()
	jp, mp, e := PlanRevision(o)
	if e != nil {
		t.Fatal(e)
	}
	if filepath.Base(jp) != "revision-plan.json" || filepath.Base(mp) != "revision-plan.md" {
		t.Fatal("incorrect revision output")
	}
	o.Plan = jp
	return o
}
func TestRevisionRoundTrip(t *testing.T) {
	server, s := mockRevision(t)
	o := buildRevision(t, revisionFixture(t, server.URL))
	if s.posts.Load() != 0 {
		t.Fatal("planning posted")
	}
	var a RevisionPlan
	if e := jsonFile(o.Plan, &a); e != nil {
		t.Fatal(e)
	}
	if a.NextRevision != "01" || len(a.Snapshot.Links) != 2 || a.Snapshot.Links[0].SessionID != "41" || a.Snapshot.Links[1].Group != "peer" {
		t.Fatal("plan omitted or reordered affected sessions")
	}
	r, e := Revise(o)
	if e != nil {
		t.Fatal(e)
	}
	if !r.Verified || !r.OldFileVerified || !r.NewFileVerified || r.Classification != "revision-published" || r.ObservedRevision != "01" || s.posts.Load() != 1 {
		t.Fatalf("incorrect revision result: %+v", r)
	}
	for _, stem := range []string{"revision-plan", "revision-result"} {
		for _, ext := range []string{"json", "md"} {
			path := filepath.Join(filepath.Dir(o.Plan), stem+"."+ext)
			assertRedacted(t, path)
			st, _ := os.Stat(path)
			if st.Mode().Perm() != 0600 {
				t.Fatal("nonprivate revision report")
			}
		}
	}
	_, e = Revise(o)
	if e == nil || s.posts.Load() != 1 {
		t.Fatal("repeated revision attempted")
	}
}
func TestRevisionPreflightRefusals(t *testing.T) {
	for _, mode := range []string{"login", "meeting", "type", "owner", "title", "filename", "inactive", "fresh-disagree", "cross-meeting", "stale-link", "duplicate-link", "missing-owner", "page", "deleted", "participant", "csrf", "scope", "unknown", "identical", "missing-history-shape", "null-history-objects"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockRevision(t)
			o := revisionFixture(t, server.URL)
			s.mode.Store(mode)
			_, _, e := PlanRevision(o)
			if e == nil || s.posts.Load() != 0 {
				t.Fatal("unsafe revision plan accepted")
			}
		})
	}
}
func TestRevisionChangedSnapshots(t *testing.T) {
	for _, mode := range []string{"advanced", "old-drift", "abstract-changed", "order", "extra-link", "session-renamed", "cross-meeting", "deleted", "participant", "scope"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockRevision(t)
			o := buildRevision(t, revisionFixture(t, server.URL))
			s.mode.Store(mode)
			_, e := Revise(o)
			if e == nil || s.posts.Load() != 0 {
				t.Fatal("changed revision state posted")
			}
		})
	}
}
func TestRevisionTamperedPlans(t *testing.T) {
	for _, mode := range []string{"confirm", "review", "mapping", "next", "snapshot", "operation", "duplicate", "unknown", "input-dir", "source-file"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockRevision(t)
			o := buildRevision(t, revisionFixture(t, server.URL))
			before := s.gets.Load()
			var a RevisionPlan
			jsonFile(o.Plan, &a)
			switch mode {
			case "confirm":
				o.Confirm = false
			case "review":
				a.Source.Eligible = false
			case "mapping":
				a.Source.Mapping["title"] = "Wrong"
			case "next":
				a.NextRevision = "02"
			case "snapshot":
				a.Snapshot.Links[0].Order = 99
			case "operation":
				a.Operation = "other"
			case "input-dir":
				o.Plan = filepath.Join(a.Source.ArtifactRoot, "revision-plan.json")
			case "source-file":
				os.WriteFile(a.Source.Artifact.Path, []byte("changed local file"), 0600)
			}
			b, _ := json.Marshal(a)
			if mode == "duplicate" {
				b = bytes.Replace(b, []byte(`"schema_version":1`), []byte(`"schema_version":1,"schema_version":1`), 1)
			}
			if mode == "unknown" {
				b = append([]byte(`{"unexpected":true,`), b[1:]...)
			}
			os.WriteFile(o.Plan, b, 0600)
			_, e := Revise(o)
			if e == nil || s.posts.Load() != 0 {
				t.Fatal("invalid revision plan posted")
			}
			if mode != "snapshot" && s.gets.Load() != before {
				t.Fatal("invalid local revision inputs used network")
			}
		})
	}
}
func TestRevisionUncertainOutcomes(t *testing.T) {
	for _, mode := range []string{"forbidden", "html-error", "redirect", "lost-response", "unexpected-revision", "link-not-updated", "extra-after", "new-corrupt", "new-private", "old-missing", "old-private", "old-corrupt"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockRevision(t)
			o := buildRevision(t, revisionFixture(t, server.URL))
			s.mode.Store(mode)
			r, e := Revise(o)
			if e == nil || !r.PostAttempted || r.Verified || r.Classification != "outcome-unknown" || s.posts.Load() != 1 {
				t.Fatal("uncertain revision misclassified")
			}
			assertRedacted(t, filepath.Join(filepath.Dir(o.Plan), "revision-result.json"))
			_, e = Revise(o)
			if e == nil || s.posts.Load() != 1 {
				t.Fatal("uncertain revision retried")
			}
		})
	}
}
func TestRevisionNumbers(t *testing.T) {
	for _, v := range []struct{ old, next string }{{"00", "01"}, {"09", "10"}, {"99", "100"}, {"999998", "999999"}} {
		got, e := followingRevision(v.old)
		if e != nil || got != v.next {
			t.Fatal("incorrect next revision")
		}
	}
	for _, bad := range []string{"", "0", "000", "-1", "x", "999999", "999999999999999999999"} {
		if _, e := followingRevision(bad); e == nil {
			t.Fatal("unsupported revision accepted")
		}
	}
}
