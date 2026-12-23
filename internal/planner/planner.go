// Package planner prepares offline Datatracker material plans. It performs no HTTP requests.
package planner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Version = "0.2.0-proposals"

type Options struct {
	Manifest, ArtifactDir, Artifact, Kind, Meeting, Session, BaseURL, TargetMap string
}
type Target struct {
	BaseURL        string `json:"base_url"`
	Meeting        string `json:"meeting"`
	Session        string `json:"session"`
	FormRoute      string `json:"form_route,omitempty"`
	VerifiedOnline bool   `json:"verified_online"`
}
type Artifact struct {
	Key          string `json:"manifest_key"`
	Path         string `json:"path"`
	Extension    string `json:"extension"`
	Bytes        int64  `json:"bytes"`
	SHA256       string `json:"sha256"`
	DeclaredHash bool   `json:"declared_hash_verified"`
}
type Plan struct {
	TargetMap         *TargetBinding             `json:"target_map,omitempty"`
	ManifestSHA256    string                     `json:"manifest_sha256"`
	AllowlistProfile  string                     `json:"allowlist_profile"`
	SchemaVersion     int                        `json:"schema_version"`
	ToolVersion       string                     `json:"tool_version"`
	Operation         string                     `json:"operation"`
	Eligible          bool                       `json:"eligible_for_upload"`
	UploadImplemented bool                       `json:"upload_implemented"`
	Blockers          []string                   `json:"blockers"`
	Warnings          []string                   `json:"warnings"`
	Manifest          string                     `json:"manifest_path"`
	ArtifactRoot      string                     `json:"artifact_root"`
	Target            Target                     `json:"target"`
	Artifact          Artifact                   `json:"artifact"`
	Mapping           map[string]string          `json:"mapping"`
	RetainedMetadata  map[string]json.RawMessage `json:"retained_metadata"`
	UnknownFields     []string                   `json:"unknown_fields"`
}
type manifest struct {
	Title         string            `json:"title"`
	SummaryStatus string            `json:"summary_status"`
	Artifacts     map[string]string `json:"artifacts"`
	Hashes        map[string]string `json:"artifact_sha256"`
}

var meetingPattern = regexp.MustCompile(`^[a-z0-9]+(?:[-.][a-z0-9]+)*$`)
var sessionPattern = regexp.MustCompile(`^[1-9][0-9]*$`)

