package upload

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/editor"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

type MinutesUploadOptions struct{ MinutesPlan, SnapshotReceipt, PublishFormat, OutputDir string }
type MinutesUploadInput struct {
	Kind       string                `json:"kind"`
	Binding    minutes.FileBinding   `json:"binding"`
	SourceRoot string                `json:"source_root"`
	Source     minutes.Source        `json:"source"`
	Artifact   minutes.ConvertedFile `json:"artifact"`
	Target     planner.MappedTarget  `json:"target"`
	Warnings   []string              `json:"source_warnings"`
	Issues     []editor.Issue        `json:"content_issues"`
}
type MinutesLink struct {
	ID       json.Number `json:"id"`
	Session  string      `json:"session_id"`
	Group    string      `json:"group"`
	Meeting  string      `json:"meeting"`
	Revision string      `json:"revision"`
}
type MinutesCurrent struct {
	ID               json.Number   `json:"id"`
	Name             string        `json:"name"`
	Title            string        `json:"title"`
	Revision         string        `json:"revision"`
	UploadedFilename string        `json:"uploaded_filename"`
	SHA256           string        `json:"sha256"`
	Bytes            int64         `json:"bytes"`
	DocumentURL      string        `json:"document_url"`
	Links            []MinutesLink `json:"linked_sessions"`
}
type MinutesUploadPlan struct {
	SchemaVersion           int                `json:"schema_version"`
	Operation               string             `json:"operation"`
	Input                   MinutesUploadInput `json:"input"`
	PublishFormat           string             `json:"publish_minutes_format"`
	ProposedAction          string             `json:"proposed_action"`
	FormRoute               string             `json:"form_route"`
	Current                 *MinutesCurrent    `json:"current_minutes"`
	NextRevision            string             `json:"expected_next_revision"`
	TargetVerifiedOnline    bool               `json:"target_verified_online"`
	Authenticated           bool               `json:"authenticated"`
	PermissionsChecked      bool               `json:"permissions_checked"`
	ActorVerified           bool               `json:"actor_verified"`
	EligibleForUpload       bool               `json:"eligible_for_upload"`
	UploadImplemented       bool               `json:"upload_implemented"`
	ServerMutationAttempted bool               `json:"server_mutation_attempted"`
	TeamApprovalVerified    bool               `json:"team_approval_verified"`
	CheckedAt               string             `json:"checked_at"`
	Blockers                []string           `json:"blockers"`
}

func minutesHash(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }

func minutesUploadFile(format string) (extension, contentType string) {
	switch format {
	case "markdown":
		return ".md", "text/plain"
	case "pdf":
		return ".pdf", "application/pdf"
	case "text":
		return ".txt", "text/plain"
	case "html":
		return ".html", "text/html"
	case "htm":
		return ".htm", "text/html"
	default:
		return "", ""
	}
}

func guardedOnlyFormat(format string) bool {
	return format == "html" || format == "htm"
}

