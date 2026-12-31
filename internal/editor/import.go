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
	"regexp"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

type ImportOptions struct {
	Plan    string
	Confirm bool
}

type ImportResult struct {
	SchemaVersion   int    `json:"schema_version"`
	Classification  string `json:"classification"`
	PlanPath        string `json:"plan_path"`
	DocumentID      string `json:"document_id,omitempty"`
	EditorURL       string `json:"editor_url,omitempty"`
	AssociationPath string `json:"association_json,omitempty"`
	PostAttempted   bool   `json:"post_attempted"`
	HTTPStatus      int    `json:"http_status,omitempty"`
	AttemptCount    int    `json:"attempt_count"`
}

type ImportFailure struct {
	Message   string
	Attempted bool
}

func (e *ImportFailure) Error() string                  { return e.Message }
func importFailed(message string, attempted bool) error { return &ImportFailure{message, attempted} }

func Import(options ImportOptions) (ImportResult, error) {
	c, t := importClient(10 * time.Second)
	defer t.CloseIdleConnections()
	return importWithClient(options, c)
}

func importWithClient(options ImportOptions, client *http.Client) (result ImportResult, err error) {
	if !options.Confirm || options.Plan == "" {
		return result, importFailed("editor import requires --plan and --confirm-import", false)
	}
	s, err := readSaved(options.Plan)
	if err != nil {
		return result, importFailed(err.Error(), false)
	}
	lock, err := lockImportDirectory(s.Directory)
	if err != nil {
		return result, importFailed(err.Error(), false)
	}
	defer lock.Close()
	attemptPath := filepath.Join(s.Directory, "editor-import-attempt.json")
	a, err := readAttempt(attemptPath, s)
	if err != nil {
		return result, importFailed(err.Error(), false)
	}
	associationPath := filepath.Join(s.Directory, "editor-association.json")
	result = ImportResult{SchemaVersion: 1, Classification: "preflight", PlanPath: s.Binding.Path, AttemptCount: len(a.Runs)}
	if len(a.Runs) > 0 && a.Runs[len(a.Runs)-1].State == "verified" {
		run := a.Runs[len(a.Runs)-1]
		if run.Reply == nil || validateReply(*run.Reply, s.Plan, run.HTTPStatus) != nil {
			return result, importFailed("saved verified import reply is invalid", false)
		}
		if err := finishImport(s, a, result, false); err != nil {
			return result, importFailed("verified import needs receipt recovery; retry this same plan", false)
		}
		result.Classification = "already-imported"
		result.DocumentID = run.Reply.DocumentID
		result.EditorURL = run.Reply.EditorURL
		result.AssociationPath = associationPath
		result.HTTPStatus = run.HTTPStatus
		return result, nil
	}
	if _, e := os.Lstat(associationPath); !os.IsNotExist(e) {
		return result, importFailed("association exists without a matching verified attempt; no request sent", false)
	}
	if len(a.Runs) >= 1000 {
		return result, importFailed("saved import attempt history reached its supported limit", false)
	}
	a.Runs = append(a.Runs, importRun{State: "outcome-unknown", StartedAt: time.Now().UTC().Format(time.RFC3339Nano)})
	if err := atomicState(attemptPath, a); err != nil {
		return result, importFailed("cannot save the retry checkpoint; no request sent", false)
	}
	result.PostAttempted = true
	result.AttemptCount = len(a.Runs)
	result.Classification = "outcome-unknown"
	run := &a.Runs[len(a.Runs)-1]
	// All request bytes are frozen and bound before the durable checkpoint.
	req, err := http.NewRequest(http.MethodPost, s.Plan.EditorOrigin+"/api/documents", bytes.NewReader(s.RequestJSON))
	if err != nil {
		return result, importFailed("cannot construct editor import request; retry only this saved plan", true)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Idempotency-Key", s.Plan.IdempotencyKey)
	resp, requestErr := client.Do(req)
	if requestErr != nil {
		_ = writeImportResult(s.Directory, result)
		return result, importFailed("editor response unavailable; outcome may be unknown; retry this same saved plan and key", true)
	}
	defer resp.Body.Close()
	run.HTTPStatus = resp.StatusCode
	result.HTTPStatus = resp.StatusCode
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		run.State = "http-rejected"
		run.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
		result.Classification = "http-rejected"
		if err := atomicState(attemptPath, a); err != nil {
			return result, importFailed("editor replied but its rejection receipt could not be saved; retry only the same plan", true)
		}
		if err := writeImportResult(s.Directory, result); err != nil {
			return result, importFailed("editor rejection received but result finalization failed; retry only the same plan", true)
		}
		return result, importFailed(fmt.Sprintf("editor returned HTTP %d; no association recorded; retry only the same saved plan", resp.StatusCode), true)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	var reply createReply
	if readErr != nil || len(raw) > 64<<10 || planner.DecodeStrictJSON(raw, &reply) != nil || validateReply(reply, s.Plan, resp.StatusCode) != nil {
		_ = atomicState(attemptPath, a)
		_ = writeImportResult(s.Directory, result)
		return result, importFailed("editor response could not be verified; outcome may be unknown; retry only this saved plan", true)
	}
	run.State = "verified"
	run.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	run.Reply = &reply
	if err := atomicState(attemptPath, a); err != nil {
		return result, importFailed("editor accepted the request but receipt persistence failed; retry this same saved plan", true)
	}
	if err := finishImport(s, a, result, true); err != nil {
		return result, importFailed("document verified; receipt finalization incomplete; retry this same plan without creating a new intent", true)
	}
	result.Classification = "imported"
	result.DocumentID = reply.DocumentID
	result.EditorURL = reply.EditorURL
	result.AssociationPath = associationPath
	return result, nil
}

var documentIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

func validateReply(r createReply, p Plan, status int) error {
	if (status != 200 && status != 201) || !documentIDPattern.MatchString(r.DocumentID) || r.Title != p.Title || r.Bytes == nil || *r.Bytes != p.Markdown.Bytes || r.ContentSHA256 != p.Markdown.SHA256 || r.Created == nil || (status == 201 && !*r.Created) || (status == 200 && *r.Created) || (r.Format != nil && *r.Format != "markdown") {
		return errors.New("editor create reply differs from the planned request")
	}
	expected := p.EditorOrigin + "/?doc=" + url.QueryEscape(r.DocumentID)
	if r.EditorURL != expected {
		return errors.New("editor URL is not the expected same-origin document URL")
	}
	return nil
}

func finishImport(s savedPlan, a importAttempt, result ImportResult, attempted bool) error {
	run := a.Runs[len(a.Runs)-1]
	reply := run.Reply
	association := associationFrom(s, run)
	path := filepath.Join(s.Directory, "editor-association.json")
	if err := writeAssociation(path, association); err != nil {
		return err
	}
	result.Classification = "imported"
	result.DocumentID = reply.DocumentID
	result.EditorURL = reply.EditorURL
	result.AssociationPath = path
	result.HTTPStatus = run.HTTPStatus
	result.PostAttempted = attempted
	result.AttemptCount = len(a.Runs)
	return writeImportResult(s.Directory, result)
}

func writeImportResult(dir string, result ImportResult) error {
	if err := atomicState(filepath.Join(dir, "editor-import-result.json"), result); err != nil {
		return err
	}
	text := fmt.Sprintf("# Grid Editor import receipt\n\nClassification: %s\n\nPOST attempted in this invocation: %t\n\nAttempt count: %d\n\nHTTP status: %d\n\nDocument: %s\n\nEditor URL: %s\n\nThe association records initial import provenance, not current live text or team approval. No Datatracker Minutes were uploaded or published. Preserve the original plan and retry key; do not generate a new import intent to recover an uncertain attempt.\n", safe(result.Classification), result.PostAttempted, result.AttemptCount, result.HTTPStatus, safe(result.DocumentID), safe(result.EditorURL))
	return atomicBytes(filepath.Join(dir, "editor-import-result.md"), []byte(text))
}

// associationFrom is shared by import finalization and read-only snapshot
// intake, keeping one definition of the verified provenance chain.
func associationFrom(s savedPlan, run importRun) Association {
	reply := run.Reply
	return Association{SchemaVersion: 1, Classification: "editor-document-imported", EditorPlan: s.Binding, MinutesPlan: s.Plan.MinutesPlan, Source: s.Plan.Source, Markdown: s.Plan.Markdown, Target: s.Plan.Target, EditorOrigin: s.Plan.EditorOrigin, IdempotencyKey: s.Plan.IdempotencyKey, RequestSHA256: s.Plan.Request.SHA256, DocumentID: reply.DocumentID, EditorURL: reply.EditorURL, ImportedSHA256: reply.ContentSHA256, ImportedBytes: *reply.Bytes, VerifiedAt: run.FinishedAt}
}
