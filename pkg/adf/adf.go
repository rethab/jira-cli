package adf

import (
	"slices"
	"strings"
)

// NodeType is an Atlassian document node type.
type NodeType string

// Node types.
const (
	NodeTypeParent  = NodeType("parent")
	NodeTypeChild   = NodeType("child")
	NodeTypeUnknown = NodeType("unknown")

	NodeBlockquote  = NodeType("blockquote")
	NodeBulletList  = NodeType("bulletList")
	NodeCodeBlock   = NodeType("codeBlock")
	NodeHeading     = NodeType("heading")
	NodeOrderedList = NodeType("orderedList")
	NodePanel       = NodeType("panel")
	NodeRule        = NodeType("rule")
	NodeParagraph   = NodeType("paragraph")
	NodeTable       = NodeType("table")
	NodeMedia       = NodeType("media")
	NodeMediaSingle = NodeType("mediaSingle")
	NodeMediaGroup  = NodeType("mediaGroup")
	NodeMediaInline = NodeType("mediaInline")

	ChildNodeText        = NodeType("text")
	ChildNodeListItem    = NodeType("listItem")
	ChildNodeTableRow    = NodeType("tableRow")
	ChildNodeTableHeader = NodeType("tableHeader")
	ChildNodeTableCell   = NodeType("tableCell")

	InlineNodeCard      = NodeType("inlineCard")
	InlineNodeEmoji     = NodeType("emoji")
	InlineNodeMention   = NodeType("mention")
	InlineNodeHardBreak = NodeType("hardBreak")

	MarkEm     = NodeType("em")
	MarkLink   = NodeType("link")
	MarkCode   = NodeType("code")
	MarkStrike = NodeType("strike")
	MarkStrong = NodeType("strong")

	MarkUnderline = NodeType("underline")
)

// TagOpener is a tag opener.
type TagOpener interface {
	Open(c Connector, depth int) string
}

// TagCloser is a tag closer.
type TagCloser interface {
	Close(Connector) string
}

// TextSanitizer escapes the text of a node for the target format. A
// TagOpenerCloser that doesn't implement it gets the default escaping.
type TextSanitizer interface {
	Sanitize(string) string
}

// TagOpenerCloser wraps tag opener and closer.
type TagOpenerCloser interface {
	TagOpener
	TagCloser
}

// Connector is a connector interface.
type Connector interface {
	GetType() NodeType
	GetAttributes() any
}

// ADF is an Atlassian document format object.
type ADF struct {
	Version int     `json:"version"`
	DocType string  `json:"type"`
	Content []*Node `json:"content"`
}

// ReplaceAll replaces all occurrences of an old string
// in a text node with a new one.
func (a *ADF) ReplaceAll(old, new string) {
	_ = a.ReplaceText(old, new)
}

// ReplaceText replaces every occurrence of old with new inside the text nodes
// of the document, at any depth, and returns how many it replaced. Formatted
// text is stored as separate text nodes, so a match never spans two of them.
// Marks, attributes and all other nodes are left alone. Jira rejects a text
// node without text, so a node that the replacement empties is removed.
func (a *ADF) ReplaceText(old, new string) int {
	if a == nil || old == "" {
		return 0
	}
	count := 0
	a.Content = replaceInNodes(a.Content, old, new, &count)
	return count
}

func replaceInNodes(nodes []*Node, old, new string, count *int) []*Node {
	if len(nodes) == 0 {
		return nodes
	}
	kept := nodes[:0]
	for _, n := range nodes {
		if n.NodeType == ChildNodeText {
			if c := strings.Count(n.Text, old); c > 0 {
				*count += c
				n.Text = strings.ReplaceAll(n.Text, old, new)
				if n.Text == "" {
					continue
				}
			}
		} else {
			n.Content = replaceInNodes(n.Content, old, new, count)
		}
		kept = append(kept, n)
	}
	// Stale pointers past the new length would keep removed nodes alive.
	clear(nodes[len(kept):])
	return kept
}

// HasMedia reports whether the document embeds any media (inline images or
// attachments) at any depth.
func (a *ADF) HasMedia() bool {
	if a == nil {
		return false
	}
	return slices.ContainsFunc(a.Content, (*Node).hasMedia)
}

func (n *Node) hasMedia() bool {
	if n == nil {
		return false
	}
	switch n.NodeType {
	case NodeMedia, NodeMediaSingle, NodeMediaGroup, NodeMediaInline:
		return true
	}
	return slices.ContainsFunc(n.Content, (*Node).hasMedia)
}

// MediaIDs returns the ids of the uploaded files embedded as media or inline media
// at any depth, in document order. External media has a url and no id.
func (a *ADF) MediaIDs() []string {
	if a == nil {
		return nil
	}
	var ids []string
	for _, n := range a.Content {
		ids = n.appendMediaIDs(ids)
	}
	return ids
}

