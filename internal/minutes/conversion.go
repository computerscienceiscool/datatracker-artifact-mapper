package minutes

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const maxDerivativeBytes = 64 << 20

type ConvertedFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type Converter struct {
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

type Derivative struct {
	Format    string          `json:"format"`
	Status    string          `json:"status"`
	Issue     string          `json:"issue,omitempty"`
	Converter Converter       `json:"converter"`
	Files     []ConvertedFile `json:"files"`
}

type converterTools struct {
	lookup func(string) (string, error)
	run    func(context.Context, string, []string, string, ...string) ([]byte, error)
}

func defaultConverterTools() converterTools {
	return converterTools{exec.LookPath, runConverter}
}

// External converter output is bounded and stays out of public diagnostics:
// it can contain source text or local filenames, not just tool information.
type limitedOutput struct{ data []byte }

func (b *limitedOutput) Write(p []byte) (int, error) {
	if len(b.data) < 4096 {
		b.data = append(b.data, p[:min(len(p), 4096-len(b.data))]...)
	}
	return len(p), nil
}

func runConverter(ctx context.Context, directory string, env []string, executable string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = directory, env, 2*time.Second
	configureConverterProcess(cmd)
	var output limitedOutput
	cmd.Stdout, cmd.Stderr = &output, &output
	err := cmd.Run()
	return output.data, err
}

func normalizeFormats(requested []string, publish string) ([]string, error) {
	seen := map[string]bool{}
	for _, format := range requested {
		switch format {
		case "pdf", "markdown", "html", "text":
		default:
			return nil, errors.New("minutes-format must be pdf, markdown, html, or text")
		}
		if seen[format] {
			return nil, errors.New("duplicate minutes-format")
		}
		seen[format] = true
	}
	if publish != "" && !seen[publish] {
		return nil, errors.New("publish-minutes-format must explicitly name one requested format")
	}
	formats := append([]string(nil), requested...)
	sort.Strings(formats)
	return formats, nil
}

// Conversion uses a hash-checked copy, never the source archive as a workdir.
func copyConversionSource(bundle Bundle, work string) (string, error) {
	f, err := os.Open(bundle.Plan.Source.Path)
	if err != nil {
		return "", errors.New("cannot reopen conversion source")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxDerivativeBytes {
		return "", errors.New("invalid conversion source")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxDerivativeBytes+1))
	if err != nil || int64(len(raw)) != bundle.Plan.Source.Bytes || digest(raw) != bundle.Plan.Source.SHA256 {
		return "", errors.New("conversion source changed; regenerate the inventory and plan")
	}
	path := filepath.Join(work, "source.docx")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		return "", err
	}
	return path, nil
}

// These adapters do not fetch linked objects. Ordinary hyperlinks remain links.
// Review is still required: converters are not a lossless archive format.
func conversionInputIssue(path string) string {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return "invalid_docx"
	}
	defer archive.Close()
	for _, file := range archive.File {
		lower := strings.ToLower(file.Name)
		if strings.Contains(lower, "vbaproject") || strings.HasPrefix(lower, "word/embeddings/") {
			return "embedded_object_requires_review"
		}
		if !strings.HasSuffix(lower, ".rels") {
			continue
		}
		if file.UncompressedSize64 > 1<<20 {
			return "unsupported_relationships"
		}
		reader, err := file.Open()
		if err != nil {
			return "unsupported_relationships"
		}
		raw, readErr := io.ReadAll(io.LimitReader(reader, (1<<20)+1))
		closeErr := reader.Close()
		if readErr != nil || closeErr != nil || len(raw) > 1<<20 {
			return "unsupported_relationships"
		}
		var relationships struct {
			Items []struct {
				Mode string `xml:"TargetMode,attr"`
				Type string `xml:"Type,attr"`
			} `xml:"Relationship"`
		}
		if xml.Unmarshal(raw, &relationships) != nil {
			return "unsupported_relationships"
		}
		for _, item := range relationships.Items {
			if strings.EqualFold(item.Mode, "External") && !strings.HasSuffix(item.Type, "/hyperlink") {
				return "external_resource_requires_review"
			}
		}
	}
	return ""
}

func converterEnvironment(work string) []string {
	// Each run owns its converter home/profile; an open Writer session is untouched.
	env := []string{}
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		switch key {
		case "HOME", "TMPDIR", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME":
			continue
		}
		env = append(env, value)
	}
	for _, key := range []string{"HOME", "TMPDIR", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		env = append(env, key+"="+work)
	}
	return env
}

func converterVersion(tools converterTools, dir string, env []string, executable string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := tools.run(ctx, dir, env, executable, "--version")
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0])
	if line == "" || len(line) > 240 || !utf8.ValidString(line) || strings.ContainsAny(line, "\x00\r") {
		return "", errors.New("invalid converter version")
	}
	return line, nil
}

