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
	"strconv"
	"strings"
	"unicode"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"golang.org/x/net/html"
)

// Attribution is separate from upload: the server retains the authenticated
// upload actor. This adapter adds explicitly reviewed content authors only.
type AttributionPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type AttributionActor struct {
	Account string `json:"account"`
	Name    string `json:"name"`
}
type AuthorEntry struct {
	Person      string `json:"person_id"`
	Email       string `json:"email_id"`
	Affiliation string `json:"affiliation"`
	Country     string `json:"country"`
}
type AttributionPlan struct {
	SchemaVersion int                 `json:"schema_version"`
	Operation     string              `json:"operation"`
	Source        planner.Plan        `json:"source"`
	Document      slideIdentity       `json:"document"`
	Abstract      string              `json:"unchanged_abstract"`
	Actor         AttributionActor    `json:"operation_actor"`
	OnBehalfOf    []string            `json:"on_behalf_of_person_ids"`
	Selected      []AttributionPerson `json:"selected_authors"`
	Before        []AuthorEntry       `json:"before_authors"`
	After         []AuthorEntry       `json:"after_authors"`
}
type AttributionOptions struct {
	Plan, CookieJar, Document, OutputDir string
	OnBehalfOf                           []string
	Confirm                              bool
}
type AttributionResult struct {
	SchemaVersion  int                 `json:"schema_version"`
	Classification string              `json:"classification"`
	DocumentURL    string              `json:"document_url"`
	Actor          AttributionActor    `json:"operation_actor"`
	Selected       []AttributionPerson `json:"selected_authors"`
	PostAttempted  bool                `json:"post_attempted"`
	Verified       bool                `json:"verified"`
	Message        string              `json:"message"`
}

var personID = regexp.MustCompile(`^[1-9][0-9]*$`)

func authorRoute(name string) string { return "/doc/" + name + "/edit/authors/" }

func validCredit(value string) bool {
	return strings.TrimSpace(value) != "" && len(value) <= 512 && strings.IndexFunc(value, unicode.IsControl) < 0
}

// actor reads only the existing authenticated account form. Names are never
// inferred from GitHub, commit identity, filenames, or the slide title.
func (s *materialSession) attributionActor() (AttributionActor, error) {
	var actor AttributionActor
	raw, err := s.get(profileRoute, 1024*1024)
	if err != nil {
		return actor, errors.New("cannot read authenticated account for attribution")
	}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return actor, errors.New("cannot parse authenticated account")
	}
	var names, accounts []string
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "input" && attr(n, "name") == "name" {
			names = append(names, attr(n, "value"))
		}
		if n.Data != "div" || !hasClass(n, "row") {
			return
		}
		label := false
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && child.Data == "label" && text(child) == "User name" {
				label = true
			}
		}
		if label {
			walk(n, func(child *html.Node) {
				if child.Type == html.ElementNode && child.Data == "p" && hasClass(child, "form-control-plaintext") {
					accounts = append(accounts, text(child))
				}
			})
		}
	})
	if len(names) != 1 || len(accounts) != 1 || !validCredit(names[0]) || !validCredit(accounts[0]) {
		return actor, errors.New("authenticated account shape unsupported or ambiguous")
	}
	return AttributionActor{accounts[0], names[0]}, nil
}

func hasClass(n *html.Node, class string) bool {
	for _, value := range strings.Fields(attr(n, "class")) {
		if value == class {
			return true
		}
	}
	return false
}
func hasAttribute(n *html.Node, name string) bool {
	for _, a := range n.Attr {
		if a.Key == name {
			return true
		}
	}
	return false
}

func (s *materialSession) attributionPerson(id string) (AttributionPerson, error) {
	var value struct {
		ID   json.Number `json:"id"`
		Name string      `json:"name"`
	}
	if !personID.MatchString(id) {
		return AttributionPerson{}, errors.New("explicit positive Person ID required")
	}
	if s.readJSON("/api/v1/person/person/"+id+"/", &value) != nil || value.ID.String() != id || !validCredit(value.Name) {
		return AttributionPerson{}, errors.New("Person identity is missing or incompatible")
	}
	return AttributionPerson{id, value.Name}, nil
}

