package planner

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

type MappedTarget struct {
	BaseURL string `json:"base_url"`
	Group   string `json:"group"`
	Meeting string `json:"meeting"`
	Session string `json:"session"`
}
type TargetRecord struct {
	SourceName string       `json:"source_name"`
	Target     MappedTarget `json:"target"`
}
type TargetBinding struct {
	Path   string       `json:"path"`
	SHA256 string       `json:"sha256"`
	Record TargetRecord `json:"record"`
}

func canonicalSourceName(name string) bool {
	return name != "" && len(name) <= 1024 && utf8.ValidString(name) && strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0 && !strings.HasSuffix(strings.ToLower(name), ".docx")
}
func strictTargetJSON(raw []byte, dest any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if uniqueValue(decoder) != nil {
		return errors.New("invalid or duplicate JSON keys in target mapping")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("target mapping must contain one object per line")
	}
	decoder = json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dest) != nil {
		return errors.New("target mapping/context has invalid fields or types")
	}
	return nil
}
func resolveTargets(o Options, context json.RawMessage) (Options, *TargetBinding, error) {
	if o.Kind != "slides" {
		return o, nil, errors.New("target-map resolution currently supports slides only")
	}
	var source struct {
		Type string `json:"source_type"`
		Name string `json:"source_name"`
	}
	if strictTargetJSON(context, &source) != nil || source.Type != "mcp" || !canonicalSourceName(source.Name) {
		return o, nil, errors.New("target-map requires exact portable MCP source_type/source_name context")
	}
	path, err := filepath.Abs(o.TargetMap)
	if err != nil {
		return o, nil, errors.New("cannot resolve target-map path")
	}
	before, err := os.Stat(path)
	if err != nil || !before.Mode().IsRegular() {
		return o, nil, errors.New("target map must be an existing regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return o, nil, errors.New("cannot open target map")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4*1024*1024 {
		return o, nil, errors.New("target map must be a regular file of at most 4 MiB")
	}
	raw, err := io.ReadAll(io.LimitReader(file, 4*1024*1024+1))
	if err != nil || len(raw) > 4*1024*1024 || !utf8.Valid(raw) {
		return o, nil, errors.New("target map is unreadable, oversized, or not UTF-8")
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 64*1024)
	seen := map[string]bool{}
	var selected *TargetRecord
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var record TargetRecord
		if err = strictTargetJSON(line, &record); err != nil {
			return o, nil, err
		}
		target := record.Target
		if !canonicalSourceName(record.SourceName) || seen[record.SourceName] {
			return o, nil, errors.New("target map has invalid or duplicate source names")
		}
		seen[record.SourceName] = true
		origin, e := baseURL(target.BaseURL)
		if target.BaseURL == "" || e != nil || target.Group == "" || len(target.Group) > 100 || !meetingPattern.MatchString(target.Group) || len(target.Meeting) > 100 || !meetingPattern.MatchString(target.Meeting) || len(target.Session) > 20 || !sessionPattern.MatchString(target.Session) {
			return o, nil, errors.New("target map has an invalid origin, group, meeting, or session")
		}
		record.Target.BaseURL = origin
		if record.SourceName == source.Name {
			copy := record
			selected = &copy
		}
	}
	if scanner.Err() != nil {
		return o, nil, errors.New("target map contains an oversized or unreadable line")
	}
	if selected == nil {
		return o, nil, errors.New("MCP source name has no reviewed target mapping")
	}
	target := selected.Target
	if (o.Meeting != "" && o.Meeting != target.Meeting) || (o.Session != "" && o.Session != target.Session) {
		return o, nil, errors.New("explicit meeting/session conflicts with reviewed target mapping")
	}
	if o.BaseURL != "" {
		origin, e := baseURL(o.BaseURL)
		if e != nil || origin != target.BaseURL {
			return o, nil, errors.New("explicit origin conflicts with reviewed target mapping")
		}
	}
	o.Meeting = target.Meeting
	o.Session = target.Session
	o.BaseURL = target.BaseURL
	digest := sha256.Sum256(raw)
	return o, &TargetBinding{Path: filepath.Clean(path), SHA256: hex.EncodeToString(digest[:]), Record: *selected}, nil
}
