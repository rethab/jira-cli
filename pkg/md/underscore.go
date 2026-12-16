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
// for a single "_" that opens inside a word.
func protectIntrawordUnderscores(markdown, token string) string {
	if !strings.Contains(markdown, "_") {
		return markdown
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

		// At either end of the input the decoded rune is utf8.RuneError,
		// which is not a word rune.
		before, _ := utf8.DecodeLastRuneInString(markdown[:i])
		after, _ := utf8.DecodeRuneInString(markdown[end:])
		if isWordRune(before) && isWordRune(after) {
			out.WriteString(strings.Repeat(token, end-i))
		} else {
			out.WriteString(markdown[i:end])
		}
		i = end
	}

	return out.String()
}

// isWordRune counts combining marks as part of a word, so that "é" written as
// "e" followed by U+0301 is a letter on both sides of its underscores, as in
// CommonMark.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// restoreUnderscores puts the underscores back into every node field that can
// hold the token.
func restoreUnderscores(ast *bf.Node, token string) {
	t, u := []byte(token), []byte("_")
	// bytes.ReplaceAll copies even when there is nothing to replace.
	restore := func(b []byte) []byte {
		if !bytes.Contains(b, t) {
			return b
		}
		return bytes.ReplaceAll(b, t, u)
	}
	ast.Walk(func(n *bf.Node, entering bool) bf.WalkStatus {
		if !entering {
			return bf.GoToNext
		}
		n.Literal = restore(n.Literal)
		n.Destination = restore(n.Destination)
		n.Title = restore(n.Title)
		n.Info = restore(n.Info)
		n.HeadingID = strings.ReplaceAll(n.HeadingID, token, "_")
		return bf.GoToNext
	})
}
