package upload

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

// AbstractPlan is separate from upload: it targets an already existing
// slide document. Source embeds the unchanged reviewed artifact mapping.
type AbstractPlan struct {
	SchemaVersion int           `json:"schema_version"`
	Operation     string        `json:"operation"`
	Source        planner.Plan  `json:"source"`
	Document      slideIdentity `json:"document"`
	OldAbstract   string        `json:"old_abstract"`
	NewAbstract   string        `json:"new_abstract"`
}
type slideIdentity struct {
	ID    json.Number `json:"id"`
	Name  string      `json:"name"`
	Title string      `json:"title"`
	Rev   string      `json:"rev"`
	Group string      `json:"group"`
	Type  string      `json:"type"`
}
type AbstractOptions struct {
	Plan, CookieJar, Document, OutputDir string
	Confirm                              bool
}
type AbstractResult struct {
	SchemaVersion  int    `json:"schema_version"`
	Classification string `json:"classification"`
	PlanPath       string `json:"plan_path"`
	Document       string `json:"document"`
	DocumentURL    string `json:"document_url"`
	Revision       string `json:"revision"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	OldAbstract    string `json:"old_abstract"`
	NewAbstract    string `json:"new_abstract"`
	PostAttempted  bool   `json:"post_attempted"`
	PostHTTPStatus int    `json:"post_http_status,omitempty"`
	Verified       bool   `json:"verified"`
	Message        string `json:"message"`
}

var slideName = regexp.MustCompile(`^slides-[a-z0-9]+(?:-[a-z0-9]+)*$`)
var slideRevision = regexp.MustCompile(`^[0-9]{2,}$`)

func reviewedSource(path string) (planner.Plan, error) {
	p, e := planner.ReadPlan(path)
	if e != nil {
		return p, errors.New("cannot read submission plan")
	}
	return planner.Revalidate(p)
}
func summary(p planner.Plan) (string, error) {
	var s string
	if json.Unmarshal(p.RetainedMetadata["summary"], &s) != nil || strings.TrimSpace(s) == "" || !utf8.ValidString(s) || len(s) > 65536 || strings.ContainsRune(s, 0) {
		return "", errors.New("abstract requires a nonempty reviewed summary of at most 64 KiB")
	}
	// HTML forms normalize newlines. Store and compare the same representation.
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), nil
}
func abstractRoute(name string) string { return "/doc/" + name + "/material/abstract/" }

type materialSession struct {
	client *http.Client
	source planner.Plan
}

func openMaterial(p planner.Plan, cookies string) (*materialSession, func(), error) {
	base, _ := url.Parse(p.Target.BaseURL)
	jar, e := readCookies(cookies, base)
	if e != nil {
		return nil, nil, e
	}
	c, t := localClient(jar)
	session := &materialSession{client: c, source: p}
	if p.TargetMap != nil {
		if _, err := session.checkTarget(); err != nil {
			t.CloseIdleConnections()
			return nil, nil, err
		}
	}
	return session, t.CloseIdleConnections, nil
}
func (s *materialSession) get(route string, limit int64) ([]byte, error) {
	r, e := s.client.Get(s.source.Target.BaseURL + route)
	if e != nil {
		return nil, errors.New("local material request failed")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New("expected authenticated local 200; permission error or redirect refused")
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, errors.New("material response unreadable or too large")
	}
	return b, nil
}
func (s *materialSession) readJSON(route string, dest any) error {
	b, e := s.get(route, 8*1024*1024)
	if e != nil {
		return e
	}
	if json.Unmarshal(b, dest) != nil {
		return errors.New("incompatible Datatracker identity response")
	}
	return nil
}

// snapshot verifies identity and session association independently of the edit
// route, and matches the served revision bytes to the reviewed local artifact.
func (s *materialSession) snapshot(name string) (d slideIdentity, old, token string, err error) {
	fail := func(message string) (slideIdentity, string, string, error) { return d, "", "", errors.New(message) }
	if !slideName.MatchString(name) {
		return fail("explicit canonical slides document name is required")
	}
	p := s.source
	var session struct {
		ID      json.Number `json:"id"`
		Meeting string      `json:"meeting"`
		Group   string      `json:"group"`
	}
	if e := s.readJSON("/api/v1/meeting/session/"+p.Target.Session+"/", &session); e != nil {
		return fail(e.Error())
	}
	if session.ID.String() != p.Target.Session || !strings.HasPrefix(session.Meeting, "/api/v1/meeting/meeting/") || !numericURI.MatchString(session.Meeting) || !strings.HasPrefix(session.Group, "/api/v1/group/group/") || !numericURI.MatchString(session.Group) {
		return fail("session identity mismatch")
	}
	var meeting struct {
		Number string `json:"number"`
	}
	if e := s.readJSON(session.Meeting, &meeting); e != nil {
		return fail(e.Error())
	}
	if meeting.Number != p.Target.Meeting {
		return fail("session belongs to another meeting")
	}
	if e := s.readJSON("/api/v1/doc/document/"+name+"/", &d); e != nil {
		return fail(e.Error())
	}
	if d.ID.String() == "" || !regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(d.ID.String()) || d.Name != name || d.Title != p.Mapping["title"] || d.Group != session.Group || d.Type != "/api/v1/name/doctypename/slides/" || !slideRevision.MatchString(d.Rev) {
		return fail("slide document identity, type, owning group, title, or revision mismatch")
	}
	var links struct {
		Meta struct {
			Total int     `json:"total_count"`
			Next  *string `json:"next"`
		} `json:"meta"`
		Objects []struct {
			Document string `json:"document"`
			Session  string `json:"session"`
			Rev      string `json:"rev"`
		} `json:"objects"`
	}
	query := "/api/v1/meeting/sessionpresentation/?session=" + url.QueryEscape(p.Target.Session) + "&document__name=" + url.QueryEscape(name)
	if e := s.readJSON(query, &links); e != nil {
		return fail(e.Error())
	}
	if links.Meta.Total != 1 || links.Meta.Next != nil || len(links.Objects) != 1 || links.Objects[0].Document != "/api/v1/doc/document/"+name+"/" || links.Objects[0].Session != "/api/v1/meeting/session/"+p.Target.Session+"/" || links.Objects[0].Rev != d.Rev {
		return fail("slide is not uniquely linked at this revision to the selected session")
	}
	if p.Artifact.Bytes > 64*1024*1024 {
		return fail("abstract verification accepts artifacts up to 64 MiB")
	}
	raw, e := s.get("/meeting/"+p.Target.Meeting+"/materials/"+name+"-"+d.Rev+p.Artifact.Extension, p.Artifact.Bytes)
	if e != nil {
		return fail(e.Error())
	}
	hash := sha256.Sum256(raw)
	if int64(len(raw)) != p.Artifact.Bytes || hex.EncodeToString(hash[:]) != p.Artifact.SHA256 {
		return fail("served slide bytes do not match reviewed artifact")
	}
	raw, e = s.get(abstractRoute(name), 8*1024*1024)
	if e != nil {
		return fail(e.Error())
	}
	old, token, e = parseAbstractForm(raw, abstractRoute(name))
	if e != nil {
		return fail(e.Error())
	}
	// The legacy API can cache identities. Corroborate current title/revision
	// and abstract with document_json, whose installed view reads Document directly.
	var fresh struct {
		Name     string `json:"name"`
		Title    string `json:"title"`
		Rev      string `json:"rev"`
		Abstract string `json:"abstract"`
		Group    struct {
			Acronym string `json:"acronym"`
		} `json:"group"`
	}
	if e := s.readJSON("/doc/"+name+"/doc.json", &fresh); e != nil {
		return fail(e.Error())
	}
	var group struct {
		Acronym string `json:"acronym"`
	}
	if e := s.readJSON(session.Group, &group); e != nil {
		return fail(e.Error())
	}
	if !acronym.MatchString(group.Acronym) || fresh.Name != d.Name || fresh.Title != d.Title || fresh.Rev != d.Rev || fresh.Abstract != old || fresh.Group.Acronym != group.Acronym {
		return fail("current document view disagrees with form or identity; stale metadata refused")
	}
	return d, old, token, nil
}
func parseAbstractForm(raw []byte, route string) (string, string, error) {
	doc, e := html.Parse(bytes.NewReader(raw))
	if e != nil {
		return "", "", errors.New("cannot parse abstract form")
	}
	type formValue struct{ old, token string }
	var found []formValue
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "form" || !strings.EqualFold(attr(n, "method"), "post") || !strings.EqualFold(attr(n, "enctype"), "multipart/form-data") || (attr(n, "action") != "" && attr(n, "action") != route) {
			return
		}
		fields := map[string]*html.Node{}
		valid := true
		walk(n, func(f *html.Node) {
			if f.Type != html.ElementNode || (f.Data != "input" && f.Data != "textarea" && f.Data != "select" && f.Data != "button") {
				return
			}
			name := attr(f, "name")
			if name == "" {
				return
			}
			if (name != "abstract" && name != "csrfmiddlewaretoken") || fields[name] != nil {
				valid = false
			}
			fields[name] = f
		})
		a, c := fields["abstract"], fields["csrfmiddlewaretoken"]
		if !valid || a == nil || a.Data != "textarea" || c == nil || c.Data != "input" || attr(c, "type") != "hidden" {
			return
		}
		token := attr(c, "value")
		if len(token) < 8 || len(token) > 1024 || strings.ContainsAny(token, "\r\n") {
			return
		}
		var b strings.Builder
		walk(a, func(v *html.Node) {
			if v.Type == html.TextNode {
				b.WriteString(v.Data)
			}
		})
		found = append(found, formValue{b.String(), token})
	})
	if len(found) != 1 {
		return "", "", errors.New("abstract form shape unsupported or ambiguous")
	}
	return found[0].old, found[0].token, nil
}

// PlanAbstract performs GET requests only and writes a new before/after plan.
func PlanAbstract(o AbstractOptions) (string, string, error) {
	if o.Plan == "" || o.CookieJar == "" || o.Document == "" || o.OutputDir == "" {
		return "", "", errors.New("abstract-plan requires plan, cookie-jar, document, and output-dir")
	}
	p, e := reviewedSource(o.Plan)
	if e != nil {
		return "", "", e
	}
	next, e := summary(p)
	if e != nil {
		return "", "", e
	}
	s, close, e := openMaterial(p, o.CookieJar)
	if e != nil {
		return "", "", e
	}
	defer close()
	d, old, _, e := s.snapshot(o.Document)
	if e != nil {
		return "", "", e
	}
	a := AbstractPlan{1, "slides-abstract-update", p, d, old, next}
	if old == next {
		return "", "", errors.New("abstract already matches; no update needed")
	}
	// Reserve a new private output directory outside the source artifacts.
	dir, e := planner.ReserveOutputDir(p.ArtifactRoot, o.OutputDir)
	if e != nil {
		return "", "", e
	}
	ap, am := filepath.Join(dir, "abstract-plan.json"), filepath.Join(dir, "abstract-plan.md")
	md := fmt.Sprintf("# Proposed slide abstract update\n\nDocument: `%s` (revision `%s`)\n\nThis plan has performed GET requests only. Review the exact target and text before running abstract-update.\n\n## Current abstract\n\n%s\n\n## Proposed abstract\n\n%s\n\nSource summary status must remain human-approved. No title, minutes, file, approval, or revision change is requested. Datatracker's form has no atomic compare-and-swap: avoid simultaneous edits.\n", d.Name, d.Rev, old, next)
	if e = writeOperationFiles(dir, "abstract-plan", a, md); e != nil {
		return "", "", e
	}
	return ap, am, nil
}

// UpdateAbstract sends exactly one POST after source, identity, bytes, revision,
// and old-text checks. Django offers no atomic compare-and-swap for this form.
func UpdateAbstract(o AbstractOptions) (r AbstractResult, err error) {
	if o.Plan == "" || o.CookieJar == "" || !o.Confirm {
		return r, failed("abstract-update requires plan, cookie-jar, and confirm-abstract", false)
	}
	var a AbstractPlan
	if planner.ReadStructured(o.Plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-abstract-update" {
		return r, failed("invalid abstract plan", false)
	}
	p, e := planner.Revalidate(a.Source)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	next, e := summary(p)
	if e != nil || next != a.NewAbstract || next == a.OldAbstract {
		return r, failed("abstract plan does not match reviewed source summary", false)
	}
	path, e := filepath.Abs(o.Plan)
	if e != nil {
		return r, failed("cannot resolve abstract plan", false)
	}
	path, e = filepath.EvalSymlinks(path)
	if e != nil {
		return r, failed("cannot resolve abstract plan", false)
	}
	dir := filepath.Dir(path)
	rel, e := filepath.Rel(p.ArtifactRoot, dir)
	if e != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return r, failed("abstract result directory must be outside input artifacts", false)
	}
	for _, n := range []string{"abstract-result.json", "abstract-result.md"} {
		if _, e := os.Lstat(filepath.Join(dir, n)); !os.IsNotExist(e) {
			return r, failed("abstract attempt already exists; inspect before retrying", false)
		}
	}
	lock, e := os.OpenFile(filepath.Join(dir, ".abstract-in-progress"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return r, failed("another abstract attempt exists", false)
	}
	lock.Close()
	defer os.Remove(filepath.Join(dir, ".abstract-in-progress"))
	r = AbstractResult{SchemaVersion: 1, Classification: "preflight", PlanPath: path, Document: a.Document.Name, DocumentURL: p.Target.BaseURL + "/doc/" + a.Document.Name + "/", Revision: a.Document.Rev, ArtifactSHA256: p.Artifact.SHA256, OldAbstract: a.OldAbstract, NewAbstract: next}
	persist := func() error {
		return writeOperationFiles(dir, "abstract-result", r, fmt.Sprintf("# Slide abstract result\n\nClassification: **%s**\n\nDocument: %s\n\n%s\n\n## Previous abstract\n\n%s\n\n## Requested abstract\n\n%s\n", r.Classification, r.DocumentURL, r.Message, r.OldAbstract, r.NewAbstract))
	}
	defer func() {
		if r.PostAttempted {
			if err != nil {
				r.Classification = "outcome-unknown"
				r.Message = "A POST was attempted but not verified. Inspect the document and history; do not retry automatically."
			}
			if persist() != nil {
				err = failed("POST attempted; cannot finalize abstract receipt; inspect server before retry", true)
			}
		}
	}()
	s, close, e := openMaterial(p, o.CookieJar)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	defer close()
	d, old, token, e := s.snapshot(a.Document.Name)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	if d != a.Document || old != a.OldAbstract {
		return r, failed("document or abstract changed; generate and review a new abstract plan", false)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if w.WriteField("abstract", next) != nil || w.WriteField("csrfmiddlewaretoken", token) != nil || w.Close() != nil {
		return r, failed("cannot prepare abstract request", false)
	}
	route := abstractRoute(d.Name)
	req, e := http.NewRequest("POST", p.Target.BaseURL+route, &body)
	if e != nil {
		return r, failed("cannot prepare abstract request", false)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", p.Target.BaseURL)
	req.Header.Set("Referer", p.Target.BaseURL+route)
	r.Classification = "post-started"
	r.PostAttempted = true
	r.Message = "POST may reach the server; inspect before retrying."
	if persist() != nil {
		r.PostAttempted = false
		return r, failed("cannot reserve abstract receipt; no POST sent", false)
	}
	resp, e := s.client.Do(req)
	if e != nil {
		return r, failed("abstract POST outcome uncertain; do not retry", true)
	}
	defer resp.Body.Close()
	r.PostHTTPStatus = resp.StatusCode
	location, e := resp.Location()
	if (resp.StatusCode != 302 && resp.StatusCode != 303) || e != nil || location.String() != r.DocumentURL {
		return r, failed("unrecognized abstract response; do not retry", true)
	}
	after, got, _, e := s.snapshot(d.Name)
	if e != nil || after != d || got != next {
		return r, failed("abstract save could not be verified; do not retry", true)
	}
	r.Classification = "abstract-updated"
	r.Verified = true
	r.Message = "Abstract verified through the edit form; document identity, revision, session association, title, and served slide bytes verified unchanged."
	return r, nil
}
func writeOperationFiles(dir, stem string, v any, md string) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	for _, f := range []struct {
		name string
		raw  []byte
	}{{stem + ".json", b}, {stem + ".md", []byte(md)}} {
		out, e := os.CreateTemp(dir, ".dtmap-abstract-")
		if e != nil {
			return e
		}
		name := out.Name()
		_, we := out.Write(f.raw)
		se := out.Sync()
		ce := out.Close()
		if we != nil || se != nil || ce != nil {
			os.Remove(name)
			return errors.New("cannot write abstract output")
		}
		if e = os.Rename(name, filepath.Join(dir, f.name)); e != nil {
			os.Remove(name)
			return e
		}
	}
	return nil
}
