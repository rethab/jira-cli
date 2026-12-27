package list

import (
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/rethab/jira-cli/api"
	"github.com/rethab/jira-cli/internal/cmdutil"
	"github.com/rethab/jira-cli/internal/view"
	"github.com/rethab/jira-cli/pkg/jira"
)

const (
	helpText = `List lists the notifications you received since a given day, newest first: the
feed behind the bell icon in Jira. It includes notifications of other Atlassian
products, which have no issue key. Listing doesn't mark anything as read.

If mentions, comments, assignments or field changes are missing, turn on their
"In product" checkbox in Jira, under your personal notification settings. Those
settings decide what the feed gets, separately from email.

Jira Cloud only. It relies on an API parameter that Atlassian doesn't document,
so it may stop working.`
	examples = `$ jira notification list

# Since the start of a given day
$ jira notification list --since 2026-01-14

# Only unread ones
$ jira notification list --unread

# Print in plain mode
$ jira notification list --plain

# Plain mode without headers, eg: for scripts
$ jira notification list --plain --no-headers

# Print in CSV format
$ jira notification list --csv

# Print the notifications as JSON, including comment bodies
$ jira notification list --raw`

	defaultDays = 7
)

// NewCmdNotificationList is a notification list command.
func NewCmdNotificationList() *cobra.Command {
	cmd := cobra.Command{
		Use:     "list",
		Short:   "List the notifications you received",
		Long:    helpText,
		Example: examples,
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		Run:     list,
	}

	cmd.Flags().SortFlags = false

	cmd.Flags().String("since", "", "Show notifications since this day, in YYYY-MM-DD format (defaults to 7 days ago)")
	cmd.Flags().Bool("unread", false, "Show only unread notifications")
	cmd.Flags().Bool("plain", false, "Display output in plain mode")
	cmd.Flags().Bool("csv", false, "Print output in CSV format")
	cmd.Flags().Bool("no-headers", false, "Don't display table headers in plain mode. Works only with --plain")
	cmd.Flags().Bool("raw", false, "Print the notifications as raw JSON")

	return &cmd
}

func list(cmd *cobra.Command, _ []string) {
	value, err := cmd.Flags().GetString("since")
	cmdutil.ExitIfError(err)

	since, err := sinceTime(value, time.Now())
	if err != nil {
		cmdutil.Failed("Invalid --since %q: expected format YYYY-MM-DD", value)
	}

	unread, err := cmd.Flags().GetBool("unread")
	cmdutil.ExitIfError(err)

	plain, err := cmd.Flags().GetBool("plain")
	cmdutil.ExitIfError(err)

	csv, err := cmd.Flags().GetBool("csv")
	cmdutil.ExitIfError(err)

	raw, err := cmd.Flags().GetBool("raw")
	cmdutil.ExitIfError(err)

	noHeaders, err := cmd.Flags().GetBool("no-headers")
	cmdutil.ExitIfError(err)

	cmdutil.ExitIfError(api.CheckNotificationsAvailable())

	client := api.DefaultClient(viper.GetBool("debug"))

	notifications, err := func() ([]jira.Notification, error) {
		s := cmdutil.Info("Fetching notifications")
		defer s.Stop()

		return client.Notifications(jira.NotificationOptions{Since: since, UnreadOnly: unread})
	}()
	cmdutil.ExitIfError(err)

	if raw {
		cmdutil.OutputRawJSON(notifications)
		return
	}

	if len(notifications) == 0 {
		if plain {
			return
		}
		kind := "notifications"
		if unread {
			kind = "unread notifications"
		}
		cmdutil.Failed("No %s found since %s", kind, since.Format(cmdutil.DateLayout))
		return
	}

	v := view.NewNotifications(notifications, view.ListDisplayFormat{Plain: plain, CSV: csv, NoHeaders: noHeaders})
	cmdutil.ExitIfError(v.Render())
}

// sinceTime returns the local midnight that starts the day given in value, or
// the day defaultDays before now if value is empty.
func sinceTime(value string, now time.Time) (time.Time, error) {
	if value == "" {
		value = now.In(time.Local).AddDate(0, 0, -defaultDays).Format(cmdutil.DateLayout)
	}
	return time.ParseInLocation(cmdutil.DateLayout, value, time.Local)
}
