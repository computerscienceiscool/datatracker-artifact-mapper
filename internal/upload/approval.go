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
	"regexp"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

type ApprovalOptions struct {
	Plan, UploadResult, CookieJar, OutputDir string
	Confirm                                  bool
}
type ApprovalPlan struct {
	SchemaVersion int              `json:"schema_version"`
	Operation     string           `json:"operation"`
	Source        planner.Plan     `json:"source"`
	ReceiptPath   string           `json:"upload_result_path"`
	ReceiptSHA256 string           `json:"upload_result_sha256"`
	Snapshot      approvalSnapshot `json:"snapshot"`
}
type approvalSnapshot struct {
	ProposalID      string `json:"proposal_id"`
	ProposalRoute   string `json:"proposal_route"`
	StagingFilename string `json:"staging_filename"`
	DocumentName    string `json:"document_name"`
	GroupURI        string `json:"group_uri"`
	Group           string `json:"group"`
	SessionRoute    string `json:"session_route"`
	RequestedLabel  string `json:"requested_label"`
}
type ApprovalResult struct {
	SchemaVersion      int    `json:"schema_version"`
	Classification     string `json:"classification"`
	PlanPath           string `json:"plan_path"`
	ProposalURL        string `json:"proposal_url"`
	DocumentURL        string `json:"document_url,omitempty"`
	DocumentID         string `json:"document_id,omitempty"`
	DocumentName       string `json:"document_name"`
	Revision           string `json:"revision"`
	ArtifactSHA256     string `json:"artifact_sha256"`
	PostAttempted      bool   `json:"post_attempted"`
	PostHTTPStatus     int    `json:"post_http_status,omitempty"`
	Published          bool   `json:"published"`
	PublicFileVerified bool   `json:"public_file_verified"`
	Message            string `json:"message"`
}

var positiveID = regexp.MustCompile(`^[1-9][0-9]*$`)

func canonicalFile(path string) (string, error) {
	p, e := filepath.Abs(path)
	if e == nil {
		p, e = filepath.EvalSymlinks(p)
	}
	if e != nil {
		return "", errors.New("cannot resolve explicit operation file")
	}
	return p, nil
}

