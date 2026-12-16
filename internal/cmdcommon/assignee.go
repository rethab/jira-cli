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

// AccountIDPrefix marks an assignee given by Cloud account id, like a [~accountid:...] mention.
const AccountIDPrefix = "accountid:"

// assigneeSearchLimit is high enough that a name shared by a few users is still seen as ambiguous.
const assigneeSearchLimit = 100

// UserLookup returns the users that match query.
type UserLookup func(query string) ([]*jira.User, error)

// UserPick chooses one of several candidates. A nil UserPick makes an ambiguous
// name an error, which is what a non-interactive run needs.
type UserPick func(query string, candidates []*jira.User) (*jira.User, error)

// ResolveUser returns the one user input names. local is true on Server/Data Center.
//
// Unlike a mention, a single search result is accepted even when it only matches
// the input partly. Cloud hides most email addresses, so `$(jira me)` can't be
// confirmed by an exact match, and callers have always relied on it working.
func ResolveUser(input string, local bool, lookup UserLookup, pick UserPick) (*jira.User, error) {
	if len(input) >= len(AccountIDPrefix) && strings.EqualFold(input[:len(AccountIDPrefix)], AccountIDPrefix) {
		if local {
			return nil, errors.New("accountid: works on Jira Cloud only; pass the username instead")
		}
		id := input[len(AccountIDPrefix):]
		if id == "" {
			return nil, errors.New("accountid: needs an account id")
		}
		return &jira.User{AccountID: id}, nil
	}

	found, err := lookup(input)
	if err != nil {
		return nil, fmt.Errorf("looking up user %q: %w", input, err)
	}

	var active, exact []*jira.User
	for _, u := range found {
		if u == nil || !u.Active {
			continue
		}
		active = append(active, u)
		if strings.EqualFold(u.DisplayName, input) || strings.EqualFold(u.Email, input) || strings.EqualFold(u.Name, input) {
			exact = append(exact, u)
		}
	}

	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(active) == 1:
		return active[0], nil
	case len(active) == 0 && pick == nil:
		return nil, fmt.Errorf("no assignable user found for %q", input)
	}

	// Users that merely contain the name are noise next to several exact matches.
	candidates := active
	if len(exact) > 1 {
		candidates = exact
	}

	if pick == nil {
		return nil, fmt.Errorf("%q matches more than one user, pass one of:\n%s", input, describeUsers(candidates, local))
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

// UserHandle is what to pass to identify u unambiguously: accountid:ID on Cloud, which can
// be pasted as the assignee, and the username on Server/Data Center.
func UserHandle(u *jira.User, local bool) string {
	if local {
		return u.Name
	}
	return AccountIDPrefix + u.AccountID
}

func describeUsers(users []*jira.User, local bool) string {
	lines := make([]string, 0, len(users))
	for _, u := range users {
		lines = append(lines, fmt.Sprintf("  %s (%s)", mention.Label(u), UserHandle(u, local)))
	}
	return strings.Join(lines, "\n")
}

// FindUser resolves input among the users who can be assigned to the issue, or to an
// issue of the project when issueKey is empty. See ResolveUser.
func FindUser(client *jira.Client, project, issueKey, input string, pick UserPick) (*jira.User, error) {
	lookup := func(query string) ([]*jira.User, error) {
		return api.ProxyUserSearch(client, &jira.UserSearchOptions{
			Query:      query,
			Project:    project,
			IssueKey:   issueKey,
			MaxResults: assigneeSearchLimit,
		})
	}
	return ResolveUser(input, viper.GetString("installation") == jira.InstallationTypeLocal, lookup, pick)
}
