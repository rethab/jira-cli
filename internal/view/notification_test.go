package view

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestNotificationsRender(t *testing.T) {
	original := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = original })

	data := []jira.Notification{
		{
			Timestamp: "2026-01-15T10:30:00.000Z",
			Content: jira.NotificationContent{
				Message: "Person A mentioned you",
				URL:     "https://example.atlassian.net/browse/TEST-1?focusedCommentId=10042",
				Actor:   jira.NotificationActor{DisplayName: "Person A"},
				Entity:  &jira.NotificationEntity{Title: "Fix the\tlogin page"},
			},
		},
		{
			Timestamp: "2026-01-14T16:05:12.000+02:00",
			Content:   jira.NotificationContent{Message: "An announcement\non two lines"},
		},
	}

	var b bytes.Buffer
	v := NewNotifications(data, ListDisplayFormat{}, WithListWriter(&b))
	require.NoError(t, v.Render())

	expected := `TIME	ACTOR	MESSAGE	KEY	TITLE
2026-01-15 10:30:00	Person A	Person A mentioned you	TEST-1	Fix the login page
2026-01-14 14:05:12		An announcement on two lines		
`
	assert.Equal(t, expected, b.String())
}
