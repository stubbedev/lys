// Package portal asks the user for a file through xdg-desktop-portal.
package portal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// FileChooserIface is org.freedesktop.portal.FileChooser.
const FileChooserIface = "org.freedesktop.portal.FileChooser"

// token returns a fresh handle_token: the spec allows [A-Za-z0-9_].
func token() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "lys_shell_" + hex.EncodeToString(b[:])
}

// FileFilter is one named filter of glob patterns.
type FileFilter struct {
	Name     string
	Patterns []string
}

// filterEntry is the portal's (sa(us)) filter: glob rules are type 0.
type filterEntry struct {
	Name  string
	Rules []filterRule
}

type filterRule struct {
	Kind    uint32
	Pattern string
}

// OpenFile asks the user for one file (GTK's FileDialog.open through
// the portal) and returns its local path. A dismissed chooser is
// portalrequest.ErrCancelled, and ctx ending takes the chooser down.
func OpenFile(ctx context.Context, conn *dbus.Conn, title string, filters ...FileFilter) (string, error) {
	opts := map[string]dbus.Variant{"modal": dbus.MakeVariant(true)}
	if len(filters) > 0 {
		entries := make([]filterEntry, 0, len(filters))
		for _, f := range filters {
			e := filterEntry{Name: f.Name}
			for _, p := range f.Patterns {
				e.Rules = append(e.Rules, filterRule{0, p})
			}
			entries = append(entries, e)
		}
		opts["filters"] = dbus.MakeVariant(entries)
	}
	const method = FileChooserIface + ".OpenFile"
	resp, _, err := portalrequest.Call(ctx, conn, method, token(), opts, "", title)
	if err != nil {
		return "", err
	}
	if err := resp.Err(); err != nil {
		return "", fmt.Errorf("portal %s: %w", method, err)
	}
	uris, _, err := dbusx.Entry[[]string](resp.Results, "uris")
	if err != nil {
		return "", fmt.Errorf("portal %s: %w", method, err)
	}
	if len(uris) == 0 {
		return "", errors.New("portal: OpenFile returned no file")
	}
	path, ok := fileuri.Path(uris[0])
	if !ok {
		return "", errors.New("portal: OpenFile returned a non-local file: " + uris[0])
	}
	return path, nil
}
