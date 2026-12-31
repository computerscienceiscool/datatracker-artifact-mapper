package upload

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/recording"
)

type RecordingTargetOptions struct{ Plan, OutputDir string }

type RecordingOwner struct {
	MeetingID string `json:"meeting_id"`
	GroupID   string `json:"group_id"`
	SessionID string `json:"session_id"`
}

type RecordingReference struct {
	AssociationID       string  `json:"association_id"`
	AssociationRevision *string `json:"association_revision"`
	DocumentID          string  `json:"document_id"`
	Name                string  `json:"name"`
	Title               string  `json:"title"`
	URL                 string  `json:"url"`
	DocumentRevision    string  `json:"document_revision"`
	OwnerGroupID        string  `json:"owner_group_id"`
	OwnedByTargetGroup  bool    `json:"owned_by_target_group"`
	DocumentURL         string  `json:"document_url"`
}

type RecordingTargetResult struct {
	SchemaVersion           int                  `json:"schema_version"`
	Operation               string               `json:"operation"`
	Status                  string               `json:"status"`
	Plan                    recording.Source     `json:"recording_plan"`
	Input                   recording.Source     `json:"source_file"`
	Target                  planner.MappedTarget `json:"target"`
	Observed                RecordingOwner       `json:"observed_target"`
	Recordings              []RecordingReference `json:"recordings"`
	RecordingsComplete      bool                 `json:"recordings_complete"`
	TargetVerifiedOnline    bool                 `json:"target_verified_online"`
	Authenticated           bool                 `json:"authenticated"`
	ActorVerified           bool                 `json:"actor_verified"`
	PermissionsChecked      bool                 `json:"permissions_checked"`
	LifecycleChecked        bool                 `json:"lifecycle_checked"`
	MediaVerified           bool                 `json:"media_verified"`
	TeamApprovalVerified    bool                 `json:"team_approval_verified"`
	ServerMutationAttempted bool                 `json:"server_mutation_attempted"`
	CreationImplemented     bool                 `json:"creation_implemented"`
	EligibleForSubmission   bool                 `json:"eligible_for_submission"`
	SnapshotAtomic          bool                 `json:"snapshot_atomic"`
	CheckedAt               string               `json:"checked_at"`
	Warnings                []string             `json:"warnings"`
}

type recordingPresentation struct {
	ID       json.Number     `json:"id"`
	Document string          `json:"document"`
	Session  string          `json:"session"`
	Revision json.RawMessage `json:"rev"`
}

var recordingName = regexp.MustCompile(`^recording-[a-z0-9][a-z0-9._-]*$`)

func recordingID(value string) bool { return len(value) <= 20 && positiveID.MatchString(value) }

func (s *materialSession) recordingOwner(target planner.MappedTarget) (RecordingOwner, error) {
	session, err := currentRevisionSession(s, target.Session)
	if err != nil {
		return RecordingOwner{}, errors.New("anonymous session observation was refused or incompatible")
	}
	group, groupOK := positiveResourceID(session.Group, "/api/v1/group/group/")
	meeting, meetingOK := positiveResourceID(session.Meeting, "/api/v1/meeting/meeting/")
	if !groupOK || !meetingOK || !recordingID(group) || !recordingID(meeting) {
		return RecordingOwner{}, errors.New("session has incompatible meeting/group identities")
	}
	meetings, err := currentList[struct {
		ID     json.Number `json:"id"`
		Number string      `json:"number"`
	}](s, "/api/v1/meeting/meeting/?id="+meeting+"&limit=2")
	if err != nil || len(meetings) != 1 || meetings[0].ID.String() != meeting || meetings[0].Number != target.Meeting {
		return RecordingOwner{}, errors.New("meeting API identity disagrees with the recording plan or is unavailable")
	}
	groups, err := currentList[struct {
		ID      json.Number `json:"id"`
		Acronym string      `json:"acronym"`
	}](s, "/api/v1/group/group/?id="+group+"&limit=2")
	if err != nil || len(groups) != 1 || groups[0].ID.String() != group || groups[0].Acronym != target.Group {
		return RecordingOwner{}, errors.New("owning group API identity disagrees with the recording plan or is unavailable")
	}
	return RecordingOwner{MeetingID: meeting, GroupID: group, SessionID: target.Session}, nil
}

func recordingAssociationRevision(raw json.RawMessage) (*string, bool) {
	if string(raw) == "null" {
		return nil, true
	}
	var revision string
	if len(raw) == 0 || json.Unmarshal(raw, &revision) != nil || !utf8.ValidString(revision) || utf8.RuneCountInString(revision) > 16 {
		return nil, false
	}
	return &revision, true
}

