package clone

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

func TestAssignClone(t *testing.T) {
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

		require.NoError(t, assignClone(client, "TEST", "TEST-2", "accountid:5b10ac8d82e05b22cc7d4ef5"))
		assert.JSONEq(t, `{"accountId": "5b10ac8d82e05b22cc7d4ef5"}`, assigned[0])
	})

	t.Run("ambiguous name assigns nobody", func(t *testing.T) {
		assigned = nil

		err := assignClone(client, "TEST", "TEST-2", "Jane Doe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "accountid:5b10a2844c20165700ede21g")
		assert.Empty(t, assigned)
	})
}
