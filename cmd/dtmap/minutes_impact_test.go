package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMinutesImpactRequiresOneExplicitOperation(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"minutes", "impact-plan", "--plan", "example.json", "--output-dir", "new",
		"--operation", "replace", "--operation", "shared-revise"}, &out, &errOut)
	if code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), "one operation") {
		t.Fatalf("ambiguous impact invocation: exit %d, output %q, error %q", code, out.String(), errOut.String())
	}
}
