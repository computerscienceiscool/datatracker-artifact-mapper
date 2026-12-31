// Package editor prepares private offline import plans and explicitly confirmed
// generic editor imports. It does not implement snapshot intake or publication.
package editor

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

const MaxContentBytes = 512 << 10

type Options struct{ MinutesPlan, Origin, Title string }

// CreateRequest contains only the editor's generic lifecycle request fields.
type CreateRequest struct {
	Title       string   `json:"title"`
	Format      string   `json:"format"`
	Content     string   `json:"content"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Collections []string `json:"collections"`
}

type Issue struct {
	Code      string `json:"code"`
	Reference string `json:"reference,omitempty"`
}

type RequestFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type Plan struct {
	SchemaVersion        int                   `json:"schema_version"`
	Operation            string                `json:"operation"`
	MinutesPlan          minutes.FileBinding   `json:"minutes_plan"`
	SourceRoot           string                `json:"source_root"`
	Source               minutes.Source        `json:"source"`
	Catalog              minutes.FileBinding   `json:"catalog"`
	Mapping              minutes.FileBinding   `json:"mapping"`
	Evidence             minutes.FileBinding   `json:"source_evidence"`
	Target               planner.MappedTarget  `json:"target_context"`
	Markdown             minutes.ConvertedFile `json:"markdown"`
	EditorOrigin         string                `json:"editor_origin"`
	HTTPMethod           string                `json:"proposed_method"`
	HTTPPath             string                `json:"proposed_path"`
	Title                string                `json:"title"`
	Request              RequestFile           `json:"request"`
	IdempotencyKey       string                `json:"idempotency_key"`
	InputsReady          bool                  `json:"inputs_ready_for_editor_import"`
	Eligible             bool                  `json:"eligible_for_editor_import"`
	ImportImplemented    bool                  `json:"editor_import_implemented"`
	EligibleForUpload    bool                  `json:"eligible_for_upload"`
	EditorVerifiedOnline bool                  `json:"editor_verified_online"`
	Issues               []Issue               `json:"issues"`
	Blockers             []string              `json:"blockers"`
	SourceWarnings       []string              `json:"source_warnings"`
}

type Bundle struct {
	Plan        Plan
	RequestJSON []byte
}

func sha(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

func newKey() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", errors.New("cannot allocate editor import retry key")
	}
	return "dtmap-" + hex.EncodeToString(value[:]), nil
}

func Build(options Options) (Bundle, error) { return build(options, newKey) }

func build(options Options, key func() (string, error)) (Bundle, error) {
	origin, err := planner.NormalizeLoopbackOrigin(options.Origin)
	if err != nil {
		return Bundle{}, err
	}
	if options.Title == "" || strings.TrimSpace(options.Title) != options.Title || !utf8.ValidString(options.Title) || utf8.RuneCountInString(options.Title) > 160 || strings.IndexFunc(options.Title, unicode.IsControl) >= 0 {
		return Bundle{}, errors.New("explicit editor title must contain 1–160 characters without boundary whitespace or controls")
	}
	prepared, err := minutes.ReadPrepared(options.MinutesPlan)
	if err != nil {
		return Bundle{}, err
	}
	data := prepared.MarkdownBytes
	if prepared.Markdown.Path == "" {
		return Bundle{}, errors.New("one prepared Markdown derivative is required; no conversion or fallback occurs")
	}
	if len(data) == 0 || !utf8.Valid(data) || len(data) > MaxContentBytes {
		return Bundle{}, errors.New("prepared Markdown must be nonempty UTF-8 and at most 512 KiB")
	}
	issues := contentIssues(data)
	for _, d := range prepared.Plan.Derivatives {
		if d.Format != "markdown" {
			continue
		}
		for _, f := range d.Files {
			if f.Path != prepared.Markdown.Path {
				issues = append(issues, Issue{"local_asset_not_transferred", f.Path})
			}
		}
	}
	request := CreateRequest{Title: options.Title, Format: "markdown", Content: string(data), Tags: []string{}, Collections: []string{}}
	raw, err := json.Marshal(request)
	if err != nil {
		return Bundle{}, err
	}
	raw = append(raw, '\n')
	id, err := key()
	if err != nil {
		return Bundle{}, err
	}
	blockers := []string{"human_review_and_confirmation_required"}
	if len(issues) > 0 {
		blockers = append(blockers, "unresolved_content_or_asset_references")
	}
	p := prepared.Plan
	plan := Plan{SchemaVersion: 1, Operation: "editor-import-plan", MinutesPlan: prepared.Binding, SourceRoot: p.SourceRoot, Source: p.Source, Catalog: p.Catalog, Mapping: p.Mapping, Evidence: prepared.EvidenceBinding, Target: p.Target, Markdown: prepared.Markdown, EditorOrigin: origin, HTTPMethod: "POST", HTTPPath: "/api/documents", Title: options.Title, Request: RequestFile{"editor-request.json", sha(raw), int64(len(raw))}, IdempotencyKey: id, InputsReady: len(issues) == 0, ImportImplemented: true, Issues: issues, Blockers: blockers, SourceWarnings: append([]string{}, p.Warnings...)}
	return Bundle{plan, raw}, nil
}
