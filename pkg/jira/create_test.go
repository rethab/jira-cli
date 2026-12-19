package jira

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type createTestServer struct {
	code int
	// path is the expected request path, /rest/api/2/issue when empty.
	path string
}

func (c *createTestServer) serve(t *testing.T, expectedBody string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := c.path
		if path == "" {
			path = "/rest/api/2/issue"
		}
		assert.Equal(t, path, r.URL.Path)
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Accept"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		actualBody := new(strings.Builder)
		_, _ = io.Copy(actualBody, r.Body)

		assert.JSONEq(t, expectedBody, actualBody.String())

		if c.code == 201 {
			resp, err := os.ReadFile("./testdata/create.json")
			assert.NoError(t, err)

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(201)
			_, _ = w.Write(resp)
		} else {
			w.WriteHeader(c.code)
		}
	}))
}

func (c *createTestServer) statusCode(code int) {
	c.code = code
}

func TestCreate(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Bug"},` +
		`"summary":"Test bug","description":"Test description","priority":{"name":"Normal"},"labels":["test","dev"],` +
		`"components":[{"name":"BE"},{"name":"FE"}],"fixVersions":[{"name":"v2.0"},{"name":"v2.1-hotfix"}],"versions":[{"name":"v3.0"},{"name":"v3.1-hotfix"}],` +
		`"timetracking":{"originalEstimate":"2d"}}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

	requestData := CreateRequest{
		Project:          "TEST",
		IssueType:        "Bug",
		Summary:          "Test bug",
		Body:             "Test description",
		Priority:         "Normal",
		Labels:           []string{"test", "dev"},
		Components:       []string{"BE", "FE"},
		FixVersions:      []string{"v2.0", "v2.1-hotfix"},
		AffectsVersions:  []string{"v3.0", "v3.1-hotfix"},
		OriginalEstimate: "2d",
	}
	actual, err := client.CreateV2(&requestData)
	assert.NoError(t, err)

	expected := &CreateResponse{
		ID:  "10057",
		Key: "TEST-3",
	}

	assert.Equal(t, expected, actual)

	testServer.statusCode(400)

	_, err = client.CreateV2(&requestData)
	assertUnexpectedResponse(t, err)
}

func TestCreateAssignee(t *testing.T) {
	cases := []struct {
		name             string
		assignee         string
		installationType string
		expectedAssignee string
	}{
		{
			name:             "unassigned on cloud",
			assignee:         AssigneeNone,
			expectedAssignee: `{"accountId":null}`,
		},
		{
			name:             "default assignee on cloud",
			assignee:         AssigneeDefault,
			expectedAssignee: `{"accountId":"-1"}`,
		},
		{
			name:             "user on cloud",
			assignee:         "a12b3",
			expectedAssignee: `{"accountId":"a12b3"}`,
		},
		{
			name:             "unassigned on local",
			assignee:         AssigneeNone,
			installationType: InstallationTypeLocal,
			expectedAssignee: `{"name":null}`,
		},
		{
			name:             "default assignee on local",
			assignee:         AssigneeDefault,
			installationType: InstallationTypeLocal,
			expectedAssignee: `{"name":"-1"}`,
		},
		{
			name:             "user on local",
			assignee:         "jdoe",
			installationType: InstallationTypeLocal,
			expectedAssignee: `{"name":"jdoe"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Bug"},` +
				`"summary":"Test bug","assignee":` + tc.expectedAssignee + `}}`

			testServer := createTestServer{code: 201}
			server := testServer.serve(t, expectedBody)
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

			requestData := CreateRequest{
				Project:   "TEST",
				IssueType: "Bug",
				Summary:   "Test bug",
				Assignee:  tc.assignee,
			}
			requestData.ForInstallationType(tc.installationType)

			_, err := client.CreateV2(&requestData)
			assert.NoError(t, err)
		})
	}
}

