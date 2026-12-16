package md

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// An image must not swallow the block separation that follows it: in Jira wiki
// a table or list that doesn't start on its own line is not rendered.
func TestToJiraMDKeepsBlockSeparationAfterImage(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "image alone",
			input:    "![](i.png)\n",
			expected: "!i.png!",
		},
		{
			name:     "image followed by paragraph and table",
			input:    "![](i.png)\n\nsome text\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n",
			expected: "!i.png!\n\nsome text\n\n||a||b||\n|1|2|",
		},
		{
			name:     "image followed by paragraph and list",
			input:    "![](i.png)\n\nsome text\n\n* a\n* b\n",
			expected: "!i.png!\n\nsome text\n\n* a\n* b",
		},
		{
			name:     "image with alt text followed by table",
			input:    "![description](i.png)\n\n| a |\n| --- |\n| 1 |\n",
			expected: "!i.png!\n\n||a||\n|1|",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ToJiraMD(tc.input))
		})
	}
}

// blackfriday ignores NoIntraEmphasis for "__" and "___", and lets a single "_"
// open emphasis inside a word. CommonMark says an underscore run between two
// letters or digits is literal.
func TestToJiraMDKeepsIntrawordUnderscoresLiteral(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "triple in link text",
			input:    "[config___file___v1](https://example.com/config___file___v1)",
			expected: `[config\_\_\_file\_\_\_v1|https://example.com/config___file___v1]`,
		},
		{name: "triple in text", input: "a___b___c", expected: `a\_\_\_b\_\_\_c`},
		{name: "double in text", input: "my__init__.py", expected: `my\_\_init\_\_.py`},
		{
			name:     "single opening inside a word",
			input:    "snake_case_ and foo_bar_ baz",
			expected: `snake\_case\_ and foo\_bar\_ baz`,
		},
		{name: "non-ASCII letters and digits", input: "ö__ä__ü 1__2__3", expected: `ö\_\_ä\_\_ü 1\_\_2\_\_3`},
		{name: "combining mark", input: "e\u0301__xe\u0301__y", expected: "e\u0301\\_\\_xe\u0301\\_\\_y"},
		{
			name:     "table cells",
			input:    "| a__b__c | d |\n| --- | --- |\n| x__y__z | 1 |",
			expected: "||a\\_\\_b\\_\\_c||d||\n|x\\_\\_y\\_\\_z|1|",
		},
		{name: "heading", input: "# head__ing__x", expected: `h1. head\_\_ing\_\_x`},
		{name: "emphasis around an intraword run", input: "__foo__bar__", expected: `*foo\_\_bar*`},
		{name: "em around an intraword run", input: "_foo_bar_", expected: `_foo\_bar_`},
		{
			name:     "guard: real emphasis",
			input:    "__bold__ and ___both___ and _em_",
			expected: "*bold* and *_both_* and _em_",
		},
		{name: "guard: emphasis after a space", input: "foo __bold__ bar", expected: "foo *bold* bar"},
		{name: "guard: leading run is not intraword", input: "__init__.py", expected: "*init*.py"},
		{name: "guard: asterisks are untouched", input: "a**b**c", expected: "a*b*c"},
		{
			name:     "guard: code spans",
			input:    "`a___b___c` and ``x__y__z``",
			expected: `{{a\_\_\_b\_\_\_c}} and {{x\_\_y\_\_z}}`,
		},
		{name: "fenced code has no backslashes", input: "```\nmy__init__.py\n```", expected: "{code}\nmy__init__.py\n{code}"},
		{
			name:     "tilde fence with info string",
			input:    "~~~py__x\nmy__init__.py\n~~~",
			expected: "{code:language=py__x}\nmy__init__.py\n{code}",
		},
		{name: "indented code block", input: "    my__init__.py", expected: "{code}\nmy__init__.py\n{code}"},
		{
			name:     "list continuation indented 4 spaces is text",
			input:    "- item\n\n    my__init__.py continued",
			expected: "* item\n\nmy\\_\\_init\\_\\_.py continued",
		},
		{
			name:     "bare URL with trailing punctuation",
			input:    "https://example.com/a__b__c.",
			expected: `[https://example.com/a\_\_b\_\_c|https://example.com/a__b__c].`,
		},
		{
			name:     "angle autolink",
			input:    "<https://example.com/a__b__c>",
			expected: `[https://example.com/a\_\_b\_\_c|https://example.com/a__b__c]`,
		},
		{
			name:     "image destination",
			input:    "![alt__x__y](https://example.com/i__m__g.png)",
			expected: "!https://example.com/i__m__g.png!",
		},
		{name: "server mention", input: "[~user__name__x] hi a__b__c", expected: `[~user__name__x] hi a\_\_b\_\_c`},
		{
			name:     "cloud mention",
			input:    "[~accountid:5b10a2844c20165700ede21g] a__b",
			expected: `[~accountid:5b10a2844c20165700ede21g] a\_\_b`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ToJiraMD(tc.input))
		})
	}
}

