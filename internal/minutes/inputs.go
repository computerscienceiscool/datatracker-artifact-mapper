package minutes

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/catalog"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func readInput(path string, maximum int64) (raw []byte, binding FileBinding, err error) {
	abs, err := filepath.Abs(path)
	if err != nil || path == "" || !utf8.ValidString(path) {
		return nil, binding, errors.New("explicit input file is required")
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil || !utf8.ValidString(abs) {
		return nil, binding, errors.New("catalog/mapping must already exist with a UTF-8 path")
	}
	before, err := os.Stat(abs)
	if err != nil || !before.Mode().IsRegular() || before.Size() > maximum {
		return nil, binding, errors.New("catalog/mapping must be a bounded regular file")
	}
	file, err := os.Open(abs)
	if err != nil {
		return nil, binding, errors.New("cannot open catalog/mapping")
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(before, opened) || opened.Size() > maximum {
		return nil, binding, errors.New("catalog/mapping must be a bounded regular file")
	}
	raw, err = io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(raw)) > maximum || !utf8.Valid(raw) {
		return nil, binding, errors.New("catalog/mapping is unreadable, oversized, or not UTF-8")
	}
	after, err := os.Stat(abs)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() ||
		!before.ModTime().Equal(after.ModTime()) || int64(len(raw)) != after.Size() {
		return nil, binding, errors.New("catalog/mapping changed while reading")
	}
	return raw, FileBinding{abs, digest(raw)}, nil
}

func rows(raw []byte, maximum int, visit func([]byte) error) error {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), maximum)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := visit(line); err != nil {
			return err
		}
	}
	if scanner.Err() != nil {
		return errors.New("catalog/mapping contains an oversized or unreadable row")
	}
	return nil
}

func selectCatalog(root, path, source string) (catalog.Record, FileBinding, error) {
	raw, binding, err := readInput(path, 16<<20)
	if err != nil {
		return catalog.Record{}, binding, err
	}
	var selected catalog.Record
	matches := 0
	seen := map[string]bool{}
	err = rows(raw, 1<<20, func(line []byte) error {
		var record catalog.Record
		if planner.DecodeStrictJSON(line, &record) != nil || validateCatalogRecord(root, record) != nil {
			return errors.New("invalid catalog row; regenerate the inventory")
		}
		if seen[record.RelativePath] {
			return errors.New("catalog contains duplicate source paths")
		}
		seen[record.RelativePath] = true
		if record.SourceName == source {
			selected = record
			matches++
		}
		return nil
	})
	if err != nil {
		return selected, binding, err
	}
	if matches != 1 {
		return selected, binding, errors.New("source-name must match exactly one resolved catalog record")
	}
	return selected, binding, nil
}

func selectMapping(path, source string) (MappingRecord, FileBinding, error) {
	raw, binding, err := readInput(path, 4<<20)
	if err != nil {
		return MappingRecord{}, binding, err
	}
	var selected MappingRecord
	found := false
	seen := map[string]bool{}
	err = rows(raw, 64<<10, func(line []byte) error {
		var record MappingRecord
		if planner.DecodeStrictJSON(line, &record) != nil || record.MaterialKind != "minutes" ||
			!planner.IsCanonicalSourceName(record.SourceName) || seen[record.SourceName] {
			return errors.New("Minutes map has invalid fields, material kind, or duplicate source names")
		}
		target, err := planner.NormalizeMappedTarget(record.Target)
		if err != nil {
			return err
		}
		record.Target = target
		seen[record.SourceName] = true
		if record.SourceName == source {
			selected, found = record, true
		}
		return nil
	})
	if err != nil {
		return selected, binding, err
	}
	if !found {
		return selected, binding, errors.New("source-name has no supplied Minutes target mapping")
	}
	return selected, binding, nil
}
