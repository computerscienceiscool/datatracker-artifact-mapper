package upload

import (
	"encoding/json"
	"errors"
	"time"
)

type TargetResult struct {
	SchemaVersion int    `json:"schema_version"`
	Status        string `json:"status"`
	BaseURL       string `json:"base_url"`
	SourceName    string `json:"source_name,omitempty"`
	ExpectedGroup string `json:"expected_group,omitempty"`
	Group         string `json:"group"`
	Meeting       string `json:"meeting"`
	Session       string `json:"session"`
	CheckedAt     string `json:"checked_at"`
	Message       string `json:"message"`
	groupID       string
	meetingID     string
}

func (s *materialSession) checkTarget() (TargetResult, error) {
	p := s.source
	r := TargetResult{SchemaVersion: 1, BaseURL: p.Target.BaseURL, Meeting: p.Target.Meeting, Session: p.Target.Session, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	if p.TargetMap != nil {
		r.SourceName = p.TargetMap.Record.SourceName
		r.ExpectedGroup = p.TargetMap.Record.Target.Group
	}
	fail := func() (TargetResult, error) {
		return r, errors.New("target session, meeting, or owning group disagrees with the plan or reviewed map")
	}
	sessions, err := currentList[struct {
		ID      json.Number `json:"id"`
		Meeting string      `json:"meeting"`
		Group   string      `json:"group"`
	}](s, "/api/v1/meeting/session/?id="+p.Target.Session+"&limit=2")
	if err != nil {
		return r, err
	}
	if len(sessions) != 1 || sessions[0].ID.String() != p.Target.Session || !validDateRoute(sessions[0].Meeting, "meeting") || !numericURI.MatchString(sessions[0].Group) {
		return fail()
	}
	session := sessions[0]
	groupID, ok := positiveResourceID(session.Group, "/api/v1/group/group/")
	if !ok {
		return fail()
	}
	meetingID, ok := positiveResourceID(session.Meeting, "/api/v1/meeting/meeting/")
	if !ok {
		return fail()
	}
	meetings, err := currentList[struct {
		ID     json.Number `json:"id"`
		Number string      `json:"number"`
	}](s, "/api/v1/meeting/meeting/?id="+meetingID+"&limit=2")
	if err != nil {
		return r, err
	}
	if len(meetings) != 1 || meetings[0].ID.String() != meetingID || meetings[0].Number != p.Target.Meeting {
		return fail()
	}
	groups, err := currentList[struct {
		ID      json.Number `json:"id"`
		Acronym string      `json:"acronym"`
	}](s, "/api/v1/group/group/?id="+groupID+"&limit=2")
	if err != nil {
		return r, err
	}
	if len(groups) != 1 || groups[0].ID.String() != groupID || !acronym.MatchString(groups[0].Acronym) || (r.ExpectedGroup != "" && groups[0].Acronym != r.ExpectedGroup) {
		return fail()
	}
	r.Group = groups[0].Acronym
	r.groupID, r.meetingID = groupID, meetingID
	r.Status = "verified"
	r.Message = "Existing session, meeting, and owning group verified at check time. No writes or publication approval; plan verification flags are unchanged."
	return r, nil
}
func positiveResourceID(value, prefix string) (string, bool) {
	if len(value) <= len(prefix) || value[:len(prefix)] != prefix || value[len(value)-1] != '/' {
		return "", false
	}
	id := value[len(prefix) : len(value)-1]
	return id, personID.MatchString(id)
}

// CheckTarget is a standalone anonymous GET-only observation, not a saved gate.
func CheckTarget(path string) (TargetResult, error) {
	p, err := reviewedSource(path)
	if err != nil {
		return TargetResult{}, err
	}
	client, transport := localClient(nil)
	defer transport.CloseIdleConnections()
	return (&materialSession{client: client, source: p}).checkTarget()
}
