package clone

import (
	"fmt"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/rethab/jira-cli/api"
	"github.com/rethab/jira-cli/internal/cmdcommon"
	"github.com/rethab/jira-cli/internal/cmdutil"
	"github.com/rethab/jira-cli/internal/query"
	"github.com/rethab/jira-cli/pkg/adf"
	"github.com/rethab/jira-cli/pkg/jira"
)

const (
	helpText = `Clone duplicates an issue and also allow you to override some of the metadata when doing so.`
	examples = `$ jira issue clone ISSUE-1

# Clone issue and modify the summary, priority and assignee
$ jira issue clone ISSUE-1 -s"Modified summary" -yHigh -a$(jira me)

# Clone issue and replace text from summary and description
$ jira issue clone ISSUE-1 -H"find me:replace with me"`
)

// NewCmdClone is a clone command.
func NewCmdClone() *cobra.Command {
	cmd := cobra.Command{
		Use:     "clone ISSUE-KEY",
		Short:   "Clone duplicates an issue",
		Long:    helpText,
		Example: examples,
		Annotations: map[string]string{
			"help:args": "ISSUE-KEY\tKey of the issue to clone, eg: ISSUE-1",
		},
		Args: cobra.MinimumNArgs(1),
		Run:  clone,
	}

	setFlags(&cmd)

	return &cmd
}

func clone(cmd *cobra.Command, args []string) {
	server := viper.GetString("server")
	project := viper.GetString("project.key")

	params := parseFlags(cmd.Flags())
	client := api.DefaultClient(params.debug)
	cc := cloneCmd{
		client: client,
		params: params,
	}

	key := cmdutil.GetJiraIssueKey(project, args[0])
	issue, err := func() (*jira.Issue, error) {
		s := cmdutil.Info("Fetching issue details...")
		defer s.Stop()

		issue, err := api.ProxyGetIssue(client, key)
		if err != nil {
			return nil, err
		}
		return issue, nil
	}()
	cmdutil.ExitIfError(err)

	cp := cc.getActualCreateParams(project, issue)

	// Resolved before cloning, so that an ambiguous name doesn't leave a clone behind that a
	// second run would duplicate.
	var assignee *jira.User
	if cp.assignee != "" {
		assignee, err = cmdcommon.FindUser(client, project, "", cp.assignee, nil)
		if err != nil {
			cmdutil.Failed("Nothing was cloned, unable to find assignee: %s", err)
		}
	}

	clonedIssueKey, err := func() (string, error) {
		s := cmdutil.Info(fmt.Sprintf("Cloning %s...", key))
		defer s.Stop()

		resp, err := api.ProxyCreate(client, createRequest(project, issue, cp))
		if err != nil {
			return "", err
		}
		return resp.Key, nil
	}()
	cmdutil.ExitIfError(err)

	cmdutil.Success("Issue cloned\n%s", cmdutil.GenerateServerBrowseURL(server, clonedIssueKey))

	var wg sync.WaitGroup

	wg.Go(func() {
		if err := client.LinkIssue(key, clonedIssueKey, "Cloners"); err != nil {
			fmt.Println()
			cmdutil.Failed("Unable to link cloned issue")
		}
	})

	if cp.assignee != "" {
		wg.Go(func() {
			if err := api.ProxyAssignIssue(client, clonedIssueKey, assignee, ""); err != nil {
				fmt.Println()
				cmdutil.Failed("Unable to set assignee: %s", err.Error())
			}
		})
	}

	s := cmdutil.Info("Updating metadata...")
	defer s.Stop()

	if web, _ := cmd.Flags().GetBool("web"); web {
		err := cmdutil.Navigate(server, clonedIssueKey)
		cmdutil.Fail(err.Error())
	}

	wg.Wait()
}

func createRequest(project string, issue *jira.Issue, cp *createParams) *jira.CreateRequest {
	cr := jira.CreateRequest{
		Project:        project,
		IssueType:      issue.Fields.IssueType.Name,
		ParentIssueKey: cp.parent,
		Summary:        cp.summary,
		Body:           cp.body,
		Priority:       cp.priority,
		Labels:         cp.labels,
		Components:     cp.components,
		EpicField:      viper.GetString("epic.link"),
	}
	// Unlike issue create, which has to look the type up in the config, the
	// source issue says whether it is a sub-task. Naming its type as the
	// sub-task type keeps a sub-task's parent in the parent field on
	// Server/Data Center, whatever the type is called.
	if issue.Fields.IssueType.Subtask {
		cr.SubtaskField = issue.Fields.IssueType.Name
	}
	cr.ForProjectType(viper.GetString("project.type"))
	cr.ForInstallationType(viper.GetString("installation"))

	return &cr
}

