package upload

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const fakeLoginPassword = "JJ-FICTIONAL-PASSWORD-84!p"
const fakeLoginAccount = "jj-fictional@example.invalid"

type authState struct {
	mode                  atomic.Value
	gets, posts, profiles atomic.Int64
	session               atomic.Value
}

func mockAuth(t *testing.T) (*httptest.Server, *authState) {
	t.Helper()
	s := &authState{}
	s.mode.Store("")
	s.session.Store("")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mode := s.mode.Load().(string)
		switch r.URL.Path {
		case loginRoute:
			if r.Method == "GET" {
				s.gets.Add(1)
				if mode == "page-redirect" {
					http.Redirect(w, r, "https://example.org/", 302)
					return
				}
				http.SetCookie(w, &http.Cookie{Name: "csrftoken", Value: fakeCookie, Path: "/"})
				extra := ""
				if mode == "mfa" {
					extra = `<input name="otp" type="text">`
				}
				if mode == "duplicate" {
					extra = `<input name="password" type="password">`
				}
				token := fakeCSRF
				if mode == "no-csrf" {
					token = ""
				}
				fmt.Fprint(w, `<form id="dt-login-form" method="post"><input name="username" type="text"><input name="password" type="password"><input name="csrfmiddlewaretoken" type="hidden" value="`+token+`">`+extra+`<button>Sign in</button></form>`)
				return
			}
			n := s.posts.Add(1)
			r.ParseForm()
			if len(r.PostForm) != 4 || r.FormValue("username") != fakeLoginAccount || r.FormValue("password") != fakeLoginPassword || r.FormValue("csrfmiddlewaretoken") != fakeCSRF || r.FormValue("next") != profileRoute {
				t.Error("incorrect normal-login fields")
			}
			c, e := r.Cookie("csrftoken")
			if e != nil || c.Value != fakeCookie {
				t.Error("missing login CSRF cookie")
			}
			if r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" {
				t.Error("missing login origin/referer")
			}
			if mode == "rejected" {
				fmt.Fprint(w, fakeLoginPassword+fakeSession)
				return
			}
			if mode == "post-forbidden" {
				w.WriteHeader(403)
				fmt.Fprint(w, fakeLoginPassword)
				return
			}
			if mode != "no-session" {
				value := fmt.Sprintf("%s-%d", fakeSession, n)
				s.session.Store(value)
				cookie := &http.Cookie{Name: "sessionid", Value: value, Path: "/", HttpOnly: true, MaxAge: 3600}
				if mode == "secure-http" {
					cookie.Secure = true
				}
				if mode == "nonroot" {
					cookie.Path = "/accounts/"
				}
				if mode == "expired" {
					cookie.MaxAge = -1
				}
				if mode == "foreign-domain" {
					cookie.Domain = "example.org"
				}
				http.SetCookie(w, cookie)
			}
			http.SetCookie(w, &http.Cookie{Name: "csrftoken", Value: fakeCookie + "-rotated", Path: "/", Expires: time.Now().Add(time.Hour)})
			if mode == "bad-redirect" {
				http.Redirect(w, r, "https://example.org/", 302)
			} else {
				http.Redirect(w, r, profileRoute, 302)
			}
		case profileRoute:
			s.profiles.Add(1)
			c, e := r.Cookie("sessionid")
			if e != nil || c.Value != s.session.Load().(string) || mode == "logged-out" {
				http.Redirect(w, r, loginRoute+"?next="+profileRoute, 302)
				return
			}
			if mode != "missing-header" {
				w.Header().Set("X-Datatracker-Is-Authenticated", "yes")
			}
			fmt.Fprint(w, "Fictional profile "+fakeLoginPassword)
		default:
			t.Errorf("unexpected auth path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return server, s
}
func authFixture(t *testing.T, base string) AuthOptions {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return AuthOptions{BaseURL: base, Username: fakeLoginAccount, Password: []byte(fakeLoginPassword)}
}
func TestLoginSavedStatusAndRenewal(t *testing.T) {
	server, s := mockAuth(t)
	o := authFixture(t, server.URL)
	before, e := AuthStatus(o)
	if e != nil || before.Authenticated || s.gets.Load() != 0 {
		t.Fatal("missing login used network")
	}
	r, e := Login(o)
	if e != nil {
		t.Fatal(e)
	}
	if !r.Authenticated || s.posts.Load() != 1 || s.profiles.Load() != 1 {
		t.Fatal("login was not verified through saved cookies")
	}
	st, e := os.Stat(r.CookieJar)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("session not private")
	}
	parent, _ := os.Stat(filepath.Dir(r.CookieJar))
	if parent.Mode().Perm() != 0700 {
		t.Fatal("session directory not private")
	}
	raw, _ := os.ReadFile(r.CookieJar)
	if bytes.Contains(raw, []byte(fakeLoginPassword)) || bytes.Contains(raw, []byte(fakeLoginAccount)) || !bytes.Contains(raw, []byte("#HttpOnly_127.0.0.1")) {
		t.Fatal("bad persistent session content")
	}
	selected, e := SavedCookieJar(server.URL)
	if e != nil || selected != r.CookieJar {
		t.Fatal("default login not selected")
	}
	status, e := AuthStatus(AuthOptions{BaseURL: server.URL})
	if e != nil || !status.Authenticated {
		t.Fatal("saved auth check failed")
	}
	out, _ := json.Marshal(status)
	if bytes.Contains(out, []byte(fakeSession)) || bytes.Contains(out, []byte(fakeLoginPassword)) {
		t.Fatal("status exposed credentials")
	}
	second, e := Login(o)
	if e != nil || second.CookieJar != r.CookieJar || s.posts.Load() != 2 {
		t.Fatal("login renewal failed")
	}
	updated, _ := os.ReadFile(second.CookieJar)
	if bytes.Equal(raw, updated) {
		t.Fatal("renewal did not replace session")
	}
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(r.CookieJar), ".dtmap-login-*"))
	if len(matches) != 0 {
		t.Fatal("temporary session candidates remain")
	}
	s.mode.Store("logged-out")
	status, e = AuthStatus(AuthOptions{BaseURL: server.URL})
	if e != nil || status.Authenticated {
		t.Fatal("expired server login reported valid")
	}
}
func TestLoginFailuresDoNotStoreSecrets(t *testing.T) {
	for _, mode := range []string{"page-redirect", "mfa", "duplicate", "no-csrf", "rejected", "post-forbidden", "no-session", "secure-http", "nonroot", "expired", "foreign-domain", "bad-redirect", "missing-header"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAuth(t)
			o := authFixture(t, server.URL)
			s.mode.Store(mode)
			_, e := Login(o)
			if e == nil {
				t.Fatal("unsupported/failed login accepted")
			}
			if strings.Contains(e.Error(), fakeLoginPassword) || strings.Contains(e.Error(), fakeSession) {
				t.Fatal("auth error exposed credentials")
			}
			path, _ := DefaultCookieJar(server.URL)
			if _, e := os.Stat(path); !os.IsNotExist(e) {
				t.Fatal("failed login saved a session")
			}
			if mode == "page-redirect" || mode == "mfa" || mode == "duplicate" || mode == "no-csrf" {
				if s.posts.Load() != 0 {
					t.Fatal("unsupported login posted password")
				}
			}
			matches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".dtmap-login-*"))
			if len(matches) != 0 {
				t.Fatal("failed login left a candidate file")
			}
		})
	}
}
func TestFailedRenewalPreservesOldFile(t *testing.T) {
	server, s := mockAuth(t)
	o := authFixture(t, server.URL)
	r, e := Login(o)
	if e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(r.CookieJar)
	for _, mode := range []string{"rejected", "missing-header"} {
		s.mode.Store(mode)
		if _, e = Login(o); e == nil {
			t.Fatal("renewal unexpectedly passed")
		}
		after, _ := os.ReadFile(r.CookieJar)
		if !bytes.Equal(before, after) {
			t.Fatal("failed renewal replaced saved cookies")
		}
	}
}
func TestLoginLocalAndFilesystemGuards(t *testing.T) {
	for _, mode := range []string{"remote", "credentials-url", "account", "password", "unknown-file", "public-file", "symlink", "public-directory"} {
		t.Run(mode, func(t *testing.T) {
			server, s := mockAuth(t)
			o := authFixture(t, server.URL)
			switch mode {
			case "remote":
				o.BaseURL = "https://example.org"
			case "credentials-url":
				o.BaseURL = "http://secret:password@localhost:8000"
			case "account":
				o.Username = ""
			case "password":
				o.Password = nil
			case "unknown-file", "public-file", "symlink":
				o.CookieJar = filepath.Join(t.TempDir(), "auth.cookies")
				os.WriteFile(o.CookieJar, []byte("existing private material"), 0600)
				if mode == "public-file" {
					os.Chmod(o.CookieJar, 0644)
				}
				if mode == "symlink" {
					target := o.CookieJar
					o.CookieJar += "-link"
					os.Symlink(target, o.CookieJar)
				}
			case "public-directory":
				root := os.Getenv("XDG_CONFIG_HOME")
				os.Mkdir(filepath.Join(root, "dtmap"), 0755)
			}
			_, e := Login(o)
			if e == nil {
				t.Fatal("unsafe target accepted")
			}
			if mode != "public-directory" && s.gets.Load() != 0 {
				t.Fatal("invalid local auth options used network")
			}
		})
	}
}
func TestLoginOriginsAndOverrides(t *testing.T) {
	server, _ := mockAuth(t)
	o := authFixture(t, server.URL)
	r, e := Login(o)
	if e != nil {
		t.Fatal(e)
	}
	other := strings.Replace(server.URL, "127.0.0.1", "localhost", 1)
	a, _ := DefaultCookieJar(server.URL)
	b, _ := DefaultCookieJar(other)
	if a == b {
		t.Fatal("distinct tool origins share a default file")
	}
	if _, e = SavedCookieJar(other); e == nil {
		t.Fatal("another origin reused login")
	}
	s, e := AuthStatus(AuthOptions{BaseURL: server.URL, CookieJar: r.CookieJar})
	if e != nil || !s.Authenticated {
		t.Fatal("explicit private cookie override failed")
	}
	raw, _ := os.ReadFile(r.CookieJar)
	raw = bytes.Replace(raw, []byte(originMarker+server.URL), []byte(originMarker+other), 1)
	os.WriteFile(r.CookieJar, raw, 0600)
	if _, e = SavedCookieJar(server.URL); e == nil {
		t.Fatal("wrong-origin marker accepted")
	}
}
