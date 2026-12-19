package clone

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestCreateRequestParent(t *testing.T) {
	tests := []struct {
		name         string
		installation string
		issueType    jira.IssueType
		wantParent   bool
	}{
		{
			name:         "story on server goes into the epic link",
			installation: jira.InstallationTypeLocal,
			issueType:    jira.IssueType{Name: "Story"},
		},
		{
			name:         "sub-task on server keeps its parent",
			installation: jira.InstallationTypeLocal,
			issueType:    jira.IssueType{Name: "Sub-task", Subtask: true},
			wantParent:   true,
		},
		{
			name:         "sub-task type with another name on server keeps its parent",
			installation: jira.InstallationTypeLocal,
			issueType:    jira.IssueType{Name: "Child", Subtask: true},
			wantParent:   true,
		},
		{
			name:         "story on cloud uses parent",
			installation: jira.InstallationTypeCloud,
			issueType:    jira.IssueType{Name: "Story"},
			wantParent:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.Set("installation", tt.installation)
			viper.Set("project.type", jira.ProjectTypeClassic)
			viper.Set("epic.link", "customfield_10001")

			var fields map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				var req struct {
					Fields map[string]any `json:"fields"`
				}
				assert.NoError(t, json.Unmarshal(body, &req))
				fields = req.Fields

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":"10001","key":"TEST-2"}`))
			}))
			defer server.Close()

			issue := &jira.Issue{Fields: jira.IssueFields{IssueType: tt.issueType}}
			cr := createRequest("TEST", issue, &createParams{parent: "TEST-1", summary: "clone"})

			client := jira.NewClient(jira.Config{Server: server.URL}, jira.WithTimeout(3*time.Second))
			_, err := client.CreateV2(cr)
			require.NoError(t, err)

			if tt.wantParent {
				assert.Equal(t, map[string]any{"key": "TEST-1"}, fields["parent"])
				assert.NotContains(t, fields, "customfield_10001")
			} else {
				assert.Equal(t, "TEST-1", fields["customfield_10001"])
				assert.NotContains(t, fields, "parent")
			}
		})
	}
}
