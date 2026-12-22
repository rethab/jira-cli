package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	apiGatewayHost     = "api.atlassian.com"
	apiGatewayJiraPath = "/ex/jira/"
)

// ErrGraphQL denotes a GraphQL request that failed despite a successful HTTP response.
type ErrGraphQL struct {
	Messages []string
}

func (e *ErrGraphQL) Error() string {
	return "jira: " + strings.Join(e.Messages, "; ")
}

// graphQLTarget returns the GraphQL endpoint and the cloud ID of the configured
// server. The endpoint is always on the configured host, so that credentials
// are never sent anywhere else.
func (c *Client) graphQLTarget() (endpoint, cloudID string, err error) {
	server, err := url.Parse(c.server)
	if err != nil {
		return "", "", err
	}

	// Scoped tokens are configured with the API gateway, whose URL names the site.
	if rest, ok := strings.CutPrefix(server.Path, apiGatewayJiraPath); ok && strings.EqualFold(server.Hostname(), apiGatewayHost) {
		cloudID, _, _ = strings.Cut(rest, "/")
		return server.Scheme + "://" + server.Host + "/graphql", cloudID, nil
	}

	cloudID, err = FetchCloudID(&http.Client{Transport: c.transport}, c.server)
	if err != nil {
		return "", "", fmt.Errorf("notifications need a Jira Cloud site: %w", err)
	}

	return c.server + "/gateway/api/graphql", cloudID, nil
}

// graphQL runs a GraphQL operation and decodes the `data` of its response into out.
func (c *Client) graphQL(ctx context.Context, endpoint, operation, query string, variables, out any) error {
	body, err := json.Marshal(map[string]any{
		"query":         query,
		"operationName": operation,
		"variables":     variables,
	})
	if err != nil {
		return err
	}

	res, err := c.request(ctx, http.MethodPost, endpoint, body, Header{
		"Accept":       "application/json",
		"Content-Type": "application/json",
	})
	if err != nil {
		return err
	}
	if res == nil {
		return ErrEmptyResponse
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return formatUnexpectedResponse(res)
	}

	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		return err
	}

	// Errors come with status 200, possibly next to partial data, which would pass for the whole answer.
	if len(envelope.Errors) > 0 {
		gqlErr := &ErrGraphQL{}
		for _, e := range envelope.Errors {
			gqlErr.Messages = append(gqlErr.Messages, e.Message)
		}
		return gqlErr
	}

	if len(envelope.Data) == 0 {
		return ErrEmptyResponse
	}

	return json.Unmarshal(envelope.Data, out)
}
