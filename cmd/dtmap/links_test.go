package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestLinksCommandGuards(t *testing.T) {
	for _, command := range []string{"links-plan", "links-update"} {
		for _, tail := range [][]string{{"--help"}, {}, {"--unknown"}, {"unexpected"}} {
			var out, errs bytes.Buffer
			code := run(append([]string{command}, tail...), &out, &errs)
			if len(tail) == 1 && tail[0] == "--help" {
				if code != 0 || !strings.Contains(errs.String(), command) {
					t.Fatal("help contract")
				}
			} else if code != 4 {
				t.Fatal("invalid options accepted")
			}
			if out.Len() != 0 {
				t.Fatal("guard wrote stdout")
			}
		}
	}
}
