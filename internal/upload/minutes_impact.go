package upload

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/minutes"
)

type MinutesImpactOptions struct{ Plan, Operation, CookieJar, OutputDir string }

type impactDocument struct {
	ID               json.Number           `json:"id"`
	Name             string                `json:"name"`
	Revision         string                `json:"revision"`
	OwnerResource    string                `json:"owner_group_resource"`
	UploadedFilename string                `json:"uploaded_filename"`
	Links            []minutesPresentation `json:"links"`
}

type impactSession struct {
	ID            string `json:"session_id"`
	Meeting       string `json:"meeting_resource"`
	OwnerResource string `json:"owner_group_resource"`
	OwnerAcronym  string `json:"owner_group"`
	FormAccess    string `json:"form_access"`
}

type minutesImpactObservation struct {
	Current               *MinutesCurrent  `json:"current_minutes"`
	CurrentOwnerResource  string           `json:"current_owner_group_resource"`
	Sessions              []impactSession  `json:"observed_sessions"`
	ReplacementNamespace  string           `json:"replacement_namespace,omitempty"`
	ReplacementCandidates []impactDocument `json:"replacement_candidates"`
}

type minutesImpactPlan struct {
	SchemaVersion           int                      `json:"schema_version"`
	Operation               string                   `json:"operation"`
	ImpactOperation         string                   `json:"impact_operation"`
	SourcePlan              minutes.FileBinding      `json:"source_upload_plan"`
	Actor                   MinutesActor             `json:"observed_actor"`
	Input                   MinutesUploadInput       `json:"input"`
	FromExtension           string                   `json:"from_extension"`
	ToExtension             string                   `json:"to_extension"`
	Observation             minutesImpactObservation `json:"observation"`
	EligibleForUpload       bool                     `json:"eligible_for_upload"`
	ServerMutationAttempted bool                     `json:"server_mutation_attempted"`
	CompleteNativeEffects   bool                     `json:"complete_native_effects_verified"`
	CheckedAt               string                   `json:"checked_at"`
	Blockers                []string                 `json:"blockers"`
}

func checkImpactIntent(p MinutesUploadPlan, operation string) error {
	if p.Current == nil {
		return errors.New("impact planning requires a reviewed plan with existing Minutes")
	}
	extension, _ := minutesUploadFile(p.PublishFormat)
	same := filepath.Ext(p.Current.UploadedFilename) == extension
	switch operation {
	case "shared-revise", "replace":
		if !same || len(p.Current.Links) < 2 {
			return errors.New("shared revision or replacement observation requires a same-format plan with at least two existing links")
		}
	case "format-change":
		if same || len(p.Current.Links) != 1 {
			return errors.New("format-change observation requires one unshared document and a different selected extension")
		}
	default:
		return errors.New("impact operation must be shared-revise, replace, or format-change")
	}
	return nil
}

// replacementNamespace lists a bounded review envelope, not a prediction of
// server-side name reclamation. Native replacement can recurse into collisions.
func (s *materialSession) replacementNamespace(prefix string, sessions map[string]bool) ([]impactDocument, error) {
	type row struct {
		slideIdentity
		UploadedFilename string `json:"uploaded_filename"`
	}
	docs, err := currentList[row](s, "/api/v1/doc/document/?name__startswith="+url.QueryEscape(prefix)+"&limit=20")
	if err != nil || len(docs) > 20 {
		return nil, errors.New("canonical replacement namespace could not be completely observed within 20 documents")
	}
	candidates := make([]impactDocument, 0, len(docs))
	seenDoc, seenName := map[json.Number]bool{}, map[string]bool{}
	totalLinks := 0
	for _, doc := range docs {
		_, ownerOK := positiveResourceID(doc.Group, "/api/v1/group/group/")
		if !positiveID.MatchString(doc.ID.String()) || !strings.HasPrefix(doc.Name, prefix) ||
			!minutesName.MatchString(doc.Name) || !ownerOK || doc.Type != "/api/v1/name/doctypename/minutes/" ||
			seenDoc[doc.ID] || seenName[doc.Name] {
			return nil, errors.New("replacement namespace contains ambiguous or unsupported document identity")
		}
		if _, err = followingRevision(doc.Rev); err != nil {
			return nil, errors.New("replacement namespace contains an unsupported revision")
		}
		seenDoc[doc.ID], seenName[doc.Name] = true, true
		links, err := currentList[minutesPresentation](s, "/api/v1/meeting/sessionpresentation/?document__name="+doc.Name+"&limit=100")
		totalLinks += len(links)
		if err != nil || totalLinks > 100 {
			return nil, errors.New("replacement candidate links could not be completely observed within 100 associations")
		}
		seenLink, seenSession := map[json.Number]bool{}, map[string]bool{}
		for _, link := range links {
			id, ok := sessionID(link.Session)
			_, revErr := followingRevision(link.Rev)
			if !ok || revErr != nil || !positiveID.MatchString(link.ID.String()) ||
				link.Document != "/api/v1/doc/document/"+doc.Name+"/" || seenLink[link.ID] || seenSession[id] {
				return nil, errors.New("replacement namespace contains ambiguous association evidence")
			}
			seenLink[link.ID], seenSession[id], sessions[id] = true, true, true
		}
		sort.Slice(links, func(i, j int) bool { return links[i].Session < links[j].Session })
		candidates = append(candidates, impactDocument{
			ID: doc.ID, Name: doc.Name, Revision: doc.Rev, OwnerResource: doc.Group,
			UploadedFilename: doc.UploadedFilename, Links: links,
		})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Name < candidates[j].Name })
	return candidates, nil
}

