package main

import (
	"bytes"
	"testing"
)

func TestRecordingCreateAndReconcileCLIContract(t *testing.T) {
	for _, args := range [][]string{{"recording", "create", "--help"}, {"recording", "reconcile", "--help"}, {"recording", "create"}, {"recording", "create", "--preflight", "missing"}, {"recording", "create", "--confirm-create"}, {"recording", "create", "--preflight", "missing", "--confirm-create", "extra"}, {"recording", "reconcile"}, {"recording", "reconcile", "--plan", "missing", "--confirm-create"}} {
		var out, err bytes.Buffer
		code := run(args, &out, &err)
		want := 2
		if args[len(args)-1] == "--help" {
			want = 0
		}
		if code != want || out.Len() != 0 {
			t.Fatalf("args=%v code=%d out=%s err=%s", args, code, &out, &err)
		}
	}
}
