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
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

type RevisionOptions struct {
	Plan, Document, CookieJar, OutputDir string
	Confirm                              bool
}
type RevisionPlan struct {
	SchemaVersion int              `json:"schema_version"`
	Operation     string           `json:"operation"`
	Source        planner.Plan     `json:"source"`
	Snapshot      revisionSnapshot `json:"snapshot"`
	NextRevision  string           `json:"next_revision"`
}
type revisionLink struct {
	ID            json.Number `json:"id"`
	SessionID     string      `json:"session_id"`
	GroupURI      string      `json:"group_uri"`
	Group         string      `json:"group"`
	SessionName   string      `json:"session_name"`
	Rev           string      `json:"rev"`
	Order         int         `json:"order"`
	Status        string      `json:"status"`
	StatusEventID string      `json:"status_event_id"`
}
type revisionSnapshot struct {
	Document         slideIdentity  `json:"document"`
	UploadedFilename string         `json:"uploaded_filename"`
	Abstract         string         `json:"abstract"`
	Group            string         `json:"group"`
	MeetingURI       string         `json:"meeting_uri"`
	FormRoute        string         `json:"form_route"`
	SessionRoute     string         `json:"session_route"`
	FileSHA256       string         `json:"file_sha256"`
	Bytes            int64          `json:"bytes"`
	Links            []revisionLink `json:"links"`
}
type RevisionResult struct {
	SchemaVersion     int            `json:"schema_version"`
	Classification    string         `json:"classification"`
	PlanPath          string         `json:"plan_path"`
	DocumentURL       string         `json:"document_url"`
	DocumentID        string         `json:"document_id"`
	OldRevision       string         `json:"old_revision"`
	RequestedRevision string         `json:"requested_revision"`
	ObservedRevision  string         `json:"observed_revision,omitempty"`
	OldSHA256         string         `json:"old_sha256"`
	NewSHA256         string         `json:"new_sha256"`
	AffectedSessions  []revisionLink `json:"affected_sessions"`
	PostAttempted     bool           `json:"post_attempted"`
	PostHTTPStatus    int            `json:"post_http_status,omitempty"`
	Verified          bool           `json:"verified"`
	OldFileVerified   bool           `json:"old_file_verified"`
	NewFileVerified   bool           `json:"new_file_verified"`
	Message           string         `json:"message"`
}

// In this installed Tastypie version get_list reads obj_get_list directly;
// detail endpoints can return cached objects. Refuse truncated list responses.
func currentList[T any](s *materialSession, route string) ([]T, error) {
	var list struct {
		Meta *struct {
			Total *int            `json:"total_count"`
			Next  json.RawMessage `json:"next"`
		} `json:"meta"`
		Objects []T `json:"objects"`
	}
	if e := s.readJSON(route, &list); e != nil {
		return nil, e
	}
	if list.Meta == nil || list.Meta.Total == nil || list.Objects == nil || string(list.Meta.Next) != "null" {
		return nil, errors.New("revision list metadata/objects are absent, invalid, or paginated")
	}
	total := *list.Meta.Total
	if total < 0 || total > 100 || total != len(list.Objects) {
		return nil, errors.New("revision list is incomplete or exceeds 100 records")
	}
	return list.Objects, nil
}

type revisionSession struct {
	ID      json.Number `json:"id"`
	Name    string      `json:"name"`
	Meeting string      `json:"meeting"`
	Group   string      `json:"group"`
}

