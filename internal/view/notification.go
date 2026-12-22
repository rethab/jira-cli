package view

import (
	"time"

	"github.com/rethab/jira-cli/pkg/jira"
	"github.com/rethab/jira-cli/pkg/tui"
)

// Notifications is a view of the notification feed.
type Notifications struct {
	Data []jira.Notification
	listView
}

// NewNotifications constructs a view for the notification feed.
func NewNotifications(data []jira.Notification, display ListDisplayFormat, opts ...ListOption) *Notifications {
	return &Notifications{Data: data, listView: newListView(display, opts)}
}

// Render renders the view.
func (n *Notifications) Render() error {
	return n.render(n.data())
}

func (n *Notifications) data() tui.TableData {
	data := make(tui.TableData, 1, 1+len(n.Data))
	data[0] = []string{"TIME", "ACTOR", "MESSAGE", "KEY", "TITLE"}
	for _, nt := range n.Data {
		var title string
		if nt.Content.Entity != nil {
			title = nt.Content.Entity.Title
		}
		data = append(data, []string{
			formatDateTime(nt.Timestamp, time.RFC3339, "Local"),
			nt.Content.Actor.DisplayName,
			oneLine(nt.Content.Message),
			nt.IssueKey(),
			oneLine(title),
		})
	}
	return data
}
