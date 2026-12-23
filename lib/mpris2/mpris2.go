// Package mpris2 is the D-Bus names of MPRIS 2, the interface media players
// serve on the session bus.
package mpris2

import dbus "github.com/stubbedev/lys/lib/third_party/godbus"

// The names of a player on the bus. Each owns a name that starts with
// BusNamePrefix.
const (
	RootInterface   = "org.mpris.MediaPlayer2"
	PlayerInterface = RootInterface + ".Player"
	BusNamePrefix   = RootInterface + "."

	Path = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	// NoTrack stands for the track of a player that names none.
	NoTrack = Path + "/TrackList/NoTrack"
)
