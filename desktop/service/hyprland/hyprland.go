// Package hyprland speaks Hyprland's IPC: the command socket for
// queries and dispatches, and the event socket for the live stream.
// The wire formats: one request per
// connection on the command socket, answered up to an EOT byte (0x04),
// and newline-terminated "event>>payload" lines on the event socket.
package hyprland

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/ipcsock"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/xdg"
)

// endOfTransmission terminates every command-socket reply.
const endOfTransmission = '\x04'

// Paths resolves the IPC socket paths for the running Hyprland
// instance. Both HYPRLAND_INSTANCE_SIGNATURE and XDG_RUNTIME_DIR must
// be set; without them Hyprland is not running as far as lys-shell is
// concerned.
func Paths() (command, events string, err error) {
	his := os.Getenv(compositor.HyprlandSocketEnv)
	if his == "" {
		return "", "", errors.New("hyprland: HYPRLAND_INSTANCE_SIGNATURE is not set")
	}
	runtime := os.Getenv(xdg.RuntimeDirEnv)
	if runtime == "" {
		return "", "", errors.New("hyprland: XDG_RUNTIME_DIR is not set")
	}
	base := filepath.Join(runtime, "hypr", his)
	return filepath.Join(base, ".socket.sock"), filepath.Join(base, ".socket2.sock"), nil
}

// Workspace is one entry of j/workspaces.
type Workspace struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Monitor     string `json:"monitor"`
	MonitorID   int    `json:"monitorID"`
	Windows     int    `json:"windows"`
	Fullscreen  bool   `json:"hasfullscreen"`
	Persistent  bool   `json:"ispersistent"`
	LastWindow  string `json:"lastwindow"`
	LastTitle   string `json:"lastwindowtitle"`
	TiledLayout string `json:"tiled_layout"`
}

// Monitor is the subset of j/monitors the shell consumes.
type Monitor struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// ActiveWS is the workspace shown on the monitor.
	ActiveWS struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"activeWorkspace"`
	// SpecialWS is the special workspace shown over it, ID 0 for none.
	SpecialWS struct {
		ID int `json:"id"`
	} `json:"specialWorkspace"`
	// Focused is the compositor's keyboard focus.
	Focused bool `json:"focused"`
}

// Client is the subset of j/clients the shell consumes.
type Client struct {
	Address   string `json:"address"`
	Class     string `json:"class"`
	Title     string `json:"title"`
	Workspace struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"workspace"`
	Monitor  int  `json:"monitor"`
	Floating bool `json:"floating"`
	// At and Size are the window's global logical position and size.
	At   [2]int `json:"at"`
	Size [2]int `json:"size"`
	// Mapped and Hidden say whether the window is on screen at all.
	Mapped bool `json:"mapped"`
	Hidden bool `json:"hidden"`
	// FocusHistoryID is the window's place in the focus history, 0 the
	// most recently focused.
	FocusHistoryID int `json:"focusHistoryID"`
}

// WorkspaceRule is one entry of j/workspacerules.
type WorkspaceRule struct {
	WorkspaceString string  `json:"workspaceString"`
	Monitor         *string `json:"monitor"`
}

// Connection is a live handle to one Hyprland instance.
type Connection struct {
	commandPath string
	eventPath   string
	timeout     ipcsock.Timeout
}

// Connect resolves the sockets for the running instance. No connection
// is opened yet: requests are one-connection-per-request, and events
// subscribe through Events.
func Connect() (*Connection, error) {
	command, events, err := Paths()
	if err != nil {
		return nil, err
	}
	return ConnectTo(command, events), nil
}

// ConnectTo builds a connection to explicit socket paths — the test
// seam and the way for embedders that already resolved the paths.
func ConnectTo(commandPath, eventPath string) *Connection {
	return &Connection{commandPath: commandPath, eventPath: eventPath, timeout: ipcsock.Standard}
}

