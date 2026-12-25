package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"github.com/rethab/jira-cli/pkg/jira"
)

// The netrc package reads its file once per process, so the file has to be in
// place before any test in this package resolves a token. Pointing NETRC at it
// also keeps the tests away from the developer's own ~/.netrc.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "jira-cli-api-test")
	if err != nil {
		panic(err)
	}

	// The parser drops entries without a password, so nopass@example.com is not
	// in the netrc at all as far as GetAPIToken can tell.
	netrcFile := filepath.Join(dir, "netrc")
	data := "machine jira.example.com login netrc@example.com password netrc-token\n" +
		"machine jira.example.com login nopass@example.com\n" +
		"machine api.atlassian.com login both@example.com password gateway-token\n" +
		"machine acme.atlassian.net login both@example.com password site-token\n" +
		"machine acme.atlassian.net login site@example.com password site-token\n"
	if err := os.WriteFile(netrcFile, []byte(data), 0o600); err != nil {
		panic(err)
	}
	if err := os.Setenv("NETRC", netrcFile); err != nil {
		panic(err)
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestGetAPIToken(t *testing.T) {
	const server = "https://jira.example.com"

	tests := []struct {
		name     string
		login    string
		explicit string
		viper    string
		keyring  string
		want     string
	}{
		{
			name:     "explicit token wins",
			login:    "netrc@example.com",
			explicit: "explicit-token",
			viper:    "viper-token",
			keyring:  "keyring-token",
			want:     "explicit-token",
		},
		{
			name:    "api_token from the config before netrc",
			login:   "netrc@example.com",
			viper:   "viper-token",
			keyring: "keyring-token",
			want:    "viper-token",
		},
		{
			name:    "netrc before the keyring",
			login:   "netrc@example.com",
			keyring: "keyring-token",
			want:    "netrc-token",
		},
		{
			name:    "keyring when netrc has no entry",
			login:   "other@example.com",
			keyring: "keyring-token",
			want:    "keyring-token",
		},
		{
			name:    "keyring when the netrc entry has no password",
			login:   "nopass@example.com",
			keyring: "keyring-token",
			want:    "keyring-token",
		},
		{
			name:  "nothing found",
			login: "other@example.com",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			keyring.MockInit()

			if tt.viper != "" {
				viper.Set("api_token", tt.viper)
			}
			if tt.keyring != "" {
				require.NoError(t, keyring.Set("jira-cli", tt.login, tt.keyring))
			}

			got := GetAPIToken(jira.Config{Server: server, Login: tt.login, APIToken: tt.explicit})

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGetAPITokenWithBrowseServer(t *testing.T) {
	const (
		gateway = "https://api.atlassian.com/ex/jira/abc-123"
		site    = "https://acme.atlassian.net"
	)

	tests := []struct {
		name         string
		login        string
		browseServer string
		want         string
	}{
		{name: "falls back to the site", login: "site@example.com", browseServer: site, want: "site-token"},
		{name: "gateway entry before the site", login: "both@example.com", browseServer: site, want: "gateway-token"},
		{name: "no site", login: "site@example.com", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			keyring.MockInit()

			got := GetAPIToken(jira.Config{Server: gateway, BrowseServer: tt.browseServer, Login: tt.login})

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClientBrowseServer(t *testing.T) {
	tests := []struct {
		name           string
		explicitServer bool
		want           string
	}{
		{name: "configured server uses the site's netrc entry", want: "site-token"},
		{
			// `jira init` over an existing config must not send that site's token elsewhere.
			name:           "explicit server doesn't",
			explicitServer: true,
			want:           "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			jiraClient = nil
			t.Cleanup(func() {
				viper.Reset()
				jiraClient = nil
			})
			keyring.MockInit()

			var got string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, got, _ = r.BasicAuth()
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{}`))
			}))
			defer server.Close()

			viper.Set("server", server.URL)
			viper.Set("browse_server", "https://acme.atlassian.net")
			viper.Set("login", "site@example.com")

			var config jira.Config
			if tt.explicitServer {
				config.Server = server.URL
			}

			_, err := Client(config).Me()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
