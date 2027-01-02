// Package minutesguard prepares requests and validates responses for the
// provisional native Minutes contract. It does not execute HTTP requests.
package minutesguard

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

const (
	maxJSONBytes     = 64 << 10
	maxSourceBytes   = 4 << 20
	maxMaterialBytes = 16 << 20
)

var (
	documentName = regexp.MustCompile(`^minutes-[a-z0-9]+(?:-[a-z0-9]+)*$`)
	digestShape  = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

type Target struct {
	Origin    string `json:"origin"`
	GroupID   string `json:"group_id"`
	Group     string `json:"group"`
	MeetingID string `json:"meeting_id"`
	Meeting   string `json:"meeting"`
	SessionID string `json:"session_id"`
}

type Fingerprint struct {
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type Source struct {
	Filename     string `json:"filename"`
	DeclaredMIME string `json:"declared_mime"`
	Fingerprint
}

type Representation struct {
	Extension string `json:"extension"`
	MediaType string `json:"media_type"`
	Fingerprint
}

type Document struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	OwnerGroupID    string         `json:"owner_group_id"`
	Revision        string         `json:"revision"`
	RevisionEventID string         `json:"revision_event_id"`
	RevisionActorID string         `json:"revision_actor_id"`
	DownloadRoute   string         `json:"download_route"`
	Output          Representation `json:"output"`
}

type Link struct {
	ID           string `json:"id"`
	SessionID    string `json:"session_id"`
	OwnerGroupID string `json:"owner_group_id"`
	Revision     string `json:"revision"`
}

type State struct {
	Kind          string    `json:"kind"`
	Target        Target    `json:"target"`
	ActorID       string    `json:"actor_id"`
	ValidatorID   string    `json:"validator_id"`
	CanonicalName string    `json:"canonical_name"`
	Document      *Document `json:"document"`
	Links         []Link    `json:"links"`
}

// Review contains only non-secret evidence. A fresh preview must match it
// before any future submission could reuse the review.
type Review struct {
	State      State          `json:"state"`
	Operation  string         `json:"operation"`
	Source     Source         `json:"source"`
	Normalized Representation `json:"normalized"`
}

type envelope struct {
	Version int    `json:"schema_version"`
	Code    string `json:"code"`
}

type stateResponse struct {
	envelope
	State State `json:"state"`
}

type previewResponse struct {
	envelope
	Review
	ExpiresAt string `json:"expires_at"`
	Binding   string `json:"binding"`
}

func positiveID(s string) (uint64, bool) {
	n, err := strconv.ParseUint(s, 10, 63)
	return n, err == nil && n != 0 && strconv.FormatUint(n, 10) == s
}

func validID(s string) bool {
	_, ok := positiveID(s)
	return ok
}

func validTarget(target Target) bool {
	mapped := planner.MappedTarget{
		BaseURL: target.Origin, Group: target.Group, Meeting: target.Meeting, Session: target.SessionID,
	}
	normalized, err := planner.NormalizeMappedTarget(mapped)
	return err == nil && normalized == mapped && validID(target.SessionID) &&
		validID(target.GroupID) && validID(target.MeetingID)
}

func revisionNumber(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0 && n <= 999999 && fmt.Sprintf("%02d", n) == s
}

func acceptableText(s string, max int) bool {
	return s != "" && len(s) <= max && utf8.ValidString(s) &&
		strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

func mediaType(extension string) string {
	switch extension {
	case ".pdf":
		return "application/pdf"
	case ".txt":
		return "text/plain"
	case ".md":
		return "text/markdown"
	case ".html", ".htm":
		return "text/html"
	default:
		return ""
	}
}

func validFingerprint(f Fingerprint, limit int64) bool {
	return f.Bytes >= 0 && f.Bytes <= limit && digestShape.MatchString(f.SHA256)
}

func validSource(source Source) bool {
	extension := path.Ext(source.Filename)
	want := mediaType(extension)
	if extension == ".md" && source.DeclaredMIME == "text/plain" {
		want = "text/plain"
	}
	return acceptableText(source.Filename, 255) && !strings.ContainsAny(source.Filename, "/\\") &&
		want != "" && want == source.DeclaredMIME && source.Bytes > 0 && validFingerprint(source.Fingerprint, maxSourceBytes)
}

func validRepresentation(output Representation) bool {
	wireType, _, err := mime.ParseMediaType(output.MediaType)
	return err == nil && len(output.MediaType) <= 128 && mediaType(output.Extension) == wireType &&
		validFingerprint(output.Fingerprint, maxMaterialBytes)
}

func safeDownloadRoute(target Target, doc Document) string {
	return "/meeting/" + target.Meeting + "/materials/" + doc.Name + "-" + doc.Revision + doc.Output.Extension
}

func currentMaterialRoute(target Target, doc Document) string {
	return "/meeting/" + target.Meeting + "/materials/" + doc.Name
}

func validState(s State) bool {
	if !validTarget(s.Target) || !validID(s.ActorID) || !acceptableText(s.ValidatorID, 256) ||
		s.Links == nil || len(s.Links) > 100 {
		return false
	}
	switch s.Kind {
	case "absent":
		if s.Document != nil || len(s.Links) != 0 || !documentName.MatchString(s.CanonicalName) {
			return false
		}
	case "current":
		if s.Document == nil || len(s.Links) == 0 || s.CanonicalName != s.Document.Name {
			return false
		}
	case "deleted", "name_collision", "ambiguous":
		// These observations can be reported but never qualify for a preview.
	default:
		return false
	}
	if doc := s.Document; doc != nil {
		_, revisionOK := revisionNumber(doc.Revision)
		if !validID(doc.ID) || !validID(doc.OwnerGroupID) || !validID(doc.RevisionEventID) ||
			!validID(doc.RevisionActorID) || !revisionOK || !documentName.MatchString(doc.Name) ||
			!validRepresentation(doc.Output) || doc.DownloadRoute != safeDownloadRoute(s.Target, *doc) {
			return false
		}
	}
	previous := uint64(0)
	sessions := make(map[string]bool, len(s.Links))
	for _, link := range s.Links {
		id, ok := positiveID(link.ID)
		if s.Document == nil || !ok || id <= previous || !validID(link.SessionID) ||
			!validID(link.OwnerGroupID) || link.Revision != s.Document.Revision || sessions[link.SessionID] {
			return false
		}
		previous, sessions[link.SessionID] = id, true
	}
	return s.Kind != "current" || sessions[s.Target.SessionID]
}

func supportedStandalone(s State) bool {
	switch s.Kind {
	case "absent":
		return true
	case "current":
		return len(s.Links) == 1 && s.Document.OwnerGroupID == s.Target.GroupID &&
			s.Links[0].SessionID == s.Target.SessionID && s.Links[0].OwnerGroupID == s.Target.GroupID
	default:
		return false
	}
}

func noStore(header http.Header) bool {
	for _, entry := range header.Values("Cache-Control") {
		for _, directive := range strings.Split(entry, ",") {
			if strings.EqualFold(strings.TrimSpace(directive), "no-store") {
				return true
			}
		}
	}
	return false
}

func boundedJSON(status *http.Response) ([]byte, error) {
	if status == nil || status.Body == nil {
		return nil, errors.New("guarded response is missing")
	}
	defer status.Body.Close()
	contentType, _, err := mime.ParseMediaType(status.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" || !noStore(status.Header) {
		return nil, errors.New("guarded response lacks no-store JSON")
	}
	raw, err := io.ReadAll(io.LimitReader(status.Body, maxJSONBytes+1))
	if err != nil || len(raw) > maxJSONBytes || !utf8.Valid(raw) {
		return nil, errors.New("guarded response is incomplete or oversized")
	}
	return raw, nil
}

func parseState(raw []byte, status int, code string) (State, error) {
	var response stateResponse
	if planner.DecodeStrictJSON(raw, &response) != nil || response.Version != 1 ||
		response.Code != code || (status != http.StatusOK && status != http.StatusCreated) ||
		!validState(response.State) {
		return State{}, errors.New("guarded state or receipt does not match the draft protocol")
	}
	return response.State, nil
}

// ReadState consumes a supplied state response and checks the exact request
// identity. It does not grant permission or claim the state is reserved.
func ReadState(response *http.Response, target Target, actorID string) (State, error) {
	raw, err := boundedJSON(response)
	if err != nil {
		return State{}, err
	}
	s, err := parseState(raw, response.StatusCode, "state")
	if err != nil || response.StatusCode != http.StatusOK || s.Target != target || s.ActorID != actorID {
		return State{}, errors.New("guarded state does not match the expected target and actor")
	}
	return s, nil
}

// ReadPreview checks the supplied response and intentionally discards its
// transient binding. The draft validators do not send a guarded request.
func ReadPreview(response *http.Response, before State, source Source, operation string, now time.Time) (Review, error) {
	preview, err := readPreview(response, before, source, operation, now)
	return preview.Review, err
}

func readPreview(response *http.Response, before State, source Source, operation string, now time.Time) (previewResponse, error) {
	raw, err := boundedJSON(response)
	if err != nil {
		return previewResponse{}, err
	}
	var preview previewResponse
	if response.StatusCode != http.StatusOK || planner.DecodeStrictJSON(raw, &preview) != nil ||
		preview.Version != 1 || preview.Code != "preview_ready" ||
		preview.Operation != operation || preview.Source != source ||
		!reflect.DeepEqual(preview.State, before) || !validReview(preview.Review) ||
		!acceptableText(preview.Binding, 4096) {
		return previewResponse{}, errors.New("guarded preview does not match the expected standalone operation")
	}
	expiry, err := time.Parse(time.RFC3339Nano, preview.ExpiresAt)
	if err != nil || !strings.HasSuffix(preview.ExpiresAt, "Z") || !expiry.After(now) {
		return previewResponse{}, errors.New("guarded preview binding is expired or has an invalid UTC expiry")
	}
	return preview, nil
}

func validReview(r Review) bool {
	if !validState(r.State) || !supportedStandalone(r.State) || !validSource(r.Source) ||
		!validRepresentation(r.Normalized) || r.Normalized.Extension != path.Ext(r.Source.Filename) {
		return false
	}
	switch r.Operation {
	case "create":
		return r.State.Kind == "absent"
	case "revise":
		if r.State.Kind != "current" || r.State.Document.Output.Extension != r.Normalized.Extension {
			return false
		}
		n, _ := revisionNumber(r.State.Document.Revision)
		return n < 999999
	default:
		return false
	}
}

// RequireEquivalentPreview compares the complete non-secret review. A new
// binding or expiry cannot make a changed preview equivalent.
func RequireEquivalentPreview(reviewed, fresh Review) error {
	if !validReview(reviewed) || !reflect.DeepEqual(reviewed, fresh) {
		return errors.New("fresh preview differs from the reviewed source, normalized representation, or state")
	}
	return nil
}

func matchesCommit(r Review, after State) bool {
	return validReview(r) && matchesReviewedCommit(r, after)
}

func matchesReviewedCommit(r Review, after State) bool {
	if !validState(after) || after.Kind != "current" || !supportedStandalone(after) ||
		after.Target != r.State.Target || after.ActorID != r.State.ActorID ||
		after.ValidatorID != r.State.ValidatorID || after.CanonicalName != r.State.CanonicalName ||
		after.Document.RevisionActorID != r.State.ActorID || after.Document.Output != r.Normalized {
		return false
	}
	if r.Operation == "create" {
		return after.Document.Revision == "00"
	}
	old := r.State.Document
	n, _ := revisionNumber(old.Revision)
	return after.Document.ID == old.ID && after.Document.Revision == fmt.Sprintf("%02d", n+1) &&
		after.Document.RevisionEventID != old.RevisionEventID && after.Links[0].ID == r.State.Links[0].ID
}

type SubmissionObservation struct {
	Classification string
	HTTPStatus     int
	Code           string
	Reported       *State
}

// ClassifySubmission classifies an already attempted response. Only the exact
// structured error codes are known pre-mutation refusals in the draft. Neither
// those responses nor an uncertain response authorize another attempt.
func ClassifySubmission(response *http.Response, reviewed Review) SubmissionObservation {
	unknown := SubmissionObservation{Classification: "uncertain"}
	if response != nil {
		unknown.HTTPStatus = response.StatusCode
	}
	raw, err := boundedJSON(response)
	if err != nil {
		return unknown
	}
	if code := refusalCode(raw, response.StatusCode, 1); code != "" {
		return SubmissionObservation{Classification: "pre_mutation_refusal", HTTPStatus: response.StatusCode, Code: code}
	}
	var code string
	switch {
	case reviewed.Operation == "create" && response.StatusCode == http.StatusCreated:
		code = "created"
	case reviewed.Operation == "revise" && response.StatusCode == http.StatusOK:
		code = "revised"
	default:
		return unknown
	}
	state, err := parseState(raw, response.StatusCode, code)
	if err != nil || !matchesCommit(reviewed, state) {
		return unknown
	}
	return SubmissionObservation{Classification: "commit_reported", HTTPStatus: response.StatusCode, Code: code, Reported: &state}
}

func refusalCode(raw []byte, status, version int) string {
	var failure envelope
	if planner.DecodeStrictJSON(raw, &failure) != nil || failure.Version != version {
		return ""
	}
	if (status == http.StatusConflict && (failure.Code == "state_changed" || failure.Code == "unsupported_scope")) ||
		(status == http.StatusForbidden && failure.Code == "forbidden") ||
		(status == http.StatusUnprocessableEntity && (failure.Code == "invalid_input" || failure.Code == "preview_expired")) {
		return failure.Code
	}
	return ""
}

// VerifyReconciliation checks independently observed authorized state and
// exact revisioned downloads. Revisions require both old and new bytes.
// It does not depend on the transient binding or infer permission to repeat.
func VerifyReconciliation(reviewed Review, state State, current, previous *http.Response) error {
	return verifyDownloads(matchesCommit(reviewed, state), reviewed.State, state, current, previous)
}

func verifyDownloads(matches bool, before, after State, current, previous *http.Response) error {
	if current != nil && current.Body != nil {
		defer current.Body.Close()
	}
	if previous != nil && previous.Body != nil {
		defer previous.Body.Close()
	}
	if !matches {
		return errors.New("committed state does not match the reviewed identity, revision, links, actor or representation")
	}
	if err := checkDownload(current, after.Target, *after.Document); err != nil {
		return err
	}
	if before.Document != nil {
		if err := checkDownload(previous, before.Target, *before.Document); err != nil {
			return errors.New("previous revision download could not be verified unchanged")
		}
	} else if previous != nil {
		return errors.New("creation has no previous revision to verify")
	}
	return nil
}

func checkDownload(download *http.Response, target Target, document Document) error {
	return checkMaterial(download, target.Origin+document.DownloadRoute, document.Output)
}

// VerifyCurrentMaterial checks what the unversioned materials link actually
// serves. Call it with independently verified active revision evidence.
func VerifyCurrentMaterial(download *http.Response, state State) error {
	if download != nil && download.Body != nil {
		defer download.Body.Close()
	}
	if !validState(state) || state.Kind != "current" || !supportedStandalone(state) {
		return errors.New("invalid guarded Minutes material state")
	}
	return checkMaterial(download, state.Target.Origin+currentMaterialRoute(state.Target, *state.Document), state.Document.Output)
}

func checkMaterial(download *http.Response, exactURL string, expected Representation) error {
	if download == nil || download.Body == nil {
		return errors.New("committed material download is missing")
	}
	if download.StatusCode != http.StatusOK || download.Request == nil || download.Request.URL == nil ||
		download.Request.Method != http.MethodGet || download.Request.URL.String() != exactURL ||
		!strings.EqualFold(download.Request.Header.Get("Accept-Encoding"), "identity") || download.Uncompressed {
		return errors.New("download is not the expected material response")
	}
	got, gotParams, gotErr := mime.ParseMediaType(download.Header.Get("Content-Type"))
	want, wantParams, wantErr := mime.ParseMediaType(expected.MediaType)
	accept, _, acceptErr := mime.ParseMediaType(download.Request.Header.Get("Accept"))
	encoding := download.Header.Get("Content-Encoding")
	if gotErr != nil || wantErr != nil || acceptErr != nil || accept != want || got != want || !reflect.DeepEqual(gotParams, wantParams) ||
		(encoding != "" && !strings.EqualFold(encoding, "identity")) ||
		(download.ContentLength >= 0 && download.ContentLength != expected.Bytes) {
		return errors.New("download media type, encoding or declared size differs from the expected representation")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(download.Body, expected.Bytes+1))
	if err != nil || n != expected.Bytes || hex.EncodeToString(hash.Sum(nil)) != expected.SHA256 {
		return errors.New("download bytes do not match the reviewed normalized representation")
	}
	return nil
}
