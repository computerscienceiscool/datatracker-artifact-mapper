package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func safe(value string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", "\r", " ", "\n", " ", "|", "\\|").Replace(value)
}

func Markdown(bundle Bundle) string {
	p := bundle.Plan
	var b strings.Builder
	b.WriteString("# Offline editor-import plan\n\nNo service was contacted and no document was created. Parsing does not establish human review, team approval or publication permission.\n\n")
	fmt.Fprintf(&b, "Source: %s\n\nSource SHA-256: `%s`\n\nMarkdown SHA-256: `%s` (%d bytes)\n\n", safe(p.Source.Name), p.Source.SHA256, p.Markdown.SHA256, p.Markdown.Bytes)
	fmt.Fprintf(&b, "Editor origin (not checked online): %s\n\nTitle: %s\n\nProposed request: `%s %s`\n\nGeneric request body: [editor-request.json](editor-request.json)\n\nRequest SHA-256: `%s`\n\n", safe(p.EditorOrigin), safe(p.Title), p.HTTPMethod, p.HTTPPath, p.Request.SHA256)
	fmt.Fprintf(&b, "Input checks ready: %t. Execution eligible from planning alone: false; import requires a separate --confirm-import command.\n\n", p.InputsReady)
	b.WriteString("## Blockers\n\n")
	for _, v := range p.Blockers {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	b.WriteString("\n## Content and asset review\n\n")
	if len(p.Issues) == 0 {
		b.WriteString("No unsupported references found by this slice's Markdown checks. This is not a fidelity, privacy or content approval.\n")
	}
	for _, i := range p.Issues {
		fmt.Fprintf(&b, "- %s", i.Code)
		if i.Reference != "" {
			fmt.Fprintf(&b, ": %s", safe(i.Reference))
		}
		b.WriteByte('\n')
	}
	b.WriteString("\n## Private target context — not sent to the editor\n\n| Field | Supplied value |\n|---|---|\n")
	for _, r := range [][2]string{{"Datatracker origin", p.Target.BaseURL}, {"group", p.Target.Group}, {"meeting", p.Target.Meeting}, {"session", p.Target.Session}} {
		fmt.Fprintf(&b, "| %s | %s |\n", r[0], safe(r[1]))
	}
	b.WriteString("\n## Source review flags\n\n")
	if len(p.SourceWarnings) == 0 {
		b.WriteString("No flags in the supported inventory fields; manual content/confidentiality review remains required.\n")
	}
	for _, w := range p.SourceWarnings {
		fmt.Fprintf(&b, "- %s\n", safe(w))
	}
	b.WriteString("\nThe plan binds a private exact request and an opaque retry key. Keep this saved plan for any later confirmed import; generating a new plan creates a new import intent. No cookies, editor capabilities or browser-handoff values are needed or stored. The Markdown itself may contain private meeting text.\n\nMinutes upload remains unimplemented. Confirmed import revalidates inputs and requires explicit confirmation; it never infers approval from this report.\n")
	return b.String()
}

func WriteFiles(bundle Bundle, directory string) (planPath, reportPath, requestPath string, err error) {
	if bundle.Plan.SourceRoot == "" || bundle.Plan.Request.Path != "editor-request.json" || sha(bundle.RequestJSON) != bundle.Plan.Request.SHA256 || int64(len(bundle.RequestJSON)) != bundle.Plan.Request.Bytes {
		return "", "", "", errors.New("invalid editor plan/request bundle")
	}
	candidate, err := filepath.Abs(directory)
	if err != nil {
		return "", "", "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(candidate))
	if err != nil {
		return "", "", "", errors.New("editor output parent must already exist")
	}
	candidate = filepath.Join(parent, filepath.Base(candidate))
	rel, err := filepath.Rel(filepath.Dir(bundle.Plan.MinutesPlan.Path), candidate)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", "", errors.New("editor output must be outside the prepared Minutes bundle")
	}
	abs, err := planner.ReserveOutputDir(bundle.Plan.SourceRoot, directory)
	if err != nil {
		return "", "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(abs))
		}
	}()
	raw, err := json.MarshalIndent(bundle.Plan, "", "  ")
	if err != nil {
		return "", "", "", err
	}
	for _, file := range []struct {
		name string
		data []byte
	}{{"editor-request.json", bundle.RequestJSON}, {"editor-plan.md", []byte(Markdown(bundle))}, {"editor-plan.json", append(raw, '\n')}} {
		f, e := os.CreateTemp(abs, ".dtmap-editor-")
		if e != nil {
			return "", "", "", errors.New("cannot create editor plan file")
		}
		_, writeErr := f.Write(file.data)
		syncErr, closeErr := f.Sync(), f.Close()
		if errors.Join(writeErr, syncErr, closeErr) != nil {
			return "", "", "", errors.New("cannot finalize editor plan file")
		}
		if e := os.Rename(f.Name(), filepath.Join(abs, file.name)); e != nil {
			return "", "", "", errors.New("cannot commit editor plan file")
		}
	}
	success = true
	return filepath.Join(abs, "editor-plan.json"), filepath.Join(abs, "editor-plan.md"), filepath.Join(abs, "editor-request.json"), nil
}
