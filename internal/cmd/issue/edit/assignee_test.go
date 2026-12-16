package edit

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestAssignIssue(t *testing.T) {
	var searches int
	var assigned []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/3/user/assignable/search":
			searches++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"accountId": "5b10ac8d82e05b22cc7d4ef5", "displayName": "Jane Doe", "active": true},
				{"accountId": "5b10a2844c20165700ede21g", "displayName": "Jane Doe", "active": true},
				{"accountId": "5b10a2844c20165700ede22h", "displayName": "Joe Roe", "active": true}
			]`))
		case "/rest/api/3/issue/TEST-1/assignee":
			assert.Equal(t, http.MethodPut, r.Method)
			body, _ := io.ReadAll(r.Body)
			assigned = append(assigned, string(body))
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := jira.NewClient(jira.Config{Server: server.URL}, jira.WithTimeout(3*time.Second))

	reset := func() { searches, assigned = 0, nil }
	assign := func(input string) error {
		user, def, err := resolveAssignee(client, "TEST", "TEST-1", input)
		if err != nil {
			return err
		}
		return assignIssue(client, "TEST-1", user, def)
	}

	t.Run("account id is assigned without a search", func(t *testing.T) {
		reset()

		require.NoError(t, assign("accountid:5b10ac8d82e05b22cc7d4ef5"))
		assert.Zero(t, searches)
		assert.JSONEq(t, `{"accountId": "5b10ac8d82e05b22cc7d4ef5"}`, assigned[0])
	})

	t.Run("unique name is assigned", func(t *testing.T) {
		reset()

		require.NoError(t, assign("Joe Roe"))
		assert.JSONEq(t, `{"accountId": "5b10a2844c20165700ede22h"}`, assigned[0])
	})

	t.Run("ambiguous name assigns nobody", func(t *testing.T) {
		reset()

		err := assign("Jane Doe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "accountid:5b10ac8d82e05b22cc7d4ef5")
		assert.Contains(t, err.Error(), "accountid:5b10a2844c20165700ede21g")
		assert.Empty(t, assigned)
	})

	t.Run("sentinels are not looked up", func(t *testing.T) {
		reset()

		require.NoError(t, assign("x"))
		require.NoError(t, assign("default"))
		assert.Zero(t, searches)
		assert.JSONEq(t, `{"accountId": null}`, assigned[0])
		assert.JSONEq(t, `{"accountId": "-1"}`, assigned[1])
	})
}