// Command sends one request and returns the reply up to the EOT byte.
func (c *Connection) Command(request string) (string, error) {
	conn, err := c.timeout.Open(c.commandPath)
	if err != nil {
		return "", fmt.Errorf("hyprland: connect for %q: %w", request, err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte(request)); err != nil {
		return "", fmt.Errorf("hyprland: write %q: %w", request, err)
	}
	reply, err := io.ReadAll(conn)
	if err != nil {
		return "", fmt.Errorf("hyprland: read the reply to %q: %w", request, err)
	}
	return strings.TrimSuffix(string(reply), string(endOfTransmission)), nil
}

// Workspaces lists the instance's workspaces (j/workspaces).
func (c *Connection) Workspaces() ([]Workspace, error) {
	reply, err := c.Command("j/workspaces")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]Workspace](reply)
}

// Monitors lists the instance's monitors (j/monitors).
func (c *Connection) Monitors() ([]Monitor, error) {
	reply, err := c.Command("j/monitors")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]Monitor](reply)
}

// Clients lists the instance's windows (j/clients), addresses
// normalized.
func (c *Connection) Clients() ([]Client, error) {
	reply, err := c.Command("j/clients")
	if err != nil {
		return nil, err
	}
	clients, err := decodeJSON[[]Client](reply)
	if err != nil {
		return nil, err
	}
	for i := range clients {
		clients[i].Address = NormalizeAddress(clients[i].Address)
	}
	return clients, nil
}

// WorkspaceRules lists the configured workspace rules
// (j/workspacerules).
func (c *Connection) WorkspaceRules() ([]WorkspaceRule, error) {
	reply, err := c.Command("j/workspacerules")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]WorkspaceRule](reply)
}

// ActiveWorkspace is j/activeworkspace: the focused monitor's
// workspace.
func (c *Connection) ActiveWorkspace() (Workspace, error) {
	reply, err := c.Command("j/activeworkspace")
	if err != nil {
		return Workspace{}, err
	}
	return decodeJSON[Workspace](reply)
}

// ActiveWindow is j/activewindow: the focused window, false when none
// is (Hyprland answers {} while a layer surface or nothing has focus).
func (c *Connection) ActiveWindow() (Client, bool, error) {
	reply, err := c.Command("j/activewindow")
	if err != nil {
		return Client{}, false, err
	}
	client, err := decodeJSON[Client](reply)
	if err != nil {
		return Client{}, false, err
	}
	client.Address = NormalizeAddress(client.Address)
	return client, client.Class != "" || client.Title != "", nil
}

const (
	replyOK                = "ok"
	replyInvalidDispatcher = "Invalid dispatcher"
)

// Action is one dispatcher in both of Hyprland's command languages: one
// Lua dispatcher, and the legacy dispatchers that do the same in order.
// An action without Lua is legacy only.
type Action struct {
	lua    string
	legacy []string
}

func luaString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// windowSelector selects a window by its address.
func windowSelector(address string) string { return "address:" + address }

// WorkspaceSelector selects a workspace in both command languages.
type WorkspaceSelector struct{ lua, legacy string }

// WorkspaceNumbered selects a workspace by number.
func WorkspaceNumbered(id int) WorkspaceSelector {
	n := strconv.Itoa(id)
	return WorkspaceSelector{lua: n, legacy: n}
}

// WorkspaceNamed selects a workspace by name.
func WorkspaceNamed(name string) WorkspaceSelector {
	selector := "name:" + name
	return WorkspaceSelector{lua: luaString(selector), legacy: selector}
}

// FocusWindow focuses a window by its address, switching to its
// workspace.
func FocusWindow(address string) Action {
	selector := windowSelector(address)
	return Action{lua: "hl.dsp.focus({window = " + luaString(selector) + "})", legacy: []string{"focuswindow " + selector}}
}

// CloseWindow asks a window to close by its address.
func CloseWindow(address string) Action {
	selector := windowSelector(address)
	return Action{lua: "hl.dsp.window.close({window = " + luaString(selector) + "})", legacy: []string{"closewindow " + selector}}
}

