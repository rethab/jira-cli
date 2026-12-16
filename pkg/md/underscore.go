package md

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	bf "github.com/russross/blackfriday/v2"
)

// protectIntrawordUnderscores replaces every underscore in a run that has a
// letter or digit on both sides with token. CommonMark never lets such a run
// open or close emphasis, but blackfriday v2.1.0 does for "__" and "___", and
// for a single "_" that opens inside a word. Runs inside Jira mentions are
// left alone because mentions are protected separately.
func protectIntrawordUnderscores(markdown, token string) string {
	if !strings.Contains(markdown, "_") {
		return markdown
	}

	mentions := mentionPattern.FindAllStringIndex(markdown, -1)
	inMention := func(i int) bool {
		for _, m := range mentions {
			if i >= m[0] && i < m[1] {
				return true
			}
		}
		return false
	}

	var out strings.Builder
	for i := 0; i < len(markdown); {
		if markdown[i] != '_' {
			out.WriteByte(markdown[i])
			i++
			continue
		}

		end := i
		for end < len(markdown) && markdown[end] == '_' {
			end++
		}
		run := markdown[i:end]

		before, _ := utf8.DecodeLastRuneInString(markdown[:i])
		after, _ := utf8.DecodeRuneInString(markdown[end:])
		if i > 0 && end < len(markdown) && isWordRune(before) && isWordRune(after) && !inMention(i) {
			run = strings.Repeat(token, end-i)
		}
		out.WriteString(run)
		i = end
	}

	return out.String()
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// restoreUnderscores puts the underscores back into every node field the
// renderers read.
func restoreUnderscores(ast *bf.Node, token string) {
	t, u := []byte(token), []byte("_")
	ast.Walk(func(n *bf.Node, entering bool) bf.WalkStatus {
		if !entering {
			return bf.GoToNext
		}
		n.Literal = bytes.ReplaceAll(n.Literal, t, u)
		n.Destination = bytes.ReplaceAll(n.Destination, t, u)
		n.Title = bytes.ReplaceAll(n.Title, t, u)
		n.Info = bytes.ReplaceAll(n.Info, t, u)
		n.HeadingID = strings.ReplaceAll(n.HeadingID, token, "_")
		return bf.GoToNext
	})
}
