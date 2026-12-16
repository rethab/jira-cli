package add

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rethab/jira-cli/pkg/jira"
)

// visibilityFlags carries whether each flag was passed, because an empty value must
// fail instead of falling back to a public comment, e.g. for an unset shell variable.
type visibilityFlags struct {
	role, group       string
	roleSet, groupSet bool
}

func (f visibilityFlags) visibility() (*jira.CommentVisibility, error) {
	if f.roleSet && f.groupSet {
		return nil, errors.New("--visibility-role and --visibility-group can't be combined")
	}

	switch {
	case f.roleSet:
		role := strings.TrimSpace(f.role)
		if role == "" {
			return nil, errors.New("--visibility-role needs a project role name")
		}
		return &jira.CommentVisibility{Type: "role", Value: role}, nil
	case f.groupSet:
		group := strings.TrimSpace(f.group)
		if group == "" {
			return nil, errors.New("--visibility-group needs a group name")
		}
		return &jira.CommentVisibility{Type: "group", Value: group}, nil
	}

	return nil, nil
}

// replyVisibility returns the visibility of a reply to the comment with the given id and
// a warning to show, if any. An explicit visibility wins over the one of the original: it
// is deliberate, while inheriting only exists to stop an accidentally public reply.
func replyVisibility(id string, explicit, original *jira.CommentVisibility) (*jira.CommentVisibility, string) {
	if original == nil {
		return explicit, ""
	}
	if explicit == nil {
		return original, fmt.Sprintf("Comment %s is restricted to %s %q, so the reply is too",
			id, original.Type, original.Value)
	}
	if explicit.Type == original.Type && explicit.Value == original.Value {
		return explicit, ""
	}
	return explicit, fmt.Sprintf("Comment %s is restricted to %s %q; the reply is restricted to %s %q as asked",
		id, original.Type, original.Value, explicit.Type, explicit.Value)
}
