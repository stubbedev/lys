package touchinput

// Motion coalesces a surface's pointer motion to one route a frame: the
// surface notes each wl_pointer.motion and routes the position the
// pointer reached once, when it draws and before any other event that
// reads the pointer, so the motions a frame gathers cost one hit test
// and a widget the pointer only crossed between two frames never turns
// hovered.
type Motion struct{ owed bool }

// Note records a motion the tree has not seen.
func (m *Motion) Note() { m.owed = true }

// Take reports whether a motion is owed, and clears it: the caller
// routes the pointer's position when it reports true.
func (m *Motion) Take() bool {
	owed := m.owed
	m.owed = false
	return owed
}
