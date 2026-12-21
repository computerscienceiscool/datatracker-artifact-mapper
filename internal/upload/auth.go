package upload

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

const loginRoute = "/accounts/login/"
const profileRoute = "/accounts/profile/"
const originMarker = "# dtmap origin: "

type AuthOptions struct {
	BaseURL, CookieJar, Username string
	Password                     []byte
}
type AuthResult struct {
	Authenticated bool   `json:"authenticated"`
	Origin        string `json:"origin"`
	CookieJar     string `json:"cookie_jar"`
	Message       string `json:"message"`
}

func DefaultCookieJar(origin string) (string, error) {
	base, e := planner.LocalOrigin(origin)
	if e != nil {
		return "", e
	}
	root, e := os.UserConfigDir()
	if e != nil || !filepath.IsAbs(root) {
		return "", errors.New("cannot locate an absolute user configuration directory")
	}
	h := sha256.Sum256([]byte(base))
	return filepath.Join(root, "dtmap", "sessions", hex.EncodeToString(h[:])+".cookies"), nil
}
func authTarget(origin, explicit string) (base, path string, defaults bool, err error) {
	base, err = planner.LocalOrigin(origin)
	if err != nil {
		return
	}
	path = explicit
	defaults = explicit == ""
	if defaults {
		path, err = DefaultCookieJar(base)
	}
	if err == nil {
		path, err = filepath.Abs(path)
	}
	if err != nil {
		err = errors.New("cannot resolve private session path")
	}
	return
}
func ownedSession(path, origin string) error {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 1024*1024 {
		return errors.New("saved session must be a private regular file")
	}
	f, e := os.Open(path)
	if e != nil {
		return errors.New("cannot read saved session")
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 1024*1024+1))
	if e != nil || len(raw) > 1024*1024 || !bytes.HasPrefix(raw, []byte("# Netscape HTTP Cookie File\n"+originMarker+origin+"\n")) {
		return errors.New("session file is not a dtmap login for this exact origin")
	}
	return nil
}

// SavedCookieJar selects only this origin's recognized private default login.
// Explicit --cookie-jar input retains the existing external-file workflow.
func SavedCookieJar(origin string) (string, error) {
	base, path, _, e := authTarget(origin, "")
	if e != nil {
		return "", e
	}
	if e = ownedSession(path, base); e != nil {
		return "", fmt.Errorf("no usable saved session; run dtmap login --datatracker-url %s", base)
	}
	return path, nil
}
func prepareAuthDir(path string, defaults bool) error {
	parent := filepath.Dir(path)
	if defaults {
		app := filepath.Dir(parent)
		if e := os.MkdirAll(filepath.Dir(app), 0700); e != nil {
			return errors.New("cannot create user configuration directory")
		}
		for _, dir := range []string{app, parent} {
			if e := os.Mkdir(dir, 0700); e != nil && !os.IsExist(e) {
				return errors.New("cannot create private dtmap session directory")
			}
			st, e := os.Lstat(dir)
			if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
				return errors.New("dtmap session directories must be private directories (0700)")
			}
		}
	} else {
		st, e := os.Stat(parent)
		if e != nil || !st.IsDir() {
			return errors.New("explicit cookie-jar parent must already exist")
		}
	}
	return nil
}

