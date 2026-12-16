package assign

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/briandowns/spinner"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/rethab/jira-cli/api"
	"github.com/rethab/jira-cli/internal/cmdcommon"
	"github.com/rethab/jira-cli/internal/cmdutil"
	"github.com/rethab/jira-cli/internal/query"
	"github.com/rethab/jira-cli/pkg/jira"
)

const (
	helpText = `Assign issue to a user.`
	examples = `$ jira issue assign ISSUE-1 jon@domain.tld

# Assignee name or email needs to be an exact match
$ jira issue assign ISSUE-1 "Jon Doe"

# Assign by account id (Jira Cloud), which is unambiguous when users share a name
$ jira issue assign ISSUE-1 accountid:5b10ac8d82e05b22cc7d4ef5

# Fail instead of prompting if the assignee is ambiguous, listing the matching users
$ jira issue assign ISSUE-1 "Jon Doe" --no-input

# Assign to self
$ jira issue assign ISSUE-1 $(jira me)

# Assign to default assignee
$ jira issue assign ISSUE-1 default

# Unassign
$ jira issue assign ISSUE-1 x`

	maxResults = 100
	lineBreak  = "----------"

	optionSearch  = "[Search...]"
	optionDefault = "Default"
	optionNone    = "No-one (Unassign)"
	optionCancel  = "Cancel"
)

// NewCmdAssign is an assign command.
func NewCmdAssign() *cobra.Command {
	cmd := cobra.Command{
		Use:     "assign ISSUE-KEY ASSIGNEE",
		Short:   "Assign issue to a user",
		Long:    helpText,
		Example: examples,
		Aliases: []string{"asg"},
		Annotations: map[string]string{
			"help:args": `ISSUE-KEY	Issue key, eg: ISSUE-1
ASSIGNEE	Email, display name or accountid:ID (Jira Cloud) of the user to assign the issue to`,
		},
		Run: assign,
	}
	cmd.Flags().Bool("no-input", false, "Fail instead of prompting when the assignee is missing or ambiguous")

	return &cmd
}

func assign(cmd *cobra.Command, args []string) {
	project := viper.GetString("project.key")
	params := parseArgsAndFlags(cmd.Flags(), args, project)
	client := api.DefaultClient(params.debug)
	ac := assignCmd{
		client:  client,
		project: project,
		local:   viper.GetString("installation") == jira.InstallationTypeLocal,
		params:  params,
	}
	nonInteractive := params.noInput || cmdutil.StdinHasData()

	cmdutil.ExitIfError(checkArgs(params, nonInteractive))
	cmdutil.ExitIfError(ac.setIssueKey(project))

	u, assignee, err := ac.findAssignee(nonInteractive)
	if err != nil {
		cmdutil.Failed("Error: %s", err.Error())
		return
	}

	var uname string

	switch {
	case u != nil:
		uname = displayName(u)
	case assignee == jira.AssigneeNone:
		uname = "unassigned"
	default:
		uname = assignee
	}

	err = func() error {
		var s *spinner.Spinner
		if uname == "unassigned" {
			s = cmdutil.Info(fmt.Sprintf("Unassigning user from issue %q...", ac.params.key))
		} else {
			s = cmdutil.Info(fmt.Sprintf("Assigning issue %q to user %q...", ac.params.key, uname))
		}
		defer s.Stop()

		return api.ProxyAssignIssue(client, ac.params.key, u, assignee)
	}()
	cmdutil.ExitIfError(err)

	if uname == "unassigned" {
		cmdutil.Success("User unassigned from the issue %q", ac.params.key)
	} else {
		cmdutil.Success("User %q assigned to issue %q", uname, ac.params.key)
	}
	fmt.Printf("%s\n", cmdutil.GenerateServerBrowseURL(viper.GetString("server"), ac.params.key))
}

type assignParams struct {
	key     string
	user    string
	noInput bool
	debug   bool
}

func parseArgsAndFlags(flags query.FlagParser, args []string, project string) *assignParams {
	var key, user string

	nargs := len(args)
	if nargs >= 1 {
		key = cmdutil.GetJiraIssueKey(project, args[0])
	}
	if nargs >= 2 {
		user = args[1]
	}

	noInput, err := flags.GetBool("no-input")
	cmdutil.ExitIfError(err)

	debug := viper.GetBool("debug")

	return &assignParams{
		key:     key,
		user:    user,
		noInput: noInput,
		debug:   debug,
	}
}

// checkArgs fails early when there is nobody to ask for what is missing.
func checkArgs(params *assignParams, nonInteractive bool) error {
	if nonInteractive && (params.key == "" || params.user == "") {
		return errors.New("ISSUE-KEY and ASSIGNEE are both required with --no-input or without a terminal")
	}
	return nil
}

type assignCmd struct {
	client  *jira.Client
	project string
	local   bool
	params  *assignParams
}

func (ac *assignCmd) setIssueKey(project string) error {
	if ac.params.key != "" {
		return nil
	}

	var ans string

	qs := &survey.Question{
		Name:     "key",
		Prompt:   &survey.Input{Message: "Issue key"},
		Validate: survey.Required,
	}
	if err := survey.Ask([]*survey.Question{qs}, &ans); err != nil {
		return err
	}
	ac.params.key = cmdutil.GetJiraIssueKey(project, ans)

	return nil
}

