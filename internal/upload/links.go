package upload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

type RelatedResource struct {
	Tag         string `json:"tag"`
	Value       string `json:"value"`
	Description string `json:"description"`
}
type relatedSessionLink struct {
	ID       json.Number `json:"id"`
	Document string      `json:"document"`
	Session  string      `json:"session"`
	Rev      string      `json:"rev"`
	Order    int         `json:"order"`
}
type LinksPlan struct {
	SchemaVersion int                  `json:"schema_version"`
	Operation     string               `json:"operation"`
	Source        planner.Plan         `json:"source"`
	Document      slideIdentity        `json:"document"`
	Abstract      string               `json:"unchanged_abstract"`
	Authors       []AuthorEntry        `json:"unchanged_authors"`
	Sessions      []relatedSessionLink `json:"unchanged_session_links"`
	Actor         AttributionActor     `json:"operation_actor"`
	SourceLinks   []string             `json:"source_links"`
	Before        []RelatedResource    `json:"before_resources"`
	After         []RelatedResource    `json:"after_resources"`
}
type LinksOptions struct {
	Plan, CookieJar, Document, OutputDir string
	Confirm                              bool
}
type LinksResult struct {
	SchemaVersion  int               `json:"schema_version"`
	Classification string            `json:"classification"`
	DocumentURL    string            `json:"document_url"`
	Actor          AttributionActor  `json:"operation_actor"`
	Before         []RelatedResource `json:"before_resources"`
	After          []RelatedResource `json:"after_resources"`
	PostAttempted  bool              `json:"post_attempted"`
	Verified       bool              `json:"verified"`
	Message        string            `json:"message"`
}