// ValidateLoginTarget rejects unsupported origins/unknown output collisions
// before a CLI asks for credentials. It creates no directory or file.
func ValidateLoginTarget(origin, path string) error {
	base, dest, _, e := authTarget(origin, path)
	if e != nil {
		return e
	}
	if _, e = os.Lstat(dest); e == nil {
		return ownedSession(dest, base)
	} else if !os.IsNotExist(e) {
		return errors.New("cannot inspect session output path")
	}
	return nil
}
func authResponse(client *http.Client, req *http.Request) ([]byte, http.Header, int, error) {
	resp, e := client.Do(req)
	if e != nil {
		return nil, nil, 0, errors.New("local authentication request failed")
	}
	defer resp.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 1024*1024+1))
	if e != nil || len(raw) > 1024*1024 {
		return nil, nil, resp.StatusCode, errors.New("authentication response is unreadable or too large")
	}
	return raw, resp.Header, resp.StatusCode, nil
}
func loginForm(raw []byte) (string, error) {
	doc, e := html.Parse(bytes.NewReader(raw))
	if e != nil {
		return "", errors.New("cannot parse Datatracker login form")
	}
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && strings.EqualFold(attr(n, "method"), "post") && (attr(n, "action") == "" || attr(n, "action") == loginRoute) && attr(n, "id") == "dt-login-form" {
			forms = append(forms, n)
		}
	})
	if len(forms) != 1 {
		return "", errors.New("supported Datatracker password-login form not found")
	}
	fields := map[string]*html.Node{}
	valid := true
	walk(forms[0], func(n *html.Node) {
		if n.Type != html.ElementNode || (n.Data != "input" && n.Data != "textarea" && n.Data != "select" && n.Data != "button") {
			return
		}
		name := attr(n, "name")
		if name == "" {
			return
		}
		if fields[name] != nil || (name != "username" && name != "password" && name != "csrfmiddlewaretoken" && name != "next") {
			valid = false
		}
		fields[name] = n
		for _, a := range n.Attr {
			if a.Key == "disabled" {
				valid = false
			}
		}
	})
	u, p, c := fields["username"], fields["password"], fields["csrfmiddlewaretoken"]
	if !valid || u == nil || p == nil || c == nil || u.Data != "input" || (attr(u, "type") != "text" && attr(u, "type") != "email") || p.Data != "input" || attr(p, "type") != "password" || c.Data != "input" || attr(c, "type") != "hidden" {
		return "", errors.New("unsupported login fields; interactive SSO/MFA flows are not implemented")
	}
	if n := fields["next"]; n != nil && (n.Data != "input" || attr(n, "type") != "hidden" || (attr(n, "value") != "" && attr(n, "value") != profileRoute)) {
		return "", errors.New("unexpected login redirect field")
	}
	token := attr(c, "value")
	if len(token) < 8 || len(token) > 1024 || strings.ContainsAny(token, "\r\n") {
		return "", errors.New("login CSRF token is missing or incompatible")
	}
	return token, nil
}

// cookieRecorder retains attributes which net/http/cookiejar intentionally
// omits from Cookies(). Only active, origin-matching root cookies are saved.
type cookieRecorder struct {
	jar    http.CookieJar
	meta   map[string]*http.Cookie
	origin *url.URL
}