func loadMinutesUploadInput(o MinutesUploadOptions) (MinutesUploadInput, []byte, []string, error) {
	var input MinutesUploadInput
	extension, _ := minutesUploadFile(o.PublishFormat)
	if (o.MinutesPlan == "") == (o.SnapshotReceipt == "") || extension == "" {
		return input, nil, nil, errors.New("upload-plan requires exactly one input and explicit --publish-minutes-format markdown, pdf, text, html or htm")
	}
	if o.PublishFormat != "markdown" && o.SnapshotReceipt != "" {
		return input, nil, nil, errors.New("received snapshots support markdown only; other formats require --minutes-plan")
	}
	var content []byte
	var roots []string
	if o.MinutesPlan != "" {
		preparedFormat := o.PublishFormat
		if guardedOnlyFormat(preparedFormat) {
			preparedFormat = "html"
		}
		readPrepared := minutes.ReadPrepared
		switch preparedFormat {
		case "pdf":
			readPrepared = minutes.ReadPreparedPDF
		case "text":
			readPrepared = minutes.ReadPreparedText
		case "html":
			readPrepared = minutes.ReadPreparedHTML
		}
		p, err := readPrepared(o.MinutesPlan)
		if err != nil {
			return input, nil, nil, err
		}
		artifact, selected := p.Markdown, p.MarkdownBytes
		switch preparedFormat {
		case "pdf":
			artifact, selected = p.PDF, p.PDFBytes
		case "text":
			artifact, selected = p.Text, p.TextBytes
		case "html":
			artifact, selected = p.HTML, p.HTMLBytes
		}
		if artifact.Path == "" || (p.Plan.PublishFormat != "" && p.Plan.PublishFormat != preparedFormat) {
			return input, nil, nil, fmt.Errorf("selected prepared %s is unavailable or disagrees with the recorded publication format", o.PublishFormat)
		}
		input = MinutesUploadInput{Kind: "prepared-derivative", Binding: p.Binding, SourceRoot: p.Plan.SourceRoot,
			Source: p.Plan.Source, Artifact: artifact, Target: p.Plan.Target, Warnings: p.Plan.Warnings}
		input.Artifact.Path = filepath.Join(filepath.Dir(p.Binding.Path), artifact.Path)
		content, roots = selected, []string{p.Plan.SourceRoot, filepath.Dir(p.Binding.Path)}
		for _, d := range p.Plan.Derivatives {
			if d.Format != preparedFormat || len(d.Files) <= 1 {
				continue
			}
			if o.PublishFormat != "markdown" {
				return input, nil, nil, errors.New("the selected upload requires a single standalone prepared file")
			}
			input.Issues = append(input.Issues, editor.Issue{Code: "local_assets_not_uploaded"})
		}
	} else {
		r, err := editor.ReadReceived(o.SnapshotReceipt)
		if err != nil {
			return input, nil, nil, err
		}
		p, err := minutes.ReadPrepared(r.Receipt.MinutesPlan.Path)
		if err != nil {
			return input, nil, nil, err
		}
		input = MinutesUploadInput{Kind: "received-snapshot", Binding: r.Binding, SourceRoot: p.Plan.SourceRoot,
			Source: r.Receipt.Source, Artifact: r.Receipt.Markdown, Target: r.Receipt.Target, Warnings: p.Plan.Warnings}
		input.Artifact.Path = filepath.Join(filepath.Dir(r.Binding.Path), r.Receipt.Markdown.Path)
		content, roots = r.MarkdownBytes, r.ProtectedRoots
	}
	if o.PublishFormat == "pdf" {
		if len(content) > editor.MaxSnapshotBytes || !bytes.HasPrefix(content, []byte("%PDF-")) {
			return input, nil, nil, errors.New("selected prepared PDF must start with %PDF- and be at most 4 MiB")
		}
	} else if len(content) == 0 || len(content) > editor.MaxSnapshotBytes || !utf8.Valid(content) || bytes.ContainsRune(content, 0) || bytes.HasPrefix(content, []byte{0xef, 0xbb, 0xbf}) {
		return input, nil, nil, fmt.Errorf("selected %s must be nonempty UTF-8 without NUL or BOM, at most 4 MiB; no normalization or fallback occurs", o.PublishFormat)
	} else if o.PublishFormat == "markdown" {
		input.Issues = append(input.Issues, editor.MarkdownIssues(content)...)
	}
	if input.Issues == nil {
		input.Issues = []editor.Issue{}
	}
	return input, content, roots, nil
}

type minutesPresentation struct {
	ID       json.Number `json:"id"`
	Document string      `json:"document"`
	Session  string      `json:"session"`
	Rev      string      `json:"rev"`
}

var minutesName = regexp.MustCompile(`^minutes-[a-z0-9]+(?:-[a-z0-9]+)*$`)