func TestCreateSubtask(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Sub-task"},` +
		`"parent":{"key":"TEST-123"},"summary":"Test sub-task","description":"Test description"}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

	requestData := CreateRequest{
		Project:        "TEST",
		IssueType:      "Sub-task",
		Summary:        "Test sub-task",
		Body:           "Test description",
		ParentIssueKey: "TEST-123",
	}
	actual, err := client.CreateV2(&requestData)
	assert.NoError(t, err)

	expected := &CreateResponse{
		ID:  "10057",
		Key: "TEST-3",
	}

	assert.Equal(t, expected, actual)

	testServer.statusCode(500)

	_, err = client.CreateV2(&requestData)
	assertUnexpectedResponse(t, err)
}

func TestCreateEpic(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"customfield_10001":"CLI","description":"Test description","issuetype":{"name":` +
		`"Bug"},"priority":{"name":"Normal"},"project":{"key":"TEST"},"summary":"Test bug"}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	requestData := CreateRequest{
		Project:   "TEST",
		IssueType: "Bug",
		Name:      "CLI",
		Summary:   "Test bug",
		Body:      "Test description",
		Priority:  "Normal",
		EpicField: "customfield_10001",
	}
	actual, err := client.CreateV2(&requestData)
	assert.NoError(t, err)

	expected := &CreateResponse{
		ID:  "10057",
		Key: "TEST-3",
	}
	assert.Equal(t, expected, actual)

	testServer.statusCode(400)

	_, err = client.CreateV2(&requestData)
	assertUnexpectedResponse(t, err)
}

func TestCreateEpicNextGen(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"description":"Test description","issuetype":{"name":"Bug"},` +
		`"parent":{"key":"TEST-123"},"project":{"key":"TEST"},"summary":"Test bug"}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	requestData := CreateRequest{
		Project:        "TEST",
		IssueType:      "Bug",
		Name:           "CLI",
		Summary:        "Test bug",
		Body:           "Test description",
		ParentIssueKey: "TEST-123",
	}
	requestData.ForProjectType(ProjectTypeNextGen)

	actual, err := client.CreateV2(&requestData)
	assert.NoError(t, err)

	expected := &CreateResponse{
		ID:  "10057",
		Key: "TEST-3",
	}
	assert.Equal(t, expected, actual)

	testServer.statusCode(401)

	_, err = client.CreateV2(&requestData)
	assertUnexpectedResponse(t, err)
}

func TestCreateParentWithoutEpicLink(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Story"},` +
		`"parent":{"key":"TEST-123"},"summary":"Test story","description":"Test description"}}`

	tests := []struct {
		name             string
		installationType string
	}{
		{name: "unset installation", installationType: ""},
		{name: "cloud", installationType: InstallationTypeCloud},
		{name: "local", installationType: InstallationTypeLocal},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testServer := createTestServer{code: 201}
			server := testServer.serve(t, expectedBody)
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
			requestData := CreateRequest{
				Project:        "TEST",
				IssueType:      "Story",
				Summary:        "Test story",
				Body:           "Test description",
				ParentIssueKey: "TEST-123",
			}
			requestData.ForProjectType(ProjectTypeClassic)
			requestData.ForInstallationType(tc.installationType)

			actual, err := client.CreateV2(&requestData)
			assert.NoError(t, err)
			assert.Equal(t, &CreateResponse{ID: "10057", Key: "TEST-3"}, actual)
		})
	}
}

func TestCreateParentWithEpicLink(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Story"},` +
		`"customfield_10001":"TEST-123","summary":"Test story","description":"Test description"}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	requestData := CreateRequest{
		Project:        "TEST",
		IssueType:      "Story",
		Summary:        "Test story",
		Body:           "Test description",
		ParentIssueKey: "TEST-123",
		EpicField:      "customfield_10001",
	}
	requestData.ForProjectType(ProjectTypeClassic)

	actual, err := client.CreateV2(&requestData)
	assert.NoError(t, err)
	assert.Equal(t, &CreateResponse{ID: "10057", Key: "TEST-3"}, actual)
}

func TestCreateParentCustomSubtaskTypeWithoutHandle(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Subtask"},` +
		`"parent":{"key":"TEST-123"},"summary":"Test sub-task","description":"Test description"}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	requestData := CreateRequest{
		Project:        "TEST",
		IssueType:      "Subtask",
		Summary:        "Test sub-task",
		Body:           "Test description",
		ParentIssueKey: "TEST-123",
	}
	requestData.ForProjectType(ProjectTypeClassic)

	actual, err := client.CreateV2(&requestData)
	assert.NoError(t, err)
	assert.Equal(t, &CreateResponse{ID: "10057", Key: "TEST-3"}, actual)
}

func TestCreateEpicNameWithoutEpicNameField(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Epic"},` +
		`"summary":"Test epic","description":"Test description"}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
	requestData := CreateRequest{
		Project:   "TEST",
		IssueType: "Epic",
		Name:      "CLI",
		Summary:   "Test epic",
		Body:      "Test description",
	}
	requestData.ForProjectType(ProjectTypeClassic)

	actual, err := client.CreateV2(&requestData)
	assert.NoError(t, err)
	assert.Equal(t, &CreateResponse{ID: "10057", Key: "TEST-3"}, actual)
}

func TestCreateOptionCustomField(t *testing.T) {
	reason := IssueTypeField{Name: "Reason", Key: "customfield_12345"}
	reason.Schema.DataType = customFieldFormatOption

	cases := []struct {
		name   string
		custom map[string]string
	}{
		{name: "key as typed in the config", custom: map[string]string{"Reason": "Some Value"}},
		{name: "lowercase key", custom: map[string]string{"reason": "Some Value"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Task"},` +
				`"summary":"Test","customfield_12345":{"value":"Some Value"}}}`

			testServer := createTestServer{code: 201}
			server := testServer.serve(t, expectedBody)
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

			requestData := CreateRequest{
				Project:      "TEST",
				IssueType:    "Task",
				Summary:      "Test",
				CustomFields: tc.custom,
			}
			requestData.WithCustomFields([]IssueTypeField{reason})

			_, err := client.CreateV2(&requestData)
			assert.NoError(t, err)
		})
	}
}

