package md

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"

	cf "github.com/kentaro-m/blackfriday-confluence"
	bf "github.com/russross/blackfriday/v2"

	"github.com/rethab/jira-cli/pkg/md/jirawiki"
)

// mentionPattern matches Jira user mentions, e.g. [~username] on Server/Data Center
// or [~accountid:5b10a2844c20165700ede21g] on Cloud.
var mentionPattern = regexp.MustCompile(`\[~[^\[\]\n]+\]`)

// nonceSize is the number of random bytes used to build a mention placeholder nonce.
const nonceSize = 8

// Option customizes ToJiraMD.
type Option func(*options)

type options struct {
	issueURL *regexp.Regexp
}

// WithSmartLinks renders bare URLs of issues on the given Jira server
// (<server>/browse/<KEY>) as smart links. Only Jira Cloud understands them,
// so callers must not pass this option for Server/Data Center.
func WithSmartLinks(server string) Option {
	server = strings.TrimRight(server, "/")
	if server == "" {
		return func(*options) {}
	}
	// Compiled here rather than in the closure so that a caller holding on to
	// the option doesn't recompile it on every conversion.
	issueURL := regexp.MustCompile(`^(?i:` + regexp.QuoteMeta(server) + `)/browse/[A-Z][A-Z0-9_]*-[0-9]+$`)
	return func(o *options) {
		o.issueURL = issueURL
	}
}

// ToJiraMD translates CommonMark to Jira flavored markdown.
func ToJiraMD(md string, opts ...Option) string {
	if md == "" {
		return md
	}

	var o options
	for _, opt := range opts {
		opt(&o)
	}

	// blackfriday-confluence's escaper backslash-escapes `[`, `~` and `]`,
	// which mangles a Jira mention like "[~displayname]" into
	// "\[\~displayname\]" and stops it from pinging the user. parse swaps
	// mentions out for placeholders that survive the render untouched, and
	// they are restored afterwards. Smart links are restored the same way,
	// because the renderer would escape the "-" in the issue key inside the
	// link text.
	ast, nonce, restore := parse(md)

	underlines := underlineSpans(ast)

	renderer := &cf.Renderer{Flags: cf.IgnoreMacroEscaping}

	// The renderer only ends a block with a newline if it has recorded
	// earlier output, but it writes text without recording it. After nothing
	// but plain text it therefore drops the newline, gluing the next heading,
	// list or table onto the paragraph. Rendering this emphasis marker into
	// io.Discard after each text node records output without writing any.
	outputMarker := bf.NewNode(bf.Emph)

	var buf bytes.Buffer

	// Verbatim text is rendered as a placeholder because the renderer would
	// escape it, and the marker keeps the block separation intact.
	emitVerbatim := func(s string) {
		restore = append(restore, s)
		text := bf.NewNode(bf.Text)
		text.Literal = []byte(placeholder(nonce, len(restore)-1))
		renderer.RenderNode(&buf, text, true)
		renderer.RenderNode(io.Discard, outputMarker, true)
	}

	ast.Walk(func(node *bf.Node, entering bool) bf.WalkStatus {
		// Jira wiki image syntax (!url!) has no place for alt text, so the
		// image node's children (the alt text) must be skipped, otherwise
		// they get concatenated into the same !...! markers by the renderer.
		// SkipChildren also suppresses the walker's "leaving" visit for this
		// node, so both markers are emitted up front while entering. They go
		// through RenderNode rather than the buffer directly because the
		// renderer tracks how much it last wrote to decide whether a
		// following block needs a leading newline; writing behind its back
		// leaves that stale and glues the next table or list onto this line.
		if node.Type == bf.Image {
			if entering {
				renderer.RenderNode(&buf, node, true)
				renderer.RenderNode(&buf, node, false)
			}
			return bf.SkipChildren
		}
		if node.Type == bf.Link && o.issueURL != nil && isBareLink(node) && o.issueURL.Match(node.Destination) {
			if entering {
				url := string(node.Destination)
				emitVerbatim("[" + url + "|" + url + "|smart-link]")
			}
			return bf.SkipChildren
		}
		if _, ok := underlines[node]; ok && node.Type == bf.HTMLSpan {
			emitVerbatim("+")
			return bf.GoToNext
		}
		status := renderer.RenderNode(&buf, node, entering)
		if node.Type == bf.Text && len(node.Literal) > 0 {
			renderer.RenderNode(io.Discard, outputMarker, true)
		}
		return status
	})

	out := buf.String()
	for i, original := range restore {
		out = strings.ReplaceAll(out, placeholder(nonce, i), original)
	}

	// The renderer ends every block with blank lines, which Jira would store
	// verbatim at the end of each description, comment and worklog.
	return strings.TrimRight(out, "\n")
}

// parse parses markdown with each Jira mention swapped for
// placeholder(nonce, i), where mentions[i] is the original mention.
//
// blackfriday ignores NoIntraEmphasis for "__" and "___", so underscores
// inside a word are swapped out too, and put back in the tree after parsing.
// That happens before mentions are swapped, so that neighbours are judged on
// what the user wrote rather than on a placeholder.
func parse(markdown string) (ast *bf.Node, nonce string, mentions []string) {
	token := placeholderNonce()
	markdown = protectIntrawordUnderscores(markdown, token)

	nonce = placeholderNonce()
	protected := mentionPattern.ReplaceAllStringFunc(markdown, func(mention string) string {
		mentions = append(mentions, strings.ReplaceAll(mention, token, "_"))
		return placeholder(nonce, len(mentions)-1)
	})

	ast = bf.New(bf.WithExtensions(bf.CommonExtensions)).Parse([]byte(protected))
	splitTrailingPunctuation(ast, []byte(protected))
	restoreUnderscores(ast, token)
	return ast, nonce, mentions
}

// placeholderNonce returns a random token used to make mention placeholders
// practically impossible to collide with real input text.
func placeholderNonce() string {
	b := make([]byte, nonceSize)
	// Since Go 1.24, crypto/rand.Read never returns an error: it panics on
	// unrecoverable OS failure instead.
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

// placeholder returns a marker that is unlikely to appear in real markdown
// and contains no characters that the confluence renderer would escape. The
// nonce also terminates the marker so that no placeholder is a prefix of
// another: otherwise restoring "<nonce>1" would corrupt "<nonce>10".
func placeholder(nonce string, i int) string {
	return fmt.Sprintf("%s%d%s", nonce, i, nonce)
}

// FromJiraMD translates Jira flavored markdown to CommonMark.
func FromJiraMD(jfm string) string {
	return jirawiki.Parse(jfm)
}
