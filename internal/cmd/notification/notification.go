package notification

import (
	"github.com/spf13/cobra"

	"github.com/rethab/jira-cli/internal/cmd/notification/list"
)

const helpText = `Notification lets you inspect the notifications you received. See available commands below.`

// NewCmdNotification is a notification command.
func NewCmdNotification() *cobra.Command {
	cmd := cobra.Command{
		Use:         "notification",
		Short:       "Inspect your notifications",
		Long:        helpText,
		Aliases:     []string{"notifications"},
		Annotations: map[string]string{"cmd:main": "true"},
		RunE:        notification,
	}

	cmd.AddCommand(list.NewCmdNotificationList())

	return &cmd
}

func notification(cmd *cobra.Command, _ []string) error {
	return cmd.Help()
}