// Build reads only explicit inputs. Eligibility describes metadata/file gates,
// not server validation or an implemented publication adapter.
func Build(o Options) (Plan, error) {
	p := Plan{AllowlistProfile: "ietf-local-inspection-2026-12-12", SchemaVersion: 1, ToolVersion: Version, Blockers: []string{}, Warnings: []string{}, UnknownFields: []string{}, Mapping: map[string]string{}}
	if o.Manifest == "" || (o.TargetMap == "" && (o.Meeting == "" || o.Session == "")) {
		return p, errors.New("manifest, meeting, and session are required")
	}
	if o.Kind != "slides" && o.Kind != "minutes" {
		return p, errors.New("kind must be slides or minutes")
	}
	abs, err := filepath.Abs(o.Manifest)
	if err != nil {
		return p, errors.New("cannot resolve manifest")
	}
	p.Manifest = filepath.Clean(abs)
	file, err := os.Open(p.Manifest)
	if err != nil {
		return p, errors.New("cannot open manifest")
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 4*1024*1024+1))
	if err != nil || len(raw) > 4*1024*1024 || !utf8.Valid(raw) {
		return p, errors.New("manifest must be readable UTF-8 JSON of at most 4 MiB")
	}
	digest := sha256.Sum256(raw)
	p.ManifestSHA256 = hex.EncodeToString(digest[:])
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := uniqueValue(dec); err != nil {
		return p, errors.New("manifest JSON is invalid or contains duplicate keys")
	}
	if _, err := dec.Token(); err != io.EOF {
		return p, errors.New("manifest must contain exactly one JSON object")
	}
	if json.Unmarshal(raw, &p.RetainedMetadata) != nil || p.RetainedMetadata == nil {
		return p, errors.New("manifest must be a JSON object")
	}
	var sensitive any
	if json.Unmarshal(raw, &sensitive) != nil || hasCredentialKey(sensitive) {
		return p, errors.New("manifest contains a credential-like field; remove it before planning")
	}
	var m manifest
	if json.Unmarshal(raw, &m) != nil {
		return p, errors.New("manifest field types are invalid")
	}
	if strings.TrimSpace(m.Title) == "" || strings.IndexFunc(m.Title, unicode.IsControl) >= 0 {
		return p, errors.New("title must be nonempty and contain no control characters")
	}
	if o.TargetMap != "" {
		var binding *TargetBinding
		o, binding, err = resolveTargets(o, p.RetainedMetadata["meeting_context"])
		if err != nil {
			return p, err
		}
		p.TargetMap = binding
	}
	if len(o.Meeting) > 100 || !meetingPattern.MatchString(o.Meeting) || !sessionPattern.MatchString(o.Session) {
		return p, errors.New("invalid meeting slug or positive session identifier")
	}
	base, err := baseURL(o.BaseURL)
	if err != nil {
		return p, err
	}
	p.Target = Target{BaseURL: base, Meeting: o.Meeting, Session: o.Session}
	root := o.ArtifactDir
	if root == "" {
		root = filepath.Dir(p.Manifest)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return p, errors.New("cannot resolve artifact directory")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return p, errors.New("artifact directory must exist")
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return p, errors.New("artifact root must be a directory")
	}
	p.ArtifactRoot = root
	key := o.Artifact
	if key == "" {
		key = "pdf"
	}
	if _, ok := m.Artifacts[key]; !ok {
		return p, errors.New("selected artifact key is missing")
	}
	// Validate every declared artifact path, not just the selected one. Verify
	// every declared digest so stale sidecar entries cannot masquerade as checked.
	keys := make([]string, 0, len(m.Artifacts))
	for k := range m.Artifacts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for k := range m.Hashes {
		if _, ok := m.Artifacts[k]; !ok {
			return p, errors.New("a declared hash has no corresponding artifact")
		}
	}
	for _, k := range keys {
		value := m.Artifacts[k]
		if value == "" || filepath.IsAbs(value) {
			return p, errors.New("artifact paths must be nonempty relative paths")
		}
		path, err := filepath.EvalSymlinks(filepath.Join(root, value))
		if err != nil || !within(root, path) {
			return p, errors.New("artifact is unavailable or escapes its root")
		}
		// Reject directories and special files before opening (a FIFO could block).
		check, err := os.Stat(path)
		if err != nil || !check.Mode().IsRegular() {
			return p, errors.New("artifact must be a regular file")
		}
		f, err := os.Open(path)
		if err != nil {
			return p, errors.New("cannot open artifact")
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			f.Close()
			return p, errors.New("artifact must be a regular file")
		}
		h := sha256.New()
		n, err := io.Copy(h, f)
		f.Close()
		if err != nil {
			return p, errors.New("cannot hash artifact")
		}
		if n == 0 {
			return p, errors.New("artifact files must not be empty")
		}
		actual := hex.EncodeToString(h.Sum(nil))
		declared, ok := m.Hashes[k]
		if ok {
			bytes, err := hex.DecodeString(declared)
			if err != nil || len(bytes) != sha256.Size || strings.ToLower(declared) != actual {
				return p, errors.New("declared artifact hash is invalid or does not match")
			}
		}
		if k == key {
			p.Artifact = Artifact{Key: k, Path: path, Extension: strings.ToLower(filepath.Ext(path)), Bytes: n, SHA256: actual, DeclaredHash: ok}
		}
	}
	allowed := map[string]bool{}
	extensions := []string{".doc", ".docx", ".pdf", ".ppt", ".pptx", ".txt"}
	if o.Kind == "minutes" {
		extensions = []string{".txt", ".html", ".htm", ".md", ".pdf"}
	}
	for _, ext := range extensions {
		allowed[ext] = true
	}
	if !allowed[p.Artifact.Extension] {
		return p, errors.New("selected artifact extension is unsupported for this material kind")
	}
	known := map[string]bool{}
	for _, k := range []string{"title", "presenters", "date", "summary", "summary_status", "artifacts", "artifact_sha256", "links", "source", "tool_version", "meeting_context", "review_history"} {
		known[k] = true
	}
	for k := range p.RetainedMetadata {
		if !known[k] {
			p.UnknownFields = append(p.UnknownFields, k)
		}
	}
	sort.Strings(p.UnknownFields)
	if len(p.UnknownFields) > 0 {
		p.Warnings = append(p.Warnings, "Unknown manifest fields are retained without target mapping.")
	}
	p.UploadImplemented = o.Kind == "slides"
	p.Operation = "slides-upload"
	if o.Kind == "slides" {
		p.Mapping["title"] = m.Title
		p.Target.FormRoute = fmt.Sprintf("/meeting/%s/session/%s/slides", o.Meeting, o.Session)
	} else {
		p.Operation = "minutes-unsupported"
		p.Blockers = append(p.Blockers, "Minutes upload adapter is not implemented; do not use the slides form.")
	}
	if m.SummaryStatus != "human-approved" {
		p.Blockers = append(p.Blockers, "Summary review is not human-approved; no review was inferred.")
	}
	if key == "notes_pdf" {
		p.Blockers = append(p.Blockers, "Presenter notes require a separate publication review.")
	}
	if !p.Artifact.DeclaredHash {
		p.Warnings = append(p.Warnings, "Selected artifact had no declared hash; the calculated hash is recorded.")
	}
	p.Warnings = append(p.Warnings, "Offline plan: target existence, permissions, and installed allowlist have not been verified online.", "The explicit uploader submits pending slide proposals only; eligibility covers file/review gates, not server validation.", "Summary, presenters, date, links, and other metadata are retained; they are not slide-upload form fields.")
	p.Eligible = len(p.Blockers) == 0
	return p, nil
}

