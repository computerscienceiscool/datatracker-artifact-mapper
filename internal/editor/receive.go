package editor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

const MaxSnapshotBytes = 4 << 20

type ReceiveOptions struct{ Association, Snapshot, OutputDir string }

type SnapshotMetadata struct {
	SnapshotID    string `json:"snapshot_id"`
	DocumentID    string `json:"document_id"`
	Label         string `json:"label"`
	CreatedAt     string `json:"created_at"`
	Bytes         *int64 `json:"bytes"`
	ContentSHA256 string `json:"content_sha256"`
	TextCID       string `json:"text_cid"`
	ReplicaCID    string `json:"replica_cid"`
}

type SnapshotReceipt struct {
	SchemaVersion           int                   `json:"schema_version"`
	Operation               string                `json:"operation"`
	Association             minutes.FileBinding   `json:"association"`
	EditorPlan              minutes.FileBinding   `json:"editor_plan"`
	MinutesPlan             minutes.FileBinding   `json:"minutes_plan"`
	Source                  minutes.Source        `json:"source"`
	ImportedMarkdown        minutes.ConvertedFile `json:"imported_markdown"`
	Target                  planner.MappedTarget  `json:"target_context"`
	EditorOrigin            string                `json:"editor_origin"`
	Snapshot                SnapshotMetadata      `json:"snapshot"`
	Metadata                minutes.FileBinding   `json:"snapshot_metadata"`
	Markdown                minutes.ConvertedFile `json:"received_markdown"`
	ReceivedAt              string                `json:"received_at"`
	ServerMutationAttempted bool                  `json:"server_mutation_attempted"`
	TeamApprovalVerified    bool                  `json:"team_approval_verified"`
	EligibleForUpload       bool                  `json:"eligible_for_upload"`
}

type ReceiveResult struct{ ReceiptJSON, ReceiptMarkdown, Markdown, Metadata string }
type ReceiveFailure struct{ Message, Stage string }

func (e *ReceiveFailure) Error() string         { return e.Message }
func receiveFailed(message, stage string) error { return &ReceiveFailure{message, stage} }

func Receive(options ReceiveOptions) (ReceiveResult, error) {
	c, t := importClient(10 * time.Second)
	defer t.CloseIdleConnections()
	return receiveWithClient(options, c)
}

func readAssociation(path string) (Association, minutes.FileBinding, savedPlan, error) {
	abs, err := filepath.Abs(path)
	if err != nil || path == "" {
		return Association{}, minutes.FileBinding{}, savedPlan{}, errors.New("explicit import association is required")
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return Association{}, minutes.FileBinding{}, savedPlan{}, errors.New("import association must already exist")
	}
	raw, err := readPrivate(abs, 1<<20)
	if err != nil {
		return Association{}, minutes.FileBinding{}, savedPlan{}, err
	}
	var a Association
	if planner.DecodeStrictJSON(raw, &a) != nil {
		return a, minutes.FileBinding{}, savedPlan{}, errors.New("invalid private import association JSON")
	}
	s, err := readSaved(a.EditorPlan.Path)
	if err != nil {
		return a, minutes.FileBinding{}, s, err
	}
	attempt, err := readAttempt(filepath.Join(s.Directory, "editor-import-attempt.json"), s)
	if err != nil || len(attempt.Runs) == 0 || attempt.Runs[len(attempt.Runs)-1].State != "verified" {
		return a, minutes.FileBinding{}, s, errors.New("association has no matching verified import checkpoint")
	}
	expected := associationFrom(s, attempt.Runs[len(attempt.Runs)-1])
	if !reflect.DeepEqual(a, expected) {
		return a, minutes.FileBinding{}, s, errors.New("association differs from its verified source-to-document provenance")
	}
	return a, minutes.FileBinding{Path: abs, SHA256: sha(raw)}, s, nil
}

