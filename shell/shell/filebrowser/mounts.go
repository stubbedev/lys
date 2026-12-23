package filebrowser

import "github.com/stubbedev/lys/desktop/mounttable"

// SystemLocations is OtherLocations of what is mounted now, as user with
// home sees it.
func SystemLocations(home, user string) func() []Place {
	return func() []Place { return OtherLocations(mounttable.System(home, user)) }
}
