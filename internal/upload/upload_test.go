package upload

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

const fakeSession = "TEST_SESSION_PRIVATE"
const fakeCSRF = "TEST_CSRF_PRIVATE"
const fakeCookie = "TEST_COOKIE_PRIVATE"
const title = "JJ Uploader Example"

var pdf = []byte("%PDF-1.4\nJJ harmless upload fixture\n")

type state struct {
	requests, posts int
	accepted        bool
}

func mock(t *testing.T, mode string) (*httptest.Server, *state) {
	t.Helper()
	s := &state{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests++
		cookie, err := r.Cookie("sessionid")
		if err != nil || cookie.Value != fakeSession {
			http.Redirect(w, r, "/accounts/login/", 302)
			return
		}
		switch r.URL.Path {
		case "/api/v1/meeting/session/41/":
			fmt.Fprint(w, `{"id":41,"meeting":"/api/v1/meeting/meeting/2/","group":"/api/v1/group/group/3/"}`)
		case "/api/v1/meeting/meeting/2/":
			if mode == "mismatch" {
				fmt.Fprint(w, `{"number":"991"}`)
			} else {
				fmt.Fprint(w, `{"number":"990"}`)
			}
		case "/api/v1/group/group/3/":
			fmt.Fprint(w, `{"acronym":"jj"}`)
		case "/meeting/990/session/jj":
			fmt.Fprint(w, `<html><div class="proposedslidelist">`)
			if s.accepted {
				fmt.Fprintf(w, `<a href="/meeting/990/slidesubmission/71">%s (today)</a>`, title)
			}
			fmt.Fprint(w, `</div></html>`)
		case "/meeting/990/session/41/slides":
			if r.Method == "GET" {
				if mode == "login" {
					http.Redirect(w, r, "/accounts/login/", 302)
					return
				}
				http.SetCookie(w, &http.Cookie{Name: "csrftoken", Value: fakeCookie, Path: "/"})
				field := `<input name="title"><input type="file" name="file">`
				if mode == "unsupported" {
					field += `<input name="new_required_field" required>`
				}
				token := fmt.Sprintf(`<input type="hidden" name="csrfmiddlewaretoken" value="%s">`, fakeCSRF)
				if mode == "missing-csrf" {
					token = ""
				}
				fmt.Fprint(w, `<form method="post" enctype="multipart/form-data">`+field+token+`<input type="checkbox" name="approved" checked><button>Upload</button></form>`)
				return
			}
			s.posts++
			if err := r.ParseMultipartForm(1024 * 1024); err != nil {
				t.Error("invalid multipart")
				w.WriteHeader(400)
				return
			}
			if r.FormValue("title") != title || r.FormValue("csrfmiddlewaretoken") != fakeCSRF {
				t.Error("wrong title or CSRF field")
			}
			for key := range r.MultipartForm.Value {
				if key != "title" && key != "csrfmiddlewaretoken" {
					t.Errorf("unexpected posted field %q", key)
				}
			}
			if len(r.MultipartForm.File) != 1 || r.FormValue("approved") != "" {
				t.Error("expanded scope or approval")
			}
			c, err := r.Cookie("csrftoken")
			if err != nil || c.Value != fakeCookie {
				t.Error("GET cookie was not retained")
			}
			file, _, err := r.FormFile("file")
			if err != nil {
				t.Error("missing file")
			} else {
				data, _ := io.ReadAll(file)
				file.Close()
				if !bytes.Equal(data, pdf) {
					t.Error("file bytes differ")
				}
			}
			if r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" {
				t.Error("missing origin/referer")
			}
			if mode == "csrf-error" {
				w.WriteHeader(403)
				fmt.Fprint(w, fakeSession+fakeCSRF+fakeCookie)
				return
			}
			if mode == "html-error" {
				fmt.Fprint(w, "error form "+fakeSession)
				return
			}
			if mode == "wrong-redirect" {
				http.Redirect(w, r, "/accounts/login/", 302)
				return
			}
			s.accepted = true
			http.Redirect(w, r, "/meeting/990/session/jj", 302)
		case "/meeting/990/slidesubmission/71":
			gotTitle := title
			if mode == "wrong-title" {
				gotTitle += " (other)"
			}
			fmt.Fprintf(w, `<input name="title" value="%s"><a href="/meeting/990/slidesubmission/71/file">File</a><button name="approve">Approve</button>`, gotTitle)
		case "/meeting/990/slidesubmission/71/file":
			if mode == "wrong-bytes" {
				fmt.Fprint(w, "different bytes")
				return
			}
			w.Header().Set("Content-Type", "application/pdf")
			w.Write(pdf)
		default:
			t.Errorf("unexpected request path %q", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return server, s
}
func fixture(t *testing.T, base string) (Options, planner.Plan) {
	t.Helper()
	root := t.TempDir()
	inputs := filepath.Join(root, "input")
	os.Mkdir(inputs, 0700)
	os.WriteFile(filepath.Join(inputs, "deck.pdf"), pdf, 0600)
	sum := sha256.Sum256(pdf)
	m := map[string]any{"title": title, "summary": "Fictional reviewed test summary.", "summary_status": "human-approved", "artifacts": map[string]string{"pdf": "deck.pdf"}, "artifact_sha256": map[string]string{"pdf": hex.EncodeToString(sum[:])}}
	raw, _ := json.Marshal(m)
	manifest := filepath.Join(inputs, "presentation.json")
	os.WriteFile(manifest, raw, 0600)
	p, err := planner.Build(planner.Options{Manifest: manifest, Kind: "slides", Meeting: "990", Session: "41", BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	planPath, _, err := planner.WriteFiles(p, filepath.Join(root, "plan"))
	if err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(root, "cookies.txt")
	os.WriteFile(jar, []byte("# Netscape HTTP Cookie File\n#HttpOnly_127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t"+fakeSession+"\n"), 0600)
	return Options{Plan: planPath, CookieJar: jar, Confirm: true}, p
}
func assertRedacted(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{fakeSession, fakeCSRF, fakeCookie} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("result exposed private auth data")
		}
	}
}
func TestProposalRoundTripAndRepeatGuard(t *testing.T) {
	server, s := mock(t, "")
	o, _ := fixture(t, server.URL)
	r, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Target.VerifiedOnline || r.Classification != "proposal-pending" || r.ProposalID != "71" || !r.FileVerified || r.Published || r.Revision != "" || s.posts != 1 {
		t.Fatalf("unexpected proposal result: %+v", r)
	}
	for _, name := range []string{"upload-result.json", "upload-result.md"} {
		path := filepath.Join(filepath.Dir(o.Plan), name)
		assertRedacted(t, path)
		st, _ := os.Stat(path)
		if st.Mode().Perm() != 0600 {
			t.Fatal("result file is not private")
		}
	}
	before := s.requests
	if _, err := Run(o); err == nil {
		t.Fatal("repeat attempt accepted")
	}
	if s.requests != before || s.posts != 1 {
		t.Fatal("repeat attempt contacted server")
	}
}
func TestPreflightRefusalsNeverPost(t *testing.T) {
	for _, mode := range []string{"mismatch", "login", "unsupported", "missing-csrf"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mock(t, mode)
			o, _ := fixture(t, server.URL)
			_, err := Run(o)
			if err == nil {
				t.Fatal("incompatible server accepted")
			}
			if s.posts != 0 {
				t.Fatal("preflight failure posted")
			}
			if strings.Contains(err.Error(), fakeSession) {
				t.Fatal("failure leaked secret")
			}
		})
	}
}
func TestUncertainOutcomesAreRecordedAndNeverRetried(t *testing.T) {
	for _, mode := range []string{"csrf-error", "html-error", "wrong-redirect", "wrong-bytes", "wrong-title"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mock(t, mode)
			o, _ := fixture(t, server.URL)
			r, err := Run(o)
			if err == nil || !r.PostAttempted || s.posts != 1 {
				t.Fatal("uncertain POST was reported as successful")
			}
			var recorded Result
			raw, e := os.ReadFile(filepath.Join(filepath.Dir(o.Plan), "upload-result.json"))
			if e != nil || json.Unmarshal(raw, &recorded) != nil || recorded.Classification != "outcome-unknown" {
				t.Fatal("missing durable uncertainty result")
			}
			assertRedacted(t, filepath.Join(filepath.Dir(o.Plan), "upload-result.json"))
			assertRedacted(t, filepath.Join(filepath.Dir(o.Plan), "upload-result.md"))
			n := s.requests
			Run(o)
			if s.requests != n || s.posts != 1 {
				t.Fatal("uncertain outcome retried")
			}
		})
	}
}
func TestLocalInputGatesPrecedeAllNetwork(t *testing.T) {
	for _, mode := range []string{"no-confirm", "bad-cookie-permissions", "changed-file", "tampered-title", "tampered-eligible", "remote-origin", "changed-manifest", "duplicate-plan"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mock(t, "")
			o, p := fixture(t, server.URL)
			switch mode {
			case "no-confirm":
				o.Confirm = false
			case "bad-cookie-permissions":
				os.Chmod(o.CookieJar, 0644)
			case "changed-file":
				os.WriteFile(p.Artifact.Path, []byte("different"), 0600)
			case "tampered-title":
				p.Mapping["title"] = "Other"
				raw, _ := planner.JSON(p)
				os.WriteFile(o.Plan, raw, 0600)
			case "tampered-eligible":
				var m map[string]any
				raw, _ := os.ReadFile(p.Manifest)
				json.Unmarshal(raw, &m)
				m["summary_status"] = "ai-generated-unreviewed"
				raw, _ = json.Marshal(m)
				os.WriteFile(p.Manifest, raw, 0600)
				p.Eligible = true
				p.Blockers = []string{}
				raw, _ = planner.JSON(p)
				os.WriteFile(o.Plan, raw, 0600)
			case "remote-origin":
				p.Target.BaseURL = "https://datatracker.ietf.org"
				raw, _ := planner.JSON(p)
				os.WriteFile(o.Plan, raw, 0600)
			case "changed-manifest":
				os.WriteFile(p.Manifest, []byte(`{}`), 0600)
			case "duplicate-plan":
				raw, _ := os.ReadFile(o.Plan)
				raw = append([]byte(`{"schema_version":1,`), raw[1:]...)
				os.WriteFile(o.Plan, raw, 0600)
			}
			if _, err := Run(o); err == nil {
				t.Fatal("invalid upload accepted")
			}
			if s.requests != 0 {
				t.Fatal("invalid local inputs contacted server")
			}
		})
	}
}
func TestLegacyPlanCapabilityFlagDoesNotBypassOrBlockRevalidation(t *testing.T) {
	server, _ := mock(t, "")
	o, p := fixture(t, server.URL)
	p.ToolVersion = "0.1.0-plan-only"
	p.UploadImplemented = false
	p.Warnings = []string{"Old explanatory warning."}
	raw, _ := planner.JSON(p)
	os.WriteFile(o.Plan, raw, 0600)
	if _, err := Run(o); err != nil {
		t.Fatal(err)
	}
}

