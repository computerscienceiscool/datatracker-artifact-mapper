package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

type createReply struct {
	DocumentID    string  `json:"document_id"`
	Title         string  `json:"title"`
	Format        *string `json:"format,omitempty"`
	Bytes         *int64  `json:"bytes"`
	ContentSHA256 string  `json:"content_sha256"`
	EditorURL     string  `json:"editor_url"`
	Created       *bool   `json:"created"`
}

type importRun struct {
	State      string       `json:"state"`
	StartedAt  string       `json:"started_at"`
	FinishedAt string       `json:"finished_at,omitempty"`
	HTTPStatus int          `json:"http_status,omitempty"`
	Reply      *createReply `json:"verified_reply,omitempty"`
}

type importAttempt struct {
	SchemaVersion  int                 `json:"schema_version"`
	Plan           minutes.FileBinding `json:"editor_plan"`
	EditorOrigin   string              `json:"editor_origin"`
	IdempotencyKey string              `json:"idempotency_key"`
	RequestSHA256  string              `json:"request_sha256"`
	Runs           []importRun         `json:"runs"`
}

// Association records import provenance, not the mutable document's current
// contents or meeting approval. Snapshot intake is a separate read-only operation.
type Association struct {
	SchemaVersion  int                   `json:"schema_version"`
	Classification string                `json:"classification"`
	EditorPlan     minutes.FileBinding   `json:"editor_plan"`
	MinutesPlan    minutes.FileBinding   `json:"minutes_plan"`
	Source         minutes.Source        `json:"source"`
	Markdown       minutes.ConvertedFile `json:"markdown"`
	Target         planner.MappedTarget  `json:"target_context"`
	EditorOrigin   string                `json:"editor_origin"`
	IdempotencyKey string                `json:"idempotency_key"`
	RequestSHA256  string                `json:"request_sha256"`
	DocumentID     string                `json:"document_id"`
	EditorURL      string                `json:"editor_url"`
	ImportedSHA256 string                `json:"imported_content_sha256"`
	ImportedBytes  int64                 `json:"imported_bytes"`
	VerifiedAt     string                `json:"verified_at"`
	Published      bool                  `json:"published"`
}

func atomicState(path string, value any) (err error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return atomicBytes(path, append(raw, '\n'))
}

// Sync both the file and its directory before allowing the next network step.
func atomicBytes(path string, raw []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".dtmap-editor-state-")
	if err != nil {
		return errors.New("cannot create private editor state")
	}
	name := f.Name()
	defer os.Remove(name)
	_, writeErr := f.Write(raw)
	syncErr, closeErr := f.Sync(), f.Close()
	if errors.Join(writeErr, syncErr, closeErr) != nil {
		return errors.New("cannot sync private editor state")
	}
	if err := os.Rename(name, path); err != nil {
		return errors.New("cannot commit private editor state")
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return errors.New("cannot open editor state directory")
	}
	err = errors.Join(dir.Sync(), dir.Close())
	if err != nil {
		return errors.New("cannot sync editor state directory")
	}
	return nil
}

func readAttempt(path string, s savedPlan) (importAttempt, error) {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return importAttempt{SchemaVersion: 1, Plan: s.Binding, EditorOrigin: s.Plan.EditorOrigin, IdempotencyKey: s.Plan.IdempotencyKey, RequestSHA256: s.Plan.Request.SHA256, Runs: []importRun{}}, nil
	}
	raw, err := readPrivate(path, 1<<20)
	if err != nil {
		return importAttempt{}, err
	}
	var a importAttempt
	if planner.DecodeStrictJSON(raw, &a) != nil || a.SchemaVersion != 1 || a.Plan != s.Binding || a.EditorOrigin != s.Plan.EditorOrigin || a.IdempotencyKey != s.Plan.IdempotencyKey || a.RequestSHA256 != s.Plan.Request.SHA256 || len(a.Runs) == 0 || len(a.Runs) > 1000 {
		return importAttempt{}, errors.New("saved import attempt does not match this exact plan and request")
	}
	for i, run := range a.Runs {
		if run.StartedAt == "" || (run.State != "outcome-unknown" && run.State != "http-rejected" && run.State != "verified") {
			return importAttempt{}, errors.New("invalid saved import attempt state")
		}
		if run.State == "verified" {
			if i != len(a.Runs)-1 || run.FinishedAt == "" || run.Reply == nil || validateReply(*run.Reply, s.Plan, run.HTTPStatus) != nil {
				return importAttempt{}, errors.New("invalid saved verified import receipt")
			}
		} else if run.Reply != nil {
			return importAttempt{}, errors.New("unverified attempt contains a success reply")
		}
	}
	return a, nil
}

func writeAssociation(path string, a Association) error {
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		existing, readErr := readPrivate(path, 1<<20)
		if readErr != nil || !bytes.Equal(existing, raw) {
			return errors.New("existing editor association differs; it will not be overwritten")
		}
		return nil
	}
	return atomicBytes(path, raw)
}