func convertOne(tools converterTools, format, source, work, directory string) Derivative {
	name := "pandoc"
	if format == "pdf" {
		name = "libreoffice"
	}
	result := Derivative{Format: format, Status: "blocked", Converter: Converter{Name: name}, Files: []ConvertedFile{}}
	executable, err := tools.lookup(name)
	if err != nil {
		result.Issue = "converter_missing"
		return result
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		result.Issue = "converter_unavailable"
		return result
	}
	result.Converter.Path = executable
	env := converterEnvironment(work)
	version, err := converterVersion(tools, work, env, executable)
	if err != nil {
		result.Issue = "converter_version_failed"
		return result
	}
	result.Converter.Version = version
	var args []string
	output := "minutes.pdf"
	if format == "pdf" {
		profile := (&url.URL{Scheme: "file", Path: filepath.Join(work, "lo-profile")}).String()
		args = []string{"-env:UserInstallation=" + profile, "--headless", "--nologo", "--nodefault", "--norestore", "--convert-to", "pdf:writer_pdf_Export", "--outdir", directory, source}
		output = "source.pdf"
	} else {
		writer, extension := "gfm", "md"
		if format == "html" {
			writer, extension = "html5", "html"
		}
		if format == "text" {
			writer, extension = "plain", "txt"
		}
		output = "minutes." + extension
		args = []string{"--sandbox", "--from=docx", "--to=" + writer, "--wrap=none", "--track-changes=all", "--output=" + output}
		if format != "text" {
			args = append(args, "--extract-media=media")
		}
		if format == "html" {
			args = append(args, "--standalone", "--metadata=pagetitle:Minutes review copy")
		}
		args = append(args, source)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := tools.run(ctx, directory, env, executable, args...); err != nil {
		result.Issue = "conversion_failed"
		if ctx.Err() != nil {
			result.Issue = "conversion_timeout"
		}
		return result
	}
	if format == "pdf" {
		if err := os.Rename(filepath.Join(directory, output), filepath.Join(directory, "minutes.pdf")); err != nil {
			result.Issue = "conversion_output_missing"
			return result
		}
		output = "minutes.pdf"
	}
	files, err := convertedFiles(directory, output, format)
	if err != nil {
		result.Issue = "conversion_output_invalid"
		return result
	}
	result.Status, result.Files = "prepared", files
	return result
}

func convertedFiles(directory, mainFile, format string) ([]ConvertedFile, error) {
	files := []ConvertedFile{}
	var total int64
	mainFound := false
	err := filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("converter produced a symlink")
		}
		if entry.IsDir() {
			return os.Chmod(path, 0700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > maxDerivativeBytes || len(files) >= 1000 {
			return errors.New("invalid derivative output")
		}
		total += info.Size()
		if total > maxDerivativeBytes {
			return errors.New("derivative bundle too large")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		if rel == mainFile {
			mainFound = true
			if len(raw) == 0 || (format == "pdf" && !bytes.HasPrefix(raw, []byte("%PDF-"))) || (format != "pdf" && !utf8.Valid(raw)) {
				return errors.New("invalid main derivative")
			}
		}
		if err := os.Chmod(path, 0600); err != nil {
			return err
		}
		files = append(files, ConvertedFile{filepath.ToSlash(filepath.Join("derivatives", format, rel)), digest(raw), int64(len(raw))})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !mainFound {
		return nil, errors.New("converter did not write requested output")
	}
	return files, nil
}

func prepareDerivatives(bundle *Bundle, directory string, tools converterTools) (err error) {
	if len(bundle.Plan.RequestedFormats) == 0 {
		return nil
	}
	work, err := os.MkdirTemp(directory, ".conversion-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	source, err := copyConversionSource(*bundle, work)
	if err != nil {
		return err
	}
	issue := conversionInputIssue(source)
	bundle.Plan.ConversionImplemented = true
	bundle.Plan.Blockers = []string{"minutes_upload_requires_separate_plan", "target_not_verified_online", "derivatives_require_human_review"}
	if bundle.Plan.PublishFormat == "" {
		bundle.Plan.Blockers = append(bundle.Plan.Blockers, "publish_minutes_format_not_selected")
	}
	if err := os.Mkdir(filepath.Join(directory, "derivatives"), 0700); err != nil {
		return err
	}
	for _, format := range bundle.Plan.RequestedFormats {
		dest := filepath.Join(directory, "derivatives", format)
		if err := os.Mkdir(dest, 0700); err != nil {
			return err
		}
		var derivative Derivative
		if issue != "" {
			name := "pandoc"
			if format == "pdf" {
				name = "libreoffice"
			}
			derivative = Derivative{Format: format, Status: "blocked", Issue: issue, Converter: Converter{Name: name}, Files: []ConvertedFile{}}
		} else {
			derivative = convertOne(tools, format, source, work, dest)
		}
		if derivative.Status != "prepared" {
			bundle.Plan.Blockers = append(bundle.Plan.Blockers, fmt.Sprintf("%s:%s", format, derivative.Issue))
			if err := os.RemoveAll(dest); err != nil {
				return err
			}
		}
		bundle.Plan.Derivatives = append(bundle.Plan.Derivatives, derivative)
	}
	return nil
}
