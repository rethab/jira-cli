//nolint:dupl
package jira

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/api/3/search", r.URL.Path)
		assert.Equal(t, url.Values{
			"jql": []string{"project=TEST AND status=Done"},
		}, r.URL.Query())
		assert.Equal(t, "text/plain", r.Header.Get("Content-Type"))

		w.WriteHeader(200)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second), WithInsecureTLS(true))
	resp, err := client.Get(context.Background(), "/search?jql=project=TEST%20AND%20status=Done", Header{
		"Content-Type": "text/plain",
	})

	assert.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestRequestRaw(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/agile/1.0/board?maxResults=10", r.URL.RequestURI())
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "Bearer api-token", r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	authType := AuthTypeBearer
	client := NewClient(
		Config{Server: server.URL, APIToken: "api-token", AuthType: &authType},
		WithTimeout(3*time.Second),
	)
	for _, tt := range []struct {
		name     string
		endpoint string
		wantErr  bool
	}{
		{
			name:     "GET",
			endpoint: "/rest/agile/1.0/board?maxResults=10",
		},
		{
			name:     "absolute URL",
			endpoint: "https://other.example.com/rest/api/3/myself",
			wantErr:  true,
		},
		{
			name:     "protocol-relative URL",
			endpoint: "//other.example.com/rest/api/3/myself",
			wantErr:  true,
		},
		{
			name:     "path without leading slash",
			endpoint: "rest/agile/1.0/board?maxResults=10",
		},
		{
			name:     "empty path",
			endpoint: "",
			wantErr:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := client.RequestRaw(context.Background(), http.MethodGet, tt.endpoint, nil, nil)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, resp)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
			_ = resp.Body.Close()
		})
	}
}

func TestRequestRawAuthorizationHeaderReplacesConfiguredAuth(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Values("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	for _, authType := range []AuthType{AuthTypeBasic, AuthTypeBearer} {
		t.Run(authType.String(), func(t *testing.T) {
			client := NewClient(
				Config{Server: server.URL, Login: "user", APIToken: "api-token", AuthType: &authType},
				WithTimeout(3*time.Second),
			)

			resp, err := client.RequestRaw(
				context.Background(), http.MethodGet, "/rest/api/3/myself", nil,
				Header{"Authorization": "Bearer other-token"},
			)
			require.NoError(t, err)
			_ = resp.Body.Close()

			assert.Equal(t, []string{"Bearer other-token"}, got)
		})
	}
}

func TestRequestRawPassesNonJSONThrough(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("attached notes"))
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.RequestRaw(context.Background(), http.MethodGet, "/rest/api/3/attachment/content/1", nil, nil)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "attached notes", string(body))
}

