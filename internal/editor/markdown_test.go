package editor

import "testing"

func TestMarkdownReferenceChecks(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		blocked      bool
	}{
		{"ordinary", "# Notes\n\n- [x] Ready\n", false},
		{"code-example", "```md\n![local](image.png)\n<img src=x>\n```\n\n`![literal](x.png)`\n", false},
		{"escaped-image", `\![literal](https://example.invalid/image.png)`, false},
		{"http-link", "[source](https://example.invalid/a?q=1#b)", false},
		{"anchor", "[section](#section)", false},
		{"autolink", "<https://example.invalid/a>", false},
		{"email", "<alice@example.invalid>", false},
		{"table-code", "| name | sample |\n|---|---|\n| example | `![image](x)` |\n", false},
		{"inline-image", "![picture](media/image.png)", true},
		{"external-image", "![picture](https://example.invalid/image.png)", true},
		{"reference-image", "![picture][asset]\n\n[asset]: media/image.png", true},
		{"collapsed-image", "![picture][]\n\n[picture]: media/image.png", true},
		{"local-link", "[slides](slides.pdf)", true},
		{"reference-local-link", "[slides][deck]\n\n[deck]: ../deck.pdf", true},
		{"root-link", "[slides](/files/deck.pdf)", true},
		{"file-link", "[file](file:///tmp/doc.txt)", true},
		{"data-link", "[file](data:text/plain,hello)", true},
		{"credential-link", "[file](https://user:secret@example.invalid/a)", true},
		{"raw-html", "<img srcset='a.png 1x, b.png 2x'>", true},
		{"html-block", "<div style='background:url(image.png)'>x</div>", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issues := contentIssues([]byte(tc.source))
			if (len(issues) > 0) != tc.blocked {
				t.Fatalf("issues=%v", issues)
			}
		})
	}
}