func TestCreateCascadingSelectCustomField(t *testing.T) {
	component := IssueTypeField{Name: "Platform Component", Key: "customfield_14694"}
	component.Schema.DataType = customFieldFormatOptionWithChild

	cases := []struct {
		name   string
		value  string
		fields string
	}{
		{
			name:   "parent and child",
			value:  "Pipelines/Scripts->Environment Management",
			fields: `{"value":"Pipelines/Scripts","child":{"value":"Environment Management"}}`,
		},
		{
			name:   "whitespace around both sides is trimmed",
			value:  "  Pipelines  ->  Environment Management ",
			fields: `{"value":"Pipelines","child":{"value":"Environment Management"}}`,
		},
		{
			name:   "parent only",
			value:  "Pipelines/Scripts",
			fields: `{"value":"Pipelines/Scripts"}`,
		},
		{
			name:   "only the first separator splits",
			value:  "Parent->Child->Grandchild",
			fields: `{"value":"Parent","child":{"value":"Child->Grandchild"}}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Task"},` +
				`"summary":"Test","customfield_14694":` + tc.fields + `}}`

			testServer := createTestServer{code: 201}
			server := testServer.serve(t, expectedBody)
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

			requestData := CreateRequest{
				Project:      "TEST",
				IssueType:    "Task",
				Summary:      "Test",
				CustomFields: map[string]string{"platform-component": tc.value},
			}
			requestData.WithCustomFields([]IssueTypeField{component})

			_, err := client.CreateV2(&requestData)
			assert.NoError(t, err)
		})
	}
}

func TestCreateCustomFieldByID(t *testing.T) {
	reason := IssueTypeField{Name: "Reason", Key: "customfield_12345"}
	reason.Schema.DataType = customFieldFormatOption

	cases := []struct {
		name string
		key  string
	}{
		{name: "lowercase id", key: "customfield_12345"},
		{name: "mixed case id", key: "CustomField_12345"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Task"},` +
				`"summary":"Test","customfield_12345":{"value":"Some Value"}}}`

			testServer := createTestServer{code: 201}
			server := testServer.serve(t, expectedBody)
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

			requestData := CreateRequest{
				Project:      "TEST",
				IssueType:    "Task",
				Summary:      "Test",
				CustomFields: map[string]string{tc.key: "Some Value"},
			}
			requestData.WithCustomFields([]IssueTypeField{reason})

			_, err := client.CreateV2(&requestData)
			assert.NoError(t, err)
		})
	}
}

func TestCustomFieldMatches(t *testing.T) {
	field := IssueTypeField{Name: "Platform Component", Key: "customfield_14694"}

	assert.True(t, CustomFieldMatches("platform-component", field))
	assert.True(t, CustomFieldMatches("Platform-Component", field))
	assert.True(t, CustomFieldMatches("customfield_14694", field))
	assert.True(t, CustomFieldMatches("CUSTOMFIELD_14694", field))
	assert.False(t, CustomFieldMatches("customfield_14695", field))
	assert.False(t, CustomFieldMatches("platform", field))
	assert.False(t, CustomFieldMatches("", IssueTypeField{}), "empty key must not match a field with no name")
}

func TestCreateWikiMarkupBodyIsNotConverted(t *testing.T) {
	wiki := "h2. Steps\n# first\n# second\n*bold* {code}a[0] - 1{code}"
	encoded, err := json.Marshal(wiki)
	assert.NoError(t, err)

	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Task"},` +
		`"summary":"Test","description":` + string(encoded) + `}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

	actual, err := client.CreateV2(&CreateRequest{
		Project:   "TEST",
		IssueType: "Task",
		Summary:   "Test",
		Body:      WikiMarkup(wiki),
	})
	assert.NoError(t, err)
	assert.Equal(t, &CreateResponse{ID: "10057", Key: "TEST-3"}, actual)
}

func TestCreateMarkdownBodyStillConverted(t *testing.T) {
	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Task"},` +
		`"summary":"Test","description":"h1. Title"}}`
	testServer := createTestServer{code: 201}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

	_, err := client.CreateV2(&CreateRequest{
		Project:   "TEST",
		IssueType: "Task",
		Summary:   "Test",
		Body:      "# Title",
	})
	assert.NoError(t, err)
}

