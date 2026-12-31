package editor

import (
	"errors"
	"path/filepath"
	"reflect"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

// Received is a locally revalidated immutable snapshot, not publication approval.
type Received struct {
	Receipt        SnapshotReceipt
	Binding        minutes.FileBinding
	MarkdownBytes  []byte
	ProtectedRoots []string
}

// ReadReceived rechecks the saved source/import/association chain and exact
// snapshot files. It never contacts the editor or falls back to live content.
func ReadReceived(path string) (Received, error) {
	abs, err := filepath.Abs(path)
	if err != nil || path == "" {
		return Received{}, errors.New("explicit snapshot receipt is required")
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return Received{}, errors.New("snapshot receipt must already exist")
	}
	raw, err := readPrivate(abs, 1<<20)
	if err != nil {
		return Received{}, err
	}
	var r SnapshotReceipt
	if planner.DecodeStrictJSON(raw, &r) != nil {
		return Received{}, errors.New("invalid snapshot receipt JSON")
	}
	a, binding, s, err := readAssociation(r.Association.Path)
	if err != nil {
		return Received{}, err
	}
	dir := filepath.Dir(abs)
	metaRaw, err := readPrivate(filepath.Join(dir, "snapshot-metadata.json"), 64<<10)
	if err != nil {
		return Received{}, err
	}
	var meta SnapshotMetadata
	if planner.DecodeStrictJSON(metaRaw, &meta) != nil || !validSnapshotMetadata(meta, r.Snapshot.SnapshotID, a.DocumentID) {
		return Received{}, errors.New("snapshot metadata differs from its associated document")
	}
	content, err := readPrivate(filepath.Join(dir, "received-snapshot.md"), MaxSnapshotBytes)
	if err != nil || int64(len(content)) != *meta.Bytes || sha(content) != meta.ContentSHA256 {
		return Received{}, errors.New("received snapshot Markdown is missing or changed")
	}
	if _, err := time.Parse(time.RFC3339Nano, r.ReceivedAt); err != nil {
		return Received{}, errors.New("invalid snapshot receive time")
	}
	expected := SnapshotReceipt{SchemaVersion: 1, Operation: "editor-snapshot-receive", Association: binding,
		EditorPlan: a.EditorPlan, MinutesPlan: a.MinutesPlan, Source: a.Source, ImportedMarkdown: a.Markdown,
		Target: a.Target, EditorOrigin: a.EditorOrigin, Snapshot: meta,
		Metadata: minutes.FileBinding{Path: "snapshot-metadata.json", SHA256: sha(metaRaw)},
		Markdown: minutes.ConvertedFile{Path: "received-snapshot.md", SHA256: sha(content), Bytes: int64(len(content))}, ReceivedAt: r.ReceivedAt}
	if !reflect.DeepEqual(r, expected) {
		return Received{}, errors.New("snapshot receipt differs from its verified provenance or claims approval")
	}
	return Received{r, minutes.FileBinding{Path: abs, SHA256: sha(raw)}, content,
		[]string{s.Plan.SourceRoot, s.Directory, filepath.Dir(s.Plan.MinutesPlan.Path), dir}}, nil
}

// MarkdownIssues shares the existing unsupported-reference checks with upload
// planning; it does not render, normalize, fetch or approve Markdown content.
func MarkdownIssues(source []byte) []Issue { return contentIssues(source) }
