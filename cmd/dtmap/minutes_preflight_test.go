package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMinutesPreflightCommandGuards(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {}, {"--plan", "missing"}, {"--plan", "missing", "--output-dir", "missing"}, {"--confirm-upload"}, {"--plan", "a", "--output-dir", "b", "unexpected"}} {
		var out, errs bytes.Buffer
		code := run(append([]string{"minutes", "preflight"}, args...), &out, &errs)
		if len(args) == 1 && args[0] == "--help" {
			if code != 0 || !strings.Contains(errs.String(), "GET") {
				t.Fatal("preflight help")
			}
		} else if code != 2 || errs.Len() == 0 {
			t.Fatal("invalid preflight accepted")
		}
		if out.Len() != 0 {
			t.Fatal("invalid preflight emitted success")
		}
	}
}
