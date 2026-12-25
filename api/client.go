package api

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/zalando/go-keyring"

	"github.com/rethab/jira-cli/internal/cmdutil"
	"github.com/rethab/jira-cli/pkg/jira"
	"github.com/rethab/jira-cli/pkg/jira/filter"
	"github.com/rethab/jira-cli/pkg/netrc"
)

const (
	// clientTimeout bounds connection setup: the TCP connect and the TLS handshake.
	clientTimeout = 15 * time.Second
	// defaultResponseTimeout bounds the wait for Jira to start answering once
	// the request is sent. It is larger than clientTimeout because heavy
	// searches and busy Data Center instances can take tens of seconds to
	// respond. The `timeout` config key overrides it.
	defaultResponseTimeout = 60 * time.Second
)

var jiraClient *jira.Client

// Client initializes and returns jira client.
func Client(config jira.Config) *jira.Client {
	if jiraClient != nil {
		return jiraClient
	}

	if config.Server == "" {
		config.Server = viper.GetString("server")
	}
	if config.Installation == "" {
		config.Installation = viper.GetString("installation")
	}
	if config.BrowseServer == "" {
		config.BrowseServer = viper.GetString("browse_server")
	}
	if config.Login == "" {
		config.Login = viper.GetString("login")
	}
	config.APIToken = GetAPIToken(config)
	if config.AuthType == nil {
		authType := jira.AuthType(viper.GetString("auth_type"))
		config.AuthType = &authType
	}
	if config.Insecure == nil {
		insecure := viper.GetBool("insecure")
		config.Insecure = &insecure
	}

	// MTLS

	if config.MTLSConfig.CaCert == "" {
		config.MTLSConfig.CaCert = viper.GetString("mtls.ca_cert")
	}
	if config.MTLSConfig.ClientCert == "" {
		config.MTLSConfig.ClientCert = viper.GetString("mtls.client_cert")
	}
	if config.MTLSConfig.ClientKey == "" {
		config.MTLSConfig.ClientKey = viper.GetString("mtls.client_key")
	}

	responseTimeout, err := configuredResponseTimeout()
	if err != nil {
		// Client has no error return and its ~50 callers all exit on failure, so
		// fail here rather than silently falling back to the default.
		cmdutil.Failed("Error: %s", err)
	}

	jiraClient = jira.NewClient(
		config,
		jira.WithTimeout(clientTimeout),
		jira.WithResponseTimeout(responseTimeout),
		jira.WithInsecureTLS(*config.Insecure),
	)

	return jiraClient
}

// configuredResponseTimeout reads the `timeout` setting. Going through
// viper.GetString is what lets AutomaticEnv pick up JIRA_TIMEOUT.
func configuredResponseTimeout() (time.Duration, error) {
	return parseResponseTimeout(viper.GetString("timeout"))
}

// parseResponseTimeout turns the raw `timeout` setting into a duration. It is
// parsed here instead of with viper.GetDuration, which reads a bare integer as
// nanoseconds, so `timeout: 120` would mean 120ns and fail every request.
// Unset means the default; zero disables the limit.
func parseResponseTimeout(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultResponseTimeout, nil
	}

	d, err := time.ParseDuration(raw)
	if err != nil {
		// ParseInt saturates on ErrRange, so out-of-range input lands in the
		// bounds checks below.
		secs, intErr := strconv.ParseInt(raw, 10, 64)
		if intErr != nil && !errors.Is(intErr, strconv.ErrRange) {
			return 0, fmt.Errorf("invalid timeout %q: use a duration like 90s or 2m, or a number of seconds", raw)
		}
		if secs < 0 {
			return 0, fmt.Errorf("invalid timeout %q: must not be negative", raw)
		}
		if secs > math.MaxInt64/int64(time.Second) {
			return 0, fmt.Errorf("invalid timeout %q: too large", raw)
		}
		d = time.Duration(secs) * time.Second
	}

	if d < 0 {
		return 0, fmt.Errorf("invalid timeout %q: must not be negative", raw)
	}

	return d, nil
}