// Check the receipt against the actual unchanged source plan, not just its URL.
func checkedUploadReceipt(path string, p planner.Plan) (r Result, full, digest string, err error) {
	full, err = canonicalFile(path)
	if err != nil {
		return
	}
	if err = planner.ReadStructured(full, &r); err != nil {
		err = errors.New("invalid upload result")
		return
	}
	source, e := planner.ReadPlan(r.PlanPath)
	if e != nil {
		err = errors.New("upload result source plan is unavailable")
		return
	}
	source, e = planner.Revalidate(source)
	if e != nil {
		err = errors.New("upload result source no longer validates")
		return
	}
	a, _ := json.Marshal(source)
	b, _ := json.Marshal(p)
	target := r.Target
	if string(a) != string(b) || r.SchemaVersion != 1 || r.Classification != "proposal-pending" || !r.PostAttempted || !r.FileVerified || r.Published || r.Revision != "" || (r.PostHTTPStatus != 302 && r.PostHTTPStatus != 303) || !target.VerifiedOnline || target.BaseURL != p.Target.BaseURL || target.Meeting != p.Target.Meeting || target.Session != p.Target.Session || target.FormRoute != p.Target.FormRoute || r.Title != p.Mapping["title"] || r.ArtifactSHA256 != p.Artifact.SHA256 || !positiveID.MatchString(r.ProposalID) || r.ProposalURL != p.Target.BaseURL+"/meeting/"+p.Target.Meeting+"/slidesubmission/"+r.ProposalID {
		err = errors.New("upload result does not describe this verified pending proposal")
		return
	}
	raw, e := os.ReadFile(full)
	if e != nil || len(raw) > 4*1024*1024 {
		err = errors.New("cannot fingerprint upload result")
		return
	}
	h := sha256.Sum256(raw)
	digest = hex.EncodeToString(h[:])
	return
}
func (s *materialSession) approvalSnapshot(r Result) (snap approvalSnapshot, token string, err error) {
	fail := func(message string) (approvalSnapshot, string, error) { return snap, "", errors.New(message) }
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
		return fail("approval session identity mismatch")
	}
	var meeting struct {
		Number string `json:"number"`
	}
	if e := s.readJSON(session.Meeting, &meeting); e != nil {
		return fail(e.Error())
	}
	if meeting.Number != p.Target.Meeting {
		return fail("proposal session belongs to another meeting")
	}
	var group struct {
		Acronym string `json:"acronym"`
	}
	if e := s.readJSON(session.Group, &group); e != nil {
		return fail(e.Error())
	}
	if !acronym.MatchString(group.Acronym) {
		return fail("approval group identity mismatch")
	}
	var proposal struct {
		ID       json.Number     `json:"id"`
		Title    string          `json:"title"`
		Filename string          `json:"filename"`
		Session  string          `json:"session"`
		Resolved json.RawMessage `json:"resolved"`
	}
	if e := s.readJSON("/api/v1/meeting/slidesubmission/"+r.ProposalID+"/", &proposal); e != nil {
		return fail(e.Error())
	}
	if proposal.ID.String() != r.ProposalID || proposal.Title != p.Mapping["title"] || proposal.Session != "/api/v1/meeting/session/"+p.Target.Session+"/" || string(proposal.Resolved) != "null" {
		return fail("proposal identity changed or is already resolved")
	}
	suffix := "-ss" + r.ProposalID + p.Artifact.Extension
	if !strings.HasSuffix(proposal.Filename, suffix) {
		return fail("proposal staging filename is incompatible")
	}
	name := strings.TrimSuffix(proposal.Filename, suffix)
	if !slideName.MatchString(name) {
		return fail("proposal does not identify a canonical new slide name")
	}
	route := "/meeting/" + p.Target.Meeting + "/slidesubmission/" + r.ProposalID
	raw, e := s.get(route, 8*1024*1024)
	if e != nil {
		return fail(e.Error())
	}
	token, label, e := approvalForm(raw, route, p.Mapping["title"], proposal.Filename)
	if e != nil {
		return fail(e.Error())
	}
	if p.Artifact.Bytes > 64*1024*1024 {
		return fail("approval supports artifacts up to 64 MiB")
	}
	raw, e = s.get(route+"/file", p.Artifact.Bytes)
	if e != nil {
		return fail(e.Error())
	}
	h := sha256.Sum256(raw)
	if int64(len(raw)) != p.Artifact.Bytes || hex.EncodeToString(h[:]) != p.Artifact.SHA256 {
		return fail("staged proposal bytes do not match reviewed artifact")
	}
	// document_json reads the current Document directly, unlike cached legacy API.
	resp, e := s.client.Get(p.Target.BaseURL + "/doc/" + name + "/doc.json")
	if e != nil {
		return fail("cannot check candidate document")
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		return fail("candidate document exists or absence cannot be verified; revisions require a separate workflow")
	}
	snap = approvalSnapshot{r.ProposalID, route, proposal.Filename, name, session.Group, group.Acronym, "/meeting/" + p.Target.Meeting + "/session/" + group.Acronym, label}
	return snap, token, nil
}