type createParams struct {
	parent     string
	summary    string
	body       any
	priority   string
	assignee   string
	labels     []string
	components []string
}

type cloneCmd struct {
	client *jira.Client
	params *cloneParams
}

func (cc *cloneCmd) getActualCreateParams(project string, issue *jira.Issue) *createParams {
	cp := createParams{}

	if cc.params.parent != "" {
		cp.parent = cmdutil.GetJiraIssueKey(project, cc.params.parent)
	} else if issue.Fields.Parent != nil {
		cp.parent = issue.Fields.Parent.Key
	}

	cp.summary = issue.Fields.Summary
	if cc.params.summary != "" {
		cp.summary = cc.params.summary
	}

	cp.priority = issue.Fields.Priority.Name
	if cc.params.priority != "" {
		cp.priority = cc.params.priority
	}

	cp.assignee = issue.Fields.Assignee.Name
	if cc.params.assignee != "" {
		cp.assignee = cc.params.assignee
	}

	cp.labels = issue.Fields.Labels
	if len(cc.params.labels) > 0 {
		cp.labels = cc.params.labels
	}

	components := make([]string, 0, len(issue.Fields.Components))
	for _, v := range issue.Fields.Components {
		components = append(components, v.Name)
	}
	cp.components = components
	if len(cc.params.components) > 0 {
		cp.components = cc.params.components
	}

	var (
		body  any
		isADF bool
	)

	if issue.Fields.Description != nil {
		body, isADF = issue.Fields.Description.(*adf.ADF)
		if !isADF {
			body = issue.Fields.Description.(string)
		}
	} else {
		body = ""
	}

	if len(cc.params.replace) > 0 {
		for _, r := range cc.params.replace {
			from, to, err := cmdcommon.ParseReplace(r)
			if err != nil {
				fmt.Println()
				cmdutil.Fail("Invalid replace string %q: %s. Skipping replacement...", r, err)
			} else {
				cp.summary = strings.ReplaceAll(cp.summary, from, to)

				if isADF {
					body.(*adf.ADF).ReplaceAll(from, to)
				} else {
					body = strings.ReplaceAll(body.(string), from, to)
				}
			}
		}
	}
	cp.body = body

	return &cp
}

type cloneParams struct {
	parent     string
	summary    string
	priority   string
	assignee   string
	labels     []string
	components []string
	replace    []string
	debug      bool
}

func parseFlags(flags query.FlagParser) *cloneParams {
	parent, err := flags.GetString("parent")
	cmdutil.ExitIfError(err)

	summary, err := flags.GetString("summary")
	cmdutil.ExitIfError(err)

	priority, err := flags.GetString("priority")
	cmdutil.ExitIfError(err)

	assignee, err := flags.GetString("assignee")
	cmdutil.ExitIfError(err)

	labels, err := flags.GetStringArray("label")
	cmdutil.ExitIfError(err)

	components, err := flags.GetStringArray("component")
	cmdutil.ExitIfError(err)

	replace, err := flags.GetStringArray("replace")
	cmdutil.ExitIfError(err)

	debug := viper.GetBool("debug")

	return &cloneParams{
		parent:     parent,
		summary:    summary,
		priority:   priority,
		assignee:   assignee,
		labels:     labels,
		components: components,
		replace:    replace,
		debug:      debug,
	}
}

func setFlags(cmd *cobra.Command) {
	cmd.Flags().SortFlags = false

	cmd.Flags().StringP("parent", "P", "", "Parent issue key")
	cmd.Flags().StringP("summary", "s", "", "Issue summary or title")
	cmd.Flags().StringP("priority", "y", "", "Issue priority")
	cmd.Flags().StringP("assignee", "a", "", "Issue assignee (email, display name, or accountid:ID)")
	cmd.Flags().StringArrayP("label", "l", []string{}, "Issue labels")
	cmd.Flags().StringArrayP("component", "C", []string{}, "Issue components")
	cmd.Flags().StringArrayP("replace", "H", []string{}, "Replace strings in summary and body. Format <search>:<replace>, eg: \"find me:replace with me\". "+
		"Split on the first colon, so only the replacement may contain colons")
	cmd.Flags().Bool("web", false, "Open in web browser after successful cloning")
}
