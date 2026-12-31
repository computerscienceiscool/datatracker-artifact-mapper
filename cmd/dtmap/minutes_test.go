package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMinutesCommandGuards(t *testing.T) {
	for _, args := range [][]string{
		{"minutes", "--help"}, {"minutes", "plan", "--help"}, {"minutes"},
		{"minutes", "upload"}, {"minutes", "plan"}, {"minutes", "plan", "--unknown"},
		{"minutes", "plan", "--minutes-format", "markdown"}, {"minutes", "plan", "unexpected"},
	} {
		var out, errs bytes.Buffer
		code := run(args, &out, &errs)
		if args[len(args)-1] == "--help" {
			if code != 0 || out.Len() != 0 || !strings.Contains(errs.String(), "minutes plan") {
				t.Fatalf("help contract failed: %v", args)
			}
		} else if code != 2 || out.Len() != 0 || errs.Len() == 0 {
			t.Fatalf("invalid Minutes invocation accepted: %v %d", args, code)
		}
	}
}
