// Package editing is what the edit operations of the nouns share: only what is
// given changes, and what is to be empty is named after --clear.
package editing

import (
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

const clearFlag = "clear"

// Clear is the parameter that names the parts to clear.
func Clear[P ~string](parts *[]P) op.Param {
	return op.Flag(clearFlag, parts, locale.Key("ctl-edit-clear"))
}

// Nothing is the error of an edit that says nothing to change.
func Nothing() error { return op.Fail(op.Misused, "ctl-error-edit-nothing") }

// Both is the error of a part that is given and to be cleared.
func Both[P ~string](part P) error {
	return op.Fail(op.Misused, "ctl-error-edit-both", locale.Str("part", string(part)))
}

// Empty is the error of a part that is given as nothing, which clears it only
// where that is said.
func Empty[P ~string](part P) error {
	return op.Fail(op.Misused, "ctl-error-edit-empty", locale.Str("part", string(part)), locale.Str("flag", "--"+clearFlag+" "+string(part)))
}