// Plain text doesn't count as output for the renderer's block separation, so
// a heading or list after nothing but plain paragraphs must still start on its
// own line. Otherwise it is glued onto the preceding paragraph line and Jira
// renders it as literal text.
func TestToJiraMDKeepsBlockSeparationAfterPlainText(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "paragraph followed by list",
			input:    "some text\n\n* a\n* b\n",
			expected: "some text\n\n* a\n* b",
		},
		{
			name:     "paragraph followed by heading",
			input:    "some text\n\n### Title\n\nmore text\n",
			expected: "some text\n\nh3. Title\nmore text",
		},
		{
			name:     "paragraphs followed by heading and list",
			input:    "some text\n\nmore text\n\n### Title\n\n- a\n- b\n",
			expected: "some text\n\nmore text\n\nh3. Title\n* a\n* b",
		},
		{
			name:     "paragraph followed by table",
			input:    "some text\n\n| a |\n| --- |\n| 1 |\n",
			expected: "some text\n\n||a||\n|1|",
		},
		{
			name:     "paragraph followed by code block",
			input:    "some text\n\n```\ncode\n```\n",
			expected: "some text\n\n{code}\ncode\n{code}",
		},
		{
			name:     "paragraph followed by horizontal rule",
			input:    "some text\n\n---\n\nmore text\n",
			expected: "some text\n\n\n----\nmore text",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ToJiraMD(tc.input))
		})
	}
}

func TestToJiraMD(t *testing.T) {
	jfm := `# H1
Some _Markdown_ text.

## H2
Foobar.

### H3
Fuga

> quote

- - - -

**strong text**
~~strikethrough text~~
[Example Domain](http://www.example.com/)
![](https://path.to/image.jpg)
![description](https://google.com)

* list1
* list2
* list3

Paragraph

1. number1
2. number2
3. number3

|a  |b  |c  |
|---|---|---|
|1  |2  |3  |
|4  |5  |6  |

{panel:title=My Title}
**Subtitle**

Some text with a title
{panel}

` + "```go" + `
package main

import "fmt"

func main() {
    fmt.Println("hello world")
}` + "```"

	expected := `h1. H1
Some _Markdown_ text.

h2. H2
Foobar.

h3. H3
Fuga

{quote}
quote

{quote}


----
*strong text*
-strikethrough text-
[Example Domain|http://www.example.com/]
!https://path.to/image.jpg!
!https://google.com!

* list1
* list2
* list3

Paragraph

# number1
# number2
# number3

||a||b||c||
|1|2|3|
|4|5|6|

{panel:title=My Title}
*Subtitle*

Some text with a title
{panel}

` + "```go" + `
package main

import "fmt"

func main\(\) {
    fmt.Println\("hello world"\)
}` + "```"

	assert.Equal(t, expected, ToJiraMD(jfm))
}

func TestToJiraMDPreservesMentions(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "plain mention",
			input:    `[~ankit]`,
			expected: "[~ankit]",
		},
		{
			name:     "cloud account mention",
			input:    `[~accountid:5b10a2844c20165700ede21g] hi`,
			expected: "[~accountid:5b10a2844c20165700ede21g] hi",
		},
		{
			name:     "mention with display name containing spaces",
			input:    `[~display name with spaces]`,
			expected: "[~display name with spaces]",
		},
		{
			name:     "mention inline in text",
			input:    `Hey [~ankit], can you take a look?`,
			expected: "Hey [~ankit], can you take a look?",
		},
		{
			name:     "mention inside a list item",
			input:    "- [~ankit] please review\n- [~jane doe] please approve",
			expected: "* [~ankit] please review\n* [~jane doe] please approve",
		},
		{
			name:     "multiple mentions",
			input:    `cc [~ankit] and [~jane]`,
			expected: "cc [~ankit] and [~jane]",
		},
		{
			name:     "more than ten mentions",
			input:    "[~user0] [~user1] [~user2] [~user3] [~user4] [~user5] [~user6] [~user7] [~user8] [~user9] [~user10] [~user11]",
			expected: "[~user0] [~user1] [~user2] [~user3] [~user4] [~user5] [~user6] [~user7] [~user8] [~user9] [~user10] [~user11]",
		},
		{
			name:     "mention in inline code",
			input:    "Use `[~ankit]` here",
			expected: "Use {{[~ankit]}} here",
		},
		{
			name:     "mention in code fence",
			input:    "```\n[~ankit]\n```",
			expected: "{code}\n[~ankit]\n{code}",
		},
		{
			name:     "non-mention brackets stay escaped",
			input:    `a [not a mention] b`,
			expected: "a \\[not a mention\\] b",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ToJiraMD(tc.input))
		})
	}
}

