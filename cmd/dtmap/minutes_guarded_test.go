package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestGuardedMinutesCommandRequiresSeparateActions(t *testing.T) {
	for _, args := range [][]string{
		{"guarded-preview", "--preflight", "input", "--output-dir", "preview"},
		{"guarded-preview", "--preflight", "input", "--output-dir", "preview", "--confirm-upload"},
		{"guarded-upload", "--preview", "preview"},
		{"guarded-upload", "--preview", "preview", "--confirm-preview"},
		{"guarded-upload", "--preflight", "input", "--confirm-upload"},
		{"guarded-reconcile", "--plan", "input", "--confirm-upload"},
	} {
		var out, errOut bytes.Buffer
		if code := run(append([]string{"minutes"}, args...), &out, &errOut); code != 2 || out.Len() != 0 || errOut.Len() == 0 {
			t.Fatalf("invalid guarded invocation was accepted: %v", args)
		}
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"minutes", "--help"}, &out, &errOut); code != 0 || out.Len() != 0 ||
		!strings.Contains(errOut.String(), "requires a compatible Datatracker server") || !strings.Contains(errOut.String(), "--confirm-preview") ||
		!strings.Contains(errOut.String(), "guarded-reconcile") {
		t.Fatal("Minutes help omitted the guarded workflow")
	}
}