// findAssignee returns the user to assign, or one of the jira.AssigneeNone and
// jira.AssigneeDefault sentinels when there is none.
func (ac *assignCmd) findAssignee(nonInteractive bool) (*jira.User, string, error) {
	lu := strings.ToLower(ac.params.user)

	switch lu {
	case "x", strings.ToLower(optionNone):
		return nil, jira.AssigneeNone, nil
	case jira.AssigneeDefault:
		return nil, jira.AssigneeDefault, nil
	}

	var (
		u   *jira.User
		err error
	)
	switch {
	case ac.params.user == "":
		u, err = ac.pick("", nil)
	case nonInteractive:
		u, err = cmdcommon.FindUser(ac.client, ac.project, ac.params.key, ac.params.user, nil)
	default:
		s := cmdutil.Info("Fetching available users. Please wait...")
		defer s.Stop()

		// The spinner would overwrite the prompt, and Stop is safe to repeat.
		pick := func(query string, candidates []*jira.User) (*jira.User, error) {
			s.Stop()
			return ac.pick(query, candidates)
		}
		u, err = cmdcommon.FindUser(ac.client, ac.project, ac.params.key, ac.params.user, pick)
	}

	var chosen sentinel
	if errors.As(err, &chosen) {
		return nil, string(chosen), nil
	}
	return u, "", err
}

// sentinel is the error a pick ends with when the user chose Default or No-one instead of a
// user, which are not users to look up.
type sentinel string

func (s sentinel) Error() string { return "assignee " + string(s) }

type option struct {
	label string
	// user is the user the option stands for. action is set for the options that are none.
	user   *jira.User
	action string
}

// buildOptions lists the choices of the picker. Users with the same label get their handle
// appended, and the answer is mapped back by index so that the second of them can be chosen.
func buildOptions(users []*jira.User, local, last bool) []option {
	var found []option

	seen := make(map[string]int)
	for _, u := range users {
		if !u.Active {
			continue
		}
		label := u.DisplayName
		if u.Name != "" {
			label += fmt.Sprintf(" (%s)", u.Name)
		}
		seen[label]++
		found = append(found, option{label: label, user: u})
	}
	for i, o := range found {
		if seen[o.label] > 1 {
			found[i].label += fmt.Sprintf(" (%s)", cmdcommon.UserHandle(o.user, local))
		}
	}

	always := []option{{label: optionDefault, action: optionDefault}, {label: optionNone, action: optionNone}, {label: optionCancel, action: optionCancel}}
	separator := option{label: lineBreak}
	options := []option{{label: optionSearch, action: optionSearch}}

	if last {
		options = append(options, found...)
		options = append(options, separator)
		options = append(options, always...)
	} else {
		options = append(options, always...)
		options = append(options, separator)
		options = append(options, found...)
	}

	return options
}

// pick lets the user choose among candidates, search for others, or choose Default or No-one.
func (ac *assignCmd) pick(_ string, candidates []*jira.User) (*jira.User, error) {
	users := candidates
	last := len(users) > 0

	for {
		options := buildOptions(users, ac.local, last)
		labels := make([]string, 0, len(options))
		for _, o := range options {
			labels = append(labels, o.label)
		}

		var idx int
		err := survey.AskOne(&survey.Select{
			Message: "Assign to user:",
			Help:    "Can't find the user? Select search and look for a keyword or cancel to abort",
			Options: labels,
		}, &idx)
		if err != nil {
			return nil, err
		}

		chosen := options[idx]
		switch {
		case chosen.user != nil:
			return chosen.user, nil
		case chosen.action == optionCancel:
			cmdutil.Fail("Action aborted")
			os.Exit(0)
		case chosen.action == optionDefault:
			return nil, sentinel(jira.AssigneeDefault)
		case chosen.action == optionNone:
			return nil, sentinel(jira.AssigneeNone)
		case chosen.action == optionSearch:
			keyword, err := ac.getSearchKeyword()
			if err != nil {
				return nil, err
			}
			users, err = ac.searchUsers(keyword)
			if err != nil {
				return nil, err
			}
			last = true
		}
	}
}

func (ac *assignCmd) getSearchKeyword() (string, error) {
	var keyword string

	qs := &survey.Question{
		Name: "user",
		Prompt: &survey.Input{
			Message: "Search user:",
			Help:    "Type user email or display name to search for a user",
		},
		Validate: func(val any) error {
			errInvalidKeyword := fmt.Errorf("enter atleast 3 characters to search")

			str, ok := val.(string)
			if !ok {
				return errInvalidKeyword
			}
			if len(str) < 3 {
				return errInvalidKeyword
			}

			return nil
		},
	}
	err := survey.Ask([]*survey.Question{qs}, &keyword)

	return keyword, err
}

func (ac *assignCmd) searchUsers(keyword string) ([]*jira.User, error) {
	return api.ProxyUserSearch(ac.client, &jira.UserSearchOptions{
		Query:      keyword,
		Project:    ac.project,
		IssueKey:   ac.params.key,
		MaxResults: maxResults,
	})
}

// displayName names u in the messages. A user given by account id was never looked up, so
// the id is all there is.
func displayName(u *jira.User) string {
	switch {
	case u.DisplayName != "":
		return u.DisplayName
	case u.Name != "":
		return u.Name
	}
	return u.AccountID
}
