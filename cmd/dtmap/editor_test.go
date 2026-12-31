package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestEditorCommandGuards(t *testing.T) {
	for _, args := range [][]string{{"editor", "--help"}, {"editor", "plan", "--help"}, {"editor"}, {"editor", "import"}, {"editor", "receive"}, {"editor", "plan"}, {"editor", "plan", "--confirm-import"}, {"editor", "plan", "--cookie-jar", "private"}, {"editor", "plan", "unexpected"}} {
		var out, errOut bytes.Buffer
		code := run(args, &out, &errOut)
		if args[len(args)-1] == "--help" {
			if code != 0 || out.Len() != 0 || !strings.Contains(errOut.String(), "editor plan") {
				t.Fatalf("help contract: %v", args)
			}
		} else if code != 2 || out.Len() != 0 || errOut.Len() == 0 {
			t.Fatalf("invalid editor command accepted: %v %d", args, code)
		}
	}
}
