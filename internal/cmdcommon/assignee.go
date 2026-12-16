package cmdcommon

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/viper"

	"github.com/rethab/jira-cli/api"
	"github.com/rethab/jira-cli/internal/mention"
	"github.com/rethab/jira-cli/pkg/jira"
)

// assigneeSearchLimit is high enough that a name shared by a few users is still seen as ambiguous.
const assigneeSearchLimit = 100

// resolveUser returns the one user input names. local is true on Server/Data Center. A nil
// pick makes an ambiguous name an error.
//
// Unlike a mention, a single search result is accepted even when it only matches
// the input partly. Cloud hides most email addresses, so `$(jira me)` can't be
// confirmed by an exact match, and callers have always relied on it working.
func resolveUser(input string, local bool, lookup mention.Lookup, pick mention.Pick) (*jira.User, error) {
	if len(input) >= len(mention.AccountIDPrefix) && strings.EqualFold(input[:len(mention.AccountIDPrefix)], mention.AccountIDPrefix) {
		if local {
			return nil, errors.New("accountid: works on Jira Cloud only; pass the username instead")
		}
		id := input[len(mention.AccountIDPrefix):]
		if id == "" {
			return nil, errors.New("accountid: needs an account id")
		}
		return &jira.User{AccountID: id}, nil
	}

	found, err := lookup(input)
	if err != nil {
		return nil, fmt.Errorf("looking up user %q: %w", input, err)
	}

	one, candidates := mention.Match(input, found)

	switch {
	case one != nil:
		return one, nil
	case len(candidates) == 1:
		return candidates[0], nil
	case pick == nil && len(candidates) == 0:
		return nil, fmt.Errorf("no assignable user found for %q", input)
	case pick == nil:
		handle := func(u *jira.User) string { return mention.Handle(u, local) }
		return nil, fmt.Errorf("%q matches more than one user, pass one of:\n%s", input, mention.Describe(candidates, handle))
	}

	u, err := pick(input, candidates)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, fmt.Errorf("no user chosen for %q", input)
	}
	return u, nil
}

// AssignableUsers looks up the users who can be assigned to the issue, or to an issue of the
// project when issueKey is empty.
func AssignableUsers(client *jira.Client, project, issueKey string) mention.Lookup {
	return func(query string) ([]*jira.User, error) {
		return api.ProxyUserSearch(client, &jira.UserSearchOptions{
			Query:      query,
			Project:    project,
			IssueKey:   issueKey,
			MaxResults: assigneeSearchLimit,
		})
	}
}

// FindUser resolves input among the AssignableUsers. It also takes accountid:ID on Cloud, which
// is used as is. A single search result is accepted even if it matches input only partly.
func FindUser(client *jira.Client, project, issueKey, input string, pick mention.Pick) (*jira.User, error) {
	local := viper.GetString("installation") == jira.InstallationTypeLocal
	return resolveUser(input, local, AssignableUsers(client, project, issueKey), pick)
}

// AssignUser assigns the issue to the one user input names, and fails rather than guess when
// the name is ambiguous.
func AssignUser(client *jira.Client, project, key, input string) error {
	user, err := FindUser(client, project, key, input, nil)
	if err != nil {
		return fmt.Errorf("unable to find assignee: %w", err)
	}
	if err = api.ProxyAssignIssue(client, key, user, ""); err != nil {
		return fmt.Errorf("unable to set assignee: %w", err)
	}
	return nil
}

// DistinctLabels labels users for a prompt and appends id(u) to the labels that would appear
// twice, since the prompt answers with the first of identical lines.
func DistinctLabels(users []*jira.User, label, id func(*jira.User) string) []string {
	labels := make([]string, 0, len(users))
	seen := make(map[string]int)
	for _, u := range users {
		l := label(u)
		labels = append(labels, l)
		seen[l]++
	}
	for i, u := range users {
		if seen[labels[i]] > 1 {
			labels[i] += " (" + id(u) + ")"
		}
	}
	return labels
}
