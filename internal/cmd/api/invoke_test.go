package api

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The api package caches its client, so the server has to outlive -count=2.
var echoJira = sync.OnceValue(func() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/login?token=secret", http.StatusFound)
		case "/redirect-keeping-method":
			http.Redirect(w, r, "/echo", http.StatusTemporaryRedirect)
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "not here")
		default:
			body, _ := io.ReadAll(r.Body)
			_, _ = io.WriteString(w, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type")+" "+string(body))
		}
	}))
})

func TestInvoke(t *testing.T) {
	server := echoJira()
	viper.Set("server", server.URL)
	viper.Set("api_token", "token")
	t.Cleanup(viper.Reset)

	input := filepath.Join(t.TempDir(), "body.json")
	require.NoError(t, os.WriteFile(input, []byte(`{"a":1}`), 0o600))

	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr string
	}{
		{
			name: "sends input as JSON",
			args: []string{"/echo", "--input", input},
			want: `POST /echo application/json {"a":1}`,
		},
		{
			name:    "fails on an error status but prints the response",
			args:    []string{"/missing"},
			want:    "not here\n",
			wantErr: "jira API request failed: 404 Not Found",
		},
		{
			name:    "fails if a redirect drops the write",
			args:    []string{"/redirect", "-X", "DELETE"},
			wantErr: "jira API request failed: DELETE was redirected to " + server.URL + "/login and not performed",
		},
		{
			name: "follows a redirect of a read",
			args: []string{"/redirect"},
			want: "GET /login  ",
		},
		{
			name: "follows a redirect that keeps the method and body",
			args: []string{"/redirect-keeping-method", "--input", input},
			want: `POST /echo application/json {"a":1}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			cmd := NewCmdAPI()
			cmd.Flags().Bool("debug", false, "")
			cmd.SetOut(&out)
			cmd.SetArgs(tt.args)

			err := cmd.Execute()
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, out.String())
		})
	}
}
