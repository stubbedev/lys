// Package iconname tells the names of symbolic icons, which take the color of
// the text beside them, from those of plain ones.
package iconname

import "strings"

// SymbolicSuffix is what the name of a symbolic icon ends in.
const SymbolicSuffix = "-symbolic"

// IsSymbolic reports whether name is that of a symbolic icon.
func IsSymbolic(name string) bool { return strings.HasSuffix(name, SymbolicSuffix) }

// Symbolic is the symbolic icon of name, which is name itself for one.
func Symbolic(name string) string {
	if IsSymbolic(name) {
		return name
	}
	return name + SymbolicSuffix
}

// CutSymbolic is the plain icon of name, and whether name was a symbolic one.
func CutSymbolic(name string) (plain string, symbolic bool) {
	return strings.CutSuffix(name, SymbolicSuffix)
}