// LocalOrigin validates the same loopback origin accepted by submission plans.
func LocalOrigin(value string) (string, error) { return baseURL(value) }

func baseURL(value string) (string, error) {
	if value == "" {
		value = "http://127.0.0.1:8000"
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", errors.New("invalid Datatracker base URL")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", errors.New("base URL must have only a loopback origin and no credentials")
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "::1" && host != "localhost" {
		return "", errors.New("only a loopback Datatracker target is supported")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New("invalid target port")
		}
	}
	u.Path = ""
	return u.String(), nil
}
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func hasCredentialKey(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, v := range x {
			normalized := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(k))
			switch normalized {
			case "password", "apikey", "authorization", "cookie", "cookies", "csrf", "csrftoken", "accesstoken", "refreshtoken", "secret", "privatekey":
				return true
			}
			if hasCredentialKey(v) {
				return true
			}
		}
	case []any:
		for _, v := range x {
			if hasCredentialKey(v) {
				return true
			}
		}
	}
	return false
}
func uniqueValue(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			s, ok := key.(string)
			if !ok || seen[s] {
				return errors.New("duplicate key")
			}
			seen[s] = true
			if err := uniqueValue(d); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := uniqueValue(d); err != nil {
				return err
			}
		}
	default:
		return errors.New("unexpected delimiter")
	}
	_, err = d.Token()
	return err
}

func JSON(p Plan) ([]byte, error) {
	b, err := json.MarshalIndent(p, "", "  ")
	return append(b, '\n'), err
}
func Markdown(p Plan) string {
	esc := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ") }
	var b strings.Builder
	fmt.Fprintf(&b, "# Datatracker submission plan\n\n**Plan only. No network requests or uploads were made.**\n\nFile/review eligibility: **%t**. Upload implemented: **%t**.\n\n", p.Eligible, p.UploadImplemented)
	fmt.Fprintf(&b, "| Item | Value |\n|---|---|\n| Manifest | %s |\n| Artifact root | %s |\n| Target origin | %s |\n| Meeting | %s |\n| Session | %s |\n| Form route | %s |\n| Selected file | %s |\n| Bytes | %d |\n| SHA-256 | %s |\n\n", esc(p.Manifest), esc(p.ArtifactRoot), esc(p.Target.BaseURL), esc(p.Target.Meeting), esc(p.Target.Session), esc(p.Target.FormRoute), esc(p.Artifact.Path), p.Artifact.Bytes, p.Artifact.SHA256)
	if p.TargetMap != nil {
		fmt.Fprintf(&b, "## Reviewed MCP target resolution\n\n| Item | Value |\n|---|---|\n| Source name | %s |\n| Expected owning group | %s |\n| Target-map file | %s |\n| Target-map SHA-256 | %s |\n\nOffline resolution only; target existence/permissions are not verified.\n\n", esc(p.TargetMap.Record.SourceName), esc(p.TargetMap.Record.Target.Group), esc(p.TargetMap.Path), p.TargetMap.SHA256)
	}
	if p.Operation == "slides-upload" {
		b.WriteString("## Supported slide-form mapping\n\n| Field | Value |\n|---|---|\n")
		fmt.Fprintf(&b, "| title | %s |\n| file | %s |\n| scope | Explicit meeting/session route above |\n\n", esc(p.Mapping["title"]), esc(p.Artifact.Path))
	} else {
		b.WriteString("## Minutes planning only\n\nThe title and metadata remain below. No upload form or field mapping is claimed; a separate minutes adapter is required.\n\n")
	}
	b.WriteString("## Blockers\n\n")
	if len(p.Blockers) == 0 {
		b.WriteString("None at the file/review gate. Upload still requires explicit confirmation and does not approve or publish the proposal.\n")
	}
	for _, s := range p.Blockers {
		fmt.Fprintf(&b, "- %s\n", s)
	}
	b.WriteString("\n## Warnings and deferred metadata mapping\n\n")
	for _, s := range p.Warnings {
		fmt.Fprintf(&b, "- %s\n", s)
	}
	b.WriteString("\nA summary needs a separate verified metadata-update operation; it is not silently sent as an unsupported slide-form field. Other artifacts are not uploaded automatically.\n\n## Retained source metadata\n\n")
	raw, _ := json.MarshalIndent(p.RetainedMetadata, "", "  ")
	fmt.Fprintf(&b, "```json\n%s\n```\n", raw)
	return b.String()
}

