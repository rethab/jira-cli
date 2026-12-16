package create

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rethab/jira-cli/pkg/jira"
)

const (
	bodyFormatMarkdown = "markdown"
	bodyFormatWiki     = "wiki"
)

// checkBodyFlags runs before anything is read or prompted for, so that a bad combination fails with
// nothing created. formatSet tells an explicit --body-format from the default.
func checkBodyFlags(format string, formatSet bool, adfBody, body, template string, local bool) error {
	if format != bodyFormatMarkdown && format != bodyFormatWiki {
		return fmt.Errorf("invalid --body-format %q (allowed values: %s, %s)", format, bodyFormatMarkdown, bodyFormatWiki)
	}
	if adfBody == "" {
		return nil
	}
	if body != "" || template != "" || formatSet {
		return errors.New("--adf-body can't be combined with --body, --template or --body-format")
	}
	if local {
		return errors.New("--adf-body needs Jira Cloud; Jira Server and Data Center store the description " +
			"as wiki markup, use --body-format wiki")
	}
	return nil
}

// description picks the type that tells the client how to send the description.
func description(format, body string, adfDoc json.RawMessage) any {
	switch {
	case adfDoc != nil:
		return adfDoc
	case format == bodyFormatWiki:
		return jira.WikiMarkup(body)
	default:
		return body
	}
}