func sessionID(uri string) (string, bool) {
	const prefix = "/api/v1/meeting/session/"
	if !strings.HasPrefix(uri, prefix) || !strings.HasSuffix(uri, "/") {
		return "", false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(uri, prefix), "/")
	return id, positiveID.MatchString(id)
}
func currentRevisionSession(s *materialSession, id string) (revisionSession, error) {
	list, e := currentList[revisionSession](s, "/api/v1/meeting/session/?id="+id+"&limit=2")
	if e != nil {
		return revisionSession{}, e
	}
	if len(list) != 1 || list[0].ID.String() != id || !strings.HasPrefix(list[0].Meeting, "/api/v1/meeting/meeting/") || !numericURI.MatchString(list[0].Meeting) || !strings.HasPrefix(list[0].Group, "/api/v1/group/group/") || !numericURI.MatchString(list[0].Group) {
		return revisionSession{}, errors.New("current session identity is incompatible")
	}
	return list[0], nil
}
func (s *materialSession) groupAcronym(uri string) (string, error) {
	var group struct {
		Acronym string `json:"acronym"`
	}
	if e := s.readJSON(uri, &group); e != nil {
		return "", e
	}
	if !acronym.MatchString(group.Acronym) {
		return "", errors.New("group identity is incompatible")
	}
	return group.Acronym, nil
}
func (s *materialSession) revisionStatus(id string) (status, eventID string, err error) {
	type event struct {
		ID      json.Number `json:"id"`
		Time    string      `json:"time"`
		Status  string      `json:"status"`
		Session string      `json:"session"`
	}
	events, e := currentList[event](s, "/api/v1/meeting/schedulingevent/?session="+id+"&limit=100")
	if e != nil {
		return "", "", e
	}
	latest := time.Time{}
	var latestID int64
	for _, v := range events {
		prefix := "/api/v1/name/sessionstatusname/"
		if !positiveID.MatchString(v.ID.String()) || v.Session != "/api/v1/meeting/session/"+id+"/" || !strings.HasPrefix(v.Status, prefix) || !strings.HasSuffix(v.Status, "/") {
			return "", "", errors.New("session status history is incompatible")
		}
		slug := strings.TrimSuffix(strings.TrimPrefix(v.Status, prefix), "/")
		if !acronym.MatchString(slug) {
			return "", "", errors.New("session status is incompatible")
		}
		when, e := time.Parse(time.RFC3339Nano, v.Time)
		if e != nil {
			return "", "", errors.New("session status time is incompatible")
		}
		n, e := strconv.ParseInt(v.ID.String(), 10, 64)
		if e != nil {
			return "", "", errors.New("session status ID is incompatible")
		}
		if when.After(latest) || (when.Equal(latest) && n > latestID) {
			latest, latestID, status, eventID = when, n, slug, v.ID.String()
		}
	}
	if status == "deleted" {
		return "", "", errors.New("a deleted session link is outside the supported revision scope")
	}
	return status, eventID, nil
}
func (s *materialSession) revisionSnapshot(name string) (snap revisionSnapshot, token string, err error) {
	fail := func(message string) (revisionSnapshot, string, error) { return snap, "", errors.New(message) }
	if !slideName.MatchString(name) {
		return fail("revision requires an explicit canonical slides document")
	}
	p := s.source
	if p.Artifact.Bytes > 64*1024*1024 {
		return fail("revision artifacts are limited to 64 MiB")
	}
	owner, e := currentRevisionSession(s, p.Target.Session)
	if e != nil {
		return fail(e.Error())
	}
	var meeting struct {
		Number string `json:"number"`
	}
	if e = s.readJSON(owner.Meeting, &meeting); e != nil {
		return fail(e.Error())
	}
	if meeting.Number != p.Target.Meeting {
		return fail("revision session belongs to another meeting")
	}
	type document struct {
		slideIdentity
		UploadedFilename string `json:"uploaded_filename"`
		Abstract         string `json:"abstract"`
	}
	docs, e := currentList[document](s, "/api/v1/doc/document/?name="+name+"&limit=2")
	if e != nil {
		return fail(e.Error())
	}
	if len(docs) != 1 {
		return fail("existing slide document is absent or ambiguous")
	}
	d := docs[0]
	if !positiveID.MatchString(d.ID.String()) || d.Name != name || d.Title != p.Mapping["title"] || d.Type != "/api/v1/name/doctypename/slides/" || d.Group != owner.Group {
		return fail("existing document identity, type, title, or owning group differs")
	}
	if _, e = followingRevision(d.Rev); e != nil {
		return fail(e.Error())
	}
	if d.UploadedFilename != name+"-"+d.Rev+p.Artifact.Extension {
		return fail("current filename/extension is unsupported; format changes need separate review")
	}
	group, e := s.groupAcronym(owner.Group)
	if e != nil {
		return fail(e.Error())
	}
	var fresh struct {
		Name     string `json:"name"`
		Title    string `json:"title"`
		Rev      string `json:"rev"`
		Abstract string `json:"abstract"`
		State    string `json:"state"`
		Group    struct {
			Acronym string `json:"acronym"`
		} `json:"group"`
	}
	if e = s.readJSON("/doc/"+name+"/doc.json", &fresh); e != nil {
		return fail(e.Error())
	}
	if fresh.Name != name || fresh.Title != d.Title || fresh.Rev != d.Rev || fresh.Abstract != d.Abstract || fresh.Group.Acronym != group || !strings.EqualFold(fresh.State, "Active") {
		return fail("current document JSON disagrees with the active revision")
	}
	type link struct {
		ID       json.Number `json:"id"`
		Document string      `json:"document"`
		Session  string      `json:"session"`
		Rev      string      `json:"rev"`
		Order    int         `json:"order"`
	}
	links, e := currentList[link](s, "/api/v1/meeting/sessionpresentation/?document__name="+name+"&limit=100")
	if e != nil {
		return fail(e.Error())
	}
	if len(links) == 0 {
		return fail("document has no session associations")
	}
	seenID, seenSession := map[string]bool{}, map[string]bool{}
	hasOwner := false
	for _, l := range links {
		id, valid := sessionID(l.Session)
		if !valid || !positiveID.MatchString(l.ID.String()) || seenID[l.ID.String()] || seenSession[id] || l.Document != "/api/v1/doc/document/"+name+"/" || l.Rev != d.Rev || l.Order < 0 {
			return fail("revision associations are duplicate, stale, or incompatible")
		}
		seenID[l.ID.String()], seenSession[id] = true, true
		sess, e := currentRevisionSession(s, id)
		if e != nil {
			return fail(e.Error())
		}
		if sess.Meeting != owner.Meeting {
			return fail("cross-meeting links require a separate revision workflow")
		}
		g, e := s.groupAcronym(sess.Group)
		if e != nil {
			return fail(e.Error())
		}
		status, event, e := s.revisionStatus(id)
		if e != nil {
			return fail(e.Error())
		}
		if id == p.Target.Session {
			hasOwner = true
			if sess.Group != d.Group {
				return fail("selected session does not own the document")
			}
		}
		snap.Links = append(snap.Links, revisionLink{l.ID, id, sess.Group, g, sess.Name, l.Rev, l.Order, status, event})
	}
	if !hasOwner {
		return fail("existing deck is not attached to the explicit owner session")
	}
	sort.Slice(snap.Links, func(i, j int) bool {
		a, b := snap.Links[i].SessionID, snap.Links[j].SessionID
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
	route := p.Target.FormRoute + "/" + name
	raw, e := s.get(route, 8*1024*1024)
	if e != nil {
		return fail(e.Error())
	}
	token, e = revisionForm(raw, route, d.Title)
	if e != nil {
		return fail(e.Error())
	}
	raw, e = s.get("/meeting/"+p.Target.Meeting+"/materials/"+d.UploadedFilename, 64*1024*1024)
	if e != nil {
		return fail(e.Error())
	}
	if len(raw) == 0 {
		return fail("current slide file is empty")
	}
	h := sha256.Sum256(raw)
	snap.Document, snap.UploadedFilename, snap.Abstract, snap.Group, snap.MeetingURI, snap.FormRoute, snap.SessionRoute, snap.FileSHA256, snap.Bytes = d.slideIdentity, d.UploadedFilename, d.Abstract, group, owner.Meeting, route, "/meeting/"+p.Target.Meeting+"/session/"+group, hex.EncodeToString(h[:]), int64(len(raw))
	return snap, token, nil
}
func followingRevision(rev string) (string, error) {
	n, e := strconv.ParseInt(rev, 10, 64)
	if e != nil || n < 0 || n >= 999999 || fmt.Sprintf("%02d", n) != rev {
		return "", errors.New("revision number is unsupported")
	}
	return fmt.Sprintf("%02d", n+1), nil
}
func revisionForm(raw []byte, route, title string) (string, error) {
	doc, e := html.Parse(bytes.NewReader(raw))
	if e != nil {
		return "", errors.New("cannot parse revision form")
	}
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && strings.EqualFold(attr(n, "method"), "post") && strings.EqualFold(attr(n, "enctype"), "multipart/form-data") && (attr(n, "action") == "" || attr(n, "action") == route) {
			forms = append(forms, n)
		}
	})
	if len(forms) != 1 {
		return "", errors.New("revision manager form absent or ambiguous")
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
		if fields[name] != nil || (name != "title" && name != "file" && name != "approved" && name != "csrfmiddlewaretoken") {
			valid = false
		}
		fields[name] = n
		for _, a := range n.Attr {
			if a.Key == "disabled" {
				valid = false
			}
		}
	})
	t, f, a, c := fields["title"], fields["file"], fields["approved"], fields["csrfmiddlewaretoken"]
	if !valid || len(fields) != 4 || t == nil || f == nil || a == nil || c == nil || t.Data != "input" || (attr(t, "type") != "" && attr(t, "type") != "text") || attr(t, "value") != title || f.Data != "input" || attr(f, "type") != "file" || a.Data != "input" || attr(a, "type") != "checkbox" || (attr(a, "value") != "" && attr(a, "value") != "on") || c.Data != "input" || attr(c, "type") != "hidden" {
		return "", errors.New("revision requires the supported manager form without extra session/scope controls")
	}
	token := attr(c, "value")
	if len(token) < 8 || len(token) > 1024 || strings.ContainsAny(token, "\r\n") {
		return "", errors.New("revision CSRF token is incompatible")
	}
	return token, nil
}
func sameSnapshot(a, b revisionSnapshot) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
func PlanRevision(o RevisionOptions) (string, string, error) {
	if o.Plan == "" || o.Document == "" || o.CookieJar == "" || o.OutputDir == "" {
		return "", "", errors.New("revision-plan requires plan, document, cookie-jar, and output-dir")
	}
	p, e := reviewedSource(o.Plan)
	if e != nil {
		return "", "", e
	}
	s, close, e := openMaterial(p, o.CookieJar)
	if e != nil {
		return "", "", e
	}
	defer close()
	snap, _, e := s.revisionSnapshot(o.Document)
	if e != nil {
		return "", "", e
	}
	if snap.FileSHA256 == p.Artifact.SHA256 {
		return "", "", errors.New("replacement bytes already match; no file revision needed")
	}
	next, e := followingRevision(snap.Document.Rev)
	if e != nil {
		return "", "", e
	}
	a := RevisionPlan{1, "slides-file-revision", p, snap, next}
	dir, e := planner.ReserveOutputDir(p.ArtifactRoot, o.OutputDir)
	if e != nil {
		return "", "", e
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# Proposed slide-file revision\n\nGET-only plan. Explicit confirmation immediately publishes a replacement file.\n\nDocument: `%s` (ID %s)\n\nCanonical URL: %s/doc/%s/\n\nTitle remains: %s\n\nOld revision: `%s`; expected next revision: `%s`\n\nOld SHA-256: `%s` (%d bytes)\n\nNew SHA-256: `%s` (%d bytes)\n\n## Existing affected sessions\n\n", snap.Document.Name, snap.Document.ID, p.Target.BaseURL, snap.Document.Name, snap.Document.Title, snap.Document.Rev, next, snap.FileSHA256, snap.Bytes, p.Artifact.SHA256, p.Artifact.Bytes)
	for _, l := range snap.Links {
		fmt.Fprintf(&md, "- Session %s, group `%s`, name %q, association %s, order %d, status %q: %s → %s\n", l.SessionID, l.Group, l.SessionName, l.ID, l.Order, l.Status, l.Rev, next)
	}
	md.WriteString("\nNo new associations, title change, or abstract change is requested. Old bytes must remain downloadable. The server has no atomic expected-revision precondition; coordinate edits. Normal notifications/integrations may run.\n")
	if e = writeOperationFiles(dir, "revision-plan", a, md.String()); e != nil {
		return "", "", e
	}
	return filepath.Join(dir, "revision-plan.json"), filepath.Join(dir, "revision-plan.md"), nil
}
func Revise(o RevisionOptions) (r RevisionResult, err error) {
	if o.Plan == "" || o.CookieJar == "" || !o.Confirm {
		return r, failed("revise requires plan, cookie-jar, and confirm-revision", false)
	}
	var a RevisionPlan
	if planner.ReadStructured(o.Plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-file-revision" {
		return r, failed("invalid revision plan", false)
	}
	p, e := planner.Revalidate(a.Source)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	next, e := followingRevision(a.Snapshot.Document.Rev)
	if e != nil || next != a.NextRevision || a.Snapshot.FileSHA256 == p.Artifact.SHA256 {
		return r, failed("revision plan has an incompatible next revision or unchanged file", false)
	}
	path, e := canonicalFile(o.Plan)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	dir := filepath.Dir(path)
	rel, e := filepath.Rel(p.ArtifactRoot, dir)
	if e != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return r, failed("revision results must be outside source artifacts", false)
	}
	for _, n := range []string{"revision-result.json", "revision-result.md"} {
		if _, e := os.Lstat(filepath.Join(dir, n)); !os.IsNotExist(e) {
			return r, failed("revision result already exists; inspect before retrying", false)
		}
	}
	lock, e := os.OpenFile(filepath.Join(dir, ".revision-in-progress"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return r, failed("another revision attempt exists", false)
	}
	lock.Close()
	defer os.Remove(filepath.Join(dir, ".revision-in-progress"))
	r = RevisionResult{SchemaVersion: 1, Classification: "preflight", PlanPath: path, DocumentURL: p.Target.BaseURL + "/doc/" + a.Snapshot.Document.Name + "/", DocumentID: a.Snapshot.Document.ID.String(), OldRevision: a.Snapshot.Document.Rev, RequestedRevision: next, OldSHA256: a.Snapshot.FileSHA256, NewSHA256: p.Artifact.SHA256, AffectedSessions: a.Snapshot.Links}
	persist := func() error {
		return writeOperationFiles(dir, "revision-result", r, fmt.Sprintf("# Slide revision result\n\nClassification: **%s**\n\n%s\n\nDocument: %s\n\nOld revision: %s; requested: %s; observed: %s\n\nOld SHA-256: `%s`\n\nNew SHA-256: `%s`\n\nNew bytes verified: %t; historical bytes verified: %t.\n", r.Classification, r.Message, r.DocumentURL, r.OldRevision, r.RequestedRevision, r.ObservedRevision, r.OldSHA256, r.NewSHA256, r.NewFileVerified, r.OldFileVerified))
	}
	defer func() {
		if r.PostAttempted {
			if err != nil {
				r.Classification = "outcome-unknown"
				r.Message = "Revision POST was attempted but not fully verified. Inspect current revision, affected sessions, history, and both files; do not retry automatically."
			}
			if persist() != nil {
				err = failed("revision POST attempted; cannot finalize receipt; inspect server before retry", true)
			}
		}
	}()
	s, close, e := openMaterial(p, o.CookieJar)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	defer close()
	current, token, e := s.revisionSnapshot(a.Snapshot.Document.Name)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	if !sameSnapshot(current, a.Snapshot) {
		return r, failed("current document, file, abstract, form, or session scope changed; generate a new plan", false)
	}
	if _, e = planner.Revalidate(a.Source); e != nil {
		return r, failed("replacement source changed during preflight", false)
	}
	f, e := os.Open(p.Artifact.Path)
	if e != nil {
		return r, failed("cannot read replacement file", false)
	}
	data, e := io.ReadAll(io.LimitReader(f, 64*1024*1024+1))
	f.Close()
	h := sha256.Sum256(data)
	if e != nil || int64(len(data)) != p.Artifact.Bytes || hex.EncodeToString(h[:]) != p.Artifact.SHA256 {
		return r, failed("replacement bytes changed before POST", false)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if w.WriteField("title", current.Document.Title) != nil || w.WriteField("csrfmiddlewaretoken", token) != nil || w.WriteField("approved", "on") != nil {
		return r, failed("cannot prepare revision fields", false)
	}
	part, e := w.CreateFormFile("file", "revision"+p.Artifact.Extension)
	if e != nil {
		return r, failed("cannot prepare revision file", false)
	}
	if _, e = part.Write(data); e != nil || w.Close() != nil {
		return r, failed("cannot prepare revision upload", false)
	}
	req, e := http.NewRequest("POST", p.Target.BaseURL+current.FormRoute, &body)
	if e != nil {
		return r, failed("cannot prepare revision request", false)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", p.Target.BaseURL)
	req.Header.Set("Referer", p.Target.BaseURL+current.FormRoute)
	r.Classification = "post-started"
	r.PostAttempted = true
	r.Message = "Revision POST may reach the server; inspect before retrying."
	if persist() != nil {
		r.PostAttempted = false
		return r, failed("cannot reserve revision receipt; no POST sent", false)
	}
	resp, e := s.client.Do(req)
	if e != nil {
		return r, failed("revision POST outcome uncertain; do not retry", true)
	}
	defer resp.Body.Close()
	r.PostHTTPStatus = resp.StatusCode
	location, e := resp.Location()
	if (resp.StatusCode != 302 && resp.StatusCode != 303) || e != nil || location.String() != p.Target.BaseURL+current.SessionRoute {
		return r, failed("unrecognized revision response; do not retry", true)
	}
	after, _, e := s.revisionSnapshot(current.Document.Name)
	if e != nil {
		return r, failed(e.Error(), true)
	}
	r.ObservedRevision = after.Document.Rev
	expected := current
	expected.Links = append([]revisionLink(nil), current.Links...)
	expected.Document.Rev = next
	expected.UploadedFilename = current.Document.Name + "-" + next + p.Artifact.Extension
	expected.FileSHA256 = p.Artifact.SHA256
	expected.Bytes = p.Artifact.Bytes
	for i := range expected.Links {
		expected.Links[i].Rev = next
	}
	if !sameSnapshot(after, expected) {
		return r, failed("published revision or affected sessions differ from the reviewed change", true)
	}
	if e = publicRevisionBytes(p, current.Document.Name, next, p.Artifact.SHA256, p.Artifact.Bytes); e != nil {
		return r, failed(e.Error(), true)
	}
	r.NewFileVerified = true
	if e = publicRevisionBytes(p, current.Document.Name, current.Document.Rev, current.FileSHA256, current.Bytes); e != nil {
		return r, failed(e.Error(), true)
	}
	r.OldFileVerified = true
	r.Classification = "revision-published"
	r.Verified = true
	r.Message = "Expected next revision, unchanged document identity/title/abstract/owner, exact existing session links/orders, new public bytes, and preserved historical bytes verified."
	return r, nil
}
func publicRevisionBytes(p planner.Plan, name, rev, expected string, size int64) error {
	c, t := localClient(nil)
	defer t.CloseIdleConnections()
	resp, e := c.Get(p.Target.BaseURL + "/meeting/" + p.Target.Meeting + "/materials/" + name + "-" + rev + p.Artifact.Extension)
	if e != nil {
		return errors.New("cannot verify signed-out revision download")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("signed-out revision file is unavailable")
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, size+1))
	h := sha256.Sum256(raw)
	if e != nil || int64(len(raw)) != size || hex.EncodeToString(h[:]) != expected {
		return errors.New("signed-out revision bytes do not match the expected hash")
	}
	return nil
}
