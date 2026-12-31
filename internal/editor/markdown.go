package editor

import (
	"net/url"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Parse Markdown rather than searching with regex: code examples are not
// images, and reference-style links need resolution before checking assets.
// No rendering, URL resolution, file access or network access occurs here.
func contentIssues(source []byte) []Issue {
	issues := []Issue{}
	seen := map[Issue]bool{}
	add := func(code, ref string) {
		if len(ref) > 512 {
			ref = string([]rune(ref)[:min(128, len([]rune(ref)))]) + "…"
		}
		i := Issue{code, ref}
		if !seen[i] {
			seen[i] = true
			issues = append(issues, i)
		}
	}
	doc := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(source))
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Image:
			add("image_reference_not_supported", string(n.Destination))
		case *ast.Link:
			if !portableLink(string(n.Destination)) {
				add("unresolved_link_reference", string(n.Destination))
			}
		case *ast.AutoLink:
			if n.AutoLinkType != ast.AutoLinkEmail && !portableLink(string(n.URL(source))) {
				add("unresolved_link_reference", string(n.URL(source)))
			}
		case *ast.RawHTML, *ast.HTMLBlock:
			add("raw_html_requires_review", "")
		}
		return ast.WalkContinue, nil
	})
	return issues
}

func portableLink(reference string) bool {
	if strings.HasPrefix(reference, "#") {
		return true
	}
	u, err := url.Parse(reference)
	if err != nil || u.User != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return u.Opaque != "" || u.Path != ""
	default:
		return false
	}
}
