// Package catalog inventories explicit DOCX inputs without modifying them or
// interpreting source metadata as Datatracker people, targets, or approval.
package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxSourceBytes = 64 << 20

// Evidence retains a literal metadata value and its one-based document paragraph.
// A participant value is source text, not a resolved person or attendance record.
type Evidence struct {
	Value     string `json:"value"`
	Label     string `json:"label"`
	Paragraph int    `json:"paragraph"`
}

type Record struct {
	SchemaVersion       int        `json:"schema_version"`
	SourceName          string     `json:"source_name"`
	SourceNameOrigin    string     `json:"source_name_origin"`
	SourcePath          string     `json:"source_path"`
	RelativePath        string     `json:"relative_path"`
	Filename            string     `json:"filename"`
	SHA256              string     `json:"sha256"`
	Bytes               int64      `json:"bytes"`
	NameEvidence        []Evidence `json:"name_evidence"`
	TitleEvidence       []Evidence `json:"title_evidence"`
	DateTimeEvidence    []Evidence `json:"date_time_evidence"`
	ParticipantEvidence []Evidence `json:"participant_evidence"`
	ReviewRequired      bool       `json:"review_required"`
	Warnings            []string   `json:"warnings"`
}

type SkippedPath struct {
	RelativePath string `json:"relative_path"`
	Reason       string `json:"reason"`
}

type Catalog struct {
	Root    string
	Records []Record
	Skipped []SkippedPath
}

// Build walks only root, skips child symlinks, and returns path-sorted evidence.
// It reads no credentials, performs no HTTP requests, and creates no files.
func Build(root string) (Catalog, error) {
	c := Catalog{Records: []Record{}, Skipped: []SkippedPath{}}
	if root == "" || !utf8.ValidString(root) {
		return c, errors.New("an explicit UTF-8 MCP root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return c, errors.New("cannot resolve MCP root")
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return c, errors.New("MCP root must be an existing directory")
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return c, errors.New("MCP root must be an existing directory")
	}
	c.Root = abs
	err = filepath.WalkDir(abs, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return errors.New("cannot read an MCP root entry")
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return errors.New("cannot identify an MCP root entry")
		}
		if !entry.Type().IsRegular() {
			c.Skipped = append(c.Skipped, SkippedPath{filepath.ToSlash(rel), "symlink_or_nonregular"})
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".docx") {
			return nil
		}
		if !utf8.ValidString(path) {
			return errors.New("DOCX source paths must be valid UTF-8")
		}
		record, err := inspect(path, filepath.ToSlash(rel))
		if err != nil {
			return fmt.Errorf("inventory %q: %w", rel, err)
		}
		c.Records = append(c.Records, record)
		return nil
	})
	if err != nil {
		return c, err
	}
	counts := map[string]int{}
	for _, record := range c.Records {
		if record.SourceName != "" {
			counts[record.SourceName]++
		}
	}
	for i := range c.Records {
		r := &c.Records[i]
		if counts[r.SourceName] > 1 {
			r.Warnings = append(r.Warnings, "duplicate_source_name")
		}
		sort.Strings(r.Warnings)
		r.ReviewRequired = len(r.Warnings) > 0
	}
	sort.Slice(c.Records, func(i, j int) bool { return c.Records[i].RelativePath < c.Records[j].RelativePath })
	return c, nil
}

func inspect(path, relative string) (record Record, err error) {
	record = Record{
		SchemaVersion: 1, SourceNameOrigin: "unresolved", SourcePath: path,
		RelativePath: relative, Filename: filepath.Base(path), NameEvidence: []Evidence{},
		TitleEvidence: []Evidence{}, DateTimeEvidence: []Evidence{},
		ParticipantEvidence: []Evidence{}, Warnings: []string{},
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() > maxSourceBytes {
		return record, errors.New("source must be a regular DOCX of at most 64 MiB")
	}
	file, err := os.Open(path)
	if err != nil {
		return record, errors.New("cannot open source")
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	raw, err := io.ReadAll(io.LimitReader(file, maxSourceBytes+1))
	if err != nil || len(raw) > maxSourceBytes {
		return record, errors.New("source is unreadable or oversized")
	}
	after, err := os.Lstat(path)
	if err != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) ||
		before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) || int64(len(raw)) != after.Size() {
		return record, errors.New("source changed during inventory; retry against a stable archive")
	}
	digest := sha256.Sum256(raw)
	record.SHA256, record.Bytes = hex.EncodeToString(digest[:]), int64(len(raw))
	paragraphs, tracked, parseErr := readParagraphs(raw)
	if parseErr != nil {
		record.Warnings = append(record.Warnings, "docx_extraction_failed", parseErr.Error())
	} else {
		if tracked {
			record.Warnings = append(record.Warnings, "tracked_changes_present")
		}
		extract(&record, paragraphs)
	}
	for _, field := range []struct {
		name string
		data []Evidence
	}{{"title", record.TitleEvidence}, {"date_time", record.DateTimeEvidence}, {"participant", record.ParticipantEvidence}} {
		if len(field.data) == 0 {
			record.Warnings = append(record.Warnings, field.name+"_evidence_missing")
		} else if (field.name == "title" && len(distinct(field.data)) > 1) ||
			(field.name == "date_time" && repeatedLabelValues(field.data)) {
			record.Warnings = append(record.Warnings, "multiple_"+field.name+"_values")
		}
	}
	return record, nil
}

func validName(name string) bool {
	return name != "" && len(name) <= 1024 && utf8.ValidString(name) &&
		strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0 &&
		!strings.HasSuffix(strings.ToLower(name), ".docx")
}

// Date and Time are complementary evidence, not conflicting values. Flag
// multiple values only when the same date/time label is repeated differently.
func repeatedLabelValues(evidence []Evidence) bool {
	first := map[string]string{}
	for _, item := range evidence {
		if value, exists := first[item.Label]; exists && value != item.Value {
			return true
		}
		first[item.Label] = item.Value
	}
	return false
}

func distinct(evidence []Evidence) []string {
	seen := map[string]bool{}
	var values []string
	for _, item := range evidence {
		if !seen[item.Value] {
			seen[item.Value] = true
			values = append(values, item.Value)
		}
	}
	return values
}

// JSONL has no scan timestamps or environment fields; repeated inventories of
// the same unchanged root produce identical bytes. An empty archive emits none.
func JSONL(c Catalog) ([]byte, error) {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	for _, record := range c.Records {
		if err := encoder.Encode(record); err != nil {
			return nil, err
		}
	}
	return output.Bytes(), nil
}