func TestMentionsSurviveTheEditorRoundTrip(t *testing.T) {
	for _, wiki := range []string{
		"Hey [~jdoe], see [the docs|https://example.com].",
		"* [~accountid:5b10a2844c20165700ede21g] please review",
	} {
		assert.Equal(t, wiki, ToJiraMD(FromJiraMD(wiki)))
	}
}

func TestFromJiraMDUnescapesWikiEscapes(t *testing.T) {
	assert.Equal(t,
		"re-reviewed enterprise rename fix in migration",
		FromJiraMD(`re\-reviewed enterprise rename fix in migration`),
	)
}

// Editing converts the stored wiki markup to markdown for the editor and back
// on submit. The wiki written the second time must equal the first, otherwise
// every edit would add backslashes or drop characters.
func TestJiraMDEditRoundTripIsStable(t *testing.T) {
	inputs := []string{
		"re-reviewed enterprise rename fix in migration",
		"snake_case_name and __init__ and _private_",
		"2 * 3 = 6 and 2*3",
		`\*not bold\* and \_not italic\_`,
		"[JIRA-1] done and [JIRA-1]: done",
		`\[text\](not a link)`,
		`\- not a list`,
		`\+ not a list`,
		"1 + 1, c++, x^2, (parenthetical), hello!, what?",
		`\~\~not struck\~\~ and a ~tilde`,
		"a|b",
		"- a real list\n- re-review",
		"`code-with-dash` and *emphasis-with-dash*",
		"```\ncode-block\n```",
		"my__init__.py",
		"a___b___c",
		"[config___file___v1](https://example.com/config___file___v1)",
	}

	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			first := ToJiraMD(in)
			second := ToJiraMD(FromJiraMD(first))

			assert.Equal(t, first, second)
		})
	}
}

func TestFromJiraMDKeepsMeaningOfEscapedMarkdown(t *testing.T) {
	// Each wiki text below holds literal characters, so the markdown must not
	// parse them as markup: converting it back to wiki must not produce any.
	inputs := []string{
		`\*not bold\*`,
		`\_not italic\_`,
		`\- not a list`,
		`\[text\]\(not a link\)`,
	}

	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			assert.Equal(t, in, ToJiraMD(FromJiraMD(in)))
		})
	}
}

func TestToJiraMDUnderline(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "u tag", input: "a <u>text</u> b", expected: "a +text+ b"},
		{name: "ins tag", input: "a <ins>text</ins> b", expected: "a +text+ b"},
		{name: "upper case", input: "a <U>text</U> and <INS>more</INS>", expected: "a +text+ and +more+"},
		{name: "inside strong", input: "**<u>both</u>**", expected: "*+both+*"},
		{name: "around strong", input: "<u>**both**</u>", expected: "+*both*+"},
		{name: "around link", input: "<u>[link](https://example.com)</u>", expected: "+[link|https://example.com]+"},
		{name: "heading", input: "# <u>Title</u>", expected: "h1. +Title+"},
		{name: "list item", input: "- <u>item</u>", expected: "* +item+"},
		{name: "table cell", input: "| h |\n|---|\n| <u>c</u> |", expected: "||h||\n|+c+|"},
		{name: "plus inside stays escaped", input: "<u>text with 1 + 2</u>", expected: "+text with 1 \\+ 2+"},
		{name: "code span", input: "`<u>code</u>`", expected: "{{<u>code</u>}}"},
		{name: "code block", input: "```\n<u>x</u>\n```", expected: "{code}\n<u>x</u>\n{code}"},
		{name: "escaped tags", input: "\\<u>x\\</u>", expected: "<u>x</u>"},
		{name: "unpaired", input: "a <u>open only", expected: "a open only"},
		{name: "mismatched names", input: "a <u>x</ins> b", expected: "a x b"},
		{name: "across paragraphs", input: "<u>a\n\nb</u>", expected: "a\n\nb"},
		{name: "empty pair", input: "<u></u>", expected: ""},
		{name: "attributes are not recognized", input: "a <u class=\"x\">text</u> b", expected: "a text b"},
		{name: "bare wiki syntax stays escaped", input: "+text+", expected: "\\+text\\+"},
		{
			name:     "mention",
			input:    "[~accountid:000000:00000000-0000-0000-0000-000000000000] <u>x</u>",
			expected: "[~accountid:000000:00000000-0000-0000-0000-000000000000] +x+",
		},
		{name: "block separation", input: "<u>x</u>\n\n# H", expected: "+x+\n\nh1. H"},
		{name: "block separation before list", input: "<u>x</u>\n\n- a", expected: "+x+\n\n* a"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ToJiraMD(tc.input))
		})
	}
}
