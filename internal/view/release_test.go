package view

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestReleaseRender(t *testing.T) {
	var b bytes.Buffer

	//nolint:unused
	type lead struct {
		Name string `json:"displayName"`
	}

	data := []*jira.ProjectVersion{
		{ID: "1000", Name: "First", Released: true, Description: "Release A", StartDate: "2024-01-01", ReleaseDate: "2024-02-01"},
		{ID: "1001", Name: "Second", Released: false, Description: "Release B", ReleaseDate: "2024-03-01"},
		{ID: "1002", Name: "Third", Released: false, Description: "Release C"},
		{
			ID: "1003", Name: "Fourth", Released: false, Description: "Release D",
			StartDate: "2024-04-01T00:00:00.000+0000", ReleaseDate: "2024-05-01T00:00:00.000+0000",
		},
	}
	project := NewRelease(data, WithReleaseWriter(&b))
	assert.NoError(t, project.Render())

	expected := `ID	NAME	RELEASED	START DATE	RELEASE DATE	DESCRIPTION
1000	First	true	2024-01-01	2024-02-01	Release A
1001	Second	false	-	2024-03-01	Release B
1002	Third	false	-	-	Release C
1003	Fourth	false	2024-04-01	2024-05-01	Release D
`
	assert.Equal(t, expected, b.String())
}
