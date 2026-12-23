// Package clipboardipc is dev.stubbe.lys.Clipboard1: the running shell
// taking text onto the clipboard for another process (`lys-shell icons
// list -i`), so the shell's clipboard owns the selection and its history
// records it, and no wl-copy is needed.
package clipboardipc

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the clipboard's interface.
const Interface = "dev.stubbe.lys.Clipboard1"

// Address is where the shell serves the clipboard.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.ClipboardPath, Interface: Interface}

// Daemon is the dev.stubbe.lys.Clipboard1 object.
type Daemon struct {
	copyText func(text string) error
}

// NewDaemon serves copies through copyText, which owns the selection
// until another client takes it.
func NewDaemon(copyText func(text string) error) *Daemon { return &Daemon{copyText: copyText} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: d})
}

// CopyText puts text on the clipboard; empty text is refused, as there
// is nothing to offer.
func (d *Daemon) CopyText(text string) *dbus.Error {
	if text == "" {
		return dbusx.InvalidArgs("no text to copy")
	}
	if err := d.copyText(text); err != nil {
		return dbusx.Failed("cannot copy to the clipboard: " + err.Error())
	}
	return nil
}

// CopyText has the running shell put text on the clipboard.
func CopyText(ctx context.Context, conn *dbus.Conn, text string) error {
	return dbusx.NewRemote(conn, Address).Call(ctx, "CopyText", nil, text)
}
