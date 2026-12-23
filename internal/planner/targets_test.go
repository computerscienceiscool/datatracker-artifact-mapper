package planner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const contextName = "mcp-503-cswg-workshop-status"

func targetFixture(t *testing.T) (Options, map[string]any, string) {
	t.Helper()
	o, m := fixture(t)
	m["meeting_context"] = map[string]string{"source_type": "mcp", "source_name": contextName}
	save(t, o.Manifest, m)
	mapping := filepath.Join(t.TempDir(), "targets.jsonl")
	row := TargetRecord{SourceName: contextName, Target: MappedTarget{BaseURL: "http://127.0.0.1:8000", Group: "cswg", Meeting: "990", Session: "41"}}
	raw, _ := json.Marshal(row)
	if err := os.WriteFile(mapping, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	o.TargetMap = mapping
	o.Meeting = ""
	o.Session = ""
	o.BaseURL = ""
	return o, m, string(raw)
}
func TestResolveReviewedTargets(t *testing.T) {
	o, _, _ := targetFixture(t)
	before, err := os.ReadFile(o.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	if p.TargetMap == nil || p.TargetMap.Record.SourceName != contextName || p.TargetMap.Record.Target.Group != "cswg" || p.Target.Meeting != "990" || p.Target.Session != "41" || p.Target.VerifiedOnline || !p.Eligible {
		t.Fatalf("incorrect resolution %+v", p)
	}
	if !strings.Contains(Markdown(p), p.TargetMap.SHA256) || !strings.Contains(Markdown(p), contextName) {
		t.Fatal("review report omits binding")
	}
	if _, err = Revalidate(p); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(o.Manifest)
	if string(before) != string(after) {
		t.Fatal("source was changed")
	}
	o.Meeting = "990"
	o.Session = "41"
	o.BaseURL = "http://127.0.0.1:8000/"
	if _, err = Build(o); err != nil {
		t.Fatal("matching explicit target rejected", err)
	}
}
func TestTargetMappingRefusals(t *testing.T) {
	for _, mode := range []string{"missing-context", "wrong-type", "extra-context-field", "empty-name", "docx-name", "case-mismatch", "unresolved", "duplicate-row", "duplicate-key", "unknown-field", "bad-json", "array", "missing-origin", "remote-origin", "credential-origin", "origin-conflict", "meeting-conflict", "session-conflict", "invalid-session", "numeric-session", "empty-group", "missing-file", "directory", "minutes"} {
		t.Run(mode, func(t *testing.T) {
			o, m, row := targetFixture(t)
			switch mode {
			case "missing-context":
				delete(m, "meeting_context")
			case "wrong-type":
				m["meeting_context"] = map[string]string{"source_type": "other", "source_name": contextName}
			case "extra-context-field":
				m["meeting_context"] = map[string]string{"source_type": "mcp", "source_name": contextName, "session": "41"}
			case "empty-name":
				m["meeting_context"] = map[string]string{"source_type": "mcp", "source_name": ""}
			case "docx-name":
				m["meeting_context"] = map[string]string{"source_type": "mcp", "source_name": contextName + ".docx"}
			case "case-mismatch":
				m["meeting_context"] = map[string]string{"source_type": "mcp", "source_name": strings.ToUpper(contextName)}
			case "unresolved":
				row = strings.ReplaceAll(row, contextName, "mcp-999-fictional")
			case "duplicate-row":
				row += "\n" + row
			case "duplicate-key":
				row = strings.Replace(row, `"source_name":`, `"source_name":"duplicate","source_name":`, 1)
			case "unknown-field":
				row = strings.Replace(row, `"source_name":`, `"other":true,"source_name":`, 1)
			case "bad-json":
				row = "not JSON"
			case "array":
				row = "[" + row + "]"
			case "missing-origin":
				row = strings.Replace(row, `http://127.0.0.1:8000`, "", 1)
			case "remote-origin":
				row = strings.Replace(row, `http://127.0.0.1:8000`, `https://example.test`, 1)
			case "credential-origin":
				row = strings.Replace(row, `http://127.0.0.1:8000`, `http://user:password@127.0.0.1:8000`, 1)
			case "origin-conflict":
				o.BaseURL = "http://127.0.0.1:8001"
			case "meeting-conflict":
				o.Meeting = "991"
			case "session-conflict":
				o.Session = "42"
			case "invalid-session":
				row = strings.Replace(row, `"session":"41"`, `"session":"0"`, 1)
			case "numeric-session":
				row = strings.Replace(row, `"session":"41"`, `"session":41`, 1)
			case "empty-group":
				row = strings.Replace(row, `"group":"cswg"`, `"group":""`, 1)
			case "missing-file":
				o.TargetMap = filepath.Join(t.TempDir(), "missing")
			case "directory":
				o.TargetMap = t.TempDir()
			case "minutes":
				o.Kind = "minutes"
			}
			save(t, o.Manifest, m)
			if mode != "missing-file" && mode != "directory" {
				if err := os.WriteFile(o.TargetMap, []byte(row), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Build(o); err == nil {
				t.Fatal("invalid mapping accepted")
			}
		})
	}
}
func TestTargetMappingInputBinding(t *testing.T) {
	for _, mode := range []string{"file-whitespace", "file-target", "file-removed", "digest", "selected-record", "path"} {
		t.Run(mode, func(t *testing.T) {
			o, _, row := targetFixture(t)
			p, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "file-whitespace":
				os.WriteFile(o.TargetMap, []byte(row+"\n\n"), 0600)
			case "file-target":
				os.WriteFile(o.TargetMap, []byte(strings.Replace(row, `"session":"41"`, `"session":"42"`, 1)), 0600)
			case "file-removed":
				os.Remove(o.TargetMap)
			case "digest":
				p.TargetMap.SHA256 = strings.Repeat("0", 64)
			case "selected-record":
				p.TargetMap.Record.Target.Group = "other"
			case "path":
				p.TargetMap.Path = ""
			}
			if _, err = Revalidate(p); err == nil {
				t.Fatal("changed mapping binding accepted")
			}
		})
	}
}
func TestTwoDecksShareOneMappedSession(t *testing.T) {
	plans := []Plan{}
	for i := 1; i <= 2; i++ {
		o, m, _ := targetFixture(t)
		payload := []byte(fmt.Sprintf("%%PDF fictional deck %d", i))
		path := filepath.Join(filepath.Dir(o.Manifest), "deck.pdf")
		if err := os.WriteFile(path, payload, 0600); err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(payload)
		m["artifact_sha256"] = map[string]string{"pdf": hex.EncodeToString(hash[:])}
		m["title"] = fmt.Sprintf("JJ mapped deck %d", i)
		save(t, o.Manifest, m)
		p, err := Build(o)
		if err != nil {
			t.Fatal(err)
		}
		plans = append(plans, p)
	}
	if plans[0].Target != plans[1].Target || plans[0].Mapping["title"] == plans[1].Mapping["title"] || plans[0].Artifact.SHA256 == plans[1].Artifact.SHA256 {
		t.Fatal("shared context merged separate deck identities")
	}
}
