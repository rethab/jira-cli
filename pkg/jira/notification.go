package jira

import (
	"context"
	"net/url"
	"regexp"
	"time"
)

const (
	notificationOperation = "NotificationFeed"
	// afterTimestampLayout is RFC 3339 with milliseconds, the precision of the feed.
	afterTimestampLayout = "2006-01-02T15:04:05.000Z07:00"
	// maxEmptyPages is how many pages without notifications are followed in a row.
	maxEmptyPages = 5

	// bodyItems is selected, although the list doesn't show it, because the feed
	// appears to leave out comments and mentions, and to return empty URLs,
	// without it.
	//
	// flat is deprecated, but the alternative groups notifications and needs one
	// more request per group to see who did what.
	notificationQuery = `query NotificationFeed(
  $site: String!
  $after: String
  $filter: InfluentsNotificationFilter!
) {
  notifications {
    notificationFeed(
      collabContextRoutingAri: $site
      first: 100
      after: $after
      flat: true
      filter: $filter
    ) {
      pageInfo {
        hasNextPage
        endCursor
      }
      nodes {
        headNotification {
          notificationId
          timestamp
          readState
          category
          content {
            type
            message
            url
            actor {
              displayName
            }
            entity {
              title
              url
            }
            bodyItems {
              document {
                format
                data
              }
            }
          }
        }
      }
    }
  }
}`
)

// browsePath matches issues only: /browse/<KEY> also exists for projects.
var browsePath = regexp.MustCompile(`^/browse/([A-Z][A-Z0-9_]*-[0-9]+)/?$`)

// Notification is one entry of the notification feed. The JSON tags follow the
// GraphQL API, so the raw output reads like its response.
type Notification struct {
	ID        string              `json:"notificationId"`
	Timestamp string              `json:"timestamp"`
	ReadState string              `json:"readState"`
	Category  string              `json:"category"`
	Content   NotificationContent `json:"content"`
}

// NotificationContent describes what a notification is about.
type NotificationContent struct {
	Type    string            `json:"type"`
	Message string            `json:"message"`
	URL     string            `json:"url"`
	Actor   NotificationActor `json:"actor"`
	// Entity is nil for notifications that aren't about a single thing, e.g. announcements.
	Entity    *NotificationEntity    `json:"entity"`
	BodyItems []NotificationBodyItem `json:"bodyItems"`
}

// NotificationActor is who caused a notification.
type NotificationActor struct {
	DisplayName string `json:"displayName"`
}

// NotificationEntity is the issue, page or other thing a notification is about.
type NotificationEntity struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// NotificationBodyItem is an excerpt of the notified content, e.g. a comment.
type NotificationBodyItem struct {
	Document NotificationDocument `json:"document"`
}

// NotificationDocument is the body of a NotificationBodyItem.
type NotificationDocument struct {
	Format string `json:"format"`
	Data   string `json:"data"`
}

// NotificationOptions narrows down the notification feed.
type NotificationOptions struct {
	// Since is the earliest time of the notifications to return.
	Since      time.Time
	UnreadOnly bool
}

// IssueKey returns the key of the issue the notification is about, or an empty
// string if it isn't about an issue.
func (n Notification) IssueKey() string {
	if key := browseKey(n.Content.URL); key != "" {
		return key
	}
	if n.Content.Entity == nil {
		return ""
	}
	return browseKey(n.Content.Entity.URL)
}

func browseKey(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	match := browsePath.FindStringSubmatch(u.Path)
	if match == nil {
		return ""
	}
	return match[1]
}

type notificationPage struct {
	Notifications *struct {
		NotificationFeed *struct {
			PageInfo struct {
				HasNextPage bool   `json:"hasNextPage"`
				EndCursor   string `json:"endCursor"`
			} `json:"pageInfo"`
			Nodes []struct {
				HeadNotification Notification `json:"headNotification"`
			} `json:"nodes"`
		} `json:"notificationFeed"`
	} `json:"notifications"`
}

// Notifications fetches all notifications of the configured user matching opts,
// newest first. It only reads: nothing gets marked as read or seen. Jira Cloud only.
func (c *Client) Notifications(opts NotificationOptions) ([]Notification, error) {
	endpoint, cloudID, err := c.graphQLTarget()
	if err != nil {
		return nil, err
	}

	// The API's bound is exclusive.
	filter := map[string]string{
		"afterTimestamp": opts.Since.Add(-time.Millisecond).UTC().Format(afterTimestampLayout),
	}
	if opts.UnreadOnly {
		filter["readStateFilter"] = "unread"
	}
	variables := map[string]any{
		"site":   "ari:cloud:platform::site/" + cloudID,
		"filter": filter,
	}

	notifications := []Notification{}
	seen := make(map[string]bool)
	emptyPages := 0

	for {
		var page notificationPage
		err := c.graphQL(context.Background(), endpoint, notificationOperation, notificationQuery, variables, &page)
		if err != nil {
			return nil, err
		}
		if page.Notifications == nil || page.Notifications.NotificationFeed == nil {
			return nil, ErrEmptyResponse
		}

		feed := page.Notifications.NotificationFeed
		for _, node := range feed.Nodes {
			notifications = append(notifications, node.HeadNotification)
		}

		// A short page doesn't mean it is the last one, and the last one may still
		// claim that more follow. An empty page can be either: the end, or a stretch
		// that the filter left nothing of. So a few of them are followed, not all.
		if len(feed.Nodes) == 0 {
			emptyPages++
		} else {
			emptyPages = 0
		}
		cursor := feed.PageInfo.EndCursor
		if !feed.PageInfo.HasNextPage || emptyPages > maxEmptyPages || cursor == "" || seen[cursor] {
			return notifications, nil
		}
		seen[cursor] = true
		variables["after"] = cursor
	}
}
