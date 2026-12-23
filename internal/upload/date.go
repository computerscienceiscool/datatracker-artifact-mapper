package upload

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

// DateResult is a point-in-time comparison, never upload permission or a write.
type DateResult struct {
	SchemaVersion int    `json:"schema_version"`
	Status        string `json:"status"`
	SourceDate    string `json:"source_date,omitempty"`
	Meeting       string `json:"meeting"`
	Session       string `json:"session"`
	TimeZone      string `json:"time_zone,omitempty"`
	AgendaURL     string `json:"agenda_url,omitempty"`
	AssignmentID  string `json:"assignment_id,omitempty"`
	StartUTC      string `json:"start_utc,omitempty"`
	StartLocal    string `json:"start_local,omitempty"`
	SessionDate   string `json:"session_date,omitempty"`
	CheckedAt     string `json:"checked_at"`
	Message       string `json:"message"`
}

var dateResource = regexp.MustCompile(`^/api/v1/meeting/(meeting|session|schedtimesessassignment|timeslot)/[1-9][0-9]*/$`)
var dateScheduleResource = regexp.MustCompile(`^/api/v1/meeting/schedule/[1-9][0-9]*/$`)

// CheckDate revalidates an eligible source plan and uses anonymous GETs only.
// agenda.json resolves the selected schedule and its base on the server; the
// legacy schedule resource does not expose the base-schedule relationship.
func CheckDate(planPath string) (DateResult, error) {
	p, err := reviewedSource(planPath)
	if err != nil {
		return DateResult{}, err
	}
	r := DateResult{SchemaVersion: 1, Meeting: p.Target.Meeting, Session: p.Target.Session, CheckedAt: time.Now().UTC().Format(time.RFC3339), Status: "missing-source-date", Message: "Source presentation date is missing; no comparison was made."}
	raw := p.RetainedMetadata["date"]
	if len(raw) == 0 {
		return r, nil
	}
	if json.Unmarshal(raw, &r.SourceDate) != nil {
		r.Status = "invalid-source-date"
		r.Message = "Source date must be a YYYY-MM-DD string."
		return r, nil
	}
	if r.SourceDate == "" {
		return r, nil
	}
	if _, err = time.Parse("2006-01-02", r.SourceDate); err != nil || len(r.SourceDate) != 10 {
		r.Status = "invalid-source-date"
		r.Message = "Source date must be a valid YYYY-MM-DD calendar date."
		return r, nil
	}
	client, transport := localClient(nil)
	defer transport.CloseIdleConnections()
	agendaRoute := "/meeting/" + p.Target.Meeting + "/agenda.json"
	read := func(route string, target any) error {
		if !dateResource.MatchString(route) && route != agendaRoute {
			return errors.New("unexpected schedule resource route")
		}
		req, err := http.NewRequest(http.MethodGet, p.Target.BaseURL+route, nil)
		if err != nil {
			return errors.New("cannot construct date-check request")
		}
		req.Header.Set("Cache-Control", "no-cache")
		response, err := client.Do(req)
		if err != nil {
			return errors.New("local date-check request failed")
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("date-check GET returned HTTP %d; redirects and unavailable resources are refused", response.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, 8*1024*1024+1))
		if err != nil || len(data) > 8*1024*1024 || json.Unmarshal(data, target) != nil {
			return errors.New("invalid or oversized schedule JSON")
		}
		return nil
	}
	sessionRoute := "/api/v1/meeting/session/" + p.Target.Session + "/"
	var session struct {
		ID          json.Number `json:"id"`
		Meeting     string      `json:"meeting"`
		Assignments []string    `json:"assignments"`
	}
	if err = read(sessionRoute, &session); err != nil {
		return r, err
	}
	if session.ID.String() != p.Target.Session || !validDateRoute(session.Meeting, "meeting") {
		return r, errors.New("session identity is incompatible")
	}
	var meeting struct {
		Number   string `json:"number"`
		TimeZone string `json:"time_zone"`
		Schedule string `json:"schedule"`
	}
	if err = read(session.Meeting, &meeting); err != nil {
		return r, err
	}
	if meeting.Number != p.Target.Meeting {
		return r, errors.New("session does not belong to the planned meeting")
	}
	r.TimeZone = meeting.TimeZone
	// Do not accept Go's empty-name or host-local timezone fallbacks.
	if meeting.TimeZone == "" || meeting.TimeZone == "Local" {
		r.Status = "unresolved-timezone"
		r.Message = "Meeting timezone is missing or not explicit."
		return r, nil
	}
	location, err := time.LoadLocation(meeting.TimeZone)
	if err != nil {
		r.Status = "unresolved-timezone"
		r.Message = "Meeting timezone could not be resolved."
		return r, nil
	}
	r.Status = "unresolved-schedule"
	r.Message = "No unique public official-agenda entry was found for this session."
	if meeting.Schedule == "" {
		return r, nil
	}
	if !dateScheduleResource.MatchString(meeting.Schedule) {
		return r, errors.New("meeting schedule identity is incompatible")
	}
	var agenda map[string][]struct {
		ObjectType string      `json:"objtype"`
		ID         json.Number `json:"id"`
		SessionID  json.Number `json:"session_id"`
		SessionURI string      `json:"session_res_uri"`
		Start      string      `json:"start"`
	}
	if err = read(agendaRoute, &agenda); err != nil {
		return r, err
	}
	entries, ok := agenda[p.Target.Meeting]
	if !ok {
		return r, errors.New("official agenda returned the wrong meeting")
	}
	match := -1
	for i, e := range entries {
		if e.ObjectType != "session" || e.SessionID.String() != p.Target.Session {
			continue
		}
		if e.SessionURI != sessionRoute {
			return r, errors.New("agenda session identity is incompatible")
		}
		if match >= 0 {
			r.Status = "ambiguous-schedule"
			r.Message = "Multiple official-agenda entries refer to this session; no date was selected."
			return r, nil
		}
		match = i
	}
	if match < 0 {
		return r, nil
	}
	entry := entries[match]
	if id, err := strconv.ParseUint(entry.ID.String(), 10, 64); err != nil || id == 0 {
		return r, errors.New("agenda assignment identity is incompatible")
	}
	assignmentRoute := "/api/v1/meeting/schedtimesessassignment/" + entry.ID.String() + "/"
	found := false
	for _, route := range session.Assignments {
		if route == assignmentRoute {
			found = true
		}
	}
	if !found {
		return r, errors.New("official agenda assignment is not attached to the planned session")
	}
	var assignment struct {
		ID       json.Number `json:"id"`
		Session  string      `json:"session"`
		Timeslot string      `json:"timeslot"`
	}
	if err = read(assignmentRoute, &assignment); err != nil {
		return r, err
	}
	if assignment.ID != entry.ID || assignment.Session != sessionRoute || !validDateRoute(assignment.Timeslot, "timeslot") {
		return r, errors.New("official assignment identity is incompatible")
	}
	var slot struct {
		Meeting string `json:"meeting"`
		Time    string `json:"time"`
	}
	if err = read(assignment.Timeslot, &slot); err != nil {
		return r, err
	}
	if slot.Meeting != session.Meeting {
		return r, errors.New("official timeslot belongs to another meeting")
	}
	start, err := time.Parse(time.RFC3339, entry.Start)
	if err != nil {
		return r, errors.New("official agenda start lacks a valid timezone-qualified timestamp")
	}
	slotStart, err := time.Parse(time.RFC3339, slot.Time)
	if err != nil || !slotStart.Equal(start) {
		return r, errors.New("official agenda and timeslot changed or disagree; rerun date-check")
	}
	r.AssignmentID = entry.ID.String()
	r.AgendaURL = p.Target.BaseURL + agendaRoute
	r.StartUTC = start.UTC().Format(time.RFC3339)
	r.StartLocal = start.In(location).Format(time.RFC3339)
	r.SessionDate = start.In(location).Format("2006-01-02")
	r.Status = "mismatch"
	r.Message = "Source date differs from the official session's local date. Nothing was changed."
	if r.SourceDate == r.SessionDate {
		r.Status = "match"
		r.Message = "Source date matches the official session's local date at check time. This does not authorize or gate an upload."
	}
	return r, nil
}

func validDateRoute(route, kind string) bool {
	return dateResource.MatchString(route) && strings.HasPrefix(route, "/api/v1/meeting/"+kind+"/")
}