func (s *materialSession) defaultAttributionPerson(actor AttributionActor) (AttributionPerson, error) {
	var page struct {
		Meta struct {
			Total int     `json:"total_count"`
			Next  *string `json:"next"`
		} `json:"meta"`
		Objects []struct {
			ID   json.Number `json:"id"`
			Name string      `json:"name"`
		} `json:"objects"`
	}
	if s.readJSON("/api/v1/person/person/?name="+url.QueryEscape(actor.Name)+"&limit=2", &page) != nil || page.Meta.Total != 1 || page.Meta.Next != nil || len(page.Objects) != 1 || page.Objects[0].Name != actor.Name {
		return AttributionPerson{}, errors.New("account name does not resolve to one Person; select an explicit --on-behalf-of Person ID")
	}
	p, err := s.attributionPerson(page.Objects[0].ID.String())
	if err != nil || p.Name != actor.Name {
		return AttributionPerson{}, errors.New("account Person lookup changed or is ambiguous")
	}
	return p, nil
}

func (s *materialSession) selectAttribution(source planner.Plan, actor AttributionActor, ids []string) ([]AttributionPerson, error) {
	var presenters []string
	if raw := source.RetainedMetadata["presenters"]; len(raw) != 0 && json.Unmarshal(raw, &presenters) != nil {
		return nil, errors.New("source presenters must be a string array")
	}
	if len(presenters) > 20 || len(ids) > 20 {
		return nil, errors.New("at most 20 explicit authors are supported")
	}
	for _, name := range presenters {
		if !validCredit(name) {
			return nil, errors.New("source presenter name is empty or invalid")
		}
	}
	if len(ids) == 0 {
		if len(presenters) > 1 || (len(presenters) == 1 && !strings.EqualFold(strings.TrimSpace(presenters[0]), strings.TrimSpace(actor.Name))) {
			return nil, errors.New("source presenter differs from the account; select --on-behalf-of Person IDs in source order")
		}
		p, err := s.defaultAttributionPerson(actor)
		return []AttributionPerson{p}, err
	}
	if len(presenters) != 0 && len(ids) != len(presenters) {
		return nil, errors.New("explicit Person IDs must cover every source presenter in order")
	}
	selected := make([]AttributionPerson, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return nil, errors.New("duplicate selected Person ID")
		}
		seen[id] = true
		p, err := s.attributionPerson(id)
		if err != nil {
			return nil, err
		}
		selected = append(selected, p)
	}
	return selected, nil
}

