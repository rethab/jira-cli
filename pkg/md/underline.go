package md

import (
	"bytes"

	bf "github.com/russross/blackfriday/v2"
)

// underlineTag recognizes the HTML tags people write for underline, because
// Markdown has none. Tags with attributes or extra whitespace are left alone.
func underlineTag(literal []byte) (name string, closing, ok bool) {
	switch string(bytes.ToLower(literal)) {
	case "<u>":
		return "u", false, true
	case "</u>":
		return "u", true, true
	case "<ins>":
		return "ins", false, true
	case "</ins>":
		return "ins", true, true
	}
	return "", false, false
}

// underlineSpans pairs underline tags among the children of each node and
// reports every paired span: true for an opening tag, false for a closing one.
// Pairs don't nest and never cross a parent, so tags split across paragraphs
// or emphasis stay unpaired and keep being treated as plain HTML.
func underlineSpans(root *bf.Node) map[*bf.Node]bool {
	spans := map[*bf.Node]bool{}
	root.Walk(func(node *bf.Node, entering bool) bf.WalkStatus {
		if !entering {
			return bf.GoToNext
		}

		var open *bf.Node
		var openName string
		for n := node.FirstChild; n != nil; n = n.Next {
			if n.Type != bf.HTMLSpan {
				continue
			}
			name, closing, ok := underlineTag(n.Literal)
			switch {
			case !ok:
			case !closing && open == nil:
				open, openName = n, name
			case closing && open != nil && name == openName:
				if hasContent(open, n) {
					spans[open] = true
					spans[n] = false
				}
				open = nil
			}
		}
		return bf.GoToNext
	})
	return spans
}

// hasContent reports whether anything is rendered between two siblings. The
// parser leaves empty text nodes around inline HTML.
func hasContent(from, to *bf.Node) bool {
	for n := from.Next; n != to; n = n.Next {
		if n.Type != bf.Text || len(n.Literal) > 0 {
			return true
		}
	}
	return false
}