func TestGetV1(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/agile/1.0/epic/TEST-1/issue", r.URL.Path)
		assert.Equal(t, url.Values{
			"jql": []string{"project=TEST AND status=Done"},
		}, r.URL.Query())

		w.WriteHeader(200)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.GetV1(context.Background(), "/epic/TEST-1/issue?jql=project=TEST%20AND%20status=Done", nil)

	assert.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestGetV2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/api/2/search", r.URL.Path)
		assert.Equal(t, url.Values{
			"jql": []string{"project=TEST AND status=Done"},
		}, r.URL.Query())
		assert.Equal(t, "text/plain", r.Header.Get("Content-Type"))

		w.WriteHeader(200)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.GetV2(context.Background(), "/search?jql=project=TEST%20AND%20status=Done", Header{
		"Content-Type": "text/plain",
	})

	assert.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestPost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/api/3/issue", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "jira-cli", r.Header.Get("X-Requested-By"))

		w.WriteHeader(201)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.Post(context.Background(), "/issue", []byte("hello"), Header{
		"Content-Type":   "application/json",
		"X-Requested-By": "jira-cli",
	})

	assert.NoError(t, err)
	assert.Equal(t, 201, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestPostV2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/api/2/issue", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "jira-cli", r.Header.Get("X-Requested-By"))

		w.WriteHeader(201)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.PostV2(context.Background(), "/issue", []byte("hello"), Header{
		"Content-Type":   "application/json",
		"X-Requested-By": "jira-cli",
	})

	assert.NoError(t, err)
	assert.Equal(t, 201, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestPostV1(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/agile/1.0/issue", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "jira-cli", r.Header.Get("X-Requested-By"))

		w.WriteHeader(201)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.PostV1(context.Background(), "/issue", []byte("hello"), Header{
		"Content-Type":   "application/json",
		"X-Requested-By": "jira-cli",
	})

	assert.NoError(t, err)
	assert.Equal(t, 201, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestPut(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/api/3/issue/TEST-1/assignee", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "jira-cli", r.Header.Get("X-Requested-By"))

		w.WriteHeader(204)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.Put(context.Background(), "/issue/TEST-1/assignee", []byte("jon"), Header{
		"Content-Type":   "application/json",
		"X-Requested-By": "jira-cli",
	})

	assert.NoError(t, err)
	assert.Equal(t, 204, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestPutV2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/api/2/issue/TEST-1/assignee", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "jira-cli", r.Header.Get("X-Requested-By"))

		w.WriteHeader(204)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.PutV2(context.Background(), "/issue/TEST-1/assignee", []byte("jon"), Header{
		"Content-Type":   "application/json",
		"X-Requested-By": "jira-cli",
	})

	assert.NoError(t, err)
	assert.Equal(t, 204, resp.StatusCode)

	_ = resp.Body.Close()
}

func TestGetV2_UnexpectedContentType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("<html><body>Please sign in</body></html>"))
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.GetV2(context.Background(), "/myself", nil)
	// request() closes the body before returning the error; bodyclose can't see that.
	if resp != nil {
		defer func() { _ = resp.Body.Close() }()
	}

	assert.Nil(t, resp)
	require.Error(t, err)

	var ctErr *ErrUnexpectedContentType
	require.ErrorAs(t, err, &ctErr)
	assert.Equal(t, 200, ctErr.StatusCode)
	assert.Equal(t, "text/html; charset=utf-8", ctErr.ContentType)
	assert.Equal(t, "<html><body>Please sign in</body></html>", ctErr.BodySnippet)
	assert.Contains(t, err.Error(), "Please sign in")
}

func TestUnexpectedContentTypeBodySnippetIsTruncated(t *testing.T) {
	body := "<html><body>" + strings.Repeat("x", 500) + "</body></html>"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.GetV2(context.Background(), "/myself", nil)
	// request() closes the body before returning the error; bodyclose can't see that.
	if resp != nil {
		defer func() { _ = resp.Body.Close() }()
	}

	var ctErr *ErrUnexpectedContentType
	require.ErrorAs(t, err, &ctErr)
	assert.Equal(t, "<html><body>"+strings.Repeat("x", 188)+"...", ctErr.BodySnippet)
}

func TestJSONResponsesPassThrough(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		statusCode  int
		body        string
	}{
		{name: "json content type", contentType: "application/json", statusCode: 200, body: `{"k":"v"}`},
		{name: "no content type on empty body", contentType: "", statusCode: 204, body: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.contentType != "" {
					w.Header().Set("Content-Type", tc.contentType)
				}
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
			resp, err := client.GetV2(context.Background(), "/myself", nil)
			require.NoError(t, err)
			require.NotNil(t, resp)
			defer func() { _ = resp.Body.Close() }()

			assert.Equal(t, tc.statusCode, resp.StatusCode)
		})
	}
}

func TestNonJSONErrorResponseStillUnexpectedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(404)
		_, _ = w.Write([]byte("<html><body>Not Found</body></html>"))
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.GetV2(context.Background(), "/myself", nil)
	require.NoError(t, err)
	require.NotNil(t, resp)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, 404, resp.StatusCode)

	var ctErr *ErrUnexpectedContentType
	assert.NotErrorAs(t, err, &ctErr)
}

func TestDeleteV2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/api/2/issue/TEST-1", r.URL.Path)
		assert.Equal(t, "jira-cli", r.Header.Get("X-Requested-By"))

		w.WriteHeader(204)
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	resp, err := client.DeleteV2(context.Background(), "/issue/TEST-1", Header{
		"X-Requested-By": "jira-cli",
	})

	assert.NoError(t, err)
	assert.Equal(t, 204, resp.StatusCode)

	_ = resp.Body.Close()
}

type mockRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f mockRoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestCFAccessRoundTripper provides a **very** narrow unit test to ensure the
// CF Access Header token value is set by the custom round-tripper.
func TestCFAccessRoundTripper(t *testing.T) {
	token := "tmp-access-token"
	wantResponse := &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	next := mockRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, token, req.Header.Get(cfAccessHeader))
		return wantResponse, nil
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"https://jira.example.com", nil)
	req.Header.Set(cfAccessHeader, "stale-token")

	resp, err := NewCFAccessRoundTripper(token, "jira.example.com", next).RoundTrip(req)

	assert.NoError(t, err)
	assert.Same(t, wantResponse, resp)
	assert.Equal(t, "stale-token", req.Header.Get(cfAccessHeader))

	_ = resp.Body.Close()
}

