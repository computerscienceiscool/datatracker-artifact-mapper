package minutes

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func escaped(value string) string {
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "\n", " ", "\r", " ", "<", "&lt;", ">", "&gt;").Replace(value)
}

// Markdown separates mapped identifiers from local source evidence and gates.
func Markdown(bundle Bundle) string {
	p := bundle.Plan
	var text strings.Builder
	text.WriteString("# Local Minutes preparation plan\n\nNo Datatracker server was contacted and no material was uploaded. Supplied mappings are not proof of target existence, permissions, or human approval. With no requested formats this remains a mapping-only artifact.\n\n")
	fmt.Fprintf(&text, "Source: %s\n\nDOCX SHA-256: %s\n\n", escaped(p.Source.Name), p.Source.SHA256)
	text.WriteString("## Supplied target — not verified online\n\n| Field | Value |\n|---|---|\n")
	for _, row := range [][2]string{{"origin", p.Target.BaseURL}, {"group", p.Target.Group}, {"meeting", p.Target.Meeting}, {"session", p.Target.Session}, {"material kind", "minutes"}} {
		fmt.Fprintf(&text, "| %s | %s |\n", row[0], escaped(row[1]))
	}
	text.WriteString("\n## Upload blockers\n\n")
	for _, blocker := range p.Blockers {
		fmt.Fprintf(&text, "- %s\n", blocker)
	}
	text.WriteString("\n## Requested derivatives\n\n")
	if len(p.Derivatives) == 0 {
		text.WriteString("No conversion requested.\n")
	}
	for _, d := range p.Derivatives {
		fmt.Fprintf(&text, "- %s: %s", d.Format, d.Status)
		if d.Issue != "" {
			fmt.Fprintf(&text, " (%s)", escaped(d.Issue))
		}
		fmt.Fprintf(&text, "; converter: %s %s\n", escaped(d.Converter.Name), escaped(d.Converter.Version))
		for _, file := range d.Files {
			fmt.Fprintf(&text, "  - [%s](%s), %d bytes, SHA-256 `%s`\n", escaped(file.Path), file.Path, file.Bytes, file.SHA256)
		}
	}
	if p.PublishFormat == "" {
		text.WriteString("\nPublication format: not selected. No format will be selected automatically.\n")
	} else {
		fmt.Fprintf(&text, "\nPlanned publication format: %s. This does not authorize upload.\n", p.PublishFormat)
	}
	text.WriteString("\nEvery prepared derivative needs human review for content, revisions, layout, and confidentiality.\n")
	text.WriteString("\n## Source review flags\n\n")
	if len(p.Warnings) == 0 {
		text.WriteString("No flags in the supported extraction fields. This does not approve the source or establish publication permission.\n")
	}
	for _, warning := range p.Warnings {
		fmt.Fprintf(&text, "- %s\n", escaped(warning))
	}
	text.WriteString("\n## Private context only\n\nTitle/date/participant evidence stays in source-evidence.json, bound by the plan's hash. No people, attendance, or author fields are mapped to Datatracker. New files outside this catalog snapshot are not discovered by this command; regenerate inventory when the archive changes. All inputs must be revalidated before any future write.\n")
	return text.String()
}

// WriteFiles writes private plan files and requested derivatives outside the
// source archive. Consumers must wait for command success before using them.
func WriteFiles(bundle Bundle, directory string) (planPath, reportPath, evidencePath string, err error) {
	return writeFiles(bundle, directory, defaultConverterTools())
}

func writeFiles(bundle Bundle, directory string, tools converterTools) (planPath, reportPath, evidencePath string, err error) {
	if _, err := normalizeFormats(bundle.Plan.RequestedFormats, bundle.Plan.PublishFormat); err != nil {
		return "", "", "", err
	}
	if len(bundle.Plan.Derivatives) != 0 {
		return "", "", "", errors.New("derivatives must be freshly prepared")
	}
	if bundle.Plan.SourceRoot == "" || bundle.Plan.Evidence.Path != "source-evidence.json" ||
		bundle.Plan.Evidence.SHA256 != digest(bundle.EvidenceJSON) {
		return "", "", "", errors.New("invalid Minutes plan/evidence bundle")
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
	if err := prepareDerivatives(&bundle, abs, tools); err != nil {
		return "", "", "", err
	}
	data, err := json.MarshalIndent(bundle.Plan, "", "  ")
	if err != nil {
		return "", "", "", err
	}
	for _, output := range []struct {
		name string
		data []byte
	}{{"minutes-plan.json", append(data, '\n')}, {"minutes-plan.md", []byte(Markdown(bundle))}, {"source-evidence.json", bundle.EvidenceJSON}} {
		file, createErr := os.CreateTemp(abs, ".dtmap-minutes-")
		if createErr != nil {
			return "", "", "", errors.New("cannot create Minutes plan file")
		}
		_, writeErr := file.Write(output.data)
		syncErr, closeErr := file.Sync(), file.Close()
		if errors.Join(writeErr, syncErr, closeErr) != nil {
			return "", "", "", errors.New("cannot finalize Minutes plan file")
		}
		if renameErr := os.Rename(file.Name(), filepath.Join(abs, output.name)); renameErr != nil {
			return "", "", "", errors.New("cannot commit Minutes plan file")
		}
	}
	success = true
	return filepath.Join(abs, "minutes-plan.json"), filepath.Join(abs, "minutes-plan.md"), filepath.Join(abs, "source-evidence.json"), nil
}
