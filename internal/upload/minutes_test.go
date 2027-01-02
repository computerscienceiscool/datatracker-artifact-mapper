package upload

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/catalog"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

// Fictional converter evidence makes this fixture independent of converter
// installation. These tests exercise revalidation/planning, not conversion.
func minutesUploadFixture(t *testing.T, base string, content []byte) MinutesUploadOptions {
	t.Helper()
	return minutesUploadFixtureFor(t, base, "markdown", content)
}

func minutesUploadFixtureFor(t *testing.T, base, format string, content []byte) MinutesUploadOptions {
	t.Helper()
	root := t.TempDir()
	archive := filepath.Join(root, "MCP")
	if err := os.Mkdir(archive, 0700); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	z := zip.NewWriter(&raw)
	entry, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = entry.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Name: mcp-fictional</w:t></w:r></w:p></w:body></w:document>`))
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(archive, "mcp-fictional.docx"), raw.Bytes())
	c, err := catalog.Build(archive)
	if err != nil {
		t.Fatal(err)
	}
	catalogPath, _, err := catalog.WriteFiles(c, filepath.Join(root, "catalog"))
	if err != nil {
		t.Fatal(err)
	}
	mapping := filepath.Join(root, "targets.jsonl")
	row, err := json.Marshal(minutes.MappingRecord{SourceName: "mcp-fictional", MaterialKind: "minutes", Target: planner.MappedTarget{BaseURL: base, Group: "cswg", Meeting: "fictional", Session: "41"}})
	if err != nil {
		t.Fatal(err)
	}
	write(mapping, append(row, '\n'))
	b, err := minutes.Build(minutes.Options{Root: archive, Catalog: catalogPath, Mapping: mapping, SourceName: "mcp-fictional"})
	if err != nil {
		t.Fatal(err)
	}
	path, _, _, err := minutes.WriteFiles(b, filepath.Join(root, "prepared"))
	if err != nil {
		t.Fatal(err)
	}
	preparedFormat := format
	if format == "htm" {
		preparedFormat = "html"
	}
	extension, _ := minutesUploadFile(preparedFormat)
	relative := filepath.ToSlash(filepath.Join("derivatives", preparedFormat, "minutes"+extension))
	file := filepath.Join(root, "prepared", relative)
	if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	write(file, content)
	converter := "pandoc"
	if format == "pdf" {
		converter = "libreoffice"
	}
	b.Plan.ConversionImplemented = true
	b.Plan.RequestedFormats = []string{preparedFormat}
	b.Plan.PublishFormat = preparedFormat
	b.Plan.Derivatives = []minutes.Derivative{{Format: preparedFormat, Status: "prepared", Converter: minutes.Converter{Name: converter, Path: "/fictional/" + converter, Version: "fictional fixture"}, Files: []minutes.ConvertedFile{{Path: relative, SHA256: minutesHash(content), Bytes: int64(len(content))}}}}
	data, err := json.Marshal(b.Plan)
	if err != nil {
		t.Fatal(err)
	}
	write(path, data)
	return MinutesUploadOptions{MinutesPlan: path, PublishFormat: format, OutputDir: filepath.Join(root, "upload-plan")}
}

func TestPDFUploadInputRequiresPreparedBinaryAndMatchingSelection(t *testing.T) {
	const origin = "http://127.0.0.1:18746"
	const payload = "%PDF-1.4\n\x00\xff\n"
	opts := minutesUploadFixtureFor(t, origin, "pdf", []byte(payload))
	input, content, _, err := loadMinutesUploadInput(opts)
	if err != nil || string(content) != payload || input.Artifact.SHA256 != minutesHash(content) || len(input.Issues) != 0 {
		t.Fatalf("binary PDF was not bound unchanged: %v", err)
	}
	opts.PublishFormat = "markdown"
	if _, _, _, err = loadMinutesUploadInput(opts); err == nil {
		t.Fatal("Markdown accepted a prepared PDF selection")
	}
	opts = MinutesUploadOptions{SnapshotReceipt: opts.MinutesPlan, PublishFormat: "pdf"}
	if _, _, _, err = loadMinutesUploadInput(opts); err == nil || !strings.Contains(err.Error(), "snapshots support markdown only") {
		t.Fatalf("PDF accepted a snapshot input: %v", err)
	}
	opts = minutesUploadFixtureFor(t, origin, "pdf", []byte("wrong signature"))
	if _, _, _, err = loadMinutesUploadInput(opts); err == nil || !strings.Contains(err.Error(), "%PDF-") {
		t.Fatalf("invalid PDF signature accepted: %v", err)
	}
}

func TestTextUploadInputKeepsExactUTF8AndExcludesSnapshot(t *testing.T) {
	const origin = "http://127.0.0.1:18746"
	content := []byte("Fictional text with café and <literal> text.\r\n")
	opts := minutesUploadFixtureFor(t, origin, "text", content)
	input, actual, _, err := loadMinutesUploadInput(opts)
	if err != nil || !bytes.Equal(actual, content) || len(input.Issues) != 0 {
		t.Fatalf("plain text was changed or treated as Markdown: %v", err)
	}
	for _, invalid := range [][]byte{{0xef, 0xbb, 0xbf, 'x'}, {'x', 0}, {0xff}} {
		opts = minutesUploadFixtureFor(t, origin, "text", invalid)
		if _, _, _, err = loadMinutesUploadInput(opts); err == nil {
			t.Fatal("text input accepted invalid UTF-8, NUL or BOM")
		}
	}
	opts = MinutesUploadOptions{SnapshotReceipt: opts.MinutesPlan, PublishFormat: "text"}
	if _, _, _, err = loadMinutesUploadInput(opts); err == nil || !strings.Contains(err.Error(), "snapshots support markdown only") {
		t.Fatalf("text accepted a snapshot input: %v", err)
	}
}

func TestLegacyOccupiedPDFPlanCannotBecomeRevision(t *testing.T) {
	server := minutesServer(t, "revise", nil)
	defer server.Close()
	opts := minutesUploadFixtureFor(t, server.URL, "pdf", []byte("%PDF-1.4\nfictional\n"))
	path, _, err := PlanMinutesUpload(opts)
	if err != nil {
		t.Fatal(err)
	}
	plan, _, _, _, err := readMinutesUploadPlan(path)
	if err != nil || !slices.Contains(plan.Blockers, "current_minutes_format_change_requires_review") {
		t.Fatalf("fresh cross-format plan lacks blocker: %v", err)
	}
	if _, _, err = PreflightMinutes(MinutesPreflightOptions{Plan: path}); err == nil ||
		!strings.Contains(err.Error(), "format changes") {
		t.Fatalf("format change proceeded to preflight: %v", err)
	}
	legacy := newMinutesUploadPlan(plan.Input, nil, plan.PublishFormat, plan.CheckedAt)
	legacy.Current = plan.Current
	legacy.ProposedAction, legacy.NextRevision = "blocked", ""
	legacy.Blockers = append(legacy.Blockers, "pdf_requires_empty_minutes_session")
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	got, _, _, _, err := readMinutesUploadPlan(path)
	if err != nil || got.ProposedAction != "blocked" {
		t.Fatalf("historical plan was rejected or upgraded: %v", err)
	}
	if _, _, err = PreflightMinutes(MinutesPreflightOptions{Plan: path}); err == nil ||
		!strings.Contains(err.Error(), "saved PDF plan is blocked") {
		t.Fatalf("historical PDF plan acquired write eligibility: %v", err)
	}
}

func minutesServer(t *testing.T, mode string, onFirst func()) *httptest.Server {
	t.Helper()
	authenticated := strings.HasPrefix(mode, "authenticated:")
	mode = strings.TrimPrefix(mode, "authenticated:")
	extension := ".md"
	if mode == "revise-html" || mode == "revise-htm" || mode == "revise-txt" {
		extension = "." + strings.TrimPrefix(mode, "revise-")
		mode = "revise"
	}
	if mode == "shared-pdf" {
		extension, mode = ".pdf", "shared"
	}
	first := true
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || (!authenticated && r.Header.Get("Cookie") != "") || r.Header.Get("Authorization") != "" {
			t.Error("planner attempted mutation or credentials")
		}
		if first {
			first = false
			if onFirst != nil {
				onFirst()
			}
		}
		if mode == "redirect" {
			http.Redirect(w, r, "https://example.invalid/", 302)
			return
		}
		if mode == "forbidden" {
			http.Error(w, "private details", 403)
			return
		}
		if mode == "bad-json" {
			_, _ = w.Write([]byte("not JSON"))
			return
		}
		var rows []any
		var next any
		docURI := "/api/v1/doc/document/minutes-fictional-cswg/"
		link := func(id, session int) map[string]any {
			return map[string]any{"id": id, "session": "/api/v1/meeting/session/" + map[int]string{41: "41", 42: "42"}[session] + "/", "document": docURI, "rev": "00"}
		}
		switch r.URL.Path {
		case "/api/v1/meeting/session/":
			id := r.URL.Query().Get("id")
			if id != "41" && id != "42" {
				t.Error("unplanned session", id)
			}
			rows = []any{map[string]any{"id": json.Number(id), "meeting": "/api/v1/meeting/meeting/2/", "group": "/api/v1/group/group/3/"}}
		case "/api/v1/meeting/meeting/":
			number := "fictional"
			if mode == "wrong-meeting" {
				number = "different"
			}
			rows = []any{map[string]any{"id": 2, "number": number}}
		case "/api/v1/group/group/":
			group := "cswg"
			if mode == "wrong-group" {
				group = "other"
			}
			rows = []any{map[string]any{"id": 3, "acronym": group}}
		case "/api/v1/group/group/3/":
			_ = json.NewEncoder(w).Encode(map[string]any{"acronym": "cswg"})
			return
		case "/api/v1/meeting/sessionpresentation/":
			rows = []any{link(9, 41)}
			if r.URL.Query().Get("session") != "" {
				if r.URL.Query().Get("document__type") != "minutes" {
					t.Error("missing Minutes filter")
				}
				if mode == "create" {
					rows = []any{}
				}
				if mode == "ambiguous" {
					rows = append(rows, link(10, 41))
				}
			} else {
				if mode == "shared" {
					rows = append(rows, link(10, 42))
				}
				if mode == "owner-id-changed" {
					rows = []any{link(10, 41)}
				}
				if mode == "duplicate-links" {
					rows = append(rows, link(9, 41))
				}
				if mode == "truncated" {
					next = "/more"
				}
				if mode == "missing-owner" {
					rows = []any{link(10, 42)}
				}
			}
		case "/api/v1/doc/document/":
			typ := "minutes"
			if mode == "wrong-type" {
				typ = "slides"
			}
			rev := "00"
			if mode == "stale-link" {
				rev = "01"
			}
			rows = []any{map[string]any{"id": 8, "name": "minutes-fictional-cswg", "title": "Fictional minutes", "rev": rev, "group": "/api/v1/group/group/3/", "type": "/api/v1/name/doctypename/" + typ + "/", "uploaded_filename": "minutes-fictional-cswg-00" + extension}}
		case "/meeting/fictional/materials/minutes-fictional-cswg-00" + extension:
			payload := "# Original fictional minutes\n"
			if extension == ".pdf" {
				payload = "%PDF-1.4\nOriginal fictional PDF\n"
			}
			_, _ = w.Write([]byte(payload))
			return
		default:
			t.Error("unexpected GET", r.URL.String())
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": len(rows), "next": next}, "objects": rows})
	}))
}

func TestMinutesUploadPlanObservesCreateRevisionAndSharedState(t *testing.T) {
	for _, mode := range []string{"create", "revise", "shared"} {
		t.Run(mode, func(t *testing.T) {
			server := minutesServer(t, mode, nil)
			defer server.Close()
			o := minutesUploadFixture(t, server.URL, []byte("# Selected corrected notes café\r\n"))
			original, err := os.ReadFile(o.MinutesPlan)
			if err != nil {
				t.Fatal(err)
			}
			path, report, err := PlanMinutesUpload(o)
			if err != nil {
				t.Fatal(err)
			}
			var p MinutesUploadPlan
			raw, err := os.ReadFile(path)
			if err != nil || json.Unmarshal(raw, &p) != nil {
				t.Fatal("invalid output plan")
			}
			if !p.TargetVerifiedOnline || !p.UploadImplemented || p.EligibleForUpload || p.PermissionsChecked || p.ActorVerified || p.Authenticated || p.ServerMutationAttempted || p.TeamApprovalVerified {
				t.Fatal("overstated plan capability")
			}
			if p.Input.Artifact.SHA256 != minutesHash([]byte("# Selected corrected notes café\r\n")) {
				t.Fatal("selected bytes changed")
			}
			if mode == "create" {
				if p.Current != nil || p.ProposedAction != "create" || p.NextRevision != "00" {
					t.Fatal("wrong create state")
				}
			} else {
				if p.Current == nil || p.Current.Revision != "00" || p.NextRevision != "01" || p.Current.SHA256 != minutesHash([]byte("# Original fictional minutes\n")) {
					t.Fatal("wrong revision snapshot")
				}
				if mode == "shared" && (len(p.Current.Links) != 2 || !slices.Contains(p.Blockers, "shared_minutes_scope_requires_separate_review")) {
					t.Fatal("shared impact hidden")
				}
			}
			for _, path := range []string{path, report} {
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatal("output is not private")
				}
			}
			info, err := os.Stat(o.OutputDir)
			if err != nil || info.Mode().Perm() != 0700 {
				t.Fatal("directory is not private")
			}
			after, err := os.ReadFile(o.MinutesPlan)
			if err != nil || !bytes.Equal(original, after) {
				t.Fatal("prepared plan changed")
			}
		})
	}
}

func TestMinutesUploadPlanRefusesIncompatibleServerState(t *testing.T) {
	for _, mode := range []string{"wrong-group", "wrong-meeting", "ambiguous", "wrong-type", "stale-link", "truncated", "missing-owner", "owner-id-changed", "duplicate-links", "redirect", "forbidden", "bad-json"} {
		t.Run(mode, func(t *testing.T) {
			server := minutesServer(t, mode, nil)
			defer server.Close()
			o := minutesUploadFixture(t, server.URL, []byte("Selected notes.\n"))
			if _, _, err := PlanMinutesUpload(o); err == nil {
				t.Fatal("incompatible target accepted")
			}
			if _, err := os.Stat(o.OutputDir); !os.IsNotExist(err) {
				t.Fatal("failed plan retained output")
			}
		})
	}
}

func TestMinutesUploadPlanRevalidatesAfterGETs(t *testing.T) {
	var source string
	server := minutesServer(t, "create", func() {
		if err := os.WriteFile(source, []byte("changed"), 0600); err != nil {
			t.Error(err)
		}
	})
	defer server.Close()
	o := minutesUploadFixture(t, server.URL, []byte("Selected notes.\n"))
	p, err := minutes.ReadPrepared(o.MinutesPlan)
	if err != nil {
		t.Fatal(err)
	}
	source = p.Plan.Source.Path
	if _, _, err = PlanMinutesUpload(o); err == nil {
		t.Fatal("changed input accepted after GETs")
	}
}

func TestMinutesUploadPlanRefusesUnsafeInputsBeforeHTTP(t *testing.T) {
	for _, mode := range []string{"missing-format", "pdf", "two-inputs", "bom", "empty", "nul", "inside-input", "existing-output", "changed-markdown"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; http.Error(w, "unexpected", 500) }))
			defer server.Close()
			content := []byte("Selected notes.\n")
			if mode == "bom" {
				content = append([]byte{0xef, 0xbb, 0xbf}, content...)
			}
			if mode == "empty" {
				content = nil
			}
			if mode == "nul" {
				content = []byte{'a', 0}
			}
			o := minutesUploadFixture(t, server.URL, content)
			switch mode {
			case "missing-format":
				o.PublishFormat = ""
			case "pdf":
				o.PublishFormat = "pdf"
			case "two-inputs":
				o.SnapshotReceipt = "unrelated"
			case "inside-input":
				o.OutputDir = filepath.Join(filepath.Dir(o.MinutesPlan), "output")
			case "existing-output":
				if err := os.Mkdir(o.OutputDir, 0700); err != nil {
					t.Fatal(err)
				}
			case "changed-markdown":
				if err := os.WriteFile(filepath.Join(filepath.Dir(o.MinutesPlan), "derivatives/markdown/minutes.md"), []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := PlanMinutesUpload(o); err == nil {
				t.Fatal("unsafe invocation accepted")
			}
			if calls != 0 {
				t.Fatal("invalid input contacted Datatracker")
			}
		})
	}
}

func TestMinutesUploadPlanMakesContentBlockersVisible(t *testing.T) {
	server := minutesServer(t, "create", nil)
	defer server.Close()
	o := minutesUploadFixture(t, server.URL, []byte("![figure](images/figure.png)\n"))
	path, _, err := PlanMinutesUpload(o)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "markdown_content_or_assets_require_review") {
		t.Fatal("missing asset blocker")
	}
}
