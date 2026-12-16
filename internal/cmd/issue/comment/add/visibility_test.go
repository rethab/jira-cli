package add

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestVisibilityFlags(t *testing.T) {
	tests := []struct {
		name    string
		in      visibilityFlags
		want    *jira.CommentVisibility
		wantErr string
	}{
		{name: "nothing set"},
		{
			name: "role",
			in:   visibilityFlags{role: "Developers", roleSet: true},
			want: &jira.CommentVisibility{Type: "role", Value: "Developers"},
		},
		{
			name: "group",
			in:   visibilityFlags{group: "jira-administrators", groupSet: true},
			want: &jira.CommentVisibility{Type: "group", Value: "jira-administrators"},
		},
		{
			name: "value is trimmed",
			in:   visibilityFlags{role: "  Developers ", roleSet: true},
			want: &jira.CommentVisibility{Type: "role", Value: "Developers"},
		},
		{
			name:    "role set but empty",
			in:      visibilityFlags{roleSet: true},
			wantErr: "--visibility-role needs a project role name",
		},
		{
			name:    "group set but blank",
			in:      visibilityFlags{group: "   ", groupSet: true},
			wantErr: "--visibility-group needs a group name",
		},
		{
			name:    "both set",
			in:      visibilityFlags{role: "Developers", roleSet: true, group: "jira-administrators", groupSet: true},
			wantErr: "--visibility-role and --visibility-group can't be combined",
		},
		{
			name:    "both set, one empty",
			in:      visibilityFlags{role: "Developers", roleSet: true, groupSet: true},
			wantErr: "--visibility-role and --visibility-group can't be combined",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.in.visibility()
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReplyVisibility(t *testing.T) {
	original := &jira.CommentVisibility{Type: "role", Value: "Administrators", Identifier: "10002"}
	explicit := &jira.CommentVisibility{Type: "group", Value: "jira-administrators"}
	sameAsOriginal := &jira.CommentVisibility{Type: "role", Value: "Administrators"}

	tests := []struct {
		name         string
		explicit     *jira.CommentVisibility
		original     *jira.CommentVisibility
		want         *jira.CommentVisibility
		wantWarnings string
	}{
		{name: "neither"},
		{
			name:         "inherits the original",
			original:     original,
			want:         original,
			wantWarnings: `Comment 10042 is restricted to role "Administrators", so the reply is too`,
		},
		{name: "explicit only", explicit: explicit, want: explicit},
		{name: "same as the original", explicit: sameAsOriginal, original: original, want: sameAsOriginal},
		{
			name:         "explicit differs from the original",
			explicit:     explicit,
			original:     original,
			want:         explicit,
			wantWarnings: `Comment 10042 is restricted to role "Administrators"; the reply is restricted to group "jira-administrators" as asked`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, warning := replyVisibility("10042", tt.explicit, tt.original)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantWarnings, warning)
		})
	}
}

func TestVisibilityFlagsRegistered(t *testing.T) {
	cmd := NewCmdCommentAdd()

	assert.NotNil(t, cmd.Flags().Lookup("visibility-role"))
	assert.NotNil(t, cmd.Flags().Lookup("visibility-group"))
}
