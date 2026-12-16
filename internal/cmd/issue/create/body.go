package create

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/rethab/jira-cli/pkg/jira"
)

const (
	bodyFormatMarkdown = "markdown"
	bodyFormatWiki     = "wiki"
)

// checkBodyFlags runs before anything is read or prompted for, so that a bad combination fails with
// nothing created. formatSet and adfSet tell an explicit flag from the default.
func checkBodyFlags(format string, formatSet bool, adfBody string, adfSet bool, body, template string, local bool) error {
	if format != bodyFormatMarkdown && format != bodyFormatWiki {
		return fmt.Errorf("invalid --body-format %q (allowed values: %s, %s)", format, bodyFormatMarkdown, bodyFormatWiki)
	}
	if !adfSet {
		return nil
	}
	// An unset shell variable would otherwise turn the flag off and the command into the
	// stdin or editor path.
	if adfBody == "" {
		return errors.New("--adf-body needs a path, or - for standard input")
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

// wikiCodeBlock matches the blocks whose text Jira shows literally. Go regexps have no backreferences, so
// each block type is spelled out to make it end at its own closing tag.
var wikiCodeBlock = regexp.MustCompile(`(?s)\{code(?::[^}]*)?\}.*?\{code\}|\{noformat(?::[^}]*)?\}.*?\{noformat\}`)

// resolveOutsideWikiCode runs resolve on body with its {code} and {noformat} blocks swapped for placeholders.
// The mention finder knows only Markdown code, so it would otherwise turn an @[...] inside such a block,
// like an Objective-C array literal, into a mention, or fail the command when no user matches it.
func resolveOutsideWikiCode(body string, resolve func(string) string) string {
	var blocks []string
	masked := wikiCodeBlock.ReplaceAllStringFunc(body, func(block string) string {
		blocks = append(blocks, block)
		return wikiPlaceholder(len(blocks) - 1)
	})
	if len(blocks) == 0 {
		return resolve(body)
	}

	pairs := make([]string, 0, 2*len(blocks))
	for i, block := range blocks {
		pairs = append(pairs, wikiPlaceholder(i), block)
	}
	return strings.NewReplacer(pairs...).Replace(resolve(masked))
}

func wikiPlaceholder(i int) string {
	return "\x00wikicode" + strconv.Itoa(i) + "\x00"
}
