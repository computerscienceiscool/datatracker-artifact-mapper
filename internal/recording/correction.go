package recording

import (
	"errors"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type CorrectionInput struct {
	SchemaVersion int                  `json:"schema_version"`
	DocumentID    string               `json:"document_id"`
	Title         string               `json:"title"`
	URL           string               `json:"url"`
	Target        planner.MappedTarget `json:"target"`
}

var correctionID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)

// ReadCorrectionInput is separate from create intent and never makes requests.
func ReadCorrectionInput(path string) (CorrectionInput, Source, error) {
	raw, source, err := readSource(path)
	if err != nil {
		return CorrectionInput{}, source, err
	}
	var input CorrectionInput
	if planner.DecodeStrictJSON(raw, &input) != nil || input.SchemaVersion != 1 || !correctionID.MatchString(input.DocumentID) {
		return input, source, errors.New("correction requires schema 1 and an explicit positive document_id string")
	}
	if input.Title == "" || strings.TrimSpace(input.Title) != input.Title || !utf8.ValidString(input.Title) || utf8.RuneCountInString(input.Title) > 255 || strings.IndexFunc(input.Title, unicode.IsControl) >= 0 || !validMediaURL(input.URL) {
		return input, source, errors.New("correction requires a trimmed title up to 255 characters and explicit valid HTTP(S) URL up to 200 characters")
	}
	origin, err := planner.NormalizeLoopbackOrigin(input.Target.BaseURL)
	if err != nil {
		return input, source, errors.New("correction requires an explicit loopback origin")
	}
	input.Target.BaseURL = origin
	target, err := planner.NormalizeMappedTarget(input.Target)
	if err != nil {
		return input, source, errors.New("correction requires explicit group, meeting and session")
	}
	input.Target = target
	return input, source, nil
}
