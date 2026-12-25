package api

import (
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
		server       string
		browseServer string
		login        string
		keyring      string
		want         string
	}{
		{name: "falls back to the site", server: gateway, browseServer: site, login: "site@example.com", want: "site-token"},
		{name: "gateway entry before the site", server: gateway, browseServer: site, login: "both@example.com", want: "gateway-token"},
		{
			name:         "keyring before the site",
			server:       gateway,
			browseServer: site,
			login:        "site@example.com",
			keyring:      "keyring-token",
			want:         "keyring-token",
		},
		{name: "no site", server: gateway, login: "site@example.com", want: ""},
		{name: "server is not the gateway", server: "https://jira.example.com", browseServer: site, login: "site@example.com", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			keyring.MockInit()
			if tt.keyring != "" {
				require.NoError(t, keyring.Set("jira-cli", tt.login, tt.keyring))
			}

			got := GetAPIToken(jira.Config{Server: tt.server, BrowseServer: tt.browseServer, Login: tt.login})

			assert.Equal(t, tt.want, got)
		})
	}
}
