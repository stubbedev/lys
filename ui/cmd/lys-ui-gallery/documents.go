package main

import (
	"strings"

	"github.com/stubbedev/lys/ui/widget"
)

// terminalOutput is what a shell shows after a build and its tests.
var terminalOutput = strings.Join([]string{
	"\x1b[1;32mlys\x1b[0m:\x1b[1;34m~/src/lys\x1b[0m$ go test ./lib/...",
	"\x1b[32mok\x1b[0m    lib/diff     0.41s",
	"\x1b[32mok\x1b[0m    lib/vt       0.77s",
	"\x1b[33mskip\x1b[0m  lib/golden   \x1b[2mno test files\x1b[0m",
	"┌────────┬───────┐",
	"│ passed │   212 │",
	"└────────┴───────┘",
	"\x1b[1;32mlys\x1b[0m:\x1b[1;34m~/src/lys\x1b[0m$ ",
}, "\r\n")

func showTerminal(t *widget.TerminalView) {
	_, _ = t.Write([]byte(terminalOutput))
}

var diffSample = widget.NewDiffText(`package greet

func Hello(name string) {
	fmt.Println("hello", name)
}
`, `package greet

func Hello(name string, loud bool) {
	fmt.Println("hello there", name)
}
`, nil)