// Accept only the inspected new-deck, single-session manager form. Its
// requested-scope label is recorded, and every session chooser/warning refused.
func approvalForm(raw []byte, route, title, filename string) (string, string, error) {
	doc, e := html.Parse(bytes.NewReader(raw))
	if e != nil {
		return "", "", errors.New("cannot parse approval form")
	}
	unsupported := false
	var infos []*html.Node
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		classes := " " + attr(n, "class") + " "
		if strings.Contains(classes, " alert-warning ") || strings.Contains(classes, " alert-danger ") || attr(n, "id") == "currently-linked" {
			unsupported = true
		}
		if n.Data == "p" && strings.Contains(classes, " alert-info ") {
			infos = append(infos, n)
		}
		if n.Data == "form" && strings.EqualFold(attr(n, "method"), "post") && strings.EqualFold(attr(n, "enctype"), "multipart/form-data") && (attr(n, "action") == "" || attr(n, "action") == route) {
			forms = append(forms, n)
		}
	})
	if unsupported || len(infos) != 1 || len(forms) != 1 {
		return "", "", errors.New("approval form indicates a revision, collision, unsupported scope, or nonpending status")
	}
	linkedFile := false
	walk(infos[0], func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" && attr(n, "href") == route+"/file" && text(n) == filename {
			linkedFile = true
		}
	})
	label := text(infos[0])
	at := strings.LastIndex(label, " for ")
	if !linkedFile || at < 0 || !strings.HasSuffix(label, ".") {
		return "", "", errors.New("cannot verify requested proposal scope")
	}
	requested := strings.TrimSuffix(label[at+5:], ".")
	if requested == "" || strings.ContainsAny(requested, ",;\r\n") {
		return "", "", errors.New("multiple or ambiguous requested sessions are unsupported")
	}
	fields := map[string]*html.Node{}
	walk(forms[0], func(n *html.Node) {
		if n.Type != html.ElementNode || (n.Data != "input" && n.Data != "textarea" && n.Data != "select" && n.Data != "button") {
			return
		}
		name := attr(n, "name")
		if name == "" {
			return
		}
		if fields[name] != nil || (name != "title" && name != "csrfmiddlewaretoken" && name != "approve" && name != "disapprove") {
			unsupported = true
		}
		fields[name] = n
	})
	if unsupported || len(fields) != 4 {
		return "", "", errors.New("approval form fields are unsupported; extra session scope is refused")
	}
	t, c, a, d := fields["title"], fields["csrfmiddlewaretoken"], fields["approve"], fields["disapprove"]
	if t == nil || c == nil || a == nil || d == nil || t.Data != "input" || attr(t, "value") != title || attr(t, "type") == "hidden" || c.Data != "input" || attr(c, "type") != "hidden" || a.Data != "button" || attr(a, "type") != "submit" || attr(a, "value") != "approve" || d.Data != "button" || attr(d, "type") != "submit" || attr(d, "value") != "disapprove" {
		return "", "", errors.New("approval form controls are incompatible")
	}
	token := attr(c, "value")
	if len(token) < 8 || len(token) > 1024 || strings.ContainsAny(token, "\r\n") {
		return "", "", errors.New("approval CSRF token is missing or incompatible")
	}
	return token, requested, nil
}