func (s *materialSession) recordingLinks(target planner.MappedTarget) ([]recordingPresentation, error) {
	rows, err := currentList[recordingPresentation](s, "/api/v1/meeting/sessionpresentation/?session="+target.Session+"&document__type=recording&limit=100")
	if err != nil {
		return nil, errors.New("recording associations are unavailable, incompatible, incomplete or exceed 100 rows")
	}
	seenLinks, seenDocuments := map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		name, ok := recordingDocumentName(row.Document)
		_, revisionOK := recordingAssociationRevision(row.Revision)
		if !recordingID(row.ID.String()) || !ok || row.Session != "/api/v1/meeting/session/"+target.Session+"/" || seenLinks[row.ID.String()] || seenDocuments[name] ||
			!revisionOK {
			return nil, errors.New("recording association has incompatible or duplicate identities")
		}
		seenLinks[row.ID.String()], seenDocuments[name] = true, true
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID.String() < rows[j].ID.String() })
	return rows, nil
}

func recordingDocumentName(uri string) (string, bool) {
	const prefix = "/api/v1/doc/document/"
	if !strings.HasPrefix(uri, prefix) || !strings.HasSuffix(uri, "/") {
		return "", false
	}
	name := strings.TrimSuffix(strings.TrimPrefix(uri, prefix), "/")
	return name, len(name) <= 255 && recordingName.MatchString(name)
}

func (s *materialSession) recordingReference(row recordingPresentation, owner RecordingOwner) (RecordingReference, error) {
	name, _ := recordingDocumentName(row.Document)
	docs, err := currentList[struct {
		ID    json.Number `json:"id"`
		Name  string      `json:"name"`
		Type  string      `json:"type"`
		Group string      `json:"group"`
		Title *string     `json:"title"`
		Rev   *string     `json:"rev"`
		URL   *string     `json:"external_url"`
	}](s, "/api/v1/doc/document/?name="+url.QueryEscape(name)+"&limit=2")
	if err != nil || len(docs) != 1 {
		return RecordingReference{}, errors.New("recording document is absent, ambiguous or incompatible")
	}
	d := docs[0]
	group, ok := positiveResourceID(d.Group, "/api/v1/group/group/")
	if !recordingID(d.ID.String()) || d.Name != name || d.Type != "/api/v1/name/doctypename/recording/" || !ok || !recordingID(group) ||
		d.Title == nil || d.URL == nil || d.Rev == nil || !utf8.ValidString(*d.Title) || utf8.RuneCountInString(*d.Title) > 255 || !utf8.ValidString(*d.URL) || utf8.RuneCountInString(*d.URL) > 200 || utf8.RuneCountInString(*d.Rev) > 16 {
		return RecordingReference{}, errors.New("recording document identity or metadata is incompatible")
	}
	revision, _ := recordingAssociationRevision(row.Revision)
	return RecordingReference{AssociationID: row.ID.String(), AssociationRevision: revision,
		DocumentID: d.ID.String(), Name: name, Title: *d.Title, URL: *d.URL, DocumentRevision: *d.Rev,
		OwnerGroupID: group, OwnedByTargetGroup: group == owner.GroupID, DocumentURL: "/doc/" + name + "/"}, nil
}

func recordingWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func recordingTargetDirectory(p recording.Plan, binding recording.Source, directory string) (string, error) {
	abs, err := filepath.Abs(directory)
	if err != nil || directory == "" {
		return "", errors.New("new recording target output directory is required")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", errors.New("recording target output parent must already exist")
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	if recordingWithin(filepath.Dir(p.Source.Path), abs) || recordingWithin(filepath.Dir(binding.Path), abs) {
		return "", errors.New("recording target output must be outside both the intent and offline-plan directories")
	}
	if _, err := os.Lstat(abs); !os.IsNotExist(err) {
		return "", errors.New("recording target output directory must be new")
	}
	return abs, nil
}

// CheckRecordingTarget saves an anonymous GET-only observation, never a write gate.
func CheckRecordingTarget(options RecordingTargetOptions) (result RecordingTargetResult, jsonPath, reportPath string, err error) {
	p, binding, err := recording.ReadSavedPlan(options.Plan)
	if err != nil {
		return result, "", "", err
	}
	if _, err := recordingTargetDirectory(p, binding, options.OutputDir); err != nil {
		return result, "", "", err
	}
	client, transport := localClient(nil)
	defer transport.CloseIdleConnections()
	// Only transport context is reused; no slide artifact or approval is fabricated.
	s := &materialSession{client: client, source: planner.Plan{Target: planner.Target{BaseURL: p.Target.BaseURL, Meeting: p.Target.Meeting, Session: p.Target.Session}}}
	owner, err := s.recordingOwner(p.Target)
	if err != nil {
		return result, "", "", err
	}
	links, err := s.recordingLinks(p.Target)
	if err != nil {
		return result, "", "", err
	}
	refs := []RecordingReference{}
	seen := map[string]bool{}
	for _, row := range links {
		ref, e := s.recordingReference(row, owner)
		if e != nil {
			return result, "", "", e
		}
		if seen[ref.DocumentID] {
			return result, "", "", errors.New("recording document identity is duplicated")
		}
		seen[ref.DocumentID] = true
		refs = append(refs, ref)
	}
	finalOwner, err := s.recordingOwner(p.Target)
	if err != nil || finalOwner != owner {
		return result, "", "", errors.New("recording target changed during observation")
	}
	finalLinks, err := s.recordingLinks(p.Target)
	if err != nil || !reflect.DeepEqual(links, finalLinks) {
		return result, "", "", errors.New("recording associations changed during observation")
	}
	_, after, err := recording.ReadSavedPlan(binding.Path)
	if err != nil || after != binding {
		return result, "", "", errors.New("recording plan or source changed during observation")
	}
	result = RecordingTargetResult{SchemaVersion: 1, Operation: "recording-target-check", Status: "verified-target",
		Plan: binding, Input: p.Source, Target: p.Target, Observed: owner, Recordings: refs,
		RecordingsComplete: true, TargetVerifiedOnline: true, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Warnings: []string{
			"Anonymous GET observations are not actor identity, write permission, lifecycle checks or publication approval.",
			"Recording associations do not imply ownership. Foreign-owned references are reported without selecting an edit target.",
			"Media URLs are metadata only; no media bytes, availability, access or content identity were verified.",
			"The observation is not atomic or a reservation. Referenced document metadata may change between reads; active/deleted visibility is not certified.",
			"The original offline plan remains blocked. Recording creation, preflight and exact-record correction are not implemented by this check.",
		},
	}
	jsonPath, reportPath, err = writeRecordingTarget(result, p, options.OutputDir)
	return result, jsonPath, reportPath, err
}

func recordingTargetMarkdown(r RecordingTargetResult) string {
	var b strings.Builder
	b.WriteString("# Recording target observation\n\nAnonymous GET only. No recording created, account loaded or media fetched. This is not permission or publication approval.\n\n")
	field := func(label, value string) {
		raw, _ := json.Marshal(value)
		fmt.Fprintf(&b, "%s:\n\n    %s\n\n", label, raw)
	}
	field("Observed at", r.CheckedAt)
	field("Datatracker origin", r.Target.BaseURL)
	field("Verified group", r.Target.Group)
	field("Verified meeting", r.Target.Meeting)
	field("Verified session", r.Target.Session)
	field("Saved offline plan", r.Plan.Path)
	field("Offline plan SHA-256", r.Plan.SHA256)
	fmt.Fprintf(&b, "Complete API associations observed: %d (maximum 100). No record was selected for replacement.\n\n", len(r.Recordings))
	for _, ref := range r.Recordings {
		fmt.Fprintf(&b, "## Recording document %s\n\n", ref.DocumentID)
		field("Association ID", ref.AssociationID)
		field("Document name", ref.Name)
		field("Title", ref.Title)
		field("Media URL — not requested", ref.URL)
		field("Document revision", ref.DocumentRevision)
		if ref.AssociationRevision == nil {
			b.WriteString("Association revision: null (not inferred).\n\n")
		} else {
			field("Association revision", *ref.AssociationRevision)
		}
		field("Owner group ID", ref.OwnerGroupID)
		fmt.Fprintf(&b, "Owned by the verified target group: %t.\n\n", ref.OwnedByTargetGroup)
		field("Local document route — not requested", ref.DocumentURL)
	}
	b.WriteString("## Limits\n\n")
	for _, warning := range r.Warnings {
		fmt.Fprintf(&b, "- %s\n", warning)
	}
	return b.String()
}

func writeRecordingTarget(r RecordingTargetResult, p recording.Plan, directory string) (jsonPath, reportPath string, err error) {
	_, after, err := recording.ReadSavedPlan(r.Plan.Path)
	if err != nil || after != r.Plan {
		return "", "", errors.New("saved recording plan or source changed before output")
	}
	if _, err := recordingTargetDirectory(p, r.Plan, directory); err != nil {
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
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", "", err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"recording-target-check.json", append(raw, '\n')}, {"recording-target-check.md", []byte(recordingTargetMarkdown(r))},
	} {
		file, e := os.CreateTemp(abs, ".dtmap-recording-target-")
		if e != nil {
			return "", "", errors.New("cannot create recording target output")
		}
		_, writeErr := file.Write(f.data)
		syncErr, closeErr := file.Sync(), file.Close()
		if errors.Join(writeErr, syncErr, closeErr) != nil {
			return "", "", errors.New("cannot finalize recording target output")
		}
		if os.Rename(file.Name(), filepath.Join(abs, f.name)) != nil {
			return "", "", errors.New("cannot commit recording target output")
		}
	}
	success = true
	return filepath.Join(abs, "recording-target-check.json"), filepath.Join(abs, "recording-target-check.md"), nil
}