var resourceLine = regexp.MustCompile(`^(\S+)\s+(\S+)(?:\s+(.*))?$`)
var resourceTag = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func linksRoute(name string) string { return "/doc/" + name + "/edit/resources/" }
func sourceLinks(p planner.Plan) ([]string, error) {
	var links []string
	if raw := p.RetainedMetadata["links"]; len(raw) == 0 || json.Unmarshal(raw, &links) != nil || len(links) == 0 || len(links) > 50 {
		return nil, errors.New("related-link mapping requires 1 to 50 source URL strings")
	}
	for _, value := range links {
		u, err := url.Parse(value)
		if err != nil || len(value) > 2083 || strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, errors.New("source related links must be HTTP(S) URLs without credentials or whitespace")
		}
	}
	return links, nil
}
func parseResourceText(value string) ([]RelatedResource, error) {
	rows := []RelatedResource{}
	value = strings.ReplaceAll(value, "\r\n", "\n")
	for _, line := range strings.Split(value, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		match := resourceLine.FindStringSubmatch(line)
		if match == nil || !resourceTag.MatchString(match[1]) || strings.IndexFunc(match[2], unicode.IsControl) >= 0 {
			return nil, errors.New("existing resource line cannot be preserved")
		}
		description := strings.Trim(match[3], "()")
		if len(description) > 255 || strings.IndexFunc(description, unicode.IsControl) >= 0 {
			return nil, errors.New("existing resource description cannot be preserved")
		}
		rows = append(rows, RelatedResource{match[1], match[2], description})
	}
	if len(rows) > 100 {
		return nil, errors.New("too many existing resources")
	}
	return rows, nil
}
func resourceText(rows []RelatedResource) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		line := row.Tag + " " + row.Value
		if row.Description != "" {
			line += " (" + row.Description + ")"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
func mergeRelated(before []RelatedResource, links []string) []RelatedResource {
	after := append([]RelatedResource{}, before...)
	seen := map[string]bool{}
	for _, row := range before {
		if row.Tag == "webpage" {
			seen[row.Value] = true
		}
	}
	for _, link := range links {
		if !seen[link] {
			after = append(after, RelatedResource{Tag: "webpage", Value: link})
			seen[link] = true
		}
	}
	return after
}
func parseResources(raw []byte, route string) ([]RelatedResource, string, error) {
	tree, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, "", errors.New("cannot parse resource editor")
	}
	type foundForm struct{ value, token string }
	found := []foundForm{}
	walk(tree, func(n *html.Node) {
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
			if (name != "resources" && name != "csrfmiddlewaretoken" && name != "submit") || fields[name] != nil {
				valid = false
			}
			fields[name] = f
		})
		v, c := fields["resources"], fields["csrfmiddlewaretoken"]
		if !valid || v == nil || v.Data != "textarea" || c == nil || c.Data != "input" || attr(c, "type") != "hidden" {
			return
		}
		token := attr(c, "value")
		if len(token) < 8 || len(token) > 1024 || strings.ContainsAny(token, "\r\n") {
			return
		}
		var value strings.Builder
		walk(v, func(node *html.Node) {
			if node.Type == html.TextNode {
				value.WriteString(node.Data)
			}
		})
		found = append(found, foundForm{value.String(), token})
	})
	if len(found) != 1 {
		return nil, "", errors.New("resource form shape unsupported or ambiguous")
	}
	rows, err := parseResourceText(found[0].value)
	return rows, found[0].token, err
}
func sameResources(a, b []RelatedResource) bool {
	// API order is not the form order; compare a multiset without dropping duplicates.
	keys := func(rows []RelatedResource) []string {
		out := []string{}
		for _, r := range rows {
			v, _ := json.Marshal(r)
			out = append(out, string(v))
		}
		sort.Strings(out)
		return out
	}
	return reflect.DeepEqual(keys(a), keys(b))
}
func (s *materialSession) linksSnapshot(name string) (LinksPlan, string, error) {
	var snap LinksPlan
	d, abstract, authors, _, err := s.attributionSnapshot(name)
	if err != nil {
		return snap, "", err
	}
	snap.Document = d
	snap.Abstract = abstract
	snap.Authors = authors
	sessions, err := currentList[relatedSessionLink](s, "/api/v1/meeting/sessionpresentation/?document__name="+name+"&limit=100")
	if err != nil {
		return snap, "", err
	}
	for _, link := range sessions {
		if !personID.MatchString(link.ID.String()) || link.Document != "/api/v1/doc/document/"+name+"/" || !validDateRoute(link.Session, "session") {
			return snap, "", errors.New("session association snapshot incompatible")
		}
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].ID.String() < sessions[j].ID.String() })
	snap.Sessions = sessions
	raw, err := s.get(linksRoute(name), 1024*1024)
	if err != nil {
		return snap, "", err
	}
	rows, token, err := parseResources(raw, linksRoute(name))
	if err != nil {
		return snap, "", err
	}
	// Decode names explicitly; display_name is not Go's default DisplayName key.
	apiRows, err := currentList[struct {
		Doc         string `json:"doc"`
		Name        string `json:"name"`
		Value       string `json:"value"`
		Description string `json:"display_name"`
	}](s, "/api/v1/doc/docextresource/?doc__name="+name+"&limit=100")
	if err != nil {
		return snap, "", err
	}
	existing := []RelatedResource{}
	for _, row := range apiRows {
		prefix := "/api/v1/name/extresourcename/"
		if row.Doc != "/api/v1/doc/document/"+name+"/" || !strings.HasPrefix(row.Name, prefix) || !strings.HasSuffix(row.Name, "/") {
			return snap, "", errors.New("resource API identity mismatch")
		}
		tag := strings.TrimSuffix(strings.TrimPrefix(row.Name, prefix), "/")
		if !resourceTag.MatchString(tag) {
			return snap, "", errors.New("resource tag incompatible")
		}
		existing = append(existing, RelatedResource{tag, row.Value, row.Description})
	}
	if !sameResources(rows, existing) {
		return snap, "", errors.New("resource editor and API disagree; existing resources cannot be preserved safely")
	}
	snap.Before = rows
	return snap, token, nil
}
func (s *materialSession) relatedWebpageTag() error {
	var tag struct {
		Slug string `json:"slug"`
		Type string `json:"type"`
		Used bool   `json:"used"`
	}
	if err := s.readJSON("/api/v1/name/extresourcename/webpage/", &tag); err != nil || tag.Slug != "webpage" || tag.Type != "/api/v1/name/extresourcetypename/url/" || !tag.Used {
		return errors.New("webpage URL resource tag is not available")
	}
	return nil
}