func PlanApproval(o ApprovalOptions) (string, string, error) {
	if o.Plan == "" || o.UploadResult == "" || o.CookieJar == "" || o.OutputDir == "" {
		return "", "", errors.New("approval-plan requires plan, upload-result, cookie-jar, and output-dir")
	}
	p, e := reviewedSource(o.Plan)
	if e != nil {
		return "", "", e
	}
	r, path, digest, e := checkedUploadReceipt(o.UploadResult, p)
	if e != nil {
		return "", "", e
	}
	s, close, e := openMaterial(p, o.CookieJar)
	if e != nil {
		return "", "", e
	}
	defer close()
	snap, _, e := s.approvalSnapshot(r)
	if e != nil {
		return "", "", e
	}
	a := ApprovalPlan{1, "slides-new-publication", p, path, digest, snap}
	dir, e := planner.ReserveOutputDir(p.ArtifactRoot, o.OutputDir)
	if e != nil {
		return "", "", e
	}
	md := fmt.Sprintf("# Proposed slide publication\n\nGET-only plan. Review the staged PDF and exact target before confirming publication.\n\n- Proposal: %s\n- Meeting: `%s`; group: `%s`; session ID: `%s`\n- Requested session label: %s\n- Title: %s\n- New document: `%s`, expected revision `00`\n- Artifact SHA-256: `%s` (%d bytes)\n\nApproval publishes this slide file and can trigger normal platform notifications/integrations. No abstract update is requested. The server lacks atomic create-if-absent protection: coordinate edits.\n", r.ProposalURL, p.Target.Meeting, snap.Group, p.Target.Session, snap.RequestedLabel, p.Mapping["title"], snap.DocumentName, p.Artifact.SHA256, p.Artifact.Bytes)
	if e = writeOperationFiles(dir, "approval-plan", a, md); e != nil {
		return "", "", e
	}
	return filepath.Join(dir, "approval-plan.json"), filepath.Join(dir, "approval-plan.md"), nil
}
func Approve(o ApprovalOptions) (r ApprovalResult, err error) {
	if o.Plan == "" || o.CookieJar == "" || !o.Confirm {
		return r, failed("approve requires plan, cookie-jar, and confirm-publication", false)
	}
	var a ApprovalPlan
	if planner.ReadStructured(o.Plan, &a) != nil || a.SchemaVersion != 1 || a.Operation != "slides-new-publication" {
		return r, failed("invalid approval plan", false)
	}
	p, e := planner.Revalidate(a.Source)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	receipt, _, digest, e := checkedUploadReceipt(a.ReceiptPath, p)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	if digest != a.ReceiptSHA256 {
		return r, failed("upload result changed; generate and review a new approval plan", false)
	}
	path, e := canonicalFile(o.Plan)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	dir := filepath.Dir(path)
	rel, e := filepath.Rel(p.ArtifactRoot, dir)
	if e != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return r, failed("approval result must be outside source inputs", false)
	}
	for _, name := range []string{"approval-result.json", "approval-result.md"} {
		if _, e := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(e) {
			return r, failed("approval result already exists; inspect before retrying", false)
		}
	}
	lock, e := os.OpenFile(filepath.Join(dir, ".approval-in-progress"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return r, failed("another approval attempt exists", false)
	}
	lock.Close()
	defer os.Remove(filepath.Join(dir, ".approval-in-progress"))
	r = ApprovalResult{SchemaVersion: 1, Classification: "preflight", PlanPath: path, ProposalURL: receipt.ProposalURL, DocumentName: a.Snapshot.DocumentName, ArtifactSHA256: p.Artifact.SHA256}
	persist := func() error {
		return writeOperationFiles(dir, "approval-result", r, fmt.Sprintf("# Slide publication result\n\nClassification: **%s**\n\n%s\n\nProposal: %s\n\nDocument: %s\n\nObserved revision: %q. Published and verified: %t. Public file verified: %t.\n\nArtifact SHA-256: `%s`\n", r.Classification, r.Message, r.ProposalURL, r.DocumentURL, r.Revision, r.Published, r.PublicFileVerified, r.ArtifactSHA256))
	}
	defer func() {
		if r.PostAttempted {
			if err != nil {
				r.Classification = "outcome-unknown"
				r.Message = "Approval POST was attempted but publication could not be fully verified. Inspect proposal, document, revision, and history; do not retry automatically."
			}
			if persist() != nil {
				err = failed("approval POST attempted; cannot finalize receipt; inspect server before retry", true)
			}
		}
	}()
	s, close, e := openMaterial(p, o.CookieJar)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	defer close()
	snap, token, e := s.approvalSnapshot(receipt)
	if e != nil {
		return r, failed(e.Error(), false)
	}
	if snap != a.Snapshot {
		return r, failed("approval target or requested scope changed; generate a new plan", false)
	}
	if _, e = planner.Revalidate(a.Source); e != nil {
		return r, failed("source changed during preflight", false)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if w.WriteField("title", p.Mapping["title"]) != nil || w.WriteField("csrfmiddlewaretoken", token) != nil || w.WriteField("approve", "approve") != nil || w.Close() != nil {
		return r, failed("cannot prepare publication request", false)
	}
	req, e := http.NewRequest("POST", p.Target.BaseURL+snap.ProposalRoute, &body)
	if e != nil {
		return r, failed("cannot prepare publication request", false)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", p.Target.BaseURL)
	req.Header.Set("Referer", p.Target.BaseURL+snap.ProposalRoute)
	r.Classification = "post-started"
	r.PostAttempted = true
	r.Message = "Approval POST may reach server; inspect before retrying."
	if persist() != nil {
		r.PostAttempted = false
		return r, failed("cannot reserve approval receipt; no POST sent", false)
	}
	resp, e := s.client.Do(req)
	if e != nil {
		return r, failed("approval POST outcome uncertain; do not retry", true)
	}
	defer resp.Body.Close()
	r.PostHTTPStatus = resp.StatusCode
	location, e := resp.Location()
	if (resp.StatusCode != 302 && resp.StatusCode != 303) || e != nil || location.String() != p.Target.BaseURL+snap.SessionRoute {
		return r, failed("unrecognized approval response; do not retry", true)
	}
	raw, e := s.get(snap.ProposalRoute, 8*1024*1024)
	if e != nil || !approvedPage(raw, snap.DocumentName) {
		return r, failed("cannot verify resolved approval page; do not retry", true)
	}
	d, e := s.publishedDocument(snap)
	if e != nil {
		return r, failed(e.Error(), true)
	}
	r.DocumentID = d.ID.String()
	r.DocumentURL = p.Target.BaseURL + "/doc/" + d.Name + "/"
	r.Revision = d.Rev
	r.Classification = "published"
	r.Published = true
	r.PublicFileVerified = true
	r.Message = "New revision-00 document, exact owning session, approved proposal page, title/group, and signed-out PDF/file bytes verified. No abstract update was requested."
	return r, nil
}
func approvedPage(raw []byte, name string) bool {
	doc, e := html.Parse(bytes.NewReader(raw))
	if e != nil {
		return false
	}
	approved, link, form := false, false, false
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "h1" && text(n) == "These slides have already been approved" {
			approved = true
		}
		if n.Data == "a" && attr(n, "href") == "/doc/"+name+"/" {
			link = true
		}
		if n.Data == "button" && (attr(n, "name") == "approve" || attr(n, "name") == "disapprove") {
			form = true
		}
	})
	return approved && link && !form
}
func (s *materialSession) publishedDocument(snap approvalSnapshot) (d slideIdentity, err error) {
	fail := func(message string) (slideIdentity, error) { return d, errors.New(message) }
	p := s.source
	if e := s.readJSON("/api/v1/doc/document/"+snap.DocumentName+"/", &d); e != nil {
		return fail(e.Error())
	}
	if !positiveID.MatchString(d.ID.String()) || d.Name != snap.DocumentName || d.Title != p.Mapping["title"] || d.Rev != "00" || d.Type != "/api/v1/name/doctypename/slides/" || d.Group != snap.GroupURI {
		return fail("unexpected published document identity or revision; inspect before retrying")
	}
	var fresh struct {
		Name  string `json:"name"`
		Title string `json:"title"`
		Rev   string `json:"rev"`
		State string `json:"state"`
		Group struct {
			Acronym string `json:"acronym"`
		} `json:"group"`
	}
	if e := s.readJSON("/doc/"+d.Name+"/doc.json", &fresh); e != nil {
		return fail(e.Error())
	}
	if fresh.Name != d.Name || fresh.Title != d.Title || fresh.Rev != "00" || fresh.Group.Acronym != snap.Group || !strings.EqualFold(fresh.State, "Active") {
		return fail("current document state or revision disagrees; inspect before retrying")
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
	if e := s.readJSON("/api/v1/meeting/sessionpresentation/?document__name="+d.Name, &links); e != nil {
		return fail(e.Error())
	}
	if links.Meta.Total != 1 || links.Meta.Next != nil || len(links.Objects) != 1 || links.Objects[0].Document != "/api/v1/doc/document/"+d.Name+"/" || links.Objects[0].Session != "/api/v1/meeting/session/"+p.Target.Session+"/" || links.Objects[0].Rev != "00" {
		return fail("published session associations differ from the reviewed single session")
	}
	// A separate cookie-free client proves the observed public download behavior.
	anon, t := localClient(nil)
	defer t.CloseIdleConnections()
	resp, e := anon.Get(p.Target.BaseURL + "/meeting/" + p.Target.Meeting + "/materials/" + d.Name + "-00" + p.Artifact.Extension)
	if e != nil {
		return fail("cannot verify signed-out published file")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fail("published file is not available to signed-out reader")
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, p.Artifact.Bytes+1))
	h := sha256.Sum256(raw)
	if e != nil || int64(len(raw)) != p.Artifact.Bytes || hex.EncodeToString(h[:]) != p.Artifact.SHA256 {
		return fail("signed-out published bytes differ from the reviewed artifact")
	}
	return d, nil
}
