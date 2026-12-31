package upload

import (
	"strings"
	"testing"
)

func TestCorrectionControlsBindExactBeforeState(t *testing.T) {
	rev := "00"
	r := RecordingReference{AssociationRevision: &rev, DocumentID: "21", AssociationID: "11", Title: "Before & chapter", URL: "https://media.invalid/before", DocumentRevision: "00"}
	route := "/meeting/mcp-fictional/session/41/recordings/21/edit"
	base := `<form method="post" id="correction"><input name="csrfmiddlewaretoken" type="hidden" value="` + recordingTestToken + `"><input type="text" name="title" value="Before &amp; chapter" maxlength="255" required><input type="url" name="url" value="https://media.invalid/before" maxlength="200" required><input type="hidden" name="expected_title" value="Before &amp; chapter"><input type="hidden" name="expected_url" value="https://media.invalid/before"><input type="hidden" name="expected_revision" value="00"><input type="hidden" name="expected_event_id" value="31"><input type="hidden" name="expected_association_id" value="11"><input type="hidden" name="expected_association_revision" value="&quot;00&quot;"><button type="submit">Save</button></form>`
	for _, tc := range []struct {
		name, body string
		ok         bool
	}{
		{"valid", base, true}, {"wrong-title", strings.Replace(base, `value="Before &amp; chapter"`, `value="Wrong"`, 1), false}, {"wrong-association", strings.Replace(base, `value="11"`, `value="12"`, 1), false}, {"missing-event", strings.Replace(base, `name="expected_event_id"`, `name="unknown"`, 1), false}, {"invalid-event", strings.Replace(base, `value="31"`, `value="0"`, 1), false}, {"duplicate", base + base, false}, {"foreign-action", strings.Replace(base, `id="correction"`, `id="correction" action="https://remote.invalid/steal"`, 1), false}, {"delete-control", strings.Replace(base, `<button`, `<input type="hidden" name="delete" value="11"><button`, 1), false}, {"disabled", strings.Replace(base, `name="title"`, `name="title" disabled`, 1), false}, {"external-control", base + `<input name="url" form="correction">`, false}, {"bad-csrf", strings.Replace(base, recordingTestToken, "wrong", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, token, e := recordingCorrectionControls([]byte(tc.body), route, r)
			if (e == nil) != tc.ok {
				t.Fatal(e)
			}
			if tc.ok && (before.EventID != "31" || before.Title != r.Title || token != recordingTestToken) {
				t.Fatal(before)
			}
		})
	}
}
