package recording

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

// Markdown uses indented code for supplied text, so titles/URLs cannot add images or HTML.
func Markdown(p Plan) string {
	var b strings.Builder
	b.WriteString("# Offline recording-reference plan\n\nNo service was contacted, no account was loaded and no recording was created. This plan is not publication approval.\n\n")
	for _, field := range [][2]string{
		{"Title", p.Mapping.Title}, {"Recording URL (not fetched)", p.Mapping.URL},
		{"Datatracker origin (not verified)", p.Target.BaseURL}, {"Group (supplied)", p.Target.Group},
		{"Meeting (supplied)", p.Target.Meeting}, {"Session (supplied)", p.Target.Session},
		{"Proposed create form route (not called)", p.FormRoute}, {"Input file", p.Source.Path},
		{"Input JSON SHA-256 (not a media hash)", p.Source.SHA256},
	} {
		fmt.Fprintf(&b, "%s:\n\n    %s\n\n", field[0], field[1])
	}
	b.WriteString("Input fields validated: true. Target, account, permissions, lifecycle, media and team approval verified: false. Mapper creation command implemented/eligible: false.\n\n## Blockers\n\n")
	for _, blocker := range p.Blockers {
		fmt.Fprintf(&b, "- %s\n", blocker)
	}
	b.WriteString("\n## Limits\n\n")
	for _, warning := range p.Warnings {
		fmt.Fprintf(&b, "- %s\n", warning)
	}
	return b.String()
}

// WriteFiles rechecks the source and creates a private, new directory outside its parent.
// Wait for successful CLI exit before consuming the finalized pair.
func WriteFiles(p Plan, directory string) (planPath, reportPath string, err error) {
	if err := revalidate(p); err != nil {
		return "", "", err
	}
	abs, err := planner.ReserveOutputDir(filepath.Dir(p.Source.Path), directory)
	if err != nil {
		return "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(abs))
		}
	}()
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return "", "", err
	}
	for _, output := range []struct {
		name string
		data []byte
	}{{"recording-plan.json", append(raw, '\n')}, {"recording-plan.md", []byte(Markdown(p))}} {
		f, e := os.CreateTemp(abs, ".dtmap-recording-")
		if e != nil {
			return "", "", errors.New("cannot create private recording plan file")
		}
		_, writeErr := f.Write(output.data)
		syncErr, closeErr := f.Sync(), f.Close()
		if errors.Join(writeErr, syncErr, closeErr) != nil {
			return "", "", errors.New("cannot finalize recording plan file")
		}
		if os.Rename(f.Name(), filepath.Join(abs, output.name)) != nil {
			return "", "", errors.New("cannot commit recording plan file")
		}
	}
	success = true
	return filepath.Join(abs, "recording-plan.json"), filepath.Join(abs, "recording-plan.md"), nil
}
