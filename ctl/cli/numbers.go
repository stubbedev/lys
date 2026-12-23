package cli

import "strings"

// shield goes before a negative number, which would read as a flag. No
// argument holds a NUL of its own.
const shield = "\x00"

// shieldNumbers marks the negative numbers of a command line, so that
// `volume -10` is a level and not the flags 1 and 0.
func shieldNumbers(args []string) []string {
	shielded := make([]string, len(args))
	for i, arg := range args {
		if arg == "--" {
			copy(shielded[i:], args[i:])
			break
		}
		if negative(arg) {
			arg = shield + arg
		}
		shielded[i] = arg
	}
	return shielded
}

func negative(arg string) bool {
	number, ok := strings.CutPrefix(arg, "-")
	number = strings.TrimPrefix(number, ".")
	return ok && number != "" && number[0] >= '0' && number[0] <= '9'
}

func unshield(text string) string { return strings.ReplaceAll(text, shield, "") }
