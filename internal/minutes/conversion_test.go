package minutes

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fakeConverters(t *testing.T) converterTools {
	t.Helper()
	return converterTools{
		lookup: func(name string) (string, error) { return "/fictional-tools/" + name, nil },
		run: func(ctx context.Context, dir string, env []string, executable string, args ...string) ([]byte, error) {
			if reflect.DeepEqual(args, []string{"--version"}) {
				return []byte(filepath.Base(executable) + " fixture 1.0\n"), nil
			}
			var output string
			var source string
			for _, arg := range args {
				if strings.HasPrefix(arg, "--output=") {
					output = strings.TrimPrefix(arg, "--output=")
				}
				if strings.HasSuffix(arg, ".docx") {
					source = arg
				}
			}
			if source == "" || filepath.Base(source) != "source.docx" || !strings.Contains(source, ".conversion-") {
				t.Fatal("converter did not receive private source copy")
			}
			if !strings.Contains(strings.Join(env, "\n"), "HOME="+filepath.Dir(source)) {
				t.Fatal("converter home not isolated")
			}
			if filepath.Base(executable) == "libreoffice" {
				output = "source.pdf"
			}
			if output == "" {
				t.Fatal("converter output unspecified")
			}
			body := []byte("Fictional converted minutes\n")
			if strings.HasSuffix(output, ".pdf") {
				body = []byte("%PDF-1.4\nFictional fixture, not an actual PDF\n")
			}
			if strings.HasSuffix(output, ".html") {
				body = []byte("<!doctype html><p>Fictional converted minutes</p>")
			}
			write(t, filepath.Join(dir, output), body)
			if strings.HasSuffix(output, ".md") || strings.HasSuffix(output, ".html") {
				if err := os.Mkdir(filepath.Join(dir, "media"), 0700); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(dir, "media", "image.png"), []byte("fictional asset"))
			}
			return nil, nil
		},
	}
}

func readPreparedPlan(t *testing.T, path string) Plan {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var p Plan
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPrepareRequestedFormatsAndHashEveryFile(t *testing.T) {
	opts, parent, _, original := fixture(t)
	opts.Formats, opts.PublishFormat = []string{"text", "pdf", "markdown", "html"}, "markdown"
	bundle, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second"} {
		dir := filepath.Join(parent, name)
		planPath, _, _, err := writeFiles(bundle, dir, fakeConverters(t))
		if err != nil {
			t.Fatal(err)
		}
		p := readPreparedPlan(t, planPath)
		if !p.ConversionImplemented || p.EligibleForUpload || !p.UploadImplemented || p.TargetVerifiedOnline || p.PublishFormat != "markdown" || len(p.Derivatives) != 4 {
			t.Fatalf("incorrect flags: %#v", p)
		}
		if !reflect.DeepEqual(p.RequestedFormats, []string{"html", "markdown", "pdf", "text"}) {
			t.Fatal("format order not canonical")
		}
		if strings.Contains(strings.Join(p.Blockers, " "), "not_prepared") || len(p.Blockers) != 3 {
			t.Fatalf("incorrect blockers: %v", p.Blockers)
		}
		for _, d := range p.Derivatives {
			if d.Status != "prepared" || d.Issue != "" || d.Converter.Version == "" || len(d.Files) == 0 {
				t.Fatalf("incomplete derivative: %#v", d)
			}
			for _, file := range d.Files {
				path := filepath.Join(dir, filepath.FromSlash(file.Path))
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if digest(raw) != file.SHA256 || int64(len(raw)) != file.Bytes || info.Mode().Perm() != 0600 {
					t.Fatal("file hash, size, or privacy mismatch")
				}
			}
		}
		if err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(entry.Name(), ".conversion-") {
				t.Error("converter scratch directory retained")
			}
			if entry.IsDir() {
				info, err := entry.Info()
				if err != nil {
					return err
				}
				if info.Mode().Perm() != 0700 {
					t.Error("directory not private")
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := os.ReadFile(filepath.Join(parent, "first", "minutes-plan.json"))
	b, _ := os.ReadFile(filepath.Join(parent, "second", "minutes-plan.json"))
	if !bytes.Equal(a, b) {
		t.Fatal("fixed converter plan not deterministic")
	}
	raw, err := os.ReadFile(original.SourcePath)
	if err != nil || digest(raw) != original.SHA256 {
		t.Fatal("source changed")
	}
}

func TestFormatAndPublicationSelectionRefusals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		formats []string
		publish string
	}{
		{"unknown", []string{"docx"}, ""}, {"case", []string{"PDF"}, ""}, {"blank", []string{""}, ""},
		{"duplicate", []string{"pdf", "pdf"}, ""}, {"unrequested", []string{"pdf"}, "markdown"}, {"selection-without-conversion", nil, "pdf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, _, _, _ := fixture(t)
			opts.Formats, opts.PublishFormat = tc.formats, tc.publish
			if _, err := Build(opts); err == nil {
				t.Fatal("invalid format selection accepted")
			}
		})
	}
}

