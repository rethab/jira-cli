package cmdcommon

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rethab/jira-cli/internal/mention"
	"github.com/rethab/jira-cli/pkg/jira"
)

var (
	janeDoe   = &jira.User{AccountID: "5b10ac8d82e05b22cc7d4ef5", Name: "jdoe", DisplayName: "Jane Doe", Email: "jane@example.com", Active: true}
	janeDoe2  = &jira.User{AccountID: "5b10a2844c20165700ede21g", Name: "jdoe2", DisplayName: "Jane Doe", Active: true}
	janeDoerr = &jira.User{AccountID: "5b10a2844c20165700ede22h", Name: "jdoerr", DisplayName: "Jane Doerr", Active: true}
	janeRoe   = &jira.User{AccountID: "5b10a2844c20165700ede23i", Name: "jroe", DisplayName: "Jane Roe", Active: true}
	janeGone  = &jira.User{AccountID: "5b10a2844c20165700ede24j", Name: "jgone", DisplayName: "Jane Gone", Active: false}
)

func lookupReturning(users ...*jira.User) (mention.Lookup, *[]string) {
	var queries []string
	return func(q string) ([]*jira.User, error) {
		queries = append(queries, q)
		return users, nil
	}, &queries
}

func TestResolveUserAccountID(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "plain id", input: "accountid:5b10ac8d82e05b22cc7d4ef5", want: "5b10ac8d82e05b22cc7d4ef5"},
		{name: "prefix is case-insensitive and id keeps its colon", input: "AccountID:712020:0e2a1f4c-aaaa-bbbb-cccc-000000000000", want: "712020:0e2a1f4c-aaaa-bbbb-cccc-000000000000"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup, queries := lookupReturning(janeDoe)

			got, err := resolveUser(tc.input, false, lookup, nil)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.AccountID)
			assert.Empty(t, *queries, "an account id is sent as is")
		})
	}
}

func TestResolveUserAccountIDOnLocal(t *testing.T) {
	lookup, queries := lookupReturning(janeDoe)

	_, err := resolveUser("accountid:5b10ac8d82e05b22cc7d4ef5", true, lookup, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "username")
	assert.Empty(t, *queries)
}

func TestResolveUserAccountIDMissing(t *testing.T) {
	lookup, _ := lookupReturning(janeDoe)

	_, err := resolveUser("accountid:", false, lookup, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "account id")
}

func TestResolveUserMatching(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		users   []*jira.User
		want    *jira.User
		wantErr string
	}{
		{name: "exact name among fuzzy matches", input: "Jane Doe", users: []*jira.User{janeDoerr, janeDoe}, want: janeDoe},
		{name: "exact email", input: "JANE@example.com", users: []*jira.User{janeDoerr, janeDoe}, want: janeDoe},
		{name: "exact username", input: "jdoe", users: []*jira.User{janeDoerr, janeDoe}, want: janeDoe},
		{name: "single result with hidden email", input: "jane@elsewhere.com", users: []*jira.User{janeDoe2}, want: janeDoe2},
		{name: "single fuzzy result", input: "Jane D", users: []*jira.User{janeDoe}, want: janeDoe},
		{name: "inactive users are ignored", input: "Jane Doe", users: []*jira.User{janeGone, janeDoe}, want: janeDoe},
		{name: "only inactive results", input: "Jane Gone", users: []*jira.User{janeGone}, wantErr: `no assignable user found for "Jane Gone"`},
		{name: "no results", input: "Nobody", wantErr: `no assignable user found for "Nobody"`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup, queries := lookupReturning(tc.users...)

			got, err := resolveUser(tc.input, false, lookup, nil)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Same(t, tc.want, got)
			assert.Equal(t, []string{tc.input}, *queries)
		})
	}
}

