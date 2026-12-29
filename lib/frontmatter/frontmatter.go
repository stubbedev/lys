// Package frontmatter reads and changes the settings a Markdown file may
// begin with: lines of YAML between a line of "---" and one of "---" or
// "...". A change touches the lines of its own setting and no other byte.
package frontmatter

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	rule    = "---"
	lastDot = "..."
)

var setting = regexp.MustCompile(`^[\w-]+[ \t]*:([ \t]|\r?\n|$)`)

func bare(line string) string { return strings.TrimRight(line, " \t\r\n") }

// Cut is the YAML text begins with, without its rules, and what follows
// them; false for a text without. A first rule that no setting follows is a
// rule of the text's own.
func Cut(text string) (settings, rest string, ok bool) {
	at := 0
	for line := range strings.Lines(text) {
		switch start := at; {
		case start == 0:
			if bare(line) != rule || !setting.MatchString(text[len(line):]) {
				return "", text, false
			}
			settings = text[len(line):]
		case bare(line) == rule || bare(line) == lastDot:
			return settings[:start-(len(text)-len(settings))], text[start+len(line):], true
		}
		at += len(line)
	}
	return "", text, false
}

// Read reads the settings of text into what into points to, which a text
// without any leaves as it is.
func Read(text string, into any) error {
	settings, _, ok := Cut(text)
	if !ok {
		return nil
	}
	if err := yaml.Unmarshal([]byte(settings), into); err != nil {
		return fmt.Errorf("read the front matter: %w", err)
	}
	return nil
}

// Set is text with the setting key as value, a scalar of YAML, or without it
// for "". The front matter comes with its first setting and goes with its
// last.
func Set(text, key, value string) string {
	settings, rest, ok := Cut(text)
	if !ok {
		if value == "" {
			return text
		}
		end := newline(text)
		return rule + end + key + ": " + value + end + rule + end + text
	}
	open := strings.Index(text, "\n") + 1
	from, to := find(settings, key)
	line := ""
	if value != "" {
		line = key + ": " + value + newline(text)
	}
	settings, after := settings[:from]+line+settings[to:], text[open+len(settings):]
	if strings.TrimSpace(settings) == "" {
		return rest
	}
	return text[:open] + settings + after
}

// find is where the lines of a setting are, the ones that go on with its
// value too, or where it would be put.
func find(settings, key string) (from, to int) {
	at, found := 0, false
	for line := range strings.Lines(settings) {
		own := setting.MatchString(line)
		switch {
		case found && (own || line[0] == '#'):
			return from, at
		case own && !found:
			if name, _, _ := strings.Cut(line, ":"); strings.TrimRight(name, " \t") == key {
				from, found = at, true
			}
		}
		at += len(line)
	}
	if !found {
		return 0, 0
	}
	return from, at
}

// newline is how the first line of text ends.
func newline(text string) string {
	if first, _, _ := strings.Cut(text, "\n"); strings.HasSuffix(first, "\r") {
		return "\r\n"
	}
	return "\n"
}
