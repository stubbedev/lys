package hyprland

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func decodeJSON[T any](reply string) (T, error) {
	var out T
	if err := json.Unmarshal([]byte(reply), &out); err != nil {
		return out, fmt.Errorf("hyprland: decode response: %w", err)
	}
	return out, nil
}

// EventKind identifies a parsed event-stream line: the wire kind as
// sent after the ">>" separator's left side. The named constants cover
// the events the shell switches on; anything else parses with its raw
// kind preserved, so new compositor events are never lost.
type EventKind string

// The events the shell consumes. Everything else parses to KindOther
// with the raw payload kept, so new compositor events are never lost.
const (
	EventWorkspace      EventKind = "workspace"
	EventWorkspaceV2    EventKind = "workspacev2"
	EventFocusedMon     EventKind = "focusedmon"
	EventFocusedMonV2   EventKind = "focusedmonv2"
	EventCreateWorkspc  EventKind = "createworkspace"
	EventCreateWspcV2   EventKind = "createworkspacev2"
	EventDestroyWorkspc EventKind = "destroyworkspace"
	EventDestroyWspcV2  EventKind = "destroyworkspacev2"
	EventMoveWorkspace  EventKind = "moveworkspace"
	EventOpenWindow     EventKind = "openwindow"
	EventCloseWindow    EventKind = "closewindow"
	EventMoveWindow     EventKind = "movewindow"
	EventMoveWindowV2   EventKind = "movewindowv2"
	EventFullscreen     EventKind = "fullscreen"
	EventUrgent         EventKind = "urgent"
	EventActiveWindow   EventKind = "activewindow"
	EventActiveWindowV2 EventKind = "activewindowv2"
	EventSubmap         EventKind = "submap"

	EventMoveWorkspaceV2  EventKind = "moveworkspacev2"
	EventRenameWorkspace  EventKind = "renameworkspace"
	EventActiveSpecialV2  EventKind = "activespecialv2"
	EventMonitorAddedV2   EventKind = "monitoraddedv2"
	EventMonitorRemovedV2 EventKind = "monitorremovedv2"
	EventWindowTitleV2    EventKind = "windowtitlev2"
	EventConfigReloaded   EventKind = "configreloaded"
)

// NormalizeAddress strips the 0x prefix: window addresses arrive with a 0x
// prefix from j/clients and without one in events; both compare equal
// once stripped.
func NormalizeAddress(address string) string { return strings.TrimPrefix(address, "0x") }

// Event is one parsed line from the event socket. Fields not named by
// the event kind stay at their zero values.
type Event struct {
	Kind EventKind
	// Name is the workspace or monitor name the event carries.
	Name string
	// ID is the numeric workspace/monitor id on v2 events (-1 when the
	// event carries no id).
	ID int
	// Class and Title carry the activewindow event's window data.
	Class string
	Title string
	// Address is the normalized window address of the window events
	// (urgent, activewindowv2, windowtitlev2, openwindow, closewindow,
	// movewindow/v2).
	Address string
	// Payload is the raw data after the ">>" separator.
	Payload string
}

// ParseEvent reads one socket2 line. A line that is no event, or whose
// payload lacks what its kind carries, is an error quoting it.
func ParseEvent(line string) (Event, error) {
	kind, data, found := strings.Cut(line, ">>")
	if !found {
		return Event{}, fmt.Errorf("hyprland: %q is not an event", line)
	}
	ev := Event{Kind: EventKind(kind), Payload: data, ID: -1}
	if err := ev.readPayload(); err != nil {
		return Event{}, fmt.Errorf("hyprland: the event %q: %w", line, err)
	}
	return ev, nil
}

func (ev *Event) readPayload() (err error) {
	data := ev.Payload
	switch ev.Kind {
	case EventWorkspace:
		ev.Name = data
	case EventWorkspaceV2, EventCreateWspcV2, EventDestroyWspcV2:
		// "id,name".
		id, name, found := strings.Cut(data, ",")
		if !found {
			return errMissingField
		}
		ev.Name = name
		ev.ID, err = parseID(id)
	case EventCreateWorkspc, EventDestroyWorkspc:
		ev.Name = data
	case EventFocusedMon:
		monitor, ws, _ := strings.Cut(data, ",")
		ev.Name, ev.ID = monitor, wsNameToID(ws)
	case EventFocusedMonV2:
		// "name,workspace_id".
		monitor, id, found := strings.Cut(data, ",")
		if !found {
			return errMissingField
		}
		ev.Name = monitor
		ev.ID, err = parseID(id)
	case EventMoveWorkspace, EventMoveWindow:
		// "name,monitor" / "address,monitor"
		first, monitor, _ := strings.Cut(data, ",")
		ev.Name = monitor
		if ev.Kind == EventMoveWindow {
			ev.Address = NormalizeAddress(first)
		}
	case EventMoveWindowV2:
		// "address,workspaceid,monitorname"
		parts := strings.SplitN(data, ",", 3)
		if len(parts) != 3 {
			return errMissingField
		}
		ev.Address, ev.Name = NormalizeAddress(parts[0]), parts[2]
		ev.ID, err = parseID(parts[1])
	case EventOpenWindow:
		// "address,workspacename,class,title"
		parts := strings.SplitN(data, ",", 3)
		ev.Address = NormalizeAddress(parts[0])
		if len(parts) >= 2 {
			ev.Name = parts[1]
		}
	case EventCloseWindow:
		ev.Name = data
		ev.Address = NormalizeAddress(data)
	case EventUrgent:
		ev.Address = NormalizeAddress(data)
	case EventWindowTitleV2:
		// "address,title"; the title may carry commas.
		address, title, _ := strings.Cut(data, ",")
		ev.Address, ev.Title = NormalizeAddress(address), title
	case EventFullscreen:
		// payload only
	case EventActiveWindow:
		// "class,title" - the title runs to the end of the line and may
		// carry commas itself.
		class, title, found := strings.Cut(data, ",")
		if !found {
			return errMissingField
		}
		ev.Class, ev.Title = class, title
	case EventSubmap:
		// The submap name; empty means the default submap.
		ev.Name = data
	case EventActiveWindowV2:
		ev.Address = NormalizeAddress(data)
	}
	return err
}

var errMissingField = errors.New("a field is missing")

func parseID(s string) (int, error) {
	id, err := strconv.Atoi(s)
	if err != nil {
		return -1, fmt.Errorf("the id: %w", err)
	}
	return id, nil
}

// wsNameToID converts a v1 workspace name to its numeric form:
// "name:3" carries the id after the colon, plain names parse directly,
// and any other name, a special workspace's too, has no number and maps
// to -1.
func wsNameToID(name string) int {
	id, err := parseID(strings.TrimPrefix(name, "name:"))
	if err != nil {
		return -1
	}
	return id
}
