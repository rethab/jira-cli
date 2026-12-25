package config

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestExists(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		input    string
		expected bool
	}{
		{
			name:     "it returns false for empty file",
			input:    "",
			expected: false,
		},
		{
			name:     "it returns false if file doesn't exist",
			input:    "invalid.txt",
			expected: false,
		},
		{
			name:     "it returns true if the file exist",
			input:    "/testdata/empty.txt",
			expected: true,
		},
	}

	cwd, err := os.Getwd()
	assert.NoError(t, err)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := tc.input
			if path != "" {
				path = cwd + tc.input
			}

			assert.Equal(t, tc.expected, Exists(path))
		})
	}
}

func TestCreate(t *testing.T) {
	cwd, err := os.Getwd()
	assert.NoError(t, err)

	file := cwd + "/testdata/.tmp/.jira.yml"

	// case: file doesn't exist
	assert.NoError(t, create(file))

	// case: file exists, will create .bkp file
	assert.NoError(t, create(file))

	// Remove created file. Fails if those files were not created.
	assert.NoError(t, os.Remove(file))
	assert.NoError(t, os.Remove(file+".bkp"))
	assert.NoError(t, os.Remove(filepath.Dir(file)))
}

func TestGetBoardSuggestionsFallsBackToNoneOnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cases := []struct {
		name         string
		installation string
	}{
		{name: "cloud installation", installation: jira.InstallationTypeCloud},
		{name: "local installation", installation: jira.InstallationTypeLocal},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{})
			gen.value.installation = tc.installation
			gen.jiraClient = jira.NewClient(jira.Config{Server: server.URL}, jira.WithTimeout(3*time.Second))

			err := gen.getBoardSuggestions("TEST")
			assert.NoError(t, err)
			assert.Equal(t, []string{optionNone}, gen.boardSuggestions)
		})
	}
}

func TestUseScopedTokenServer(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/_edge/tenant_info", r.URL.Path)
		_, _ = w.Write([]byte(`{"cloudId":"abc-123"}`))
	}))
	defer site.Close()

	gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{ScopedToken: new(true)})
	gen.value.server = site.URL + "/jira/your-work"

	assert.NoError(t, gen.useScopedTokenServer(site.Client()))
	assert.Equal(t, "https://api.atlassian.com/ex/jira/abc-123", gen.value.server)
	assert.Equal(t, site.URL, gen.value.browseServer)
}

func TestUseScopedTokenServerEscapesCloudID(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"cloudId":"abc/../123"}`))
	}))
	defer site.Close()

	gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{ScopedToken: new(true)})
	gen.value.server = site.URL

	assert.NoError(t, gen.useScopedTokenServer(site.Client()))
	assert.Equal(t, "https://api.atlassian.com/ex/jira/abc%2F..%2F123", gen.value.server)
}

func TestUseScopedTokenServerReturnsLookupError(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer site.Close()

	gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{ScopedToken: new(true)})
	gen.value.server = site.URL

	err := gen.useScopedTokenServer(site.Client())
	assert.ErrorContains(t, err, "cloud ID")
	assert.Equal(t, site.URL, gen.value.server)
	assert.Empty(t, gen.value.browseServer)
}

func TestUseScopedTokenServerKeepsGatewayServer(t *testing.T) {
	gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{ScopedToken: new(true)})
	gen.value.server = "https://api.atlassian.com/ex/jira/abc-123"

	assert.NoError(t, gen.useScopedTokenServer(&http.Client{Transport: failingTransport{}}))
	assert.Equal(t, "https://api.atlassian.com/ex/jira/abc-123", gen.value.server)
	assert.Empty(t, gen.value.browseServer)
}

func TestUseScopedTokenServerRejectsInvalidURL(t *testing.T) {
	for _, server := range []string{"acme.atlassian.net", "ftp://acme.atlassian.net", "https://"} {
		gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{ScopedToken: new(true)})
		gen.value.server = server

		assert.ErrorContains(t, gen.useScopedTokenServer(&http.Client{Transport: failingTransport{}}), "not a valid server URL")
	}
}

func TestCloudIDLookupClientHonoursInsecure(t *testing.T) {
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"cloudId":"abc-123"}`))
	}))
	defer site.Close()

	for _, insecure := range []bool{false, true} {
		gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{ScopedToken: new(true), Insecure: insecure})
		gen.value.server = site.URL

		err := gen.useScopedTokenServer(gen.cloudIDLookupClient())
		if insecure {
			assert.NoError(t, err)
		} else {
			assert.ErrorContains(t, err, "certificate")
		}
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("unexpected request")
}