// GetAPIToken resolves the token the client authenticates with, so that the
// pre-flight check in the root command agrees with what Client will use.
func GetAPIToken(config jira.Config) string {
	if config.APIToken != "" {
		return config.APIToken
	}
	if apiToken := viper.GetString("api_token"); apiToken != "" {
		return apiToken
	}

	if netrcConfig, _ := netrc.Read(config.Server, config.Login); netrcConfig != nil && netrcConfig.Password != "" {
		return netrcConfig.Password
	}

	if secret, _ := keyring.Get("jira-cli", config.Login); secret != "" {
		return secret
	}

	// The site comes last, because its entry may still hold a classic token,
	// which the gateway rejects. Any other server is a different host that must
	// not get the site's password.
	if jira.IsAPIGateway(config.Server) {
		if netrcConfig, _ := netrc.Read(config.BrowseServer, config.Login); netrcConfig != nil && netrcConfig.Password != "" {
			return netrcConfig.Password
		}
	}

	return ""
}

// DefaultClient returns default jira client.
func DefaultClient(debug bool) *jira.Client {
	return Client(jira.Config{Debug: debug})
}

// ProxyCreate uses either a v2 or v3 version of the Jira POST /issue
// endpoint to create an issue based on configured installation type.
// Defaults to v3 if installation type is not defined in the config.
func ProxyCreate(c *jira.Client, cr *jira.CreateRequest) (*jira.CreateResponse, error) {
	var (
		resp *jira.CreateResponse
		err  error
	)

	it := viper.GetString("installation")

	if it == jira.InstallationTypeLocal {
		resp, err = c.CreateV2(cr)
	} else {
		resp, err = c.Create(cr)
	}

	return resp, err
}

// ProxyGetIssueRaw executes the same request as ProxyGetIssue but returns raw API response body string.
func ProxyGetIssueRaw(c *jira.Client, key string) (string, error) {
	it := viper.GetString("installation")
	if it == jira.InstallationTypeLocal {
		return c.GetIssueV2Raw(key)
	}
	return c.GetIssueRaw(key)
}

// ProxyGetIssue uses either a v2 or v3 version of the Jira GET /issue/{key}
// endpoint to fetch the issue details based on configured installation type.
// Defaults to v3 if installation type is not defined in the config.
func ProxyGetIssue(c *jira.Client, key string, opts ...filter.Filter) (*jira.Issue, error) {
	var (
		iss *jira.Issue
		err error
	)

	it := viper.GetString("installation")

	if it == jira.InstallationTypeLocal {
		iss, err = c.GetIssueV2(key, opts...)
	} else {
		iss, err = c.GetIssue(key, opts...)
	}

	return iss, err
}

// ProxyGetIssueComments uses either a v2 or v3 version of the Jira GET
// /issue/{key}/comment endpoint based on configured installation type, so
// comment bodies are ADF on Cloud and wiki markup on Server/Data Center.
// Defaults to v3 if installation type is not defined in the config.
func ProxyGetIssueComments(c *jira.Client, key string) ([]jira.Comment, error) {
	if viper.GetString("installation") == jira.InstallationTypeLocal {
		return c.GetIssueCommentsV2(key)
	}
	return c.GetIssueComments(key)
}

// ProxyGetIssueComment is ProxyGetIssueComments for a single comment.
func ProxyGetIssueComment(c *jira.Client, key, id string) (*jira.Comment, error) {
	if viper.GetString("installation") == jira.InstallationTypeLocal {
		return c.GetIssueCommentV2(key, id)
	}
	return c.GetIssueComment(key, id)
}

// ProxySearch uses either a v2 or v3 version of the Jira GET /search endpoint
// to search for the relevant issues based on configured installation type.
// Defaults to v3 if installation type is not defined in the config.
func ProxySearch(c *jira.Client, jql string, from, limit uint) (*jira.SearchResult, error) {
	var (
		issues *jira.SearchResult
		err    error
	)

	it := viper.GetString("installation")

	if it == jira.InstallationTypeLocal {
		issues, err = c.SearchV2(jql, from, limit)
	} else {
		issues, err = c.Search(jql, limit)
	}

	return issues, err
}

// ProxyAssignIssue uses either a v2 or v3 version of the PUT /issue/{key}/assignee
// endpoint to assign an issue to the user.
// Defaults to v3 if installation type is not defined in the config.
func ProxyAssignIssue(c *jira.Client, key string, user *jira.User, def string) error {
	it := viper.GetString("installation")
	assignee := def

	if user != nil {
		switch it {
		case jira.InstallationTypeLocal:
			assignee = user.Name
		default:
			assignee = user.AccountID
		}
	}

	if it == jira.InstallationTypeLocal {
		return c.AssignIssueV2(key, assignee)
	}
	return c.AssignIssue(key, assignee)
}

