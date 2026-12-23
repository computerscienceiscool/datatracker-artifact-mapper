package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTargetCheckCommandGuards(t *testing.T) {
	for _, tail := range [][]string{{"--help"}, {}, {"--unknown"}, {"unexpected"}, {"--plan", "/nonexistent/plan"}} {
		var out, errs bytes.Buffer
		code := run(append([]string{"target-check"}, tail...), &out, &errs)
		if len(tail) == 1 && tail[0] == "--help" {
			if code != 0 || !strings.Contains(errs.String(), "GET requests only") {
				t.Fatal("help contract")
			}
		} else if code != 4 {
			t.Fatal("guard accepted invalid request")
		}
		if out.Len() != 0 {
			t.Fatal("guard emitted stdout")
		}
	}
}