func TestConverterFailuresAreExplicitAndLeaveNoPartialDerivative(t *testing.T) {
	for _, problem := range []string{"missing", "version", "exit", "no-output", "symlink", "bad-pdf"} {
		t.Run(problem, func(t *testing.T) {
			opts, parent, _, _ := fixture(t)
			opts.Formats = []string{"pdf"}
			bundle, err := Build(opts)
			if err != nil {
				t.Fatal(err)
			}
			tools := fakeConverters(t)
			if problem == "missing" {
				tools.lookup = func(string) (string, error) { return "", errors.New("missing") }
			}
			original := tools.run
			tools.run = func(ctx context.Context, dir string, env []string, exe string, args ...string) ([]byte, error) {
				version := len(args) == 1 && args[0] == "--version"
				if problem == "version" || (!version && problem == "exit") {
					return []byte("private source contents"), errors.New("private error")
				}
				if !version && problem == "no-output" {
					return nil, nil
				}
				if !version && problem == "symlink" {
					return nil, os.Symlink(opts.Catalog, filepath.Join(dir, "source.pdf"))
				}
				result, err := original(ctx, dir, env, exe, args...)
				if !version && problem == "bad-pdf" {
					write(t, filepath.Join(dir, "source.pdf"), []byte("not a PDF"))
				}
				return result, err
			}
			dir := filepath.Join(parent, "blocked")
			path, _, _, err := writeFiles(bundle, dir, tools)
			if err != nil {
				t.Fatal(err)
			}
			p := readPreparedPlan(t, path)
			if len(p.Derivatives) != 1 || p.Derivatives[0].Status != "blocked" || p.Derivatives[0].Issue == "" || len(p.Derivatives[0].Files) != 0 {
				t.Fatal("converter failure hidden")
			}
			if p.PublishFormat != "" || !strings.Contains(strings.Join(p.Blockers, " "), "publish_minutes_format_not_selected") {
				t.Fatal("implicit publication format selected")
			}
			if _, err := os.Lstat(filepath.Join(dir, "derivatives", "pdf")); !os.IsNotExist(err) {
				t.Fatal("partial derivative retained")
			}
			raw, _ := os.ReadFile(path)
			if bytes.Contains(raw, []byte("private source contents")) || bytes.Contains(raw, []byte("private error")) {
				t.Fatal("raw converter output leaked")
			}
		})
	}
}

func TestConversionSourceChangedAfterPlanning(t *testing.T) {
	opts, parent, _, original := fixture(t)
	opts.Formats = []string{"text"}
	bundle, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	write(t, original.SourcePath, []byte("changed after Build"))
	dir := filepath.Join(parent, "output")
	if _, _, _, err := writeFiles(bundle, dir, fakeConverters(t)); err == nil {
		t.Fatal("changed source converted")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("failed output not removed")
	}
}

func TestConversionInputReviewBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, file, xml, want string }{
		{"external-image", "word/_rels/document.xml.rels", `<Relationships><Relationship Type="image" TargetMode="External"/></Relationships>`, "external_resource_requires_review"},
		{"hyperlink", "word/_rels/document.xml.rels", `<Relationships><Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" TargetMode="External"/></Relationships>`, ""},
		{"malformed", "word/_rels/document.xml.rels", `<broken`, "unsupported_relationships"},
		{"object", "word/embeddings/data.bin", "contents", "embedded_object_requires_review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "input.docx")
			var raw bytes.Buffer
			z := zip.NewWriter(&raw)
			f, err := z.Create(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write([]byte(tc.xml)); err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			write(t, path, raw.Bytes())
			if got := conversionInputIssue(path); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestConverterDeadlineBoundsOwnedProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux process-group qualification")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := runConverter(ctx, t.TempDir(), os.Environ(), "/bin/sh", "-c", "sleep 30")
	if err == nil || ctx.Err() == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("converter timeout not bounded: %v", err)
	}
}
