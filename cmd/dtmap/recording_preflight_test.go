package main

import (
	"bytes"
	"testing"
)

func TestRecordingPreflightCLIContract(t *testing.T) {
	for _, args := range [][]string{{"recording", "preflight", "--help"}, {"recording", "preflight"}, {"recording", "preflight", "--plan", "missing"}, {"recording", "preflight", "--plan", "missing", "--output-dir", "x", "--confirm"}, {"recording", "preflight", "--plan", "missing", "--output-dir", "x", "extra"}} {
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