// ProxyUserSearch uses either v2 or v3 version of the GET /user/assignable/search
// endpoint to search for the users assignable to the given issue.
// Defaults to v3 if installation type is not defined in the config.
func ProxyUserSearch(c *jira.Client, opts *jira.UserSearchOptions) ([]*jira.User, error) {
	var (
		users []*jira.User
		err   error
	)

	it := viper.GetString("installation")

	if it == jira.InstallationTypeLocal {
		users, err = c.UserSearchV2(opts)
	} else {
		users, err = c.UserSearch(opts)
	}

	return users, err
}

// ProxyUserSearchViewIssue uses either v2 or v3 version of the GET /user/viewissue/search
// endpoint to search for the users that can view the given issue or project.
// Defaults to v3 if installation type is not defined in the config.
func ProxyUserSearchViewIssue(c *jira.Client, opts *jira.UserSearchOptions) ([]*jira.User, error) {
	if viper.GetString("installation") == jira.InstallationTypeLocal {
		return c.UserSearchViewIssueV2(opts)
	}
	return c.UserSearchViewIssue(opts)
}

// ProxyTransitions uses either v2 or v3 version of the GET /issue/{key}/transitions
// endpoint to fetch valid transitions for an issue.
// Defaults to v3 if installation type is not defined in the config.
func ProxyTransitions(c *jira.Client, key string) ([]*jira.Transition, error) {
	var (
		transitions []*jira.Transition
		err         error
	)

	it := viper.GetString("installation")

	if it == jira.InstallationTypeLocal {
		transitions, err = c.TransitionsV2(key)
	} else {
		transitions, err = c.Transitions(key)
	}

	return transitions, err
}

// ProxyTransitionsRaw executes the same request as ProxyTransitions but returns raw API response body string.
func ProxyTransitionsRaw(c *jira.Client, key string) (string, error) {
	it := viper.GetString("installation")
	if it == jira.InstallationTypeLocal {
		return c.TransitionsV2Raw(key)
	}
	return c.TransitionsRaw(key)
}

// ProxyTransitionsWithFields is ProxyTransitions with the fields of each transition's screen expanded.
func ProxyTransitionsWithFields(c *jira.Client, key string) ([]*jira.Transition, error) {
	if viper.GetString("installation") == jira.InstallationTypeLocal {
		return c.TransitionsV2WithFields(key)
	}
	return c.TransitionsWithFields(key)
}

// ProxyTransitionsWithFieldsRaw is ProxyTransitionsRaw with the fields of each transition's screen expanded.
func ProxyTransitionsWithFieldsRaw(c *jira.Client, key string) (string, error) {
	if viper.GetString("installation") == jira.InstallationTypeLocal {
		return c.TransitionsV2WithFieldsRaw(key)
	}
	return c.TransitionsWithFieldsRaw(key)
}

// ProxyChangelog uses either the v3 changelog endpoint or the v2 expanded issue to fetch
// all changelog histories of an issue, oldest first, based on configured installation type.
// Defaults to v3 if installation type is not defined in the config.
func ProxyChangelog(c *jira.Client, key string) ([]jira.ChangelogHistory, error) {
	if viper.GetString("installation") == jira.InstallationTypeLocal {
		return c.ChangelogV2(key)
	}
	return c.Changelog(key)
}

// ProxyWatchIssue uses either a v2 or v3 version of the PUT /issue/{key}/watchers
// endpoint to assign an issue to the user. Defaults to v3 if installation type is
// not defined in the config.
func ProxyWatchIssue(c *jira.Client, key string, user *jira.User) error {
	it := viper.GetString("installation")

	var assignee string

	if user != nil {
		switch it {
		case jira.InstallationTypeLocal:
			assignee = user.Name
		default:
			assignee = user.AccountID
		}
	}

	if it == jira.InstallationTypeLocal {
		return c.WatchIssueV2(key, assignee)
	}
	return c.WatchIssue(key, assignee)
}

// CheckNotificationsAvailable returns an error if the configured installation
// has no notification feed, which only Jira Cloud does. Call it before creating
// a client: with cf-access, creating one already contacts the server.
func CheckNotificationsAvailable() error {
	if strings.EqualFold(strings.TrimSpace(viper.GetString("installation")), jira.InstallationTypeLocal) {
		return errors.New("notifications are available on Jira Cloud only")
	}
	return nil
}