// parseAuthors preserves existing credit and optional author fields. It ignores
// only the installed form's explicitly identified empty-row JavaScript template.
func parseAuthors(raw []byte, route string) ([]AuthorEntry, string, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, "", errors.New("cannot parse author form")
	}
	var forms []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && attr(n, "id") == "authors-form" && strings.EqualFold(attr(n, "method"), "post") && (attr(n, "action") == "" || attr(n, "action") == route) {
			forms = append(forms, n)
		}
	})
	if len(forms) != 1 {
		return nil, "", errors.New("supported author form not found; Secretariat access is required")
	}
	fields := map[string]string{}
	invalid := false
	var collect func(*html.Node)
	collect = func(n *html.Node) {
		if n.Type == html.ElementNode && attr(n, "id") == "empty-author-form" {
			return
		}
		if n.Type == html.ElementNode && (n.Data == "input" || n.Data == "select" || n.Data == "textarea" || n.Data == "button") {
			name := attr(n, "name")
			if name != "" {
				if _, exists := fields[name]; exists || hasAttribute(n, "disabled") {
					invalid = true
				}
				value := attr(n, "value")
				if n.Data == "textarea" {
					value = text(n)
				}
				if n.Data == "input" && attr(n, "type") == "checkbox" {
					value = ""
					if hasAttribute(n, "checked") {
						invalid = true
					}
				}
				if n.Data == "select" {
					var selected []string
					walk(n, func(option *html.Node) {
						if option.Type == html.ElementNode && option.Data == "option" && hasAttribute(option, "selected") {
							selected = append(selected, attr(option, "value"))
						}
					})
					// Datatracker's Select2 person widget stores initial choices in
					// data-pre, not selected <option> elements. Read that explicit
					// initial state without running or trusting arbitrary JavaScript.
					if hasAttribute(n, "data-pre") {
						var pre []struct {
							ID       json.Number `json:"id"`
							Selected bool        `json:"selected"`
						}
						if !strings.HasSuffix(name, "-person") || !hasClass(n, "select2-field") || attr(n, "data-max-entries") != "1" || json.Unmarshal([]byte(attr(n, "data-pre")), &pre) != nil || pre == nil {
							invalid = true
						}
						initial := []string{}
						for _, item := range pre {
							if item.Selected {
								initial = append(initial, item.ID.String())
							}
						}
						if len(selected) != 0 && !reflect.DeepEqual(selected, initial) {
							invalid = true
						}
						selected = initial
					}
					if len(selected) > 1 {
						invalid = true
					}
					value = ""
					if len(selected) == 1 {
						value = selected[0]
					}
				}
				fields[name] = value
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(forms[0])
	count, err := strconv.Atoi(fields["author-INITIAL_FORMS"])
	if invalid || err != nil || count < 0 || count > 50 || fields["author-TOTAL_FORMS"] != strconv.Itoa(count) || fields["author-MIN_NUM_FORMS"] != "0" || fields["author-MAX_NUM_FORMS"] != "1000" {
		return nil, "", errors.New("author form management fields unsupported")
	}
	token := fields["csrfmiddlewaretoken"]
	if len(token) < 8 || len(token) > 1024 || strings.ContainsAny(token, "\r\n") {
		return nil, "", errors.New("author form CSRF missing or incompatible")
	}
	allowed := map[string]bool{"csrfmiddlewaretoken": true, "basis": true, "author-TOTAL_FORMS": true, "author-INITIAL_FORMS": true, "author-MIN_NUM_FORMS": true, "author-MAX_NUM_FORMS": true}
	rows := make([]AuthorEntry, 0, count)
	seen := map[string]bool{}
	for i := 0; i < count; i++ {
		prefix := fmt.Sprintf("author-%d-", i)
		for _, suffix := range []string{"person", "email", "affiliation", "country", "ORDER", "DELETE"} {
			allowed[prefix+suffix] = true
			if _, ok := fields[prefix+suffix]; !ok {
				return nil, "", errors.New("author form row incomplete")
			}
		}
		id := fields[prefix+"person"]
		if !personID.MatchString(id) || seen[id] || fields[prefix+"ORDER"] != strconv.Itoa(i+1) || (fields[prefix+"email"] != "" && !validCredit(fields[prefix+"email"])) {
			return nil, "", errors.New("author form identity or order incompatible")
		}
		seen[id] = true
		rows = append(rows, AuthorEntry{id, fields[prefix+"email"], fields[prefix+"affiliation"], fields[prefix+"country"]})
	}
	for name := range fields {
		if !allowed[name] {
			return nil, "", errors.New("unexpected author form field")
		}
	}
	if _, ok := fields["basis"]; !ok {
		return nil, "", errors.New("author change reason field missing")
	}
	return rows, token, nil
}

func (s *materialSession) attributionSnapshot(name string) (slideIdentity, string, []AuthorEntry, string, error) {
	doc, abstract, _, err := s.snapshot(name)
	if err != nil {
		return doc, "", nil, "", err
	}
	raw, err := s.get(authorRoute(name), 8*1024*1024)
	if err != nil {
		return doc, "", nil, "", errors.New("cannot read author editor; existing Secretariat permission is required")
	}
	rows, token, err := parseAuthors(raw, authorRoute(name))
	return doc, abstract, rows, token, err
}

func addSelectedAuthors(before []AuthorEntry, selected []AttributionPerson) []AuthorEntry {
	after := append([]AuthorEntry{}, before...)
	for _, person := range selected {
		found := false
		for _, entry := range before {
			if entry.Person == person.ID {
				found = true
			}
		}
		if !found {
			after = append(after, AuthorEntry{Person: person.ID})
		}
	}
	return after
}

// PlanAttribution makes GET requests only and never edits source manifests.
func PlanAttribution(o AttributionOptions) (string, string, error) {
	if o.Plan == "" || o.CookieJar == "" || o.Document == "" || o.OutputDir == "" {
		return "", "", errors.New("attribution-plan requires plan, document, cookie-jar, and output-dir")
	}
	source, err := reviewedSource(o.Plan)
	if err != nil {
		return "", "", err
	}
	s, close, err := openMaterial(source, o.CookieJar)
	if err != nil {
		return "", "", err
	}
	defer close()
	actor, err := s.attributionActor()
	if err != nil {
		return "", "", err
	}
	selected, err := s.selectAttribution(source, actor, o.OnBehalfOf)
	if err != nil {
		return "", "", err
	}
	doc, abstract, before, _, err := s.attributionSnapshot(o.Document)
	if err != nil {
		return "", "", err
	}
	after := addSelectedAuthors(before, selected)
	if len(after) > 50 {
		return "", "", errors.New("combined author list exceeds supported limit")
	}
	if reflect.DeepEqual(before, after) {
		return "", "", errors.New("selected authors already present; no attribution update needed")
	}
	ids := append([]string{}, o.OnBehalfOf...)
	plan := AttributionPlan{1, "slides-attribution-update", source, doc, abstract, actor, ids, selected, before, after}
	dir, err := planner.ReserveOutputDir(source.ArtifactRoot, o.OutputDir)
	if err != nil {
		return "", "", err
	}
	md := "# Proposed slide author attribution\n\nGET-only plan. Review the source presenters and selected Person IDs before confirming. Existing authors are preserved. No upload, file revision, abstract, or permission change is requested.\n\n"
	md += fmt.Sprintf("Document: `%s` revision `%s`\n\nAuthenticated operation actor: %s (%s). The server records the real account; author credit does not impersonate the uploader.\n\n", doc.Name, doc.Rev, actor.Name, actor.Account)
	var presenters []string
	_ = json.Unmarshal(source.RetainedMetadata["presenters"], &presenters)
	md += fmt.Sprintf("Source presenters: %q\n\n", presenters)
	for _, p := range selected {
		md += fmt.Sprintf("- Content author/presenter: %s — Person `%s`\n", p.Name, p.ID)
	}
	md += "\nWithout --on-behalf-of, the account defaults to content author only when explicit source credit agrees or is empty. This adds authors through the existing Secretariat form. It does not add a presenter display to Datatracker. Coordinate concurrent author edits: the form has no atomic compare-and-swap.\n"
	if err = writeOperationFiles(dir, "attribution-plan", plan, md); err != nil {
		return "", "", err
	}
	return filepath.Join(dir, "attribution-plan.json"), filepath.Join(dir, "attribution-plan.md"), nil
}

// UpdateAttribution adds reviewed authors through the existing Django form.
// The authenticated account remains the change-event actor; no actor field is sent.
func UpdateAttribution(o AttributionOptions) (result AttributionResult, err error) {
	if !o.Confirm || o.Plan == "" || o.CookieJar == "" {
		return result, failed("attribution-update requires plan, cookie-jar, and confirm-attribution", false)
	}
	var plan AttributionPlan
	if planner.ReadStructured(o.Plan, &plan) != nil || plan.SchemaVersion != 1 || plan.Operation != "slides-attribution-update" {
		return result, failed("invalid attribution plan", false)
	}
	source, err := planner.Revalidate(plan.Source)
	if err != nil {
		return result, failed(err.Error(), false)
	}
	s, close, err := openMaterial(source, o.CookieJar)
	if err != nil {
		return result, failed(err.Error(), false)
	}
	defer close()
	actor, err := s.attributionActor()
	if err != nil || actor != plan.Actor {
		return result, failed("authenticated operation actor changed or is unavailable", false)
	}
	selected, err := s.selectAttribution(source, actor, plan.OnBehalfOf)
	if err != nil || len(plan.After) > 50 || !reflect.DeepEqual(selected, plan.Selected) || !reflect.DeepEqual(addSelectedAuthors(plan.Before, selected), plan.After) || reflect.DeepEqual(plan.Before, plan.After) {
		return result, failed("attribution mapping changed or is invalid; prepare a new plan", false)
	}
	doc, abstract, before, token, err := s.attributionSnapshot(plan.Document.Name)
	if err != nil || doc != plan.Document || abstract != plan.Abstract || !reflect.DeepEqual(before, plan.Before) {
		return result, failed("document or author list changed; prepare a new plan", false)
	}
	path, err := filepath.Abs(o.Plan)
	if err != nil {
		return result, failed("cannot resolve attribution plan", false)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return result, failed("cannot resolve attribution plan", false)
	}
	dir := filepath.Dir(path)
	rel, err := filepath.Rel(source.ArtifactRoot, dir)
	if err != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return result, failed("result directory must be outside artifact inputs", false)
	}
	for _, name := range []string{"attribution-result.json", "attribution-result.md"} {
		if _, e := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(e) {
			return result, failed("attribution attempt already exists; inspect before retrying", false)
		}
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".attribution-in-progress"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, failed("another attribution attempt exists", false)
	}
	lock.Close()
	defer os.Remove(lock.Name())
	result = AttributionResult{SchemaVersion: 1, Classification: "preflight", DocumentURL: source.Target.BaseURL + "/doc/" + doc.Name + "/", Actor: actor, Selected: selected, Message: "No POST attempted."}
	writeResult := func() error {
		return writeOperationFiles(dir, "attribution-result", result, fmt.Sprintf("# Author attribution result\n\nClassification: **%s**\n\n%s\n\nDocument: %s\n\nActual authenticated operation actor: %s (%s). Content authors are separate from uploader history.\n", result.Classification, result.Message, result.DocumentURL, actor.Name, actor.Account))
	}
	defer func() {
		if result.PostAttempted {
			if err != nil {
				result.Classification = "outcome-unknown"
				result.Message = "A POST was attempted but not verified. Inspect authors/history before retrying."
			}
			if e := writeResult(); e != nil {
				err = failed("POST attempted; cannot finalize attribution receipt; inspect server", true)
			}
		}
	}()
	fields := map[string]string{"csrfmiddlewaretoken": token, "basis": "Recorded explicit presentation author credit via dtmap; upload actor unchanged", "author-TOTAL_FORMS": strconv.Itoa(len(plan.After)), "author-INITIAL_FORMS": strconv.Itoa(len(before)), "author-MIN_NUM_FORMS": "0", "author-MAX_NUM_FORMS": "1000"}
	for i, entry := range plan.After {
		prefix := fmt.Sprintf("author-%d-", i)
		for key, value := range map[string]string{"person": entry.Person, "email": entry.Email, "affiliation": entry.Affiliation, "country": entry.Country, "ORDER": strconv.Itoa(i + 1)} {
			fields[prefix+key] = value
		}
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if writer.WriteField(key, fields[key]) != nil {
			return result, failed("cannot prepare attribution form", false)
		}
	}
	if writer.Close() != nil {
		return result, failed("cannot prepare attribution form", false)
	}
	request, err := http.NewRequest("POST", source.Target.BaseURL+authorRoute(doc.Name), &body)
	if err != nil {
		return result, failed("cannot prepare attribution request", false)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Origin", source.Target.BaseURL)
	request.Header.Set("Referer", source.Target.BaseURL+authorRoute(doc.Name))
	result.Classification = "posting"
	result.Message = "Prepared one author update; outcome not yet known."
	if err = writeResult(); err != nil {
		return result, failed("cannot checkpoint attribution attempt", false)
	}
	result.PostAttempted = true
	response, err := s.client.Do(request)
	if err != nil {
		return result, failed("attribution response unavailable", true)
	}
	response.Body.Close()
	location := response.Header.Get("Location")
	want := "/doc/" + doc.Name + "/"
	if (response.StatusCode != 302 && response.StatusCode != 303) || (location != want && location != source.Target.BaseURL+want) {
		return result, failed("unexpected attribution result; inspect server before retrying", true)
	}
	afterDoc, afterAbstract, after, _, err := s.attributionSnapshot(doc.Name)
	if err != nil || afterDoc != doc || afterAbstract != abstract || !reflect.DeepEqual(after, plan.After) {
		return result, failed("saved authors or unchanged slide context could not be verified", true)
	}
	result.Classification = "attribution-updated"
	result.Verified = true
	result.Message = "Reviewed authors saved; existing authors, title, abstract, revision, session association and PDF bytes verified. Server retains the actual authenticated actor."
	return result, nil
}