func TestCFAccessURLUsesHTTPS(t *testing.T) {
	cases := []struct {
		server   string
		expected string
	}{
		{server: "https://jira.example.com", expected: "https://jira.example.com"},
		{server: "http://jira.example.com", expected: "https://jira.example.com"},
		{server: "http://jira.example.com/jira", expected: "https://jira.example.com/jira"},
	}

	for _, tc := range cases {
		t.Run(tc.server, func(t *testing.T) {
			u, err := cfAccessURL(tc.server)

			require.NoError(t, err)
			assert.Equal(t, tc.expected, u.String())
		})
	}
}

func TestCFAccessRoundTripperSkipsOtherHosts(t *testing.T) {
	next := mockRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		assert.Empty(t, req.Header.Get(cfAccessHeader))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"https://cdn.example.com/attachment", nil)

	resp, err := NewCFAccessRoundTripper("tmp-access-token", "jira.example.com", next).RoundTrip(req)

	assert.NoError(t, err)

	_ = resp.Body.Close()
}

func requireTimeout(t *testing.T, client *Client) {
	t.Helper()

	resp, err := client.Get(context.Background(), "/myself", nil)
	if resp != nil {
		_ = resp.Body.Close()
	}

	var netErr net.Error
	require.ErrorAs(t, err, &netErr)
	assert.True(t, netErr.Timeout(), "expected a timeout error, got: %v", err)
}

func TestResponseHeaderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	requireTimeout(t, NewClient(
		Config{Server: server.URL},
		WithTimeout(3*time.Second),
		WithResponseTimeout(200*time.Millisecond),
	))
}

func TestTLSHandshakeTimeout(t *testing.T) {
	// Never accepting still lets the kernel complete the TCP connect, but
	// nothing ever answers the ClientHello.
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	requireTimeout(t, NewClient(
		Config{Server: "https://" + ln.Addr().String()},
		WithTimeout(200*time.Millisecond),
		WithInsecureTLS(true),
	))
}

