package create

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rethab/jira-cli/internal/cmdcommon"
	"github.com/rethab/jira-cli/pkg/jira"
)

func TestCheckBodyFlags(t *testing.T) {
	const (
		exclusive = "--adf-body can't be combined with --body, --template or --body-format"
		needCloud = "--adf-body needs Jira Cloud; Jira Server and Data Center store the description " +
			"as wiki markup, use --body-format wiki"
	)

	tests := []struct {
		name      string
		format    string
		formatSet bool
		adfBody   string
		adfSet    bool
		body      string
		template  string
		local     bool
		wantErr   string
	}{
		{name: "defaults", format: "markdown"},
		{name: "wiki with body", format: "wiki", formatSet: true, body: "h2. Title"},
		{name: "wiki with template", format: "wiki", formatSet: true, template: "task.wiki"},
		{name: "wiki on local", format: "wiki", formatSet: true, body: "h2. Title", local: true},
		{
			name: "invalid format", format: "wik", formatSet: true,
			wantErr: `invalid --body-format "wik" (allowed values: markdown, wiki)`,
		},
		{name: "adf body alone", format: "markdown", adfBody: "doc.json", adfSet: true},
		{name: "adf body from stdin", format: "markdown", adfBody: "-", adfSet: true},
		{name: "adf body with body", format: "markdown", adfBody: "doc.json", adfSet: true, body: "text", wantErr: exclusive},
		{name: "adf body with template", format: "markdown", adfBody: "doc.json", adfSet: true, template: "t.tmpl", wantErr: exclusive},
		{name: "adf body with wiki format", format: "wiki", formatSet: true, adfBody: "doc.json", adfSet: true, wantErr: exclusive},
		{name: "adf body with explicit markdown format", format: "markdown", formatSet: true, adfBody: "doc.json", adfSet: true, wantErr: exclusive},
		{
			name: "adf body with empty path", format: "markdown", adfSet: true,
			wantErr: "--adf-body needs a path, or - for standard input",
		},
		{name: "adf body on local", format: "markdown", adfBody: "doc.json", adfSet: true, local: true, wantErr: needCloud},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkBodyFlags(tc.format, tc.formatSet, tc.adfBody, tc.adfSet, tc.body, tc.template, tc.local)
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tc.wantErr)
		})
	}
}

func TestDescription(t *testing.T) {
	doc := json.RawMessage(`{"type":"doc","version":1,"content":[]}`)

	assert.Equal(t, doc, description("markdown", "", doc))
	assert.Equal(t, doc, description("wiki", "", doc))
	assert.Equal(t, jira.WikiMarkup("h2. Title"), description("wiki", "h2. Title", nil))
	assert.Equal(t, "# Title", description("markdown", "# Title", nil))
}

func TestGetRemainingQuestionsWithADFBody(t *testing.T) {
	cc := &createCmd{
		params: &cmdcommon.CreateParams{
			Summary:        "Summary",
			ParentIssueKey: "TEST-1",
			// Reading this would fail the command: with --adf-body - the template read would eat the document.
			Template: "/nonexistent/template",
		},
		adfDoc: json.RawMessage(`{"type":"doc","version":1,"content":[]}`),
	}

	assert.Empty(t, cc.getRemainingQuestions())
	assert.Empty(t, cc.params.Body)
}

func TestGetRemainingQuestionsWithBody(t *testing.T) {
	cc := &createCmd{
		params: &cmdcommon.CreateParams{
			Summary:        "Summary",
			ParentIssueKey: "TEST-1",
			Body:           "text",
			// Reading this would fail the command, standing in for a pipe that never reaches EOF.
			Template: "/nonexistent/template",
			NoInput:  true,
		},
	}

	assert.Empty(t, cc.getRemainingQuestions())
	assert.Equal(t, "text", cc.params.Body)
}

func TestResolveOutsideWikiCode(t *testing.T) {
	var seen string
	resolve := func(body string) string {
		seen = body
		return strings.ReplaceAll(body, "@[Jane]", "[~accountid:1]")
	}

	body := "hi @[Jane]\n{code:objc}NSArray *a = @[@\"x\"];\n```\n@[Jane]{code}\n@[Jane] {noformat}@[Jane]{noformat}"
	got := resolveOutsideWikiCode(body, resolve)

	assert.Equal(t, "hi [~accountid:1]\n{code:objc}NSArray *a = @[@\"x\"];\n```\n@[Jane]{code}\n"+
		"[~accountid:1] {noformat}@[Jane]{noformat}", got)
	assert.NotContains(t, seen, "NSArray", "code blocks must be hidden from the mention finder")

	assert.Equal(t, "[~accountid:1]", resolveOutsideWikiCode("@[Jane]", resolve))
}