func TestWriteBrowseServer(t *testing.T) {
	cases := []struct {
		name         string
		browseServer string
	}{
		{name: "scoped token", browseServer: "https://acme.atlassian.net"},
		{name: "classic token", browseServer: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yml")

			assert.NoError(t, create(path))

			gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{})
			gen.value.server = "https://example.test"
			gen.value.browseServer = tc.browseServer

			_, err := gen.write(path)
			assert.NoError(t, err)

			got := viper.New()
			got.SetConfigFile(path)
			assert.NoError(t, got.ReadInConfig())
			assert.Equal(t, "https://example.test", got.GetString("server"))
			assert.Equal(t, tc.browseServer, got.GetString("browse_server"))
			assert.Equal(t, tc.browseServer != "", got.IsSet("browse_server"))
		})
	}
}

func TestConfigureInstallationTypeRejectsScopedTokenForLocal(t *testing.T) {
	gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{Installation: "local", ScopedToken: new(true)})

	assert.ErrorIs(t, gen.configureInstallationType(), ErrScopedTokenLocal)
}

func TestConfigureInstallationTypeAcceptsDisabledScopedTokenForLocal(t *testing.T) {
	gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{Installation: "local", ScopedToken: new(false)})

	assert.NoError(t, gen.configureInstallationType())
}

// The prompt fails without a terminal, so no error means that nothing was asked.
func TestConfigureCloudTokenTypeDoesNotPrompt(t *testing.T) {
	cases := []struct {
		name         string
		installation string
		interactive  bool
		scopedToken  *bool
	}{
		{name: "stdin is not a terminal", installation: jira.InstallationTypeCloud},
		{name: "local installation", installation: jira.InstallationTypeLocal, interactive: true},
		{name: "--scoped-token", installation: jira.InstallationTypeCloud, interactive: true, scopedToken: new(true)},
		{name: "--scoped-token=false", installation: jira.InstallationTypeCloud, interactive: true, scopedToken: new(false)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gen := NewJiraCLIConfigGenerator(&JiraCLIConfig{ScopedToken: tc.scopedToken})
			gen.value.installation = tc.installation

			assert.NoError(t, gen.configureCloudTokenType(tc.interactive))
			assert.Equal(t, tc.scopedToken, gen.usrCfg.ScopedToken)
		})
	}
}

func TestConfigureCloudTokenTypePromptsOnlyIfNeeded(t *testing.T) {
	allFlags := JiraCLIConfig{
		Installation: "cloud",
		Server:       "https://acme.atlassian.net",
		Login:        "person@example.com",
		Project:      "TEST",
		Board:        "None",
	}

	cases := []struct {
		name    string
		change  func(*JiraCLIConfig)
		prompts bool
	}{
		{name: "all flags", change: func(*JiraCLIConfig) {}},
		{name: "gateway server", change: func(c *JiraCLIConfig) {
			*c = JiraCLIConfig{Server: "https://api.atlassian.com/ex/jira/abc-123"}
		}},
		{name: "no installation", change: func(c *JiraCLIConfig) { c.Installation = "" }, prompts: true},
		{name: "no server", change: func(c *JiraCLIConfig) { c.Server = "" }, prompts: true},
		{name: "no login", change: func(c *JiraCLIConfig) { c.Login = "" }, prompts: true},
		{name: "no project", change: func(c *JiraCLIConfig) { c.Project = "" }, prompts: true},
		{name: "no board", change: func(c *JiraCLIConfig) { c.Board = "" }, prompts: true},
	}

	// A closed stdin makes the prompt fail, also if the tests run in a terminal.
	stdin := os.Stdin
	t.Cleanup(func() { os.Stdin = stdin })
	closed, err := os.Open(os.DevNull)
	assert.NoError(t, err)
	assert.NoError(t, closed.Close())
	os.Stdin = closed

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := allFlags
			tc.change(&cfg)
			gen := NewJiraCLIConfigGenerator(&cfg)
			gen.value.installation = jira.InstallationTypeCloud

			err := gen.configureCloudTokenType(true)
			if tc.prompts {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