func receiveWithClient(o ReceiveOptions, client *http.Client) (result ReceiveResult, err error) {
	if o.Association == "" || o.OutputDir == "" || !documentIDPattern.MatchString(o.Snapshot) {
		return result, receiveFailed("receive requires --association, an explicit snapshot ID (not a URL), and --output-dir", "input")
	}
	a, binding, s, err := readAssociation(o.Association)
	if err != nil {
		return result, receiveFailed(err.Error(), "input")
	}
	abs, err := reserveSnapshotOutput(o.OutputDir, s)
	if err != nil {
		return result, receiveFailed(err.Error(), "output")
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(abs))
		}
	}()
	base := a.EditorOrigin + "/api/snapshots/" + url.PathEscape(o.Snapshot)
	metaRaw, err := snapshotGET(client, base, 64<<10, "application/json")
	if err != nil {
		return result, receiveFailed("selected snapshot metadata could not be read with HTTP 200", "remote")
	}
	var meta SnapshotMetadata
	if !utf8.Valid(metaRaw) || planner.DecodeStrictJSON(metaRaw, &meta) != nil || !validSnapshotMetadata(meta, o.Snapshot, a.DocumentID) {
		return result, receiveFailed("selected snapshot metadata is invalid or belongs to a different document", "remote")
	}
	content, err := snapshotGET(client, base+"/export?format=markdown", *meta.Bytes, "text/plain, text/markdown")
	if err != nil || len(content) == 0 || int64(len(content)) != *meta.Bytes || !utf8.Valid(content) || sha(content) != meta.ContentSHA256 {
		return result, receiveFailed("selected snapshot Markdown does not match its declared UTF-8 bytes and SHA-256", "remote")
	}
	receipt := SnapshotReceipt{SchemaVersion: 1, Operation: "editor-snapshot-receive", Association: binding, EditorPlan: a.EditorPlan, MinutesPlan: a.MinutesPlan, Source: a.Source, ImportedMarkdown: a.Markdown, Target: a.Target, EditorOrigin: a.EditorOrigin, Snapshot: meta, Metadata: minutes.FileBinding{Path: "snapshot-metadata.json", SHA256: sha(metaRaw)}, Markdown: minutes.ConvertedFile{Path: "received-snapshot.md", SHA256: sha(content), Bytes: int64(len(content))}, ReceivedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	outputs := []struct {
		name string
		data []byte
	}{{"received-snapshot.md", content}, {"snapshot-metadata.json", metaRaw}, {"snapshot-receipt.md", []byte(snapshotReport(receipt))}}
	for _, output := range outputs {
		if e := atomicBytes(filepath.Join(abs, output.name), output.data); e != nil {
			return result, receiveFailed("cannot finalize private snapshot files", "output")
		}
	}
	if e := atomicState(filepath.Join(abs, "snapshot-receipt.json"), receipt); e != nil {
		return result, receiveFailed("cannot finalize private snapshot receipt", "output")
	}
	success = true
	return ReceiveResult{filepath.Join(abs, "snapshot-receipt.json"), filepath.Join(abs, "snapshot-receipt.md"), filepath.Join(abs, "received-snapshot.md"), filepath.Join(abs, "snapshot-metadata.json")}, nil
}

func snapshotGET(client *http.Client, endpoint string, limit int64, accept string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid snapshot request")
	}
	req.Header.Set("Accept", accept)
	response, err := client.Do(req)
	if err != nil {
		return nil, errors.New("snapshot request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, errors.New("snapshot request did not return 200")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("snapshot response unreadable or oversized")
	}
	return raw, nil
}

var contentHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validSnapshotMetadata(m SnapshotMetadata, snapshot, document string) bool {
	if m.SnapshotID != snapshot || m.DocumentID != document || m.Bytes == nil || *m.Bytes < 1 || *m.Bytes > MaxSnapshotBytes || !contentHashPattern.MatchString(m.ContentSHA256) || m.Label == "" || len(m.Label) > 160 || strings.IndexFunc(m.Label, unicode.IsControl) >= 0 {
		return false
	}
	if _, err := time.Parse(time.RFC3339Nano, m.CreatedAt); err != nil {
		return false
	}
	for _, cid := range []string{m.TextCID, m.ReplicaCID} {
		if cid == "" || len(cid) > 256 || strings.IndexFunc(cid, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			return false
		}
	}
	return true
}

func reserveSnapshotOutput(path string, s savedPlan) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", errors.New("invalid snapshot output path")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", errors.New("snapshot output parent must already exist")
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	for _, root := range []string{s.Plan.SourceRoot, s.Directory, filepath.Dir(s.Plan.MinutesPlan.Path)} {
		rel, err := filepath.Rel(root, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", errors.New("snapshot output must be outside source, prepared Minutes and editor plan directories")
		}
	}
	return planner.ReserveOutputDir(s.Plan.SourceRoot, abs)
}

// Quote remote labels as text, preventing Markdown/HTML from becoming an
// active image/link in the receipt. The exported Markdown remains exact bytes.
func snapshotText(s string) string {
	return strings.NewReplacer("\\", "\\\\", "`", "\\`", "[", "\\[", "]", "\\]", "!", "\\!", "*", "\\*", "_", "\\_", "<", "&lt;", ">", "&gt;", "\r", " ", "\n", " ").Replace(s)
}

func snapshotReport(r SnapshotReceipt) string {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# Received immutable editor snapshot\n\nDocument: %s\n\nSnapshot: %s\n\nEditor label (evidence): %s\n\nEditor timestamp (evidence): %s\n\nReceived at: %s\n\nMarkdown: [received-snapshot.md](received-snapshot.md)\n\nSHA-256: `%s` (%d bytes)\n\n", r.Snapshot.DocumentID, r.Snapshot.SnapshotID, snapshotText(r.Snapshot.Label), snapshotText(r.Snapshot.CreatedAt), r.ReceivedAt, r.Markdown.SHA256, r.Markdown.Bytes)
	fmt.Fprintf(&b, "Original source: %s\n\nOriginal DOCX SHA-256: `%s`\n\nImported Markdown SHA-256: `%s`\n\nPrivate association SHA-256: `%s`\n\n", snapshotText(r.Source.Name), r.Source.SHA256, r.ImportedMarkdown.SHA256, r.Association.SHA256)
	b.WriteString("Only the explicitly selected snapshot was received using GET. No live document was changed or frozen. The label, timestamp and filename do not establish team approval or personal review by JJ. Upload eligibility remains false; no official Minutes, MCP number or publication was changed.\n\nThis bundle contains exact Markdown and provenance, not hosted image assets. The editor's text export preserves source bytes; its HTML export wraps escaped source in `<pre>`. Neither alternative was requested.\n")
	return b.String()
}