// MoveWindowToWorkspace moves a window by its address to a workspace,
// leaving the focus where it is.
func MoveWindowToWorkspace(address string, ws WorkspaceSelector) Action {
	selector := windowSelector(address)
	return Action{
		lua:    "hl.dsp.window.move({workspace = " + ws.lua + ", follow = false, window = " + luaString(selector) + "})",
		legacy: []string{"movetoworkspacesilent " + ws.legacy + "," + selector},
	}
}

// MoveWindowToMonitor moves a window by its address to a monitor,
// leaving the focus where it is; shown is the workspace the monitor
// shows, where the legacy language, which moves only the focused window
// to a monitor, moves it instead.
func MoveWindowToMonitor(address, monitor string, shown WorkspaceSelector) Action {
	selector := windowSelector(address)
	return Action{
		lua:    "hl.dsp.window.move({monitor = " + luaString(monitor) + ", follow = false, window = " + luaString(selector) + "})",
		legacy: []string{"movetoworkspacesilent " + shown.legacy + "," + selector},
	}
}

// ToggleFloating floats a window by its address, or tiles it again.
func ToggleFloating(address string) Action {
	selector := windowSelector(address)
	return Action{lua: `hl.dsp.window.float({action = "toggle", window = ` + luaString(selector) + "})", legacy: []string{"togglefloating " + selector}}
}

// ToggleFullscreen makes a window by its address cover its monitor, or
// ends that. The legacy language fullscreens only the focused window, so
// there it focuses the window first.
func ToggleFullscreen(address string) Action {
	selector := windowSelector(address)
	return Action{
		lua:    `hl.dsp.window.fullscreen({action = "toggle", window = ` + luaString(selector) + "})",
		legacy: []string{"focuswindow " + selector, "fullscreen 0"},
	}
}

// LegacyDispatcher is a legacy dispatcher and its argument, as j/binds
// lists a bind of a configuration without Lua.
func LegacyDispatcher(dispatcher, arg string) Action {
	return Action{legacy: []string{strings.TrimSpace(dispatcher + " " + arg)}}
}

// FocusWorkspace switches to a workspace by number.
func FocusWorkspace(id int) Action { return focusWorkspace(WorkspaceNumbered(id)) }

// FocusNamedWorkspace switches to a workspace by name.
func FocusNamedWorkspace(name string) Action { return focusWorkspace(WorkspaceNamed(name)) }

func focusWorkspace(ws WorkspaceSelector) Action {
	return Action{lua: "hl.dsp.focus({workspace = " + ws.lua + "})", legacy: []string{"workspace " + ws.legacy}}
}

// FocusPreviousWorkspace switches back to the workspace focused before.
func FocusPreviousWorkspace() Action {
	return Action{lua: `hl.dsp.focus({workspace = "previous"})`, legacy: []string{"workspace previous"}}
}

// NextKeyboardLayout moves every keyboard to its next layout. It is a
// request of its own, not a dispatcher, and fails on any reply but the ack.
func (c *Connection) NextKeyboardLayout() error { return c.switchLayout("next") }

// switchLayout is `switchxkblayout all <to>`, to a layout's index or
// "next".
func (c *Connection) switchLayout(to string) error {
	request := "switchxkblayout all " + to
	reply, err := c.Command(request)
	if err != nil {
		return err
	}
	if reply != "ok" {
		return fmt.Errorf("hyprland: %s: %s", request, reply)
	}
	return nil
}

// Dispatch runs an action, in the legacy language on an instance that
// has no Lua or for an action that has none, and fails on any reply but
// the ack. Legacy dispatchers run in order, stopping at the first that
// fails.
func (c *Connection) Dispatch(action Action) error {
	if action.lua != "" {
		request := "dispatch " + action.lua
		reply, err := c.Command(request)
		if err != nil {
			return err
		}
		if reply != replyInvalidDispatcher {
			return acked(request, reply)
		}
	}
	for _, legacy := range action.legacy {
		request := "dispatch " + legacy
		reply, err := c.Command(request)
		if err != nil {
			return err
		}
		if err := acked(request, reply); err != nil {
			return err
		}
	}
	return nil
}

func acked(request, reply string) error {
	if reply != replyOK {
		return fmt.Errorf("hyprland: %q: %s", request, reply)
	}
	return nil
}