func TestResolveUserAmbiguous(t *testing.T) {
	t.Run("same name on cloud lists account ids", func(t *testing.T) {
		lookup, _ := lookupReturning(janeDoe2, janeDoe, janeDoerr)

		_, err := resolveUser("Jane Doe", false, lookup, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `"Jane Doe" matches more than one user`)
		assert.Contains(t, err.Error(), "  Jane Doe (accountid:5b10a2844c20165700ede21g)")
		assert.Contains(t, err.Error(), "  Jane Doe <jane@example.com> (accountid:5b10ac8d82e05b22cc7d4ef5)")
		assert.NotContains(t, err.Error(), "Doerr", "fuzzy matches are noise next to exact ones")
	})

	t.Run("same name on local lists usernames", func(t *testing.T) {
		lookup, _ := lookupReturning(janeDoe2, janeDoe)

		_, err := resolveUser("Jane Doe", true, lookup, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "(jdoe2)")
		assert.Contains(t, err.Error(), "(jdoe)")
		assert.NotContains(t, err.Error(), "accountid:")
	})

	t.Run("no exact match", func(t *testing.T) {
		lookup, _ := lookupReturning(janeDoe, janeRoe)

		_, err := resolveUser("Jane", false, lookup, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Jane Doe")
		assert.Contains(t, err.Error(), "Jane Roe")
	})

	t.Run("pick chooses among the candidates", func(t *testing.T) {
		lookup, _ := lookupReturning(janeDoe, janeRoe)

		var offered []*jira.User
		pick := func(query string, candidates []*jira.User) (*jira.User, error) {
			assert.Equal(t, "Jane", query)
			offered = candidates
			return candidates[1], nil
		}

		got, err := resolveUser("Jane", false, lookup, pick)
		require.NoError(t, err)
		assert.Same(t, janeRoe, got)
		assert.Equal(t, []*jira.User{janeDoe, janeRoe}, offered)
	})

	t.Run("pick is not called for a single exact match", func(t *testing.T) {
		lookup, _ := lookupReturning(janeDoe, janeDoerr)
		pick := func(string, []*jira.User) (*jira.User, error) {
			t.Fatal("pick must not be called")
			return nil, nil
		}

		got, err := resolveUser("Jane Doe", false, lookup, pick)
		require.NoError(t, err)
		assert.Same(t, janeDoe, got)
	})

	t.Run("pick error is returned as is", func(t *testing.T) {
		lookup, _ := lookupReturning(janeDoe, janeRoe)
		boom := errors.New("boom")

		_, err := resolveUser("Jane", false, lookup, func(string, []*jira.User) (*jira.User, error) { return nil, boom })
		assert.ErrorIs(t, err, boom)
	})

	t.Run("pick is offered the chance to search again when nothing matches", func(t *testing.T) {
		lookup, _ := lookupReturning()

		var called bool
		got, err := resolveUser("Nobody", false, lookup, func(_ string, c []*jira.User) (*jira.User, error) {
			called = true
			assert.Empty(t, c)
			return janeDoe, nil
		})
		require.NoError(t, err)
		assert.True(t, called)
		assert.Same(t, janeDoe, got)
	})
}

func TestResolveUserLookupError(t *testing.T) {
	boom := errors.New("boom")

	_, err := resolveUser("Jane", false, func(string) ([]*jira.User, error) { return nil, boom }, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), `"Jane"`)
}

func TestAssignUser(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	var assigned []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/3/user/assignable/search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"accountId": "5b10ac8d82e05b22cc7d4ef5", "displayName": "Jane Doe", "active": true},
				{"accountId": "5b10a2844c20165700ede21g", "displayName": "Jane Doe", "active": true}
			]`))
		case "/rest/api/3/issue/TEST-2/assignee":
			body, _ := io.ReadAll(r.Body)
			assigned = append(assigned, string(body))
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := jira.NewClient(jira.Config{Server: server.URL}, jira.WithTimeout(3*time.Second))

	t.Run("account id", func(t *testing.T) {
		assigned = nil

		require.NoError(t, AssignUser(client, "TEST", "TEST-2", "accountid:5b10ac8d82e05b22cc7d4ef5"))
		assert.JSONEq(t, `{"accountId": "5b10ac8d82e05b22cc7d4ef5"}`, assigned[0])
	})

	t.Run("ambiguous name assigns nobody", func(t *testing.T) {
		assigned = nil

		err := AssignUser(client, "TEST", "TEST-2", "Jane Doe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "accountid:5b10a2844c20165700ede21g")
		assert.Empty(t, assigned)
	})
}

func TestDistinctLabels(t *testing.T) {
	name := func(u *jira.User) string { return u.DisplayName }
	id := func(u *jira.User) string { return u.AccountID }

	got := DistinctLabels([]*jira.User{janeDoe, janeRoe, janeDoe2}, name, id)

	assert.Equal(t, []string{"Jane Doe (5b10ac8d82e05b22cc7d4ef5)", "Jane Roe", "Jane Doe (5b10a2844c20165700ede21g)"}, got)
}
