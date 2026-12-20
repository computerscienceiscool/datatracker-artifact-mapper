package planner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (Options, map[string]any) {
	t.Helper()
	root := t.TempDir()
	pdf := []byte("%PDF-1.4\nJJ harmless fixture\n")
	if err := os.WriteFile(filepath.Join(root, "deck.pdf"), pdf, 0600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(pdf)
	m := map[string]any{"title": "JJ Example Deck", "summary": "Whole-deck example.", "summary_status": "human-approved", "presenters": []string{"JJ Example"}, "artifacts": map[string]string{"pdf": "deck.pdf"}, "artifact_sha256": map[string]string{"pdf": hex.EncodeToString(h[:])}}
	o := Options{Manifest: filepath.Join(root, "presentation.json"), Kind: "slides", Meeting: "mcp-503-cswg-workshop-status", Session: "36233"}
	save(t, o.Manifest, m)
	return o, m
}
func save(t *testing.T, path string, m map[string]any) {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestPlanPreservesMetadataAndUsesExplicitTargets(t *testing.T) {
	o, m := fixture(t)
	m["custom_context"] = map[string]any{"topic": "JJ example"}
	m["meeting_context"] = map[string]string{"source_type": "mcp", "source_name": "mcp-503-example"}
	save(t, o.Manifest, m)
	p, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Eligible || !p.UploadImplemented || p.Target.VerifiedOnline {
		t.Fatalf("unexpected planning gates: %+v", p)
	}
	if p.Target.FormRoute != "/meeting/mcp-503-cswg-workshop-status/session/36233/slides" || p.Mapping["title"] != "JJ Example Deck" || len(p.Mapping) != 1 {
		t.Fatalf("unexpected mapping: %+v", p)
	}
	if !p.Artifact.DeclaredHash || p.ManifestSHA256 == "" || p.RetainedMetadata["custom_context"] == nil || p.RetainedMetadata["summary"] == nil || len(p.UnknownFields) != 1 {
		t.Fatal("lost metadata or integrity context")
	}
	a, _ := JSON(p)
	again, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := JSON(again)
	if string(a) != string(b) {
		t.Fatal("plan is nondeterministic")
	}
	if !strings.Contains(Markdown(p), "Whole-deck example.") {
		t.Fatal("report omitted summary")
	}
}
func TestReviewStatusesFailClosed(t *testing.T) {
	for _, status := range []string{"", "generated-unreviewed", "generated-outline-needs-human-review", "ai-generated-unreviewed", "human-rejected", "approved", "unknown"} {
		t.Run(status, func(t *testing.T) {
			o, m := fixture(t)
			m["summary_status"] = status
			save(t, o.Manifest, m)
			p, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			if p.Eligible || len(p.Blockers) == 0 {
				t.Fatalf("status accepted: %q", status)
			}
		})
	}
}
func TestInvalidInputs(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*testing.T, *Options, map[string]any)
	}{
		{"missing title", func(t *testing.T, o *Options, m map[string]any) { delete(m, "title") }},
		{"empty title", func(t *testing.T, o *Options, m map[string]any) { m["title"] = "  " }},
		{"control title", func(t *testing.T, o *Options, m map[string]any) { m["title"] = "JJ\nunsafe" }},
		{"wrong title type", func(t *testing.T, o *Options, m map[string]any) { m["title"] = 7 }},
		{"unknown artifact", func(t *testing.T, o *Options, m map[string]any) { o.Artifact = "absent" }},
		{"missing file", func(t *testing.T, o *Options, m map[string]any) {
			m["artifacts"] = map[string]string{"pdf": "missing.pdf"}
		}},
		{"empty file", func(t *testing.T, o *Options, m map[string]any) {
			os.WriteFile(filepath.Join(filepath.Dir(o.Manifest), "deck.pdf"), nil, 0600)
		}},
		{"wrong hash", func(t *testing.T, o *Options, m map[string]any) {
			m["artifact_sha256"] = map[string]string{"pdf": strings.Repeat("0", 64)}
		}},
		{"orphan hash", func(t *testing.T, o *Options, m map[string]any) {
			m["artifact_sha256"] = map[string]string{"unknown": strings.Repeat("0", 64)}
		}},
		{"traversal", func(t *testing.T, o *Options, m map[string]any) {
			m["artifacts"] = map[string]string{"pdf": "../outside.pdf"}
		}},
		{"absolute path", func(t *testing.T, o *Options, m map[string]any) {
			m["artifacts"] = map[string]string{"pdf": filepath.Join(filepath.Dir(o.Manifest), "deck.pdf")}
		}},
		{"unsupported slides HTML", func(t *testing.T, o *Options, m map[string]any) {
			os.WriteFile(filepath.Join(filepath.Dir(o.Manifest), "deck.html"), []byte("<h1>JJ</h1>"), 0600)
			m["artifacts"] = map[string]string{"pdf": "deck.html"}
			delete(m, "artifact_sha256")
		}},
		{"missing meeting", func(t *testing.T, o *Options, m map[string]any) { o.Meeting = "" }},
		{"route injection", func(t *testing.T, o *Options, m map[string]any) { o.Meeting = "503/../../admin" }},
		{"missing session", func(t *testing.T, o *Options, m map[string]any) { o.Session = "" }},
		{"noncanonical session", func(t *testing.T, o *Options, m map[string]any) { o.Session = "001" }},
		{"unknown kind", func(t *testing.T, o *Options, m map[string]any) { o.Kind = "agenda" }},
		{"Vesta target", func(t *testing.T, o *Options, m map[string]any) { o.BaseURL = "http://vesta.d4.t7a.org:3050" }},
		{"remote target", func(t *testing.T, o *Options, m map[string]any) { o.BaseURL = "https://datatracker.ietf.org" }},
		{"origin path", func(t *testing.T, o *Options, m map[string]any) { o.BaseURL = "http://127.0.0.1:8000/other" }},
		{"origin query", func(t *testing.T, o *Options, m map[string]any) {
			o.BaseURL = "http://127.0.0.1:8000?token=not-a-real-secret"
		}},
		{"origin credentials", func(t *testing.T, o *Options, m map[string]any) {
			o.BaseURL = "http://name:not-a-real-secret@localhost:8000"
		}},
		{"nested credentials", func(t *testing.T, o *Options, m map[string]any) {
			m["extra"] = map[string]string{"api_key": "not-a-real-secret"}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, m := fixture(t)
			c.mutate(t, &o, m)
			save(t, o.Manifest, m)
			_, err := Build(o)
			if err == nil {
				t.Fatal("invalid input accepted")
			}
			if strings.Contains(err.Error(), "not-a-real-secret") {
				t.Fatal("error disclosed credential value")
			}
		})
	}
}
func TestAllArtifactsAndSymlinksAreChecked(t *testing.T) {
	o, m := fixture(t)
	outside := filepath.Join(t.TempDir(), "outside.pdf")
	os.WriteFile(outside, []byte("outside"), 0600)
	if err := os.Symlink(outside, filepath.Join(filepath.Dir(o.Manifest), "linked.pdf")); err != nil {
		t.Fatal(err)
	}
	m["artifacts"] = map[string]string{"pdf": "deck.pdf", "notes_pdf": "linked.pdf"}
	save(t, o.Manifest, m)
	if _, err := Build(o); err == nil {
		t.Fatal("unselected symlink escape accepted")
	}
}
func TestMalformedAndDuplicateJSON(t *testing.T) {
	for _, raw := range []string{`{"title":`, `{"title":"JJ","title":"other"}`, `{} {}`, `[]`, `null`, `{"x":{"duplicate":1,"duplicate":2}}`} {
		t.Run(raw, func(t *testing.T) {
			o, _ := fixture(t)
			os.WriteFile(o.Manifest, []byte(raw), 0600)
			if _, err := Build(o); err == nil {
				t.Fatal("ambiguous JSON accepted")
			}
		})
	}
}
func TestMinutesNeverUseSlidesRoute(t *testing.T) {
	o, _ := fixture(t)
	o.Kind = "minutes"
	p, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	if p.Eligible || p.Target.FormRoute != "" || p.Operation != "minutes-unsupported" {
		t.Fatal("minutes routed as slides")
	}
}
func TestExplicitNotesStayBlocked(t *testing.T) {
	o, m := fixture(t)
	m["artifacts"] = map[string]string{"notes_pdf": "deck.pdf"}
	m["artifact_sha256"] = map[string]string{}
	save(t, o.Manifest, m)
	o.Artifact = "notes_pdf"
	p, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	if p.Eligible {
		t.Fatal("speaker-note publication review bypassed")
	}
}
func TestOutputCollisionsAndInputProtection(t *testing.T) {
	o, _ := fixture(t)
	p, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "new-plan")
	a, b, err := WriteFiles(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{a, b} {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != 0600 {
			t.Fatalf("plan file permissions: %v %v", st, err)
		}
	}
	before, _ := os.ReadFile(a)
	if _, _, err := WriteFiles(p, dir); err == nil {
		t.Fatal("existing output overwritten")
	}
	after, _ := os.ReadFile(a)
	if string(before) != string(after) {
		t.Fatal("collision changed plan")
	}
	if _, _, err := WriteFiles(p, filepath.Join(p.ArtifactRoot, "plan")); err == nil {
		t.Fatal("wrote inside input root")
	}
}
func TestOfflineLiteralAndNamedLoopbackTargets(t *testing.T) {
	for _, target := range []string{"http://127.0.0.1:1", "http://localhost:1", "https://[::1]:1"} {
		t.Run(target, func(t *testing.T) {
			o, _ := fixture(t)
			o.BaseURL = target
			p, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			if p.Target.VerifiedOnline {
				t.Fatal("offline plan claims online verification")
			}
		})
	}
}

func TestDocumentedExtensionProfiles(t *testing.T) {
	for _, kind := range []string{"slides", "minutes"} {
		for _, ext := range []string{".doc", ".docx", ".pdf", ".ppt", ".pptx", ".txt", ".html", ".htm", ".md", ".exe"} {
			t.Run(kind+ext, func(t *testing.T) {
				o, m := fixture(t)
				o.Kind = kind
				name := "material" + ext
				if err := os.WriteFile(filepath.Join(filepath.Dir(o.Manifest), name), []byte("JJ harmless extension fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				m["artifacts"] = map[string]string{"pdf": name}
				delete(m, "artifact_sha256")
				save(t, o.Manifest, m)
				allowed := map[string]bool{".pdf": true, ".txt": true}
				if kind == "slides" {
					for _, x := range []string{".doc", ".docx", ".ppt", ".pptx"} {
						allowed[x] = true
					}
				} else {
					for _, x := range []string{".html", ".htm", ".md"} {
						allowed[x] = true
					}
				}
				_, err := Build(o)
				if (err == nil) != allowed[ext] {
					t.Fatalf("extension accepted=%t expected=%t", err == nil, allowed[ext])
				}
			})
		}
	}
}
