package autobrightness

import "fmt"

// RoomProperty is how lit the room is, as automatic brightness last
// estimated it.
const RoomProperty = "Room"

// Room is how lit the room is: unknown before the first estimate,
// bright where a keyboard backlight helps nobody, dim otherwise.
type Room uint8

// The rooms.
const (
	RoomUnknown Room = iota + 1
	RoomDim
	RoomBright
)

var roomNames = [...]string{RoomUnknown: "unknown", RoomDim: "dim", RoomBright: "bright"}

func (r Room) known() bool { return r >= RoomUnknown && r <= RoomBright }

func (r Room) String() string {
	if !r.known() {
		return fmt.Sprintf("Room(%d)", uint8(r))
	}
	return roomNames[r]
}

// ParseRoom reads a room as the bus spells it.
func ParseRoom(wire string) (Room, error) {
	for r := RoomUnknown; r <= RoomBright; r++ {
		if roomNames[r] == wire {
			return r, nil
		}
	}
	return 0, fmt.Errorf("auto-brightness room %q: want unknown, dim or bright", wire)
}

// PublishRoom announces how lit the room is now.
func (s *Server) PublishRoom(room Room) error {
	if !room.known() {
		return fmt.Errorf("publish %s: there is no %s", RoomProperty, room)
	}
	s.room.Set(room)
	return nil
}
