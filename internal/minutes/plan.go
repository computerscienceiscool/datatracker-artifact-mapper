// Package minutes prepares local plans and optional derivatives for one explicit MCP.
// It does not contact Datatracker or implement Minutes upload.
package minutes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/catalog"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

type Options struct {
	Root, Catalog, Mapping, SourceName string
	Formats                            []string
	PublishFormat                      string
}

type FileBinding struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type MappingRecord struct {
	SourceName   string               `json:"source_name"`
	Target       planner.MappedTarget `json:"target"`
	MaterialKind string               `json:"material_kind"`
}

type Source struct {
	Name         string `json:"source_name"`
	Path         string `json:"path"`
	RelativePath string `json:"relative_path"`
	SHA256       string `json:"sha256"`
	Bytes        int64  `json:"bytes"`
}

type Plan struct {
	SchemaVersion         int                  `json:"schema_version"`
	Operation             string               `json:"operation"`
	MaterialKind          string               `json:"material_kind"`
	EligibleForUpload     bool                 `json:"eligible_for_upload"`
	UploadImplemented     bool                 `json:"upload_implemented"`
	ConversionImplemented bool                 `json:"conversion_implemented"`
	TargetVerifiedOnline  bool                 `json:"target_verified_online"`
	SourceRoot            string               `json:"source_root"`
	Source                Source               `json:"source"`
	Catalog               FileBinding          `json:"catalog"`
	Mapping               FileBinding          `json:"mapping"`
	Target                planner.MappedTarget `json:"target"`
	Evidence              FileBinding          `json:"source_evidence"`
	Blockers              []string             `json:"blockers"`
	Warnings              []string             `json:"warnings"`
	RequestedFormats      []string             `json:"requested_formats,omitempty"`
	PublishFormat         string               `json:"publish_minutes_format,omitempty"`
	Derivatives           []Derivative         `json:"derivatives,omitempty"`
}

type Bundle struct {
	Plan         Plan
	EvidenceJSON []byte
}

func digest(raw []byte) string {
	value := sha256.Sum256(raw)
	return hex.EncodeToString(value[:])
}

// Build revalidates the selected DOCX against its catalog record and resolves
// exactly one supplied Minutes target. Human review is not inferred by parsing.
func Build(options Options) (Bundle, error) {
	if !planner.IsCanonicalSourceName(options.SourceName) || options.Catalog == "" || options.Mapping == "" {
		return Bundle{}, errors.New("explicit source-name, catalog, and mapping are required")
	}
	formats, err := normalizeFormats(options.Formats, options.PublishFormat)
	if err != nil {
		return Bundle{}, err
	}
	root, err := catalog.ResolveRoot(options.Root)
	if err != nil {
		return Bundle{}, err
	}
	record, catalogBinding, err := selectCatalog(root, options.Catalog, options.SourceName)
	if err != nil {
		return Bundle{}, err
	}
	fresh, err := catalog.ReadSource(root, record.RelativePath)
	if err != nil {
		return Bundle{}, err
	}
	if !reflect.DeepEqual(record, fresh) {
		return Bundle{}, errors.New("selected catalog evidence does not match the current source; regenerate the catalog")
	}
	mapping, mappingBinding, err := selectMapping(options.Mapping, options.SourceName)
	if err != nil {
		return Bundle{}, err
	}
	evidence, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return Bundle{}, err
	}
	evidence = append(evidence, '\n')
	plan := Plan{
		SchemaVersion: 1, Operation: "minutes-plan", MaterialKind: "minutes", SourceRoot: root, UploadImplemented: true,
		Source:  Source{record.SourceName, record.SourcePath, record.RelativePath, record.SHA256, record.Bytes},
		Catalog: catalogBinding, Mapping: mappingBinding, Target: mapping.Target,
		Evidence:         FileBinding{"source-evidence.json", digest(evidence)},
		Blockers:         []string{"minutes_derivatives_not_prepared", "minutes_upload_requires_separate_plan", "target_not_verified_online"},
		Warnings:         append([]string{}, record.Warnings...),
		RequestedFormats: formats, PublishFormat: options.PublishFormat,
	}
	return Bundle{plan, evidence}, nil
}

func validateCatalogRecord(root string, record catalog.Record) error {
	clean := filepath.Clean(filepath.FromSlash(record.RelativePath))
	if record.SchemaVersion != 1 || clean == "." || filepath.IsAbs(clean) || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.ToSlash(clean) != record.RelativePath ||
		!strings.EqualFold(filepath.Ext(clean), ".docx") || record.Filename != filepath.Base(clean) ||
		record.SourcePath != filepath.Join(root, clean) || record.Bytes < 0 || record.Bytes > 64<<20 {
		return errors.New("catalog contains an invalid schema, source path, or size")
	}
	raw, err := hex.DecodeString(record.SHA256)
	if err != nil || len(raw) != sha256.Size || strings.ToLower(record.SHA256) != record.SHA256 {
		return errors.New("catalog contains an invalid source hash")
	}
	if record.SourceName == "" {
		if record.SourceNameOrigin != "unresolved" {
			return errors.New("catalog has an inconsistent unresolved identity")
		}
	} else if !planner.IsCanonicalSourceName(record.SourceName) ||
		(record.SourceNameOrigin != "embedded-name" && record.SourceNameOrigin != "filename-stem") {
		return errors.New("catalog contains an invalid source identity")
	}
	if record.ReviewRequired != (len(record.Warnings) > 0) || record.NameEvidence == nil ||
		record.TitleEvidence == nil || record.DateTimeEvidence == nil || record.ParticipantEvidence == nil || record.Warnings == nil {
		return errors.New("catalog evidence fields or review flags are incomplete")
	}
	return nil
}
