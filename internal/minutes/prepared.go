package minutes

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

// Prepared is a checked view of a saved Minutes bundle, not publication approval.
// The requested main artifact is retained so callers need not reopen it.
type Prepared struct {
	Plan            Plan
	Binding         FileBinding
	EvidenceBinding FileBinding
	Markdown        ConvertedFile
	MarkdownBytes   []byte
	PDF             ConvertedFile
	PDFBytes        []byte
	Text            ConvertedFile
	TextBytes       []byte
	HTML            ConvertedFile
	HTMLBytes       []byte
}

// ReadPrepared reuses Build's source/catalog/map validation without converting
// or contacting a service. Hashes bind evidence; they do not authenticate a
// human reviewer or prove that conversion preserved all source content.
func ReadPrepared(path string) (Prepared, error) {
	return readPrepared(path, "markdown")
}

// ReadPreparedPDF validates the same bundle and retains the selected PDF.
func ReadPreparedPDF(path string) (Prepared, error) {
	return readPrepared(path, "pdf")
}

// ReadPreparedText validates the same bundle and retains the selected TXT file.
func ReadPreparedText(path string) (Prepared, error) {
	return readPrepared(path, "text")
}

// ReadPreparedHTML validates the same bundle and retains the selected HTML file.
func ReadPreparedHTML(path string) (Prepared, error) {
	return readPrepared(path, "html")
}

func readPrepared(path, selectedFormat string) (Prepared, error) {
	raw, binding, err := readInput(path, 4<<20)
	if err != nil {
		return Prepared{}, err
	}
	var p Plan
	if err := planner.DecodeStrictJSON(raw, &p); err != nil {
		return Prepared{}, errors.New("invalid prepared Minutes plan JSON")
	}
	if p.SchemaVersion != 1 || p.Operation != "minutes-plan" || p.MaterialKind != "minutes" || p.EligibleForUpload || p.TargetVerifiedOnline {
		return Prepared{}, errors.New("unsupported or inconsistent prepared Minutes plan")
	}
	formats, err := normalizeFormats(p.RequestedFormats, p.PublishFormat)
	if err != nil || !slices.Equal(formats, p.RequestedFormats) || p.ConversionImplemented != (len(formats) > 0) || len(p.Derivatives) != len(formats) {
		return Prepared{}, errors.New("invalid prepared Minutes formats")
	}
	fresh, err := Build(Options{Root: p.SourceRoot, Catalog: p.Catalog.Path, Mapping: p.Mapping.Path, SourceName: p.Source.Name, Formats: formats, PublishFormat: p.PublishFormat})
	if err != nil {
		return Prepared{}, err
	}
	f := fresh.Plan
	if p.SourceRoot != f.SourceRoot || p.Source != f.Source || p.Catalog != f.Catalog || p.Mapping != f.Mapping || p.Target != f.Target || p.Evidence != f.Evidence || !reflect.DeepEqual(p.Warnings, f.Warnings) {
		return Prepared{}, errors.New("prepared Minutes provenance does not match current source evidence and mapping")
	}
	dir := filepath.Dir(binding.Path)
	if withinDirectory(p.SourceRoot, dir) {
		return Prepared{}, errors.New("prepared Minutes bundle must be outside the source archive")
	}
	evidence, err := readBundleBytes(dir, p.Evidence.Path, 16<<20)
	if err != nil || digest(evidence) != p.Evidence.SHA256 || !bytes.Equal(evidence, fresh.EvidenceJSON) {
		return Prepared{}, errors.New("prepared source evidence is missing or changed")
	}
	result := Prepared{Plan: p, Binding: binding, EvidenceBinding: FileBinding{filepath.Join(dir, p.Evidence.Path), p.Evidence.SHA256}}
	for i, d := range p.Derivatives {
		if d.Format != formats[i] || (d.Status != "prepared" && d.Status != "blocked") {
			return Prepared{}, errors.New("invalid derivative status or format order")
		}
		if d.Status == "blocked" {
			if d.Issue == "" || len(d.Files) != 0 {
				return Prepared{}, errors.New("blocked derivative has inconsistent output")
			}
			continue
		}
		if d.Issue != "" || len(d.Files) == 0 || len(d.Files) > 1000 || d.Converter.Path == "" || !filepath.IsAbs(d.Converter.Path) || d.Converter.Version == "" || !utf8.ValidString(d.Converter.Version) || len(d.Converter.Version) > 240 {
			return Prepared{}, errors.New("prepared derivative lacks converter/file evidence")
		}
		expectedTool := "pandoc"
		if d.Format == "pdf" {
			expectedTool = "libreoffice"
		}
		if d.Converter.Name != expectedTool {
			return Prepared{}, errors.New("unsupported derivative converter")
		}
		prefix := "derivatives/" + d.Format + "/"
		extension := map[string]string{"pdf": "pdf", "markdown": "md", "html": "html", "text": "txt"}[d.Format]
		mainPath := prefix + "minutes." + extension
		seen := map[string]bool{}
		var total int64
		for _, file := range d.Files {
			if !strings.HasPrefix(file.Path, prefix) || seen[file.Path] || file.Bytes < 0 || file.Bytes > maxDerivativeBytes {
				return Prepared{}, errors.New("invalid or duplicate derivative file")
			}
			seen[file.Path] = true
			total += file.Bytes
			if total > maxDerivativeBytes {
				return Prepared{}, errors.New("derivative files exceed supported size")
			}
			data, err := readBundleBytes(dir, file.Path, maxDerivativeBytes)
			if err != nil || int64(len(data)) != file.Bytes || digest(data) != file.SHA256 {
				return Prepared{}, errors.New("prepared derivative file is missing or changed")
			}
			if file.Path == mainPath && d.Format == selectedFormat {
				switch d.Format {
				case "markdown":
					result.Markdown, result.MarkdownBytes = file, data
				case "pdf":
					result.PDF, result.PDFBytes = file, data
				case "text":
					result.Text, result.TextBytes = file, data
				case "html":
					result.HTML, result.HTMLBytes = file, data
				}
			}
		}
		if !seen[mainPath] {
			return Prepared{}, errors.New("prepared derivative has no main file")
		}
	}
	return result, nil
}

func withinDirectory(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// readBundleBytes refuses traversal and child symlinks and bounds binary reads.
// The caller supplies an independently checked expected size and hash.
func readBundleBytes(directory, relative string, limit int64) (raw []byte, err error) {
	clean := filepath.Clean(filepath.FromSlash(relative))
	if relative == "" || !utf8.ValidString(relative) || filepath.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.ToSlash(clean) != relative {
		return nil, errors.New("invalid bundle-relative path")
	}
	path := filepath.Join(directory, clean)
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || path != resolved {
		return nil, errors.New("bundle file missing or traverses a symlink")
	}
	before, err := os.Stat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() > limit {
		return nil, errors.New("bundle file must be a bounded regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open bundle file")
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return nil, errors.New("bundle file changed while opening")
	}
	raw, err = io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("bundle file is unreadable or oversized")
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) || int64(len(raw)) != after.Size() {
		return nil, errors.New("bundle file changed while reading")
	}
	return raw, nil
}
