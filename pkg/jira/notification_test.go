package jira

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testCloudID = "11111111-2222-3333-4444-555555555555"
	testSiteARI = "ari:cloud:platform::site/" + testCloudID
)

type graphQLCall struct {
	Query         string          `json:"query"`
	OperationName string          `json:"operationName"`
	Variables     json.RawMessage `json:"variables"`
}

// notificationSite fakes a Jira Cloud site: the tenant lookup plus a GraphQL
// gateway that answers with the given pages in order.
type notificationSite struct {
	*httptest.Server
	lookups int
	calls   []graphQLCall
}

func newNotificationSite(t *testing.T, pages ...string) *notificationSite {
	t.Helper()

	site := &notificationSite{}
	site.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_edge/tenant_info":
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Empty(t, r.Header.Get("Authorization"))

			site.lookups++
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"cloudId":%q}`, testCloudID)
		case "/gateway/api/graphql":
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			assert.Equal(t, "application/json", r.Header.Get("Accept"))

			login, token, ok := r.BasicAuth()
			assert.True(t, ok)
			assert.Equal(t, "person@example.com", login)
			assert.Equal(t, "secret", token)

			var call graphQLCall
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&call))
			site.calls = append(site.calls, call)

			if len(site.calls) > len(pages) {
				t.Errorf("unexpected request number %d", len(site.calls))
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, pages[len(site.calls)-1])
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(site.Close)

	return site
}

func (s *notificationSite) client() *Client {
	return NewClient(Config{Server: s.URL, Login: "person@example.com", APIToken: "secret"}, WithTimeout(3*time.Second))
}

func readFixture(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return string(data)
}

func feedPage(hasNextPage bool, endCursor string, ids ...string) string {
	nodes := make([]string, len(ids))
	for i, id := range ids {
		nodes[i] = fmt.Sprintf(`{"headNotification":{"notificationId":%q}}`, id)
	}
	return fmt.Sprintf(
		`{"data":{"notifications":{"notificationFeed":{"pageInfo":{"hasNextPage":%t,"endCursor":%q},"nodes":[%s]}}}}`,
		hasNextPage, endCursor, strings.Join(nodes, ","),
	)
}

func notificationIDs(notifications []Notification) []string {
	ids := make([]string, len(notifications))
	for i, n := range notifications {
		ids[i] = n.ID
	}
	return ids
}

func since() time.Time {
	return time.Date(2026, 1, 14, 0, 0, 0, 0, time.UTC)
}

func TestNotificationsRequest(t *testing.T) {
	site := newNotificationSite(t, readFixture(t, "notifications-2.json"))

	got, err := site.client().Notifications(NotificationOptions{Since: since()})
	require.NoError(t, err)

	assert.Equal(t, 1, site.lookups)
	require.Len(t, site.calls, 1)
	assert.Equal(t, "NotificationFeed", site.calls[0].OperationName)
	assert.Contains(t, site.calls[0].Query, "query NotificationFeed(")
	assert.Contains(t, site.calls[0].Query, "bodyItems")
	assert.NotContains(t, site.calls[0].Query, "mutation")
	assert.JSONEq(t, `{
		"site": "`+testSiteARI+`",
		"filter": {"afterTimestamp": "2026-01-13T23:59:59.999Z"}
	}`, string(site.calls[0].Variables))

	assert.Equal(t, []Notification{{
		ID:        "notification-3",
		Timestamp: "2026-01-14T09:00:00.000Z",
		ReadState: "read",
		Category:  "watching",
		Content: NotificationContent{
			Type:    "updated",
			Message: "Person B updated a page",
			URL:     "https://example.atlassian.net/wiki/spaces/DOC/pages/1001",
			Actor:   NotificationActor{DisplayName: "Person B"},
			Entity: &NotificationEntity{
				Title: "Release checklist",
				URL:   "https://example.atlassian.net/wiki/spaces/DOC/pages/1001",
			},
			BodyItems: []NotificationBodyItem{},
		},
	}}, got)
}

func TestNotificationsFilter(t *testing.T) {
	site := newNotificationSite(t, feedPage(false, ""))
	zone := time.FixedZone("UTC+2", 2*60*60)

	_, err := site.client().Notifications(NotificationOptions{
		Since:      time.Date(2026, 1, 14, 0, 0, 0, 0, zone),
		UnreadOnly: true,
	})
	require.NoError(t, err)

	require.Len(t, site.calls, 1)
	assert.JSONEq(t, `{
		"site": "`+testSiteARI+`",
		"filter": {"afterTimestamp": "2026-01-13T21:59:59.999Z", "readStateFilter": "unread"}
	}`, string(site.calls[0].Variables))
}

func TestNotificationsFollowsShortPages(t *testing.T) {
	site := newNotificationSite(t, readFixture(t, "notifications-1.json"), readFixture(t, "notifications-2.json"))

	got, err := site.client().Notifications(NotificationOptions{Since: since()})
	require.NoError(t, err)

	assert.Equal(t, []string{"notification-1", "notification-2", "notification-3"}, notificationIDs(got))
	assert.Equal(t, 1, site.lookups)
	require.Len(t, site.calls, 2)
	assert.JSONEq(t, `{
		"site": "`+testSiteARI+`",
		"after": "cursor-1",
		"filter": {"afterTimestamp": "2026-01-13T23:59:59.999Z"}
	}`, string(site.calls[1].Variables))
}

func TestNotificationsPagingEnds(t *testing.T) {
	cases := []struct {
		name  string
		pages []string
		want  []string
	}{
		{
			name:  "no next page",
			pages: []string{feedPage(false, "cursor-1", "a")},
			want:  []string{"a"},
		},
		{
			name: "empty page before the end",
			pages: []string{
				feedPage(true, "cursor-1"),
				feedPage(true, "cursor-2", "a"),
				feedPage(true, "cursor-3"),
				feedPage(false, "", "b"),
			},
			want: []string{"a", "b"},
		},
		{
			name: "only empty pages that claim more",
			pages: []string{
				feedPage(true, "cursor-1", "a"),
				feedPage(true, "cursor-2"),
				feedPage(true, "cursor-3"),
				feedPage(true, "cursor-4"),
				feedPage(true, "cursor-5"),
				feedPage(true, "cursor-6"),
				feedPage(true, "cursor-7"),
			},
			want: []string{"a"},
		},
		{
			name: "repeated cursor",
			pages: []string{
				feedPage(true, "cursor-1", "a"),
				feedPage(true, "cursor-2", "b"),
				feedPage(true, "cursor-1", "c"),
			},
			want: []string{"a", "b", "c"},
		},
		{
			name:  "missing cursor",
			pages: []string{feedPage(true, "", "a")},
			want:  []string{"a"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			site := newNotificationSite(t, tc.pages...)

			got, err := site.client().Notifications(NotificationOptions{Since: since()})
			require.NoError(t, err)

			assert.Equal(t, tc.want, notificationIDs(got))
			assert.Len(t, site.calls, len(tc.pages))
		})
	}
}

func TestNotificationsNullFields(t *testing.T) {
	site := newNotificationSite(t, readFixture(t, "notifications-1.json"), feedPage(false, ""))

	got, err := site.client().Notifications(NotificationOptions{Since: since()})
	require.NoError(t, err)

	require.Len(t, got, 2)
	assert.Equal(t, NotificationContent{Type: "created", Message: "An announcement"}, got[1].Content)
	assert.Equal(t, "ADF", got[0].Content.BodyItems[0].Document.Format)
	assert.JSONEq(t, `{"type":"doc","version":1,"content":[]}`, got[0].Content.BodyItems[0].Document.Data)
}

func TestNotificationsNoResult(t *testing.T) {
	site := newNotificationSite(t, feedPage(false, ""))

	got, err := site.client().Notifications(NotificationOptions{Since: since()})
	require.NoError(t, err)

	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestNotificationsGraphQLErrors(t *testing.T) {
	const message = "Auth category: UNAUTHENTICATED is not allowed in service notifications"

	nullData := `{"errors":[{"message":"` + message + `",
		"extensions":{"classification":"IncorrectAuthException","statusCode":403}}],
		"data":{"notifications":null}}`
	partialData := strings.Replace(
		feedPage(false, "", "a"),
		`{"data":`, `{"errors":[{"message":"`+message+`"},{"message":"Second"}],"data":`, 1,
	)

	cases := []struct {
		name string
		body string
		want string
	}{
		{name: "null data", body: nullData, want: "jira: " + message},
		{name: "partial data", body: partialData, want: "jira: " + message + "; Second"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			site := newNotificationSite(t, tc.body)

			got, err := site.client().Notifications(NotificationOptions{Since: since()})

			var target *ErrGraphQL
			require.ErrorAs(t, err, &target)
			assert.Equal(t, tc.want, err.Error())
			assert.Nil(t, got)
		})
	}
}

func TestNotificationsWithoutData(t *testing.T) {
	for _, body := range []string{`{}`, `{"data":null}`, `{"data":{"notifications":null}}`, `{"data":{"notifications":{}}}`} {
		t.Run(body, func(t *testing.T) {
			site := newNotificationSite(t, body)

			_, err := site.client().Notifications(NotificationOptions{Since: since()})

			assert.ErrorIs(t, err, ErrEmptyResponse)
		})
	}
}

func TestNotificationsBadResponse(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		contentType string
		body        string
		assert      func(*testing.T, error)
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, contentType: "application/json", body: `{}`, assert: assertUnexpectedResponse},
		{name: "rate limited", status: http.StatusTooManyRequests, contentType: "application/json", body: `{}`, assert: assertUnexpectedResponse},
		{
			name: "html", status: http.StatusOK, contentType: "text/html", body: `<html>log in</html>`,
			assert: func(t *testing.T, err error) {
				t.Helper()

				var target *ErrUnexpectedContentType
				assert.ErrorAs(t, err, &target)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/_edge/tenant_info" {
					_, _ = io.WriteString(w, `{"cloudId":"`+testCloudID+`"}`)
					return
				}
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

			_, err := client.Notifications(NotificationOptions{Since: since()})

			tc.assert(t, err)
		})
	}
}

func TestNotificationsWithoutCloudID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/_edge/tenant_info", r.URL.Path)
		assert.Equal(t, http.MethodGet, r.Method)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL, APIToken: "secret"}, WithTimeout(3*time.Second))

	_, err := client.Notifications(NotificationOptions{Since: since()})

	assert.ErrorContains(t, err, "notifications need a Jira Cloud site")
	assert.ErrorContains(t, err, "404")
}

func TestNotificationsRedirectToOtherHost(t *testing.T) {
	redirected := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		assert.Empty(t, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer other.Close()

	// net/http compares host names without the port, and both servers listen on 127.0.0.1.
	otherURL := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_edge/tenant_info" {
			_, _ = io.WriteString(w, `{"cloudId":"`+testCloudID+`"}`)
			return
		}
		assert.NotEmpty(t, r.Header.Get("Authorization"))
		http.Redirect(w, r, otherURL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL, Login: "person@example.com", APIToken: "secret"}, WithTimeout(3*time.Second))

	_, err := client.Notifications(NotificationOptions{Since: since()})

	assertUnexpectedResponse(t, err)
	assert.True(t, redirected)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestNotificationsScopedToken(t *testing.T) {
	var (
		urls      []string
		variables json.RawMessage
	)

	client := NewClient(Config{Server: "https://api.atlassian.com/ex/jira/" + testCloudID, APIToken: "secret"})
	client.transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		urls = append(urls, r.Method+" "+r.URL.String())

		var call graphQLCall
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&call))
		variables = call.Variables

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(feedPage(false, ""))),
		}, nil
	})

	_, err := client.Notifications(NotificationOptions{Since: since()})
	require.NoError(t, err)

	assert.Equal(t, []string{"POST https://api.atlassian.com/graphql"}, urls)
	assert.JSONEq(t, `{
		"site": "`+testSiteARI+`",
		"filter": {"afterTimestamp": "2026-01-13T23:59:59.999Z"}
	}`, string(variables))
}

func TestNotificationIssueKey(t *testing.T) {
	const (
		site  = "https://example.atlassian.net"
		issue = site + "/browse/TEST-1"
		page  = site + "/wiki/spaces/DOC/pages/1001"
	)

	cases := []struct {
		name    string
		content NotificationContent
		want    string
	}{
		{name: "browse url", content: NotificationContent{URL: issue}, want: "TEST-1"},
		{name: "query and fragment", content: NotificationContent{URL: issue + "?focusedCommentId=10042#comment-10042"}, want: "TEST-1"},
		{name: "trailing slash", content: NotificationContent{URL: issue + "/"}, want: "TEST-1"},
		{name: "falls back to the entity", content: NotificationContent{Entity: &NotificationEntity{URL: issue}}, want: "TEST-1"},
		{name: "entity of a non-issue url", content: NotificationContent{URL: page, Entity: &NotificationEntity{URL: issue}}, want: "TEST-1"},
		{name: "wiki page", content: NotificationContent{URL: page, Entity: &NotificationEntity{URL: page}}, want: ""},
		{name: "project", content: NotificationContent{URL: site + "/browse/TEST"}, want: ""},
		{name: "path below an issue", content: NotificationContent{URL: issue + "/details"}, want: ""},
		{name: "browse further down the path", content: NotificationContent{URL: site + "/wiki/browse/TEST-1"}, want: ""},
		{name: "unparsable url", content: NotificationContent{URL: "://"}, want: ""},
		{name: "nothing", content: NotificationContent{}, want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Notification{Content: tc.content}.IssueKey())
		})
	}
}