func (s *materialSession) observeMinutes(target planner.MappedTarget) (*MinutesCurrent, error) {
	links, err := currentList[minutesPresentation](s, "/api/v1/meeting/sessionpresentation/?session="+target.Session+"&document__type=minutes&limit=2")
	if err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return nil, nil
	}
	if len(links) != 1 {
		return nil, errors.New("session has ambiguous Minutes associations")
	}
	l := links[0]
	const prefix = "/api/v1/doc/document/"
	if !strings.HasPrefix(l.Document, prefix) || !strings.HasSuffix(l.Document, "/") || l.Session != "/api/v1/meeting/session/"+target.Session+"/" || !positiveID.MatchString(l.ID.String()) {
		return nil, errors.New("Minutes association has incompatible identities")
	}
	name := strings.TrimSuffix(strings.TrimPrefix(l.Document, prefix), "/")
	if !minutesName.MatchString(name) {
		return nil, errors.New("unsupported Minutes document name")
	}
	type doc struct {
		slideIdentity
		UploadedFilename string `json:"uploaded_filename"`
	}
	docs, err := currentList[doc](s, "/api/v1/doc/document/?name="+name+"&limit=2")
	if err != nil {
		return nil, err
	}
	owner, err := currentRevisionSession(s, target.Session)
	if err != nil {
		return nil, err
	}
	if len(docs) != 1 {
		return nil, errors.New("Minutes document is absent or ambiguous")
	}
	d := docs[0]
	if !positiveID.MatchString(d.ID.String()) || d.Name != name || d.Type != "/api/v1/name/doctypename/minutes/" || d.Group != owner.Group || d.Rev != l.Rev {
		return nil, errors.New("Minutes document type, owner or revision disagrees with its session")
	}
	if _, err := followingRevision(d.Rev); err != nil {
		return nil, err
	}
	ext := filepath.Ext(d.UploadedFilename)
	if (ext != ".md" && ext != ".txt" && ext != ".html" && ext != ".htm" && ext != ".pdf") || d.UploadedFilename != d.Name+"-"+d.Rev+ext {
		return nil, errors.New("unsupported current Minutes filename")
	}
	all, err := currentList[minutesPresentation](s, "/api/v1/meeting/sessionpresentation/?document__name="+name+"&limit=100")
	if err != nil {
		return nil, err
	}
	current := &MinutesCurrent{ID: d.ID, Name: d.Name, Title: d.Title, Revision: d.Rev, UploadedFilename: d.UploadedFilename,
		DocumentURL: "/doc/" + d.Name + "/", Links: []MinutesLink{}}
	seenID, seenSession := map[string]bool{}, map[string]bool{}
	for _, v := range all {
		id, ok := sessionID(v.Session)
		if !ok || !positiveID.MatchString(v.ID.String()) || seenID[v.ID.String()] || seenSession[id] || v.Document != l.Document || v.Rev != d.Rev {
			return nil, errors.New("Minutes has duplicate, stale or incompatible session links")
		}
		if id == target.Session && v.ID != l.ID {
			return nil, errors.New("selected Minutes association changed during observation")
		}
		seenID[v.ID.String()], seenSession[id] = true, true
		session, err := currentRevisionSession(s, id)
		if err != nil {
			return nil, err
		}
		if session.Meeting != owner.Meeting {
			return nil, errors.New("cross-meeting Minutes sharing requires separate review")
		}
		group, err := s.groupAcronym(session.Group)
		if err != nil {
			return nil, err
		}
		current.Links = append(current.Links, MinutesLink{v.ID, id, group, target.Meeting, v.Rev})
	}
	if !seenID[l.ID.String()] || !seenSession[target.Session] {
		return nil, errors.New("Minutes links changed during observation")
	}
	sort.Slice(current.Links, func(i, j int) bool { return current.Links[i].Session < current.Links[j].Session })
	raw, err := s.get("/meeting/"+target.Meeting+"/materials/"+d.UploadedFilename, 64<<20)
	if err != nil || (len(raw) == 0 && ext != ".html" && ext != ".htm") {
		return nil, errors.New("current Minutes bytes could not be read")
	}
	current.SHA256, current.Bytes = minutesHash(raw), int64(len(raw))
	return current, nil
}

