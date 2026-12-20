// Package upload submits reviewed slides as pending proposals through the
// authenticated local Django form. It never approves or publishes a document.
package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

type Options struct {
	Plan, CookieJar string
	Confirm         bool
}
type Result struct {
	SchemaVersion  int            `json:"schema_version"`
	Classification string         `json:"classification"`
	PlanPath       string         `json:"plan_path"`
	Target         planner.Target `json:"target"`
	Title          string         `json:"title"`
	ArtifactSHA256 string         `json:"artifact_sha256"`
	PostAttempted  bool           `json:"post_attempted"`
	PostHTTPStatus int            `json:"post_http_status,omitempty"`
	ProposalURL    string         `json:"proposal_url,omitempty"`
	ProposalID     string         `json:"proposal_id,omitempty"`
	FileVerified   bool           `json:"file_verified"`
	Published      bool           `json:"published"`
	Revision       string         `json:"revision"`
	Message        string         `json:"message"`
}
type Failure struct {
	Message   string
	Attempted bool
}

func (e *Failure) Error() string { return e.Message }
func failed(message string, attempted bool) error {
	return &Failure{Message: message, Attempted: attempted}
}

var numericURI = regexp.MustCompile(`^/api/v1/(meeting/meeting|group/group)/[1-9][0-9]*/$`)
var acronym = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func Run(o Options) (result Result, err error) {
	if !o.Confirm || o.Plan == "" || o.CookieJar == "" {
		return result, failed("upload requires --plan, --cookie-jar, and --confirm-upload", false)
	}
	p, err := planner.ReadPlan(o.Plan)
	if err != nil {
		return result, failed("cannot read a valid tool-generated plan", false)
	}
	p, err = planner.Revalidate(p)
	if err != nil {
		return result, failed(err.Error(), false)
	}
	path, err := filepath.Abs(o.Plan)
	if err != nil {
		return result, failed("cannot resolve plan path", false)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return result, failed("cannot resolve plan path", false)
	}
	dir := filepath.Dir(path)
	rel, err := filepath.Rel(p.ArtifactRoot, dir)
	if err != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return result, failed("result directory must be outside artifact inputs", false)
	}
	for _, name := range []string{"upload-result.json", "upload-result.md"} {
		if _, e := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(e) {
			return result, failed("an upload result already exists; do not retry automatically", false)
		}
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".upload-in-progress"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, failed("another attempt exists; inspect it before retrying", false)
	}
	lock.Close()
	defer os.Remove(filepath.Join(dir, ".upload-in-progress"))
	result = Result{SchemaVersion: 1, Classification: "preflight", PlanPath: path, Target: p.Target, Title: p.Mapping["title"], ArtifactSHA256: p.Artifact.SHA256, Message: "No POST attempted."}
	defer func() {
		if result.PostAttempted {
			if err != nil {
				result.Classification = "outcome-unknown"
				result.Message = "A POST was attempted but could not be verified. Inspect the server; do not retry automatically."
			}
			if e := writeResult(dir, result); e != nil {
				err = failed("POST attempted; could not finalize result files. Inspect the server before any retry", true)
			}
		}
	}()
	// Freeze the selected bytes before contacting the server, closing the file-swap window.
	if p.Artifact.Bytes > 64*1024*1024 {
		return result, failed("this uploader accepts files up to 64 MiB", false)
	}
	f, e := os.Open(p.Artifact.Path)
	if e != nil {
		return result, failed("cannot read selected artifact", false)
	}
	body, e := io.ReadAll(io.LimitReader(f, 64*1024*1024+1))
	f.Close()
	digest := sha256.Sum256(body)
	if e != nil || int64(len(body)) != p.Artifact.Bytes || hex.EncodeToString(digest[:]) != p.Artifact.SHA256 {
		return result, failed("selected artifact changed before upload", false)
	}
	base, _ := url.Parse(p.Target.BaseURL)
	jar, e := readCookies(o.CookieJar, base)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true, ForceAttemptHTTP2: false, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 15 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, errors.New("invalid local endpoint")
		}
		ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
		if e != nil || len(ips) == 0 {
			return nil, errors.New("local target did not resolve")
		}
		for _, ip := range ips {
			if !ip.IP.IsLoopback() {
				return nil, errors.New("non-loopback target refused")
			}
		}
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Jar: jar, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(route string) ([]byte, error) {
		req, e := http.NewRequest("GET", p.Target.BaseURL+route, nil)
		if e != nil {
			return nil, errors.New("cannot construct local request")
		}
		req.Header.Set("Accept", "application/json, text/html")
		resp, e := client.Do(req)
		if e != nil {
			return nil, errors.New("local request failed")
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, errors.New("expected authenticated local 200 response; redirect or error refused")
		}
		limit := int64(8 * 1024 * 1024)
		if strings.HasSuffix(route, "/file") {
			limit = p.Artifact.Bytes
		}
		b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if e != nil || int64(len(b)) > limit {
			return nil, errors.New("local response unreadable or too large")
		}
		return b, nil
	}
	// The installed upload view looks up session_id independently of num. Verify
	// the relation from read-only resources rather than trusting the form URL.
	sessionRaw, e := get("/api/v1/meeting/session/" + p.Target.Session + "/")
	if e != nil {
		return result, failed(e.Error(), false)
	}
	var session struct {
		ID      json.Number `json:"id"`
		Meeting string      `json:"meeting"`
		Group   string      `json:"group"`
	}
	if json.Unmarshal(sessionRaw, &session) != nil || session.ID.String() != p.Target.Session || !strings.HasPrefix(session.Meeting, "/api/v1/meeting/meeting/") || !numericURI.MatchString(session.Meeting) || !strings.HasPrefix(session.Group, "/api/v1/group/group/") || !numericURI.MatchString(session.Group) {
		return result, failed("session identity response is incompatible", false)
	}
	meetingRaw, e := get(session.Meeting)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	var meeting struct {
		Number string `json:"number"`
	}
	if json.Unmarshal(meetingRaw, &meeting) != nil || meeting.Number != p.Target.Meeting {
		return result, failed("session does not belong to the planned meeting", false)
	}
	groupRaw, e := get(session.Group)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	var group struct {
		Acronym string `json:"acronym"`
	}
	if json.Unmarshal(groupRaw, &group) != nil || !acronym.MatchString(group.Acronym) {
		return result, failed("group identity response is incompatible", false)
	}
	sessionRoute := "/meeting/" + p.Target.Meeting + "/session/" + group.Acronym
	beforeRaw, e := get(sessionRoute)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	before, e := proposals(beforeRaw, p.Target.Meeting, result.Title)
	if e != nil {
		return result, failed("cannot inspect pending proposals", false)
	}
	formRaw, e := get(p.Target.FormRoute)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	token, e := uploadForm(formRaw, p.Target.FormRoute)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	result.Target.VerifiedOnline = true
	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	writer.WriteField("title", result.Title)
	writer.WriteField("csrfmiddlewaretoken", token)
	part, e := writer.CreateFormFile("file", filepath.Base(p.Artifact.Path))
	if e != nil {
		return result, failed("cannot prepare selected file", false)
	}
	if _, e = part.Write(body); e != nil {
		return result, failed("cannot prepare selected file", false)
	}
	if writer.Close() != nil {
		return result, failed("cannot prepare multipart request", false)
	}
	req, e := http.NewRequest("POST", p.Target.BaseURL+p.Target.FormRoute, &payload)
	if e != nil {
		return result, failed("cannot prepare upload request", false)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Origin", p.Target.BaseURL)
	req.Header.Set("Referer", p.Target.BaseURL+p.Target.FormRoute)
	// Durable uncertainty marker comes before the one POST; redirects are never
	// followed automatically, and no approved/scope-expansion fields are sent.
	result.Classification = "post-started"
	result.PostAttempted = true
	result.Message = "POST may have reached the server; inspect before retrying."
	if writeResult(dir, result) != nil {
		result.PostAttempted = false
		return result, failed("cannot reserve upload result files; no POST sent", false)
	}
	resp, e := client.Do(req)
	if e != nil {
		return result, failed("POST outcome could not be verified; do not retry", true)
	}
	defer resp.Body.Close()
	result.PostHTTPStatus = resp.StatusCode
	location, e := resp.Location()
	expected := p.Target.BaseURL + sessionRoute
	if (resp.StatusCode != 302 && resp.StatusCode != 303) || e != nil || location.String() != expected {
		return result, failed("unrecognized upload response; do not retry", true)
	}
	afterRaw, e := get(sessionRoute)
	if e != nil {
		return result, failed("cannot verify uploaded proposal; do not retry", true)
	}
	after, e := proposals(afterRaw, p.Target.Meeting, result.Title)
	if e != nil {
		return result, failed("cannot verify uploaded proposal; do not retry", true)
	}
	fresh := []string{}
	for route := range after {
		if !before[route] {
			fresh = append(fresh, route)
		}
	}
	if len(fresh) != 1 {
		return result, failed("cannot uniquely identify the new pending proposal; do not retry", true)
	}
	route := fresh[0]
	detail, e := get(route)
	if e != nil || !proposalDetail(detail, route, result.Title) {
		return result, failed("proposal title or pending status could not be verified; do not retry", true)
	}
	fileRaw, e := get(route + "/file")
	if e != nil {
		return result, failed("cannot retrieve pending proposal bytes; do not retry", true)
	}
	actual := sha256.Sum256(fileRaw)
	if hex.EncodeToString(actual[:]) != p.Artifact.SHA256 {
		return result, failed("pending proposal bytes do not match the reviewed artifact; do not retry", true)
	}
	result.Classification = "proposal-pending"
	result.ProposalURL = p.Target.BaseURL + route
	result.ProposalID = route[strings.LastIndex(route, "/")+1:]
	result.FileVerified = true
	result.Message = "Pending proposal verified. No approval, publication, abstract update, or active revision was performed."
	return result, nil
}

