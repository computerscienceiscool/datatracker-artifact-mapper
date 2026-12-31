package editor

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

var retryKeyPattern = regexp.MustCompile(`^dtmap-[0-9a-f]{64}$`)

type savedPlan struct {
	Bundle
	Binding   minutes.FileBinding
	Directory string
}

// readSaved rechecks the exact saved intent, including its original key. It
// does not generate a replacement plan or silently reinterpret a changed body.
func readSaved(path string) (savedPlan, error) {
	abs, err := filepath.Abs(path)
	if err != nil || path == "" {
		return savedPlan{}, errors.New("explicit editor plan is required")
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return savedPlan{}, errors.New("editor plan must already exist")
	}
	raw, err := readPrivate(abs, 4<<20)
	if err != nil {
		return savedPlan{}, err
	}
	var p Plan
	if planner.DecodeStrictJSON(raw, &p) != nil || !retryKeyPattern.MatchString(p.IdempotencyKey) {
		return savedPlan{}, errors.New("invalid saved editor plan or retry key")
	}
	fresh, err := build(Options{p.MinutesPlan.Path, p.EditorOrigin, p.Title}, func() (string, error) { return p.IdempotencyKey, nil })
	if err != nil {
		return savedPlan{}, err
	}
	// Slice-A plans record the importer as unavailable. Preserve that historical
	// capability snapshot while requiring the same exact intent and confirmation.
	if !p.ImportImplemented {
		fresh.Plan.ImportImplemented = false
		fresh.Plan.Blockers = append([]string{"editor_import_not_implemented"}, fresh.Plan.Blockers...)
	}
	if !reflect.DeepEqual(p, fresh.Plan) {
		return savedPlan{}, errors.New("saved editor plan no longer matches its source, request or supported intent")
	}
	if !p.InputsReady || len(p.Issues) > 0 {
		return savedPlan{}, errors.New("editor plan has unresolved content or asset blockers")
	}
	dir := filepath.Dir(abs)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return savedPlan{}, errors.New("editor plan directory must be private (0700)")
	}
	body, err := readPrivate(filepath.Join(dir, "editor-request.json"), 4<<20)
	if err != nil || !bytes.Equal(body, fresh.RequestJSON) || sha(body) != p.Request.SHA256 {
		return savedPlan{}, errors.New("saved editor request is missing or changed")
	}
	return savedPlan{Bundle{p, body}, minutes.FileBinding{Path: abs, SHA256: sha(raw)}, dir}, nil
}

func readPrivate(path string, limit int64) (raw []byte, err error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > limit {
		return nil, errors.New("private state must be a bounded regular 0600 file without symlinks")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open private state")
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("private state changed while opening")
	}
	raw, err = io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) > limit || !utf8.Valid(raw) {
		return nil, errors.New("private state unreadable, oversized or not UTF-8")
	}
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, after) || !info.ModTime().Equal(after.ModTime()) || after.Size() != int64(len(raw)) {
		return nil, errors.New("private state changed while reading")
	}
	return raw, nil
}
