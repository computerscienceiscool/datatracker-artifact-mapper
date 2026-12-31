package main

import (
	"bytes"
	"testing"
)

func TestRecordingCorrectionCLIRequiresExplicitScope(t *testing.T) {
	for _, args := range [][]string{{"recording", "correction-plan", "--help"}, {"recording", "correct", "--help"}, {"recording", "correction-reconcile", "--help"}, {"recording", "correction-plan"}, {"recording", "correct", "--plan", "missing"}, {"recording", "correct", "--confirm-correction"}, {"recording", "correction-reconcile"}, {"recording", "correction-reconcile", "--plan", "missing", "--confirm-correction"}} {
		var out, err bytes.Buffer
		code := run(args, &out, &err)
		want := 2
		if args[len(args)-1] == "--help" {
			want = 0
		}
		if code != want || out.Len() != 0 {
			t.Fatalf("%v code=%d out=%s err=%s", args, code, &out, &err)
		}
	}
}