// ReserveOutputDir reserves a private new directory outside source inputs.
func ReserveOutputDir(root, dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil || dir == "" {
		return "", errors.New("output directory is required")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", errors.New("output parent must already exist")
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	if within(root, abs) {
		return "", errors.New("output must be outside the artifact input directory")
	}
	if err := os.Mkdir(abs, 0700); err != nil {
		return "", errors.New("output directory must be new and writable; existing plans are never overwritten")
	}
	return abs, nil
}

// WriteFiles atomically finalizes each plan file in a new reserved directory.
// Readers should wait for successful CLI exit before consuming the pair.
func WriteFiles(p Plan, dir string) (string, string, error) {
	abs, err := ReserveOutputDir(p.ArtifactRoot, dir)
	if err != nil {
		return "", "", err
	}

	success := false
	defer func() {
		if !success {
			for _, n := range []string{"submission-plan.json", "submission-plan.md"} {
				os.Remove(filepath.Join(abs, n))
			}
			os.Remove(abs)
		}
	}()
	raw, err := JSON(p)
	if err != nil {
		return "", "", err
	}
	for _, entry := range []struct {
		name string
		data []byte
	}{{"submission-plan.json", raw}, {"submission-plan.md", []byte(Markdown(p))}} {
		temp, err := os.CreateTemp(abs, ".dtmap-")
		if err != nil {
			return "", "", errors.New("cannot create plan file")
		}
		name := temp.Name()
		_, writeErr := temp.Write(entry.data)
		syncErr := temp.Sync()
		closeErr := temp.Close()
		if writeErr != nil || syncErr != nil || closeErr != nil {
			os.Remove(name)
			return "", "", errors.New("cannot write plan file")
		}
		if err := os.Rename(name, filepath.Join(abs, entry.name)); err != nil {
			os.Remove(name)
			return "", "", errors.New("cannot finalize plan file")
		}
	}
	success = true
	return filepath.Join(abs, "submission-plan.json"), filepath.Join(abs, "submission-plan.md"), nil
}

// ReadPlan rejects ambiguous or unexpected plan fields before any upload work.
func ReadPlan(path string) (Plan, error) {
	var p Plan
	err := ReadStructured(path, &p)
	return p, err
}

// ReadStructured validates bounded, unique-key JSON and rejects unknown fields.
func ReadStructured(path string, dest any) error {
	f, err := os.Open(path)
	if err != nil {
		return errors.New("cannot open submission plan")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4*1024*1024+1))
	if err != nil || len(raw) > 4*1024*1024 {
		return errors.New("submission plan is unreadable or too large")
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	if uniqueValue(d) != nil {
		return errors.New("invalid or duplicate plan JSON")
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("plan must contain one JSON object")
	}
	d = json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if d.Decode(dest) != nil {
		return errors.New("invalid submission plan schema")
	}
	return nil
}

// Revalidate rebuilds the security-relevant mapping from the unchanged inputs.
// Old plan-only tool versions remain readable; build capability flags and
// explanatory warnings are not approval evidence.
func Revalidate(p Plan) (Plan, error) {
	if p.SchemaVersion != 1 || p.Operation != "slides-upload" || !p.Eligible || len(p.Blockers) != 0 {
		return p, errors.New("only eligible, reviewed slide plans can be uploaded")
	}
	mapPath := ""
	if p.TargetMap != nil {
		mapPath = p.TargetMap.Path
	}
	fresh, err := Build(Options{Manifest: p.Manifest, ArtifactDir: p.ArtifactRoot, Artifact: p.Artifact.Key, Kind: "slides", Meeting: p.Target.Meeting, Session: p.Target.Session, BaseURL: p.Target.BaseURL, TargetMap: mapPath})
	if err != nil {
		return p, errors.New("plan inputs no longer validate")
	}
	if !fresh.Eligible || p.ManifestSHA256 != fresh.ManifestSHA256 || p.AllowlistProfile != fresh.AllowlistProfile || p.ArtifactRoot != fresh.ArtifactRoot || p.Artifact != fresh.Artifact || p.Target != fresh.Target || !reflect.DeepEqual(p.TargetMap, fresh.TargetMap) {
		return p, errors.New("plan inputs or target changed; generate and review a new plan")
	}
	originalMap, _ := json.Marshal(p.Mapping)
	freshMap, _ := json.Marshal(fresh.Mapping)
	originalMeta, _ := json.Marshal(p.RetainedMetadata)
	freshMeta, _ := json.Marshal(fresh.RetainedMetadata)
	if string(originalMap) != string(freshMap) || string(originalMeta) != string(freshMeta) {
		return p, errors.New("plan mapping or retained metadata changed; generate a new plan")
	}
	return fresh, nil
}
