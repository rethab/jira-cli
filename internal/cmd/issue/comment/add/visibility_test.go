package add

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestCommentVisibility(t *testing.T) {
	tests := []struct {
		name    string
		flags   map[string]string
		want    *jira.CommentVisibility
		wantErr string
	}{
		{name: "nothing set"},
		{
			name:  "role",
			flags: map[string]string{"visibility-role": "Developers"},
			want:  &jira.CommentVisibility{Type: "role", Value: "Developers"},
		},
		{
			name:  "group",
			flags: map[string]string{"visibility-group": "jira-administrators"},
			want:  &jira.CommentVisibility{Type: "group", Value: "jira-administrators"},
		},
		{
			name:  "value is trimmed",
			flags: map[string]string{"visibility-role": "  Developers "},
			want:  &jira.CommentVisibility{Type: "role", Value: "Developers"},
		},
		{
			name:    "role set but empty",
			flags:   map[string]string{"visibility-role": ""},
			wantErr: "--visibility-role needs a project role name",
		},
		{
			name:    "group set but blank",
			flags:   map[string]string{"visibility-group": "   "},
			wantErr: "--visibility-group needs a group name",
		},
		{
			name:    "both set",
			flags:   map[string]string{"visibility-role": "Developers", "visibility-group": "jira-administrators"},
			wantErr: "--visibility-role and --visibility-group can't be combined",
		},
		{
			name:    "both set, one empty",
			flags:   map[string]string{"visibility-role": "Developers", "visibility-group": ""},
			wantErr: "--visibility-role and --visibility-group can't be combined",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flags := NewCmdCommentAdd().Flags()
			for name, value := range tt.flags {
				assert.NoError(t, flags.Set(name, value))
			}

			got, err := commentVisibility(flags)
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