func (n *Node) appendMediaIDs(ids []string) []string {
	if n == nil {
		return ids
	}
	if n.NodeType == NodeMedia || n.NodeType == NodeMediaInline {
		if attrs, ok := n.Attributes.(map[string]any); ok {
			if id, ok := attrs["id"].(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
	}
	for _, c := range n.Content {
		ids = c.appendMediaIDs(ids)
	}
	return ids
}

// Node is an ADF content node.
type Node struct {
	NodeType   NodeType `json:"type"`
	Content    []*Node  `json:"content,omitempty"`
	Attributes any      `json:"attrs,omitempty"`
	NodeValue
}

// GetType gets node type.
func (n Node) GetType() NodeType { return n.NodeType }

// GetAttributes gets node attributes.
func (n Node) GetAttributes() any { return n.Attributes }

// NodeValue is an actual ADF node content.
type NodeValue struct {
	Text  string     `json:"text,omitempty"`
	Marks []MarkNode `json:"marks,omitempty"`
}

// MarkNode is a mark node type.
type MarkNode struct {
	MarkType   NodeType `json:"type,omitempty"`
	Attributes any      `json:"attrs,omitempty"`
}

// GetType gets node type.
func (n MarkNode) GetType() NodeType { return n.MarkType }

// GetAttributes gets node attributes.
func (n MarkNode) GetAttributes() any { return n.Attributes }

// ParentNodes returns supported ADF parent nodes.
func ParentNodes() []NodeType {
	return []NodeType{
		NodeBlockquote,
		NodeBulletList,
		NodeCodeBlock,
		NodeHeading,
		NodeOrderedList,
		NodePanel,
		NodeParagraph,
		NodeTable,
		NodeMedia,
	}
}

// ChildNodes returns supported ADF child nodes.
func ChildNodes() []NodeType {
	return []NodeType{
		ChildNodeText,
		ChildNodeListItem,
		ChildNodeTableRow,
		ChildNodeTableHeader,
		ChildNodeTableCell,
	}
}

// IsParentNode checks if the node is a parent node.
func IsParentNode(identifier NodeType) bool {
	return slices.Contains(ParentNodes(), identifier)
}

// IsChildNode checks if the node is a child node.
func IsChildNode(identifier NodeType) bool {
	return slices.Contains(ChildNodes(), identifier)
}

// GetADFNodeType returns the type of ADF node.
func GetADFNodeType(identifier NodeType) NodeType {
	if IsParentNode(identifier) {
		return NodeTypeParent
	}
	if IsChildNode(identifier) {
		return NodeTypeChild
	}
	return NodeTypeUnknown
}

// Translator transforms ADF to a new format.
type Translator struct {
	doc *ADF
	tsl TagOpenerCloser
	buf *strings.Builder
}

// NewTranslator constructs an ADF translator.
func NewTranslator(adf *ADF, tr TagOpenerCloser) *Translator {
	return &Translator{
		doc: adf,
		tsl: tr,
		buf: new(strings.Builder),
	}
}

// Translate translates ADF to a new format.
func (a *Translator) Translate() string {
	a.walk()
	return a.buf.String()
}

func (a *Translator) walk() {
	if a.doc == nil || len(a.doc.Content) == 0 {
		return
	}
	for _, parent := range a.doc.Content {
		a.visit(parent, 0)
	}
}

func (a *Translator) visit(n *Node, depth int) {
	a.buf.WriteString(a.tsl.Open(n, depth))

	for _, child := range n.Content {
		a.visit(child, depth+1)
	}

	if GetADFNodeType(n.NodeType) == NodeTypeChild {
		var tag strings.Builder

		opened := make([]MarkNode, 0, len(n.Marks))
		if n.NodeType == ChildNodeText {
			for _, m := range n.Marks {
				opened = append(opened, m)
				tag.WriteString(a.tsl.Open(m, depth))
			}
		}

		tag.WriteString(a.sanitize(n.Text))

		// Close tags in reverse order.
		for _, m := range slices.Backward(opened) {
			tag.WriteString(a.tsl.Close(m))
		}

		a.buf.WriteString(tag.String())
	}

	a.buf.WriteString(a.tsl.Close(n))
}

func (a *Translator) sanitize(s string) string {
	if ts, ok := a.tsl.(TextSanitizer); ok {
		return ts.Sanitize(s)
	}
	return sanitize(s)
}

func sanitize(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "\n")
	s = strings.ReplaceAll(s, "<", "❬")
	s = strings.ReplaceAll(s, ">", "❭")
	return s
}

// Append adds the content of doc to the end of a, merging a leading list of doc
// into a trailing list of a of the same type. Existing nodes are not modified
// other than gaining list items. A nil a yields doc.
func (a *ADF) Append(doc *ADF) *ADF {
	if a == nil {
		return doc
	}
	if doc == nil || len(doc.Content) == 0 {
		return a
	}

	out := &ADF{Version: a.Version, DocType: a.DocType, Content: slices.Clone(a.Content)}
	added := doc.Content

	// Only the very last node is considered, so that a list is never pulled
	// across other content the author placed after it.
	if last := len(out.Content) - 1; last >= 0 {
		tail, head := out.Content[last], added[0]
		if isList(tail) && tail.NodeType == head.NodeType {
			merged := *tail
			merged.Content = append(slices.Clone(tail.Content), head.Content...)
			out.Content[last] = &merged
			added = added[1:]
		}
	}

	out.Content = append(out.Content, added...)

	return out
}

// Prepend adds the content of doc before the content of a, merging a trailing
// list of doc into a leading list of a of the same type. Existing nodes are not
// modified other than gaining list items, and the merged list keeps a's attrs.
// A nil a yields doc.
func (a *ADF) Prepend(doc *ADF) *ADF {
	if a == nil {
		return doc
	}
	if doc == nil || len(doc.Content) == 0 {
		return a
	}

	out := &ADF{Version: a.Version, DocType: a.DocType, Content: slices.Clone(a.Content)}
	added := doc.Content

	// Only the first node is considered, so that a list is never pulled
	// across other content the author placed before it.
	if len(out.Content) > 0 {
		head, tail := out.Content[0], added[len(added)-1]
		if isList(head) && head.NodeType == tail.NodeType {
			merged := *head
			merged.Content = append(slices.Clone(tail.Content), head.Content...)
			out.Content[0] = &merged
			added = added[:len(added)-1]
		}
	}

	out.Content = append(slices.Clone(added), out.Content...)

	return out
}

func isList(n *Node) bool {
	return n != nil && (n.NodeType == NodeBulletList || n.NodeType == NodeOrderedList)
}
