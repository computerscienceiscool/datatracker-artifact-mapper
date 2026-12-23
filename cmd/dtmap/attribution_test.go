package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestAttributionCommandGuards(t *testing.T) {
	for _, command := range []string{"attribution-plan", "attribution-update"} {
		for _, tail := range [][]string{{"--help"}, {}, {"--unknown"}, {"unexpected"}} {
			var out, errs bytes.Buffer
			code := run(append([]string{command}, tail...), &out, &errs)
			if len(tail) == 1 && tail[0] == "--help" {
				if code != 0 || out.Len() != 0 || !strings.Contains(errs.String(), command) {
					t.Fatal("invalid attribution help")
				}
			} else if code != 4 || out.Len() != 0 {
				t.Fatal("invalid attribution options accepted")
			}
		}
	}
}