func readCookies(path string, base *url.URL) (http.CookieJar, error) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("cookie jar must be a private regular file (mode 0600)")
	}
	if st.Size() > 1024*1024 {
		return nil, errors.New("cookie jar is too large")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read cookie jar")
	}
	jar, _ := cookiejar.New(nil)
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "#HttpOnly_") {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		} else if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		columns := strings.Split(line, "\t")
		if len(columns) != 7 {
			return nil, errors.New("cookie jar must use Netscape tab-separated format")
		}
		if strings.TrimPrefix(strings.ToLower(columns[0]), ".") != strings.ToLower(base.Hostname()) {
			continue
		}
		if columns[2] == "" || !strings.HasPrefix(columns[2], "/") {
			return nil, errors.New("invalid cookie path")
		}
		if (columns[1] != "TRUE" && columns[1] != "FALSE") || (columns[3] != "TRUE" && columns[3] != "FALSE") {
			return nil, errors.New("invalid cookie flags")
		}
		expiry, err := strconv.ParseInt(columns[4], 10, 64)
		if err != nil || expiry < 0 {
			return nil, errors.New("invalid cookie expiry")
		}
		c := &http.Cookie{Name: columns[5], Value: columns[6], Path: columns[2], Secure: columns[3] == "TRUE", HttpOnly: true}
		if expiry > 0 {
			c.Expires = time.Unix(expiry, 0)
		}
		if c.Valid() != nil {
			return nil, errors.New("invalid cookie data")
		}
		if c.Secure && base.Scheme != "https" {
			continue
		}
		jar.SetCookies(base, []*http.Cookie{c})
	}
	if len(jar.Cookies(base)) == 0 {
		return nil, errors.New("no usable authentication cookies for the planned origin")
	}
	return jar, nil
}
func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func walk(n *html.Node, fn func(*html.Node)) {
	fn(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, fn)
	}
}
func text(n *html.Node) string {
	var b strings.Builder
	walk(n, func(v *html.Node) {
		if v.Type == html.TextNode {
			b.WriteString(v.Data)
		}
	})
	return strings.Join(strings.Fields(b.String()), " ")
}
func uploadForm(raw []byte, route string) (string, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return "", errors.New("cannot parse upload form")
	}
	forms := []*html.Node{}
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && strings.EqualFold(attr(n, "method"), "post") && strings.EqualFold(attr(n, "enctype"), "multipart/form-data") {
			forms = append(forms, n)
		}
	})
	tokens := []string{}
	for _, form := range forms {
		action := attr(form, "action")
		if action != "" && action != route {
			continue
		}
		fields := map[string]*html.Node{}
		valid := true
		allowed := map[string]bool{"title": true, "file": true, "csrfmiddlewaretoken": true, "approved": true, "apply_to_all": true, "apply_to_sessions": true, "scope": true}
		walk(form, func(n *html.Node) {
			if n.Type != html.ElementNode || (n.Data != "input" && n.Data != "select" && n.Data != "textarea") {
				return
			}
			name := attr(n, "name")
			if name == "" {
				return
			}
			if !allowed[name] {
				valid = false
			}
			if _, ok := fields[name]; ok && name != "apply_to_sessions" && name != "scope" {
				valid = false
			}
			fields[name] = n
		})
		if !valid || fields["title"] == nil || fields["file"] == nil || fields["csrfmiddlewaretoken"] == nil {
			continue
		}
		if attr(fields["file"], "type") != "file" || attr(fields["csrfmiddlewaretoken"], "type") != "hidden" {
			continue
		}
		token := attr(fields["csrfmiddlewaretoken"], "value")
		if len(token) < 8 || len(token) > 1024 || strings.ContainsAny(token, "\r\n") {
			continue
		}
		tokens = append(tokens, token)
	}
	if len(tokens) != 1 {
		return "", errors.New("upload form shape is unsupported or ambiguous")
	}
	return tokens[0], nil
}
func proposals(raw []byte, meeting, title string) (map[string]bool, error) {
	title = strings.Join(strings.Fields(title), " ")
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	pattern := regexp.MustCompile(`^/meeting/` + regexp.QuoteMeta(meeting) + `/slidesubmission/[1-9][0-9]*$`)
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "a" {
			return
		}
		route := attr(n, "href")
		if !pattern.MatchString(route) {
			return
		}
		inside := false
		for p := n.Parent; p != nil; p = p.Parent {
			if strings.Contains(" "+attr(p, "class")+" ", " proposedslidelist ") {
				inside = true
				break
			}
		}
		label := text(n)
		if inside && (strings.HasPrefix(label, title+" (") || strings.Contains(label, " - "+title+" (")) {
			found[route] = true
		}
	})
	return found, nil
}
func writeResult(dir string, r Result) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	md := fmt.Sprintf("# Datatracker upload result\n\nClassification: **%s**\n\n%s\n\nProposal: %s\n\nPublished: %t. Active revision: %q.\n\nArtifact SHA-256: `%s`\n", r.Classification, r.Message, r.ProposalURL, r.Published, r.Revision, r.ArtifactSHA256)
	for _, entry := range []struct {
		name string
		data []byte
	}{{"upload-result.json", raw}, {"upload-result.md", []byte(md)}} {
		f, err := os.CreateTemp(dir, ".upload-result-")
		if err != nil {
			return err
		}
		name := f.Name()
		_, e := f.Write(entry.data)
		s := f.Sync()
		c := f.Close()
		if e != nil || s != nil || c != nil {
			os.Remove(name)
			return errors.New("cannot save result")
		}
		if e = os.Rename(name, filepath.Join(dir, entry.name)); e != nil {
			os.Remove(name)
			return e
		}
	}
	return nil
}

// A new pending-list link is discovery, not proof of its exact title/status.
func proposalDetail(raw []byte, route, title string) bool {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	hasFile, hasPendingForm, titleOK, statusOK := false, false, false, false
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "a" && attr(n, "href") == route+"/file" {
			hasFile = true
		}
		if n.Data == "button" && attr(n, "name") == "approve" {
			hasPendingForm = true
		}
		if n.Data == "input" && attr(n, "name") == "title" && attr(n, "value") == title {
			titleOK = true
		}
		if n.Data == "dt" {
			next := n.NextSibling
			for next != nil && next.Type != html.ElementNode {
				next = next.NextSibling
			}
			if next != nil && next.Data == "dd" {
				if text(n) == "Title" && text(next) == strings.Join(strings.Fields(title), " ") {
					titleOK = true
				}
				if text(n) == "Status" && strings.Contains(text(next), "Awaiting approval") {
					statusOK = true
				}
			}
		}
	})
	return hasFile && titleOK && (hasPendingForm || statusOK)
}