func (s *materialSession) observeMinutesImpact(p MinutesUploadPlan, operation string) (minutesImpactObservation, error) {
	var observation minutesImpactObservation
	if _, err := s.checkTarget(); err != nil {
		return observation, err
	}
	current, err := s.observeMinutes(p.Input.Target)
	if err != nil {
		return observation, err
	}
	if !reflect.DeepEqual(current, p.Current) {
		return observation, errors.New("current Minutes changed; create and review a fresh upload plan")
	}
	target, err := currentRevisionSession(s, p.Input.Target.Session)
	if err != nil {
		return observation, err
	}
	observation.Current = current
	observation.CurrentOwnerResource = target.Group
	sessions := make(map[string]bool, len(current.Links))
	for _, link := range current.Links {
		sessions[link.Session] = true
	}
	observation.ReplacementCandidates = []impactDocument{}
	if operation == "replace" {
		observation.ReplacementNamespace = "minutes-" + p.Input.Target.Meeting + "-"
		candidates, err := s.replacementNamespace(observation.ReplacementNamespace, sessions)
		if err != nil {
			return observation, err
		}
		observation.ReplacementCandidates = candidates
		if strings.HasPrefix(current.Name, observation.ReplacementNamespace) {
			matched := false
			for _, candidate := range candidates {
				if candidate.Name == current.Name && candidate.ID == current.ID &&
					candidate.Revision == current.Revision && candidate.OwnerResource == target.Group &&
					len(candidate.Links) == len(current.Links) {
					matched = true
					for i, link := range candidate.Links {
						if link.ID != current.Links[i].ID || link.Session != "/api/v1/meeting/session/"+current.Links[i].Session+"/" ||
							link.Rev != current.Links[i].Revision {
							matched = false
							break
						}
					}
					break
				}
			}
			if !matched {
				return observation, errors.New("replacement namespace disagrees with the observed current document and links")
			}
		}
	}
	ids := make([]string, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		row, err := currentRevisionSession(s, id)
		if err != nil {
			return observation, err
		}
		group, err := s.groupAcronym(row.Group)
		if err != nil {
			return observation, err
		}
		snapshot := impactSession{ID: id, Meeting: row.Meeting, OwnerResource: row.Group, OwnerAcronym: group, FormAccess: "not_verified"}
		// The intended meeting route is only valid for same-meeting candidates.
		if row.Meeting == target.Meeting {
			route := "/meeting/" + p.Input.Target.Meeting + "/session/" + id + "/minutes"
			if raw, getErr := s.authenticatedGET(route, 8<<20); getErr == nil {
				if _, formErr := minutesUploadForm(raw, route); formErr == nil {
					snapshot.FormAccess = "supported_form_readable"
				}
			}
		}
		observation.Sessions = append(observation.Sessions, snapshot)
	}
	return observation, nil
}

