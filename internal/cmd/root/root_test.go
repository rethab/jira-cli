package root

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The api package caches its client, so the server has to outlive -count=2.
var emptyJira = sync.OnceValue(func() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		resp := `{"issues":[],"isLast":true,"comments":[],"worklogs":[],"total":0}`
		switch {
		case strings.HasSuffix(r.URL.Path, "/tenant_info"):
			resp = `{"cloudId":"cloud-1"}`
		case strings.HasSuffix(r.URL.Path, "/graphql"):
			resp = `{"data":{"notifications":{"notificationFeed":{"nodes":[],"pageInfo":{"hasNextPage":false}}}}}`
		case strings.HasSuffix(r.URL.Path, "/issue/TEST-1"):
			resp = `{"key":"TEST-1","fields":{"attachment":[]}}`
		}
		_, _ = io.WriteString(w, resp)
	}))
})

// Scripts rely on the exit code to tell an empty result from a failed request.
// A command that reports an empty result as an error exits the process, which
// fails the whole test binary.
func TestListPlainSucceedsWithoutResults(t *testing.T) {
	server := emptyJira()

	// Variables such as JIRA_SERVER win over the config file, so a developer's
	// own ones would send these requests to their Jira.
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "JIRA_") {
			t.Setenv(name, "")
		}
	}

	configFile := filepath.Join(t.TempDir(), "config.yml")
	config := "installation: Cloud\nserver: " + server.URL + "\nlogin: user@example.test\nauth_type: basic\nproject:\n  key: TEST\n"
	require.NoError(t, os.WriteFile(configFile, []byte(config), 0o600))
	t.Setenv("JIRA_CONFIG_FILE", configFile)
	t.Setenv("JIRA_API_TOKEN", "token")

	for _, args := range []string{
		"issue list",
		"issue comment list TEST-1",
		"issue attachment list TEST-1",
		"issue worklog list TEST-1",
		"worklog list --user user@example.test",
		"notification list",
	} {
		t.Run(args, func(t *testing.T) {
			cmd := NewCmdRoot()
			cmd.SetArgs(append(strings.Fields(args), "--plain"))

			assert.Empty(t, captureStdout(t, func() {
				require.NoError(t, cmd.Execute())
			}))
		})
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	original := os.Stdout
	defer func() { os.Stdout = original }()

	out, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	require.NoError(t, err)
	defer func() { _ = out.Close() }()

	os.Stdout = out
	fn()

	data, err := os.ReadFile(out.Name())
	require.NoError(t, err)
	return string(data)
}