func (j *cookieRecorder) Cookies(u *url.URL) []*http.Cookie { return j.jar.Cookies(u) }
func (j *cookieRecorder) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.jar.SetCookies(u, cookies)
	for _, c := range cookies {
		domain := strings.TrimPrefix(strings.ToLower(c.Domain), ".")
		if u.Hostname() != j.origin.Hostname() || (domain != "" && domain != strings.ToLower(j.origin.Hostname())) || c.Path != "/" {
			continue
		}
		copy := *c
		if c.MaxAge > 0 {
			copy.Expires = time.Now().Add(time.Duration(c.MaxAge) * time.Second)
		}
		j.meta[c.Name] = &copy
	}
}
func (j *cookieRecorder) serialize(origin string) ([]byte, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "# Netscape HTTP Cookie File\n%s%s\n# Private dtmap session; never share or commit this file.\n", originMarker, origin)
	var lines []string
	for _, c := range j.jar.Cookies(j.origin) {
		saved := j.meta[c.Name]
		if saved == nil || saved.Value != c.Value || saved.MaxAge < 0 || saved.Valid() != nil || (saved.Secure && j.origin.Scheme != "https") || (!saved.Expires.IsZero() && !saved.Expires.After(time.Now())) {
			continue
		}
		expiry := int64(0)
		if !saved.Expires.IsZero() {
			expiry = saved.Expires.Unix()
		}
		secure := "FALSE"
		if saved.Secure {
			secure = "TRUE"
		}
		host := j.origin.Hostname()
		if saved.HttpOnly {
			host = "#HttpOnly_" + host
		}
		lines = append(lines, fmt.Sprintf("%s\tFALSE\t/\t%s\t%d\t%s\t%s\n", host, secure, expiry, saved.Name, saved.Value))
	}
	if len(lines) == 0 {
		return nil, errors.New("login returned no persistable root session cookies")
	}
	sort.Strings(lines)
	for _, line := range lines {
		b.WriteString(line)
	}
	return []byte(b.String()), nil
}
func Login(o AuthOptions) (r AuthResult, err error) {
	base, path, defaults, e := authTarget(o.BaseURL, o.CookieJar)
	if e != nil {
		return r, e
	}
	if e = ValidateLoginTarget(base, path); e != nil {
		return r, e
	}
	username := strings.TrimSpace(o.Username)
	if username == "" || len(username) > 1024 || strings.IndexFunc(username, unicode.IsControl) >= 0 || len(o.Password) == 0 || len(o.Password) > 4096 || bytes.ContainsAny(o.Password, "\x00\r\n") {
		return r, errors.New("account and password are required; unsupported credential input")
	}
	u, _ := url.Parse(base)
	plain, _ := cookiejar.New(nil)
	jar := &cookieRecorder{plain, map[string]*http.Cookie{}, u}
	client, t := localClient(jar)
	defer t.CloseIdleConnections()
	get, _ := http.NewRequest("GET", base+loginRoute, nil)
	raw, _, status, e := authResponse(client, get)
	if e != nil {
		return r, e
	}
	if status != 200 {
		return r, errors.New("login page redirected or failed; unsupported authentication flow")
	}
	token, e := loginForm(raw)
	if e != nil {
		return r, e
	}
	values := url.Values{"username": {username}, "password": {string(o.Password)}, "csrfmiddlewaretoken": {token}, "next": {profileRoute}}
	request, _ := http.NewRequest("POST", base+loginRoute, strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", base)
	request.Header.Set("Referer", base+loginRoute)
	_, headers, status, e := authResponse(client, request)
	values.Set("password", "")
	if e != nil {
		return r, errors.New("login POST outcome was not confirmed; no session file saved")
	}
	location := headers.Get("Location")
	target, e := url.Parse(location)
	if e != nil {
		return r, errors.New("login redirect is incompatible")
	}
	target = u.ResolveReference(target)
	if (status != 302 && status != 303) || target.String() != base+profileRoute {
		return r, errors.New("login not confirmed; check account/password or unsupported login requirements")
	}
	encoded, e := jar.serialize(base)
	if e != nil {
		return r, e
	}
	defer clear(encoded)
	if e = prepareAuthDir(path, defaults); e != nil {
		return r, e
	}
	if e = ValidateLoginTarget(base, path); e != nil {
		return r, e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".dtmap-login-")
	if e != nil {
		return r, errors.New("cannot create private session file")
	}
	name := f.Name()
	defer os.Remove(name)
	_, we := f.Write(encoded)
	se := f.Sync()
	ce := f.Close()
	if we != nil || se != nil || ce != nil {
		return r, errors.New("cannot save private session candidate")
	}
	checked, e := AuthStatus(AuthOptions{BaseURL: base, CookieJar: name})
	if e != nil || !checked.Authenticated {
		return r, errors.New("saved-session verification failed; existing session was not replaced")
	}
	if e = ValidateLoginTarget(base, path); e != nil {
		return r, e
	}
	if e = os.Rename(name, path); e != nil {
		return r, errors.New("cannot finalize private login session")
	}
	return AuthResult{true, base, path, "Signed in. Commands for this Datatracker can use the saved session automatically."}, nil
}
func AuthStatus(o AuthOptions) (r AuthResult, err error) {
	base, path, defaults, e := authTarget(o.BaseURL, o.CookieJar)
	if e != nil {
		return r, e
	}
	r = AuthResult{false, base, path, "No usable saved login; run dtmap login for this origin."}
	if _, e = os.Lstat(path); os.IsNotExist(e) {
		return r, nil
	}
	if defaults {
		if e = ownedSession(path, base); e != nil {
			return r, e
		}
	}
	u, _ := url.Parse(base)
	jar, e := readCookies(path, u)
	if e != nil {
		return r, e
	}
	c, t := localClient(jar)
	defer t.CloseIdleConnections()
	req, _ := http.NewRequest("GET", base+profileRoute, nil)
	_, headers, status, e := authResponse(c, req)
	if e != nil {
		return r, e
	}
	if status == 200 && headers.Get("X-Datatracker-Is-Authenticated") == "yes" {
		r.Authenticated = true
		r.Message = "Saved session is signed in. Permissions are checked separately by each operation."
		return r, nil
	}
	if status == 302 || status == 303 || headers.Get("X-Datatracker-Is-Authenticated") == "no" {
		return r, nil
	}
	return r, errors.New("cannot verify saved login with the installed Datatracker authentication header")
}