func TestResponseTimeoutDoesNotLimitBody(t *testing.T) {
	const responseTimeout = 500 * time.Millisecond

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := NewClient(
		Config{Server: server.URL},
		WithTimeout(3*time.Second),
		WithResponseTimeout(responseTimeout),
	)

	resp, err := client.Get(context.Background(), "/myself", nil)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	// Holding the body back past the limit only passes if the limit stopped
	// counting once the headers arrived.
	time.Sleep(responseTimeout + 100*time.Millisecond)
	close(release)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"ok":true}`, string(body))
}

// captureStdout redirects os.Stdout to a pipe, runs fn, then returns
// whatever was written. This is used to verify debug output.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	origStdout := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)

	os.Stdout = w
	t.Cleanup(func() { os.Stdout = origStdout })

	fn()

	require.NoError(t, w.Close())
	os.Stdout = origStdout

	var buf bytes.Buffer
	_, err = io.Copy(&buf, r)
	require.NoError(t, err)

	return buf.String()
}

func TestDumpRedactsAuthorizationHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	}))
	defer server.Close()

	tests := []struct {
		name     string
		authType AuthType
		login    string
		token    string
	}{
		{
			name:     "bearer token is redacted",
			authType: AuthTypeBearer,
			token:    "super-secret-pat-token",
		},
		{
			name:     "basic auth is redacted",
			authType: AuthTypeBasic,
			login:    "user@example.com",
			token:    "super-secret-api-token",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewClient(Config{
				Server:   server.URL,
				Login:    tt.login,
				APIToken: tt.token,
				AuthType: &tt.authType,
				Debug:    true,
			}, WithTimeout(3*time.Second))

			output := captureStdout(t, func() {
				resp, err := client.GetV2(context.Background(), "/search", nil)
				require.NoError(t, err)
				_ = resp.Body.Close()
			})

			assert.Contains(t, output, "[REDACTED]",
				"debug output should contain redacted placeholder")
			assert.NotContains(t, output, tt.token,
				"debug output must not contain the raw token")
			basic := base64.StdEncoding.EncodeToString([]byte(tt.login + ":" + tt.token))
			assert.NotContains(t, output, basic,
				"debug output must not contain the encoded basic credentials")
		})
	}

	// MTLS with a bearer token is tested via dump() directly because
	// NewClient requires real certificate files for MTLS initialization.
	t.Run("mtls bearer token is redacted", func(t *testing.T) {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/test", http.NoBody)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer super-secret-mtls-token")

		output := captureStdout(t, func() {
			dump(req, nil)
		})

		assert.Contains(t, output, "[REDACTED]",
			"debug output should contain redacted placeholder")
		assert.NotContains(t, output, "super-secret-mtls-token",
			"debug output must not contain the raw MTLS token")
	})
}

func TestDumpPreservesOriginalHeaders(t *testing.T) {
	var receivedAuth string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		w.WriteHeader(200)
	}))
	defer server.Close()

	authType := AuthTypeBearer
	client := NewClient(Config{
		Server:   server.URL,
		APIToken: "my-secret-token",
		AuthType: &authType,
		Debug:    true,
	}, WithTimeout(3*time.Second))

	_ = captureStdout(t, func() {
		resp, err := client.GetV2(context.Background(), "/search", nil)
		require.NoError(t, err)
		_ = resp.Body.Close()
	})

	assert.Equal(t, "Bearer my-secret-token", receivedAuth,
		"server must receive the real Authorization header, not the redacted one")
}

func TestDumpWithNoAuthorizationHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	}))
	defer server.Close()

	// Create a request without any auth to verify dump does not panic
	// or inject a spurious [REDACTED] header.
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/test", http.NoBody)
	require.NoError(t, err)

	output := captureStdout(t, func() {
		dump(req, nil)
	})

	assert.NotContains(t, output, "Authorization",
		"dump should not add an Authorization header when none exists")
	assert.NotContains(t, output, "[REDACTED]",
		"dump should not show redacted placeholder when no auth header is present")
	assert.Contains(t, output, "REQUEST DETAILS",
		"dump should still produce request output")
}

func TestDumpWithMultipleAuthorizationValues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	}))
	defer server.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/test", http.NoBody)
	require.NoError(t, err)

	// Simulate multiple Authorization header values (unlikely but possible).
	req.Header.Add("Authorization", "Bearer token-one")
	req.Header.Add("Authorization", "Bearer token-two")

	output := captureStdout(t, func() {
		dump(req, nil)
	})

	assert.NotContains(t, output, "token-one",
		"first authorization value must be redacted")
	assert.NotContains(t, output, "token-two",
		"second authorization value must be redacted")
	assert.Contains(t, output, "[REDACTED]",
		"redacted placeholder should appear in output")

	// Verify original request headers are untouched.
	vals := req.Header.Values("Authorization")
	assert.Len(t, vals, 2, "original request should still have both Authorization values")
	assert.Equal(t, "Bearer token-one", vals[0])
	assert.Equal(t, "Bearer token-two", vals[1])
}

func TestRedactHeaders(t *testing.T) {
	cases := []struct {
		name     string
		dump     string
		expected string
	}{
		{
			name:     "sensitive headers in any case are redacted, others kept",
			dump:     "GET /rest HTTP/1.1\r\nHost: jira\r\nauthorization: Bearer t\r\nCookie: JSESSIONID=s\r\nAccept: */*\r\n\r\n",
			expected: "GET /rest HTTP/1.1\r\nHost: jira\r\nauthorization: [REDACTED]\r\nCookie: [REDACTED]\r\nAccept: */*\r\n\r\n",
		},
		{
			name:     "proxy and Cloudflare Access credentials are redacted",
			dump:     "GET / HTTP/1.1\r\nProxy-Authorization: Basic x\r\nCf-Access-Token: t\r\nCf-Access-Client-Secret: s\r\n\r\n",
			expected: "GET / HTTP/1.1\r\nProxy-Authorization: [REDACTED]\r\nCf-Access-Token: [REDACTED]\r\nCf-Access-Client-Secret: [REDACTED]\r\n\r\n",
		},
		{
			name:     "body is kept byte for byte",
			dump:     "POST /rest HTTP/1.1\r\nAuthorization: Basic x\r\n\r\n{\"a\":1}\r\n\r\nAuthorization: in body",
			expected: "POST /rest HTTP/1.1\r\nAuthorization: [REDACTED]\r\n\r\n{\"a\":1}\r\n\r\nAuthorization: in body",
		},
		{
			name:     "a colon in the request line is not a header",
			dump:     "GET /a:b?Authorization:y HTTP/1.1\r\nHost: jira\r\n\r\n",
			expected: "GET /a:b?Authorization:y HTTP/1.1\r\nHost: jira\r\n\r\n",
		},
		{
			name:     "set-cookie in a response is redacted",
			dump:     "HTTP/1.1 200 OK\r\nSet-Cookie: JSESSIONID=s; Path=/\r\nContent-Type: application/json\r\n\r\n",
			expected: "HTTP/1.1 200 OK\r\nSet-Cookie: [REDACTED]\r\nContent-Type: application/json\r\n\r\n",
		},
		{
			name:     "empty dump",
			dump:     "",
			expected: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, string(redactHeaders([]byte(tc.dump))))
		})
	}
}
