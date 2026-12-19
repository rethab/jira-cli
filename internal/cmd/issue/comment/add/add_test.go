package add

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetQuestionsWithBody(t *testing.T) {
	ac := &addCmd{params: &addParams{
		body:        "Thanks, fixed",
		replyPrefix: "[~jane] wrote:\n",
		// Reading this would fail the command, standing in for a pipe that never reaches EOF.
		template: "/nonexistent/template",
		noInput:  true,
	}}

	assert.Empty(t, ac.getQuestions())
	assert.Equal(t, "Thanks, fixed", ac.params.body)
}
