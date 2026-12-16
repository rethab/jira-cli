package assign

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rethab/jira-cli/pkg/jira"
)

func labels(options []option) []string {
	out := make([]string, 0, len(options))
	for _, o := range options {
		out = append(out, o.label)
	}
	return out
}

func TestBuildOptionsDisambiguatesDuplicateLabels(t *testing.T) {
	first := &jira.User{AccountID: "5b10ac8d82e05b22cc7d4ef5", DisplayName: "Jane Doe", Active: true}
	second := &jira.User{AccountID: "5b10a2844c20165700ede21g", DisplayName: "Jane Doe", Active: true}
	other := &jira.User{AccountID: "5b10a2844c20165700ede22h", DisplayName: "Joe Roe", Active: true}
	gone := &jira.User{AccountID: "5b10a2844c20165700ede23i", DisplayName: "Jim Gone", Active: false}

	options := buildOptions([]*jira.User{first, second, other, gone}, false, true)

	assert.Equal(t, []string{
		optionSearch,
		"Jane Doe (accountid:5b10ac8d82e05b22cc7d4ef5)",
		"Jane Doe (accountid:5b10a2844c20165700ede21g)",
		"Joe Roe",
		lineBreak,
		optionDefault,
		optionNone,
		optionCancel,
	}, labels(options))

	// The answer is an index, so choosing the second Jane must not assign the first.
	assert.Same(t, second, options[2].user)
	assert.Same(t, other, options[3].user)
}

func TestBuildOptionsOrder(t *testing.T) {
	user := &jira.User{AccountID: "5b10ac8d82e05b22cc7d4ef5", DisplayName: "Jane Doe", Active: true}

	t.Run("users first after a search", func(t *testing.T) {
		got := labels(buildOptions([]*jira.User{user}, false, true))
		assert.Equal(t, []string{optionSearch, "Jane Doe", lineBreak, optionDefault, optionNone, optionCancel}, got)
	})

	t.Run("actions first otherwise", func(t *testing.T) {
		got := labels(buildOptions([]*jira.User{user}, false, false))
		assert.Equal(t, []string{optionSearch, optionDefault, optionNone, optionCancel, lineBreak, "Jane Doe"}, got)
	})

	t.Run("username is shown on server", func(t *testing.T) {
		local := &jira.User{Name: "jdoe", DisplayName: "Jane Doe", Active: true}
		got := labels(buildOptions([]*jira.User{local}, true, true))
		assert.Equal(t, "Jane Doe (jdoe)", got[1])
	})
}

func TestBuildOptionsActions(t *testing.T) {
	options := buildOptions(nil, false, false)

	require.Len(t, options, 5)
	assert.Equal(t, optionSearch, options[0].action)
	assert.Equal(t, optionDefault, options[1].action)
	assert.Equal(t, optionNone, options[2].action)
	assert.Equal(t, optionCancel, options[3].action)
	assert.Empty(t, options[4].action, "the separator is not a choice")
	assert.Nil(t, options[4].user)
}

func TestCheckArgs(t *testing.T) {
	tests := []struct {
		name           string
		key, user      string
		nonInteractive bool
		wantErr        bool
	}{
		{name: "both given", key: "TEST-1", user: "Jane Doe", nonInteractive: true},
		{name: "interactive may prompt for both"},
		{name: "no input without key", user: "Jane Doe", nonInteractive: true, wantErr: true},
		{name: "no input without assignee", key: "TEST-1", nonInteractive: true, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkArgs(&assignParams{key: tc.key, user: tc.user}, tc.nonInteractive)
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "ISSUE-KEY")
				assert.Contains(t, err.Error(), "ASSIGNEE")
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestDisplayName(t *testing.T) {
	assert.Equal(t, "Jane Doe", displayName(&jira.User{AccountID: "5b10ac8d82e05b22cc7d4ef5", DisplayName: "Jane Doe", Name: "jdoe"}))
	assert.Equal(t, "jdoe", displayName(&jira.User{Name: "jdoe"}))
	assert.Equal(t, "5b10ac8d82e05b22cc7d4ef5", displayName(&jira.User{AccountID: "5b10ac8d82e05b22cc7d4ef5"}))
}