func TestCreateADFBodyRaw(t *testing.T) {
	doc, err := os.ReadFile("./testdata/create-adf-description.json")
	assert.NoError(t, err)

	expectedBody := `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Task"},` +
		`"summary":"Test","description":` + string(doc) + `}}`

	testServer := createTestServer{code: 201, path: "/rest/api/3/issue"}
	server := testServer.serve(t, expectedBody)
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

	requestData := CreateRequest{
		Project:   "TEST",
		IssueType: "Task",
		Summary:   "Test",
		Body:      json.RawMessage(doc),
	}
	actual, err := client.Create(&requestData)
	assert.NoError(t, err)
	assert.Equal(t, &CreateResponse{ID: "10057", Key: "TEST-3"}, actual)

	testServer.statusCode(400)

	_, err = client.Create(&requestData)
	assertUnexpectedResponse(t, err)
}

func TestCreateADFBodyKeepsNumbers(t *testing.T) {
	doc := `{"type":"doc","version":1,"content":[{"type":"extension","attrs":{"parameters":{"id":12345678901234567891}}}]}`

	var raw string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		raw = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":"1","key":"TEST-1"}`))
	}))
	defer server.Close()

	client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))

	_, err := client.Create(&CreateRequest{Project: "TEST", IssueType: "Task", Summary: "Test", Body: json.RawMessage(doc)})
	assert.NoError(t, err)
	assert.Contains(t, raw, "12345678901234567891")
}

func TestCreateParentFields(t *testing.T) {
	const (
		parentStory   = `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Story"},"parent":{"key":"PARENT-1"},"summary":"child"}}`
		epicLinkStory = `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Story"},"customfield_10001":"PARENT-1","summary":"child"}}`
	)

	// Every case sets an Epic Link field, so the parent field comes from the
	// rule under test and not from the fallback for a missing epic.link.
	for _, tt := range []struct {
		name         string
		installation string
		project      string
		issueType    string
		subtaskField string
		epicField    string
		expectedBody string
	}{
		{
			name:         "cloud unspecified project",
			installation: InstallationTypeCloud,
			issueType:    "Story",
			epicField:    "customfield_10001",
			expectedBody: parentStory,
		},
		{
			name:         "cloud legacy epic field",
			installation: InstallationTypeCloud,
			project:      ProjectTypeClassic,
			issueType:    "Story",
			epicField:    "customfield_10001",
			expectedBody: parentStory,
		},
		{
			name:         "cloud next gen",
			installation: InstallationTypeCloud,
			project:      ProjectTypeNextGen,
			issueType:    "Story",
			epicField:    "customfield_10001",
			expectedBody: parentStory,
		},
		{
			name:         "local epic link",
			installation: InstallationTypeLocal,
			project:      ProjectTypeClassic,
			issueType:    "Story",
			epicField:    "customfield_10001",
			expectedBody: epicLinkStory,
		},
		{
			name:         "local next gen with epic link",
			installation: InstallationTypeLocal,
			project:      ProjectTypeNextGen,
			issueType:    "Story",
			epicField:    "customfield_10001",
			expectedBody: parentStory,
		},
		{
			name:         "local subtask",
			installation: InstallationTypeLocal,
			project:      ProjectTypeClassic,
			issueType:    "Sub-task",
			epicField:    "customfield_10001",
			expectedBody: `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Sub-task"},"parent":{"key":"PARENT-1"},"summary":"child"}}`,
		},
		{
			name:         "local custom subtask",
			installation: InstallationTypeLocal,
			project:      ProjectTypeClassic,
			issueType:    "Child",
			subtaskField: "Child",
			epicField:    "customfield_10001",
			expectedBody: `{"update":{},"fields":{"project":{"key":"TEST"},"issuetype":{"name":"Child"},"parent":{"key":"PARENT-1"},"summary":"child"}}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testServer := createTestServer{code: http.StatusCreated}
			server := testServer.serve(t, tt.expectedBody)
			defer server.Close()

			client := NewClient(Config{Server: server.URL}, WithTimeout(3*time.Second))
			req := CreateRequest{
				Project:        "TEST",
				IssueType:      tt.issueType,
				Summary:        "child",
				ParentIssueKey: "PARENT-1",
				SubtaskField:   tt.subtaskField,
				EpicField:      tt.epicField,
			}
			req.ForInstallationType(tt.installation)
			req.ForProjectType(tt.project)

			_, err := client.CreateV2(&req)
			assert.NoError(t, err)
		})
	}
}