// PlanMinutesUpload observes public target state using anonymous GET only.
// It records no cookie, CSRF token, authority grant or publication approval.
func PlanMinutesUpload(o MinutesUploadOptions) (planPath, reportPath string, err error) {
	input, content, roots, err := loadMinutesUploadInput(o)
	if err != nil {
		return "", "", err
	}
	abs, err := reserveMinutesOutput(input.SourceRoot, o.OutputDir, roots)
	if err != nil {
		return "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(abs))
		}
	}()
	client, transport := localClient(nil)
	defer transport.CloseIdleConnections()
	p := planner.Plan{Target: planner.Target{BaseURL: input.Target.BaseURL, Meeting: input.Target.Meeting, Session: input.Target.Session},
		TargetMap: &planner.TargetBinding{Record: planner.TargetRecord{SourceName: input.Source.Name, Target: input.Target}}}
	s := &materialSession{client: client, source: p}
	if _, err = s.checkTarget(); err != nil {
		return "", "", err
	}
	current, err := s.observeMinutes(input.Target)
	if err != nil {
		return "", "", err
	}
	plan := newMinutesUploadPlan(input, current, o.PublishFormat, time.Now().UTC().Format(time.RFC3339Nano))
	// Refuse changed inputs across the GET sequence; this is not an atomic
	// source/server transaction and must be repeated before any later write.
	fresh, freshContent, _, err := loadMinutesUploadInput(o)
	if err != nil || !reflect.DeepEqual(input, fresh) || !bytes.Equal(content, freshContent) {
		return "", "", errors.New("Minutes upload input changed during observation")
	}
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return "", "", err
	}
	for _, file := range []struct {
		name string
		data []byte
	}{{"minutes-upload-plan.json", append(raw, '\n')}, {"minutes-upload-plan.md", []byte(minutesUploadReport(plan))}} {
		f, e := os.OpenFile(filepath.Join(abs, file.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return "", "", e
		}
		_, writeErr := f.Write(file.data)
		err = errors.Join(writeErr, f.Sync(), f.Close())
		if err != nil {
			return "", "", err
		}
	}
	success = true
	return filepath.Join(abs, "minutes-upload-plan.json"), filepath.Join(abs, "minutes-upload-plan.md"), nil
}

func minutesUploadReport(p MinutesUploadPlan) string {
	safe := func(s string) string {
		return strings.NewReplacer("\\", "\\\\", "`", "\\`", "[", "\\[", "]", "\\]", "!", "\\!", "*", "\\*", "_", "\\_", "<", "&lt;", ">", "&gt;", "\r", " ", "\n", " ", "|", "\\|").Replace(s)
	}
	var b strings.Builder
	b.WriteString("# Read-only Minutes upload plan\n\nOnly anonymous GET requests were made. No account, upload permission or acting person was verified. No material was submitted or approved.\n\n")
	fmt.Fprintf(&b, "Input: %s\n\nSelected artifact: %s\n\nSHA-256: `%s` (%d bytes)\n\nExplicit format: %s\n\n", p.Input.Kind, safe(p.Input.Artifact.Path), p.Input.Artifact.SHA256, p.Input.Artifact.Bytes, p.PublishFormat)
	fmt.Fprintf(&b, "Target: %s · group %s · meeting %s · session %s\n\nProposed action: %s; expected next revision %s.\n\n", safe(p.Input.Target.BaseURL), safe(p.Input.Target.Group), safe(p.Input.Target.Meeting), safe(p.Input.Target.Session), p.ProposedAction, p.NextRevision)
	if p.Current == nil {
		b.WriteString("No Minutes association was found at observation time.\n\n")
	} else {
		fmt.Fprintf(&b, "Current Minutes: [%s](%s), revision %s, SHA-256 `%s` (%d bytes).\n\n", safe(p.Current.Name), p.Current.DocumentURL, p.Current.Revision, p.Current.SHA256, p.Current.Bytes)
		for _, l := range p.Current.Links {
			fmt.Fprintf(&b, "- Affected session %s · group %s · meeting %s · revision %s\n", l.Session, safe(l.Group), safe(l.Meeting), l.Revision)
		}
		b.WriteByte('\n')
	}
	b.WriteString("## Blockers\n\n")
	for _, v := range p.Blockers {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	b.WriteString("\n## Content and source review\n\n")
	for _, v := range p.Input.Issues {
		fmt.Fprintf(&b, "- %s: %s\n", v.Code, safe(v.Reference))
	}
	for _, v := range p.Input.Warnings {
		fmt.Fprintf(&b, "- %s\n", safe(v))
	}
	b.WriteString("\nA future confirmed form submission immediately changes active Minutes. An identical uncertain POST must not be retried automatically: it can allocate another revision. Shared Minutes and replacement need separate scope support. This observation is not atomic and may become stale; all inputs, current revision, links, permissions and actor must be rechecked before any write. Team approval and MCP numbering remain separate.\n")
	return b.String()
}