// PlanMinutesImpact only reads a mapped Datatracker through the existing
// loopback client. Its output is intentionally incompatible with write receipts.
func PlanMinutesImpact(o MinutesImpactOptions) (planPath, reportPath string, err error) {
	p, binding, _, roots, err := readMinutesUploadPlan(o.Plan)
	if err != nil {
		return "", "", err
	}
	if err = checkImpactIntent(p, o.Operation); err != nil {
		return "", "", err
	}
	dir, err := reserveMinutesOutput(p.Input.SourceRoot, o.OutputDir, roots)
	if err != nil {
		return "", "", err
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	session, closeSession, err := openMinutesSession(p, o.CookieJar)
	if err != nil {
		return "", "", err
	}
	defer closeSession()
	actor, err := session.minutesActor()
	if err != nil {
		return "", "", err
	}
	observation, err := session.observeMinutesImpact(p, o.Operation)
	if err != nil {
		return "", "", err
	}
	after, err := session.observeMinutesImpact(p, o.Operation)
	if err != nil || !reflect.DeepEqual(observation, after) {
		return "", "", errors.New("Minutes impact evidence changed or became incomplete during observation")
	}
	currentActor, err := session.minutesActor()
	if err != nil || actor != currentActor {
		return "", "", errors.New("signed-in actor changed during impact observation")
	}
	_, fresh, _, _, err := readMinutesUploadPlan(o.Plan)
	if err != nil || fresh != binding {
		return "", "", errors.New("reviewed upload plan or its inputs changed during impact observation")
	}
	result := minutesImpactPlan{
		SchemaVersion: 1, Operation: "minutes-impact-plan", ImpactOperation: o.Operation,
		SourcePlan: binding, Actor: actor, Input: p.Input, FromExtension: filepath.Ext(p.Current.UploadedFilename),
		ToExtension: filepath.Ext(p.Input.Artifact.Path), Observation: observation, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Blockers: []string{"broader_minutes_execution_unsupported", "native_conditional_write_and_authority_unverified"},
	}
	if o.Operation == "replace" {
		result.Blockers = append(result.Blockers, "native_replacement_cascade_unverified")
	}
	if err = writeOperationFiles(dir, "minutes-impact-plan", result, minutesImpactReport(result)); err != nil {
		return "", "", err
	}
	success = true
	return filepath.Join(dir, "minutes-impact-plan.json"), filepath.Join(dir, "minutes-impact-plan.md"), nil
}

func minutesImpactReport(p minutesImpactPlan) string {
	var b strings.Builder
	d := p.Observation.Current
	b.WriteString("# Minutes impact observation\n\nAuthenticated GETs only. Form visibility is observational. This report cannot authorize or execute any write.\n\n")
	fmt.Fprintf(&b, "Operation %s. Target group %s, meeting %s, session %s.\n\n", p.ImpactOperation, snapshotSafe(p.Input.Target.Group), snapshotSafe(p.Input.Target.Meeting), p.Input.Target.Session)
	fmt.Fprintf(&b, "Observed account %s and Person %s (ID %s).\n\n", snapshotSafe(p.Actor.Username), snapshotSafe(p.Actor.Name), p.Actor.PersonID)
	fmt.Fprintf(&b, "Current document %s (ID %s), group %s, revision %s. Current %s SHA-256 `%s`. Selected %s SHA-256 `%s`.\n\n",
		snapshotSafe(d.Name), d.ID, p.Observation.CurrentOwnerResource, d.Revision, p.FromExtension, d.SHA256, p.ToExtension, p.Input.Artifact.SHA256)
	b.WriteString("Current associations\n\n")
	for _, l := range d.Links {
		fmt.Fprintf(&b, "- Session %s, group %s, link %s, revision %s.\n", l.Session, snapshotSafe(l.Group), l.ID, l.Revision)
	}
	if p.ImpactOperation == "replace" {
		fmt.Fprintf(&b, "\nExisting replacement namespace %s. These are candidates only. The native cascade and any allocations are unverified.\n\n", snapshotSafe(p.Observation.ReplacementNamespace))
		for _, doc := range p.Observation.ReplacementCandidates {
			fmt.Fprintf(&b, "- Document %s (ID %s), group %s, revision %s.\n", snapshotSafe(doc.Name), doc.ID, doc.OwnerResource, doc.Revision)
			for _, link := range doc.Links {
				fmt.Fprintf(&b, "  - %s, link %s, revision %s.\n", link.Session, link.ID, link.Rev)
			}
		}
	}
	b.WriteString("\nObserved session form access\n\n")
	for _, s := range p.Observation.Sessions {
		fmt.Fprintf(&b, "- Session %s, meeting %s, group %s (%s), %s.\n", s.ID, s.Meeting, snapshotSafe(s.OwnerAcronym), s.OwnerResource, s.FormAccess)
	}
	b.WriteString("\nExecution blockers\n\n")
	for _, blocker := range p.Blockers {
		fmt.Fprintf(&b, "- %s\n", blocker)
	}
	return b.String()
}
