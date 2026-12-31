package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMinutesUploadPlanCommandGuards(t *testing.T) {
	for _, args := range [][]string{
		{"--help"}, {}, {"--minutes-plan", "missing"}, {"--snapshot-receipt", "missing", "--publish-minutes-format", "markdown", "--output-dir", "missing"},
		{"--minutes-plan", "a", "--snapshot-receipt", "b", "--publish-minutes-format", "markdown", "--output-dir", "out"},
		{"--minutes-plan", "a", "--publish-minutes-format", "pdf", "--output-dir", "out"},
		{"--minutes-plan", "a", "--publish-minutes-format", "markdown", "--publish-minutes-format", "markdown", "--output-dir", "out"},
		{"--cookie-jar", "secret"}, {"--confirm-upload"},
	} {
		var out, errs bytes.Buffer
		code := run(append([]string{"minutes", "upload-plan"}, args...), &out, &errs)
		if len(args) == 1 && args[0] == "--help" {
			if code != 0 || !strings.Contains(errs.String(), "GET-only") {
				t.Fatal("help contract")
			}
		} else if code != 2 || errs.Len() == 0 {
			t.Fatalf("invalid upload-plan accepted: %v", args)
		}
		if out.Len() != 0 {
			t.Fatal("invalid or help invocation emitted success")
		}
	}
}
