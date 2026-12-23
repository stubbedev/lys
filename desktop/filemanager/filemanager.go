// Package filemanager asks the file manager of the desktop, whichever
// serves org.freedesktop.FileManager1, to show something.
package filemanager

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/lib/fileuri"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// What the file manager is on the session bus, which starts it when it is
// not running.
const (
	BusName   = "org.freedesktop.FileManager1"
	Path      = dbus.ObjectPath("/org/freedesktop/FileManager1")
	Interface = BusName
)

// ShowItems shows each of files, a local path or the URI of a file
// elsewhere, selected in its folder. token raises the window, "" for none.
func ShowItems(ctx context.Context, conn *dbus.Conn, files []string, token string) error {
	uris := make([]string, len(files))
	for i, file := range files {
		if uris[i] = file; filepath.IsAbs(file) {
			uris[i] = fileuri.FromPath(file)
		}
	}
	if err := conn.Object(BusName, Path).CallWithContext(ctx, Interface+".ShowItems", 0, uris, token).Err; err != nil {
		return fmt.Errorf("show %s in the file manager: %w", strings.Join(files, ", "), err)
	}
	return nil
}
