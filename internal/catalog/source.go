package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// ResolveRoot resolves an explicit source directory without creating anything.
func ResolveRoot(root string) (string, error) {
	if root == "" || !utf8.ValidString(root) {
		return "", errors.New("an explicit UTF-8 MCP root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", errors.New("cannot resolve MCP root")
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", errors.New("MCP root must be an existing directory")
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", errors.New("MCP root must be an existing directory")
	}
	return abs, nil
}

// ReadSource rechecks one catalog-selected source, refusing child symlinks or
// traversal. It applies the same extractor as inventory without scanning peers.
func ReadSource(root, relative string) (Record, error) {
	abs, err := ResolveRoot(root)
	if err != nil {
		return Record{}, err
	}
	clean := filepath.Clean(filepath.FromSlash(relative))
	if relative == "" || !utf8.ValidString(relative) || filepath.IsAbs(clean) || clean == "." ||
		clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) ||
		filepath.ToSlash(clean) != relative || !strings.EqualFold(filepath.Ext(clean), ".docx") {
		return Record{}, errors.New("catalog source path must be a clean relative DOCX path")
	}
	path := filepath.Join(abs, clean)
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return Record{}, errors.New("catalog source is missing or traverses a child symlink")
	}
	record, err := inspect(path, relative)
	if err != nil {
		return record, err
	}
	sort.Strings(record.Warnings)
	record.ReviewRequired = len(record.Warnings) > 0
	return record, nil
}
