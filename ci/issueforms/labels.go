package main

import (
	"regexp"
	"strings"
)

// labelPrefix starts the label of every issue area.
const labelPrefix = "component:"

// labelColor is the colour every area's label has on GitHub.
const labelColor = "c5def5"

// labelCommands is, for each area, the gh command that creates its label
// with labelColor and the area's title as its description, or updates the
// label that exists.
func labelCommands(areas []area) [][]string {
	commands := make([][]string, 0, len(areas))
	for _, a := range areas {
		commands = append(commands, []string{"gh", "label", "create", a.Label, "--color", labelColor, "--description", a.Title, "--force"})
	}
	return commands
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellWords is argv as one line a POSIX shell splits back into argv.
func shellWords(argv []string) string {
	words := make([]string, len(argv))
	for i, arg := range argv {
		if shellSafe.MatchString(arg) {
			words[i] = arg
			continue
		}
		words[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	return strings.Join(words, " ")
}