func TestCookieJarValidation(t *testing.T) {
	base, _ := url.Parse("http://127.0.0.1:8000")
	cases := []struct {
		name, line string
		ok         bool
	}{
		{"session", "127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\tTEST_ONLY", true},
		{"expired", "127.0.0.1\tFALSE\t/\tFALSE\t1\tsessionid\tTEST_ONLY", false},
		{"secure-over-http", "127.0.0.1\tFALSE\t/\tTRUE\t0\tsessionid\tTEST_ONLY", false},
		{"malformed-flags", "127.0.0.1\tFALSE\t/\ttrue\t0\tsessionid\tTEST_ONLY", false},
		{"negative-expiry", "127.0.0.1\tFALSE\t/\tFALSE\t-1\tsessionid\tTEST_ONLY", false},
		{"different-host", "example.invalid\tFALSE\t/\tFALSE\t0\tsessionid\tTEST_ONLY", false},
		{"wrong-format", "sessionid=TEST_ONLY", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cookies.txt")
			os.WriteFile(path, []byte(c.line+"\n"), 0600)
			_, err := readCookies(path, base)
			if (err == nil) != c.ok {
				t.Fatalf("cookie accepted=%t expected=%t", err == nil, c.ok)
			}
		})
	}
}

func TestParticipantProposalDetail(t *testing.T) {
	for _, mode := range []string{"pending", "wrong-title", "approved", "missing-file"} {
		t.Run(mode, func(t *testing.T) {
			got, status, file := title, "Awaiting approval by the chairs.", `<a href="/meeting/990/slidesubmission/71/file">file</a>`
			if mode == "wrong-title" {
				got = "Other"
			}
			if mode == "approved" {
				status = "Approved"
			}
			if mode == "missing-file" {
				file = ""
			}
			page := fmt.Sprintf(`<dl><dt>Title</dt><dd>%s</dd><dt>Status</dt><dd>%s</dd></dl>%s`, got, status, file)
			if accepted := proposalDetail([]byte(page), "/meeting/990/slidesubmission/71", title); accepted != (mode == "pending") {
				t.Fatalf("participant result accepted=%t", accepted)
			}
		})
	}
}
