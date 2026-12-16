package add

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/pflag"

	"github.com/rethab/jira-cli/pkg/jira"
)

// commentVisibility fails on a flag that is passed with an empty value instead of
// falling back to a public comment, e.g. for an unset shell variable.
func commentVisibility(flags *pflag.FlagSet) (*jira.CommentVisibility, error) {
	roleSet, groupSet := flags.Changed("visibility-role"), flags.Changed("visibility-group")

	switch {
	case roleSet && groupSet:
		return nil, errors.New("--visibility-role and --visibility-group can't be combined")
	case roleSet:
		return restriction(flags, "visibility-role", "role", "a project role name")
	case groupSet:
		return restriction(flags, "visibility-group", "group", "a group name")
	}

	return nil, nil
}

func restriction(flags *pflag.FlagSet, flag, typ, what string) (*jira.CommentVisibility, error) {
	value, err := flags.GetString(flag)
	if err != nil {
		return nil, err
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("--%s needs %s", flag, what)
	}
	return &jira.CommentVisibility{Type: typ, Value: value}, nil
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
