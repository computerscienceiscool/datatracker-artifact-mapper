package planner

import "testing"

func TestExplicitEditorOrigin(t *testing.T) {
	for _, value := range []string{"", "https://remote.invalid", "http://user:secret@localhost", "http://127.0.0.1:7025/path", "http://localhost?", "http://localhost#", "http://localhost:0", "http://localhost:65536", "http://localhost:", "file:///tmp/editor"} {
		if _, err := NormalizeLoopbackOrigin(value); err == nil {
			t.Fatalf("invalid origin accepted: %q", value)
		}
	}
	for _, tc := range [][2]string{{"http://LOCALHOST:07025/", "http://localhost:7025"}, {"https://[::1]:7025/", "https://[::1]:7025"}, {"http://127.0.0.1:7025", "http://127.0.0.1:7025"}} {
		if got, err := NormalizeLoopbackOrigin(tc[0]); err != nil || got != tc[1] {
			t.Fatalf("%q: got %q (%v)", tc[0], got, err)
		}
	}
}
