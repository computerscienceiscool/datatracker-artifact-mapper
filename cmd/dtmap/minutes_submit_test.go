package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMinutesSubmitAndReconcileCommandGuards(t *testing.T) {
	for _, args := range [][]string{{"upload", "--help"}, {"reconcile", "--help"}, {"upload"}, {"upload", "--preflight", "missing"}, {"upload", "--confirm-upload"}, {"upload", "--preflight", "missing", "--confirm-upload"}, {"reconcile"}, {"reconcile", "--confirm-upload"}} {
		var out, errs bytes.Buffer
		code := run(append([]string{"minutes"}, args...), &out, &errs)
		if args[len(args)-1] == "--help" {
			if code != 0 || !strings.Contains(errs.String(), "minutes ") {
				t.Fatal("help")
			}
		} else if code != 2 || errs.Len() == 0 {
			t.Fatal("invalid mutation options accepted")
		}
		if out.Len() != 0 {
			t.Fatal("invalid mutation emitted success")
		}
	}
}
