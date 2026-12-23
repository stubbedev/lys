// Package portal is the operations on the desktop portal: what apps were
// granted through it, and its dialogs.
package portal

import (
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
)

// Noun is `lysctl portal`.
func Noun(c *dial.Connections) op.Noun { return noun(onPermissionStore(c), onDialogs(c)) }

func noun(grants op.Service[store], shell op.Service[dialogs]) op.Noun {
	grants = op.Within(grants, func(s store, limits op.Limits) store { return limited{grants: s, limits: limits} })
	return op.Noun{
		Name:    "portal",
		Area:    op.System,
		Summary: "What apps were granted through the desktop portal, and its dialogs",
		Declare: func() []op.Operation {
			return []op.Operation{listPermissions(grants), revokePermission(grants), showDialog(shell)}
		},
	}
}