func PlanLinks(o LinksOptions) (string, string, error) {
	if o.Plan == "" || o.CookieJar == "" || o.Document == "" || o.OutputDir == "" {
		return "", "", errors.New("links-plan requires source plan, document, cookie-jar, and output-dir")
	}
	p, err := reviewedSource(o.Plan)
	if err != nil {
		return "", "", err
	}
	selected, err := sourceLinks(p)
	if err != nil {
		return "", "", err
	}
	s, close, err := openMaterial(p, o.CookieJar)
	if err != nil {
		return "", "", err
	}
	defer close()
	actor, err := s.attributionActor()
	if err != nil {
		return "", "", err
	}
	plan, _, err := s.linksSnapshot(o.Document)
	if err != nil {
		return "", "", err
	}
	plan.SchemaVersion = 1
	plan.Operation = "slides-related-links-update"
	plan.Source = p
	plan.Actor = actor
	plan.SourceLinks = selected
	plan.After = mergeRelated(plan.Before, selected)
	if sameResources(plan.Before, plan.After) {
		return "", "", errors.New("source related links already present; no update needed")
	}
	if len(plan.After) > 100 {
		return "", "", errors.New("too many proposed resources")
	}
	if err = s.relatedWebpageTag(); err != nil {
		return "", "", err
	}
	dir, err := planner.ReserveOutputDir(p.ArtifactRoot, o.OutputDir)
	if err != nil {
		return "", "", err
	}
	md := fmt.Sprintf("# Proposed slide related links\n\nGET-only plan for `%s`. Generic webpage links are added in source order; existing resources are preserved. No link purpose is inferred. Review before confirmed links-update.\n\n## Before\n\n```text\n%s\n```\n\n## After\n\n```text\n%s\n```\n\nThe server replaces the complete collection and has no atomic compare-and-swap. Coordinate concurrent edits. Resources are current-document metadata, not revision snapshots. Actual actor: %s (%s).\n", plan.Document.Name, resourceText(plan.Before), resourceText(plan.After), actor.Name, actor.Account)
	if err = writeOperationFiles(dir, "links-plan", plan, md); err != nil {
		return "", "", err
	}
	return filepath.Join(dir, "links-plan.json"), filepath.Join(dir, "links-plan.md"), nil
}
func UpdateLinks(o LinksOptions) (result LinksResult, err error) {
	if o.Plan == "" || o.CookieJar == "" || !o.Confirm {
		return result, failed("links-update requires plan, cookie-jar, and confirm-links", false)
	}
	var plan LinksPlan
	if planner.ReadStructured(o.Plan, &plan) != nil || plan.SchemaVersion != 1 || plan.Operation != "slides-related-links-update" {
		return result, failed("invalid related-links plan", false)
	}
	source, e := planner.Revalidate(plan.Source)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	selected, e := sourceLinks(source)
	if e != nil || !reflect.DeepEqual(selected, plan.SourceLinks) || !reflect.DeepEqual(mergeRelated(plan.Before, selected), plan.After) || sameResources(plan.Before, plan.After) || len(plan.After) > 100 {
		return result, failed("related-link mapping differs from source or is invalid", false)
	}
	s, close, e := openMaterial(source, o.CookieJar)
	if e != nil {
		return result, failed(e.Error(), false)
	}
	defer close()
	actor, e := s.attributionActor()
	if e != nil || actor != plan.Actor {
		return result, failed("operation account changed or is unavailable", false)
	}
	if e = s.relatedWebpageTag(); e != nil {
		return result, failed(e.Error(), false)
	}
	before, token, e := s.linksSnapshot(plan.Document.Name)
	if e != nil || before.Document != plan.Document || before.Abstract != plan.Abstract || !reflect.DeepEqual(before.Authors, plan.Authors) || !reflect.DeepEqual(before.Sessions, plan.Sessions) || !reflect.DeepEqual(before.Before, plan.Before) {
		return result, failed("document, resources, authors, or sessions changed; prepare a new plan", false)
	}
	path, e := canonicalFile(o.Plan)
	if e != nil {
		return result, failed("cannot resolve links plan", false)
	}
	dir := filepath.Dir(path)
	rel, e := filepath.Rel(source.ArtifactRoot, dir)
	if e != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return result, failed("links results must be outside input artifacts", false)
	}
	for _, name := range []string{"links-result.json", "links-result.md"} {
		if _, e = os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(e) {
			return result, failed("related-link attempt already exists; inspect before retrying", false)
		}
	}
	lock, e := os.OpenFile(filepath.Join(dir, ".links-in-progress"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return result, failed("another related-link attempt exists", false)
	}
	lock.Close()
	defer os.Remove(lock.Name())
	result = LinksResult{SchemaVersion: 1, Classification: "preflight", DocumentURL: source.Target.BaseURL + "/doc/" + plan.Document.Name + "/", Actor: actor, Before: plan.Before, After: plan.After, Message: "No POST attempted."}
	persist := func() error {
		return writeOperationFiles(dir, "links-result", result, fmt.Sprintf("# Related-link result\n\nClassification: **%s**\n\n%s\n\nDocument: %s\n\nActual account: %s (%s).\n", result.Classification, result.Message, result.DocumentURL, actor.Name, actor.Account))
	}
	defer func() {
		if result.PostAttempted {
			if err != nil {
				result.Classification = "outcome-unknown"
				result.Message = "POST attempted but not verified. Inspect resources and history; do not retry automatically."
			}
			if persist() != nil {
				err = failed("POST attempted; cannot finalize related-link receipt; inspect server", true)
			}
		}
	}()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if writer.WriteField("resources", resourceText(plan.After)) != nil || writer.WriteField("csrfmiddlewaretoken", token) != nil || writer.Close() != nil {
		return result, failed("cannot prepare related-link form", false)
	}
	route := linksRoute(plan.Document.Name)
	request, e := http.NewRequest("POST", source.Target.BaseURL+route, &body)
	if e != nil {
		return result, failed("cannot prepare related-link request", false)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Origin", source.Target.BaseURL)
	request.Header.Set("Referer", source.Target.BaseURL+route)
	result.Classification = "post-started"
	result.PostAttempted = true
	result.Message = "One related-link POST may reach the server; inspect before retrying."
	if e = persist(); e != nil {
		result.PostAttempted = false
		return result, failed("cannot reserve related-link receipt; no POST sent", false)
	}
	response, e := s.client.Do(request)
	if e != nil {
		return result, failed("related-link response unavailable", true)
	}
	response.Body.Close()
	location := response.Header.Get("Location")
	want := "/doc/" + plan.Document.Name + "/"
	if (response.StatusCode != 302 && response.StatusCode != 303) || (location != want && location != source.Target.BaseURL+want) {
		return result, failed("unrecognized related-link response", true)
	}
	after, _, e := s.linksSnapshot(plan.Document.Name)
	if e != nil || after.Document != plan.Document || after.Abstract != plan.Abstract || !reflect.DeepEqual(after.Authors, plan.Authors) || !reflect.DeepEqual(after.Sessions, plan.Sessions) || !sameResources(after.Before, plan.After) {
		return result, failed("related-link save or surrounding metadata could not be verified", true)
	}
	result.Classification = "links-updated"
	result.Verified = true
	result.Message = "Related resources verified; existing resources, authors, all session associations, title, abstract, revision, and served slide bytes preserved."
	return result, nil
}
