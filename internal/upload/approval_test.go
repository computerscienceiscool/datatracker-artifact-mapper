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
	"sync/atomic"
	"testing"
)

const approvalName = "slides-990-jj-uploader-example"

type approvalState struct {
	gets, posts atomic.Int64
	mode        atomic.Value
	published   atomic.Bool
	requested   atomic.Value
}

func approvalHTML(mode string) string {
	warning := ""
	if mode == "revision" {
		warning = `<p class="alert alert-info">This is a proposed new revision of <a href="/doc/` + approvalName + `/">Existing</a></p>`
	}
	if mode == "collision" {
		warning = `<p class="alert alert-warning">Existing deck warning</p>`
	}
	extra := ""
	if mode == "scope" {
		extra = `<input name="sessions" type="checkbox" value="42" checked>`
	}
	if mode == "unknown" {
		extra = `<input name="new_field" value="x">`
	}
	if mode == "duplicate" {
		extra = `<input name="title" value="duplicate">`
	}
	token := fakeCSRF
	if mode == "csrf" {
		token = ""
	}
	requested := "Fri 15:00"
	if mode == "requested" {
		requested += ", Fri 16:00"
	}
	return warning + `<p class="alert alert-info">Fictional submitter proposed <a href="/meeting/990/slidesubmission/71/file">` + approvalName + `-ss71.pdf</a> for ` + requested + `.</p><form method="post" enctype="multipart/form-data"><input type="hidden" name="csrfmiddlewaretoken" value="` + token + `"><input type="text" name="title" value="` + html.EscapeString(title) + `">` + extra + `<button type="submit" name="approve" value="approve">Approve</button><button type="submit" name="disapprove" value="disapprove">Decline</button></form>`
}
func mockApproval(t *testing.T) (*httptest.Server, *approvalState) {
	t.Helper()
	s := &approvalState{}
	s.mode.Store("")
	s.requested.Store("")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		download := r.URL.Path == "/meeting/990/materials/"+approvalName+"-00.pdf"
		if download {
			if _, e := r.Cookie("sessionid"); e == nil {
				t.Error("public verification sent authentication cookie")
			}
			if s.mode.Load().(string) == "private-file" {
				http.Redirect(w, r, "/accounts/login/", 302)
				return
			}
			if s.mode.Load().(string) == "published-bytes" {
				fmt.Fprint(w, "wrong published file")
			} else {
				w.Write(pdf)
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
		if s.mode.Load().(string) == "login" {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		switch r.URL.Path {
		case "/api/v1/meeting/session/41/":
			fmt.Fprint(w, `{"id":41,"meeting":"/api/v1/meeting/meeting/2/","group":"/api/v1/group/group/3/"}`)
		case "/api/v1/meeting/meeting/2/":
			n := "990"
			if s.mode.Load().(string) == "meeting" {
				n = "991"
			}
			fmt.Fprintf(w, `{"number":%q}`, n)
		case "/api/v1/group/group/3/":
			fmt.Fprint(w, `{"acronym":"jj"}`)
		case "/api/v1/meeting/slidesubmission/71/":
			id, session, name, filename, resolved := "71", "/api/v1/meeting/session/41/", title, approvalName+"-ss71.pdf", "null"
			switch s.mode.Load().(string) {
			case "proposal":
				id = "72"
			case "session":
				session = "/api/v1/meeting/session/42/"
			case "proposal-title":
				name = "Other deck"
			case "filename":
				filename = "../not-slides-ss71.pdf"
			case "resolved":
				resolved = `"2026-12-20T10:00:00Z"`
			}
			fmt.Fprintf(w, `{"id":%s,"title":%q,"filename":%q,"session":%q,"resolved":%s}`, id, name, filename, session, resolved)
		case "/meeting/990/slidesubmission/71":
			if r.Method == "GET" {
				if s.published.Load() {
					state := "approved"
					if s.mode.Load().(string) == "not-approved" {
						state = "declined"
					}
					fmt.Fprintf(w, `<h1>These slides have already been %s</h1><a href="/doc/%s/">view slides</a>`, state, approvalName)
					return
				}
				if s.mode.Load().(string) == "participant" {
					fmt.Fprint(w, `<h1>Awaiting approval</h1>`)
					return
				}
				http.SetCookie(w, &http.Cookie{Name: "csrftoken", Value: fakeCookie, Path: "/"})
				raw := approvalHTML(s.mode.Load().(string))
				if requested := s.requested.Load().(string); requested != "" {
					raw = strings.ReplaceAll(raw, "Fri 15:00", requested)
				}
				fmt.Fprint(w, raw)
				return
			}
			s.posts.Add(1)
			if e := r.ParseMultipartForm(1024 * 1024); e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			if len(r.MultipartForm.Value) != 3 || len(r.MultipartForm.File) != 0 || r.FormValue("title") != title || r.FormValue("csrfmiddlewaretoken") != fakeCSRF || r.FormValue("approve") != "approve" {
				t.Error("incorrect publication POST fields")
			}
			c, e := r.Cookie("csrftoken")
			if e != nil || c.Value != fakeCookie {
				t.Error("missing CSRF cookie")
			}
			if r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" {
				t.Error("missing origin/referer")
			}
			switch s.mode.Load().(string) {
			case "forbidden":
				w.WriteHeader(403)
				fmt.Fprint(w, fakeCookie)
				return
			case "html-error":
				fmt.Fprint(w, fakeSession)
				return
			case "bad-redirect":
				http.Redirect(w, r, "https://example.org/", 302)
				return
			case "lost-response":
				h := w.(http.Hijacker)
				conn, _, _ := h.Hijack()
				conn.Close()
				return
			}
			s.published.Store(true)
			http.Redirect(w, r, "/meeting/990/session/jj", 302)
		case "/meeting/990/slidesubmission/71/file":
			if s.mode.Load().(string) == "staged-bytes" {
				fmt.Fprint(w, "different staged file")
			} else {
				w.Write(pdf)
			}
		case "/doc/" + approvalName + "/doc.json":
			if !s.published.Load() {
				if s.mode.Load().(string) == "existing" {
					fmt.Fprint(w, `{"name":"existing"}`)
				} else {
					w.WriteHeader(404)
				}
				return
			}
			rev := "00"
			if s.mode.Load().(string) == "race-revision" {
				rev = "01"
			}
			json.NewEncoder(w).Encode(map[string]any{"name": approvalName, "title": title, "rev": rev, "state": "Active", "group": map[string]string{"acronym": "jj"}})
		case "/api/v1/doc/document/" + approvalName + "/":
			rev, tit, group, typ := "00", title, "/api/v1/group/group/3/", "/api/v1/name/doctypename/slides/"
			switch s.mode.Load().(string) {
			case "race-revision":
				rev = "01"
			case "published-title":
				tit = "Different published title"
			case "published-group":
				group = "/api/v1/group/group/9/"
			case "published-type":
				typ = "/api/v1/name/doctypename/minutes/"
			}
			json.NewEncoder(w).Encode(slideIdentity{ID: "7", Name: approvalName, Title: tit, Rev: rev, Group: group, Type: typ})
		case "/api/v1/meeting/sessionpresentation/":
			if r.URL.Query().Get("document__name") != approvalName {
				t.Error("missing document association filter")
			}
			total, session := 1, "/api/v1/meeting/session/41/"
			if s.mode.Load().(string) == "extra-link" {
				total = 2
			}
			if s.mode.Load().(string) == "wrong-link" {
				session = "/api/v1/meeting/session/42/"
			}
			fmt.Fprintf(w, `{"meta":{"total_count":%d,"next":null},"objects":[{"document":"/api/v1/doc/document/%s/","session":%q,"rev":"00"}]}`, total, approvalName, session)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return server, s
}
func approvalFixture(t *testing.T, base string) ApprovalOptions {
	t.Helper()
	o, p := fixture(t, base)
	r := Result{SchemaVersion: 1, Classification: "proposal-pending", PlanPath: o.Plan, Target: p.Target, Title: title, ArtifactSHA256: p.Artifact.SHA256, PostAttempted: true, PostHTTPStatus: 302, ProposalURL: base + "/meeting/990/slidesubmission/71", ProposalID: "71", FileVerified: true}
	r.Target.VerifiedOnline = true
	if e := writeResult(filepath.Dir(o.Plan), r); e != nil {
		t.Fatal(e)
	}
	return ApprovalOptions{Plan: o.Plan, UploadResult: filepath.Join(filepath.Dir(o.Plan), "upload-result.json"), CookieJar: o.CookieJar, OutputDir: filepath.Join(filepath.Dir(filepath.Dir(o.Plan)), "approval"), Confirm: true}
}
func buildApproval(t *testing.T, o ApprovalOptions) ApprovalOptions {
	t.Helper()
	jp, mp, e := PlanApproval(o)
	if e != nil {
		t.Fatal(e)
	}
	if filepath.Base(jp) != "approval-plan.json" || filepath.Base(mp) != "approval-plan.md" {
		t.Fatal("wrong output names")
	}
	o.Plan = jp
	return o
}
func TestApprovalRoundTrip(t *testing.T) {
	server, s := mockApproval(t)
	o := buildApproval(t, approvalFixture(t, server.URL))
	if s.posts.Load() != 0 {
		t.Fatal("approval planning performed POST")
	}
	var a ApprovalPlan
	if e := jsonFile(o.Plan, &a); e != nil {
		t.Fatal(e)
	}
	if a.Snapshot.DocumentName != approvalName || a.Snapshot.RequestedLabel != "Fri 15:00" {
		t.Fatal("wrong planned scope")
	}
	r, e := Approve(o)
	if e != nil {
		t.Fatal(e)
	}
	if !r.Published || !r.PublicFileVerified || r.Classification != "published" || r.Revision != "00" || r.DocumentID != "7" || s.posts.Load() != 1 {
		t.Fatalf("incorrect publication result: %+v", r)
	}
	for _, stem := range []string{"approval-plan", "approval-result"} {
		for _, ext := range []string{"json", "md"} {
			p := filepath.Join(filepath.Dir(o.Plan), stem+"."+ext)
			assertRedacted(t, p)
			st, _ := os.Stat(p)
			if st.Mode().Perm() != 0600 {
				t.Fatal("nonprivate output")
			}
		}
	}
	_, e = Approve(o)
	if e == nil || s.posts.Load() != 1 {
		t.Fatal("repeated approval attempt permitted")
	}
}
func TestApprovalPreflightRefusals(t *testing.T) {
	for _, mode := range []string{"login", "participant", "meeting", "proposal", "session", "proposal-title", "filename", "resolved", "revision", "collision", "existing", "scope", "requested", "unknown", "duplicate", "csrf", "staged-bytes"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockApproval(t)
			o := approvalFixture(t, server.URL)
			s.mode.Store(mode)
			_, _, e := PlanApproval(o)
			if e == nil || s.posts.Load() != 0 {
				t.Fatal("unsafe approval plan accepted")
			}
		})
	}
}
func TestApprovalPlanAndReceiptTampering(t *testing.T) {
	for _, mode := range []string{"confirm", "source-review", "source-map", "receipt-title", "receipt-path", "receipt-hash", "snapshot", "operation", "duplicate", "unknown", "input-dir"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockApproval(t)
			o := buildApproval(t, approvalFixture(t, server.URL))
			before := s.gets.Load()
			var a ApprovalPlan
			if e := jsonFile(o.Plan, &a); e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "confirm":
				o.Confirm = false
			case "source-review":
				a.Source.Eligible = false
			case "source-map":
				a.Source.Mapping["title"] = "Wrong title"
			case "receipt-title":
				var r Result
				jsonFile(a.ReceiptPath, &r)
				r.Title = "Wrong receipt"
				b, _ := json.Marshal(r)
				os.WriteFile(a.ReceiptPath, b, 0600)
			case "receipt-path":
				a.ReceiptPath += "-missing"
			case "receipt-hash":
				a.ReceiptSHA256 = "wrong"
			case "snapshot":
				a.Snapshot.DocumentName = "slides-other"
			case "operation":
				a.Operation = "different"
			case "input-dir":
				o.Plan = filepath.Join(a.Source.ArtifactRoot, "approval-plan.json")
			}
			b, _ := json.Marshal(a)
			if mode == "duplicate" {
				b = bytes.Replace(b, []byte(`"schema_version":1`), []byte(`"schema_version":1,"schema_version":1`), 1)
			}
			if mode == "unknown" {
				b = append([]byte(`{"unexpected":true,`), b[1:]...)
			}
			os.WriteFile(o.Plan, b, 0600)
			_, e := Approve(o)
			if e == nil || s.posts.Load() != 0 {
				t.Fatal("tampered approval plan posted")
			}
			if mode != "snapshot" && s.gets.Load() != before {
				t.Fatal("invalid local inputs used network")
			}
		})
	}
}
func TestApprovalStaleScopeAndCollision(t *testing.T) {
	for _, mode := range []string{"existing", "resolved", "revision", "collision", "scope", "staged-bytes", "requested-label"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockApproval(t)
			o := buildApproval(t, approvalFixture(t, server.URL))
			if mode == "requested-label" {
				s.requested.Store("Fri 17:00")
			} else {
				s.mode.Store(mode)
			}
			_, e := Approve(o)
			if e == nil || s.posts.Load() != 0 {
				t.Fatal("changed target was approved")
			}
		})
	}
}
func TestApprovalUncertainOutcomes(t *testing.T) {
	for _, mode := range []string{"forbidden", "html-error", "bad-redirect", "lost-response", "not-approved", "race-revision", "published-title", "published-group", "published-type", "extra-link", "wrong-link", "published-bytes", "private-file"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockApproval(t)
			o := buildApproval(t, approvalFixture(t, server.URL))
			s.mode.Store(mode)
			r, e := Approve(o)
			if e == nil || !r.PostAttempted || r.Published || r.Classification != "outcome-unknown" || s.posts.Load() != 1 {
				t.Fatal("uncertain publication misclassified")
			}
			assertRedacted(t, filepath.Join(filepath.Dir(o.Plan), "approval-result.json"))
			_, e = Approve(o)
			if e == nil || s.posts.Load() != 1 {
				t.Fatal("uncertain publication retried")
			}
		})
	}
}
func TestApprovalReceiptValidationBeforeNetwork(t *testing.T) {
	for _, mode := range []string{"pending", "title", "hash", "id", "url", "target", "file-verified", "published", "revision", "status", "plan", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockApproval(t)
			o := approvalFixture(t, server.URL)
			var r Result
			jsonFile(o.UploadResult, &r)
			switch mode {
			case "pending":
				r.Classification = "outcome-unknown"
			case "title":
				r.Title = "Wrong"
			case "hash":
				r.ArtifactSHA256 = "wrong"
			case "id":
				r.ProposalID = "../71"
			case "url":
				r.ProposalURL = "https://example.org/"
			case "target":
				r.Target.Session = "42"
			case "file-verified":
				r.FileVerified = false
			case "published":
				r.Published = true
			case "revision":
				r.Revision = "00"
			case "status":
				r.PostHTTPStatus = 200
			case "plan":
				r.PlanPath += "-missing"
			}
			b, _ := json.Marshal(r)
			if mode == "duplicate" {
				b = bytes.Replace(b, []byte(`"schema_version":1`), []byte(`"schema_version":1,"schema_version":1`), 1)
			}
			os.WriteFile(o.UploadResult, b, 0600)
			_, _, e := PlanApproval(o)
			if e == nil || s.gets.Load() != 0 || s.posts.Load() != 0 {
				t.Fatal("invalid receipt used network")
			}
		})
	}
}
