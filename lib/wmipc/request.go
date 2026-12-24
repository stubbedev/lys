package wmipc

import "strconv"

// Request is one request line. The wire form of a request without
// params leaves them out.
type Request[P any] struct {
	Request Kind `json:"request"`
	Params  P    `json:"params,omitzero"`
}

// Response is one answer line: Error when lys-wm refused the request,
// otherwise Result, nil where the request has none.
type Response[R any] struct {
	Version int    `json:"version"`
	Error   *Error `json:"error,omitempty"`
	Result  *R     `json:"result,omitempty"`
}

// None is the params of a request without any and the result of one that
// is only acknowledged.
type None struct{}

// DispatchParams are the actions of KindDispatch, run in order in one
// pass until one fails. Window, when given, is the window they act on in
// place of the focused one, which keeps the focus; every action then has to
// be one that acts on a window.
type DispatchParams struct {
	Window  *WindowID `json:"window,omitempty"`
	Actions []string  `json:"actions"`
}

// WatchParams are the params of KindWatch: Snapshot starts the stream
// with the events that build the current state, and Kinds are the events
// it carries.
type WatchParams struct {
	Snapshot bool  `json:"snapshot,omitempty"`
	Kinds    Kinds `json:"kinds,omitempty"`
}

// StreamID names one watch stream of a lys-wm, across its upgrades too.
type StreamID string

// WatchResult is the result of KindWatch, ahead of the events. A lys-wm
// that cannot change the events of a stream answers none.
type WatchResult struct {
	Stream StreamID `json:"stream"`
}

// SetWatchKindsParams are the params of KindSetWatchKinds: the stream and
// the events it carries from now on.
type SetWatchKindsParams struct {
	Stream StreamID `json:"stream"`
	Kinds  Kinds    `json:"kinds,omitempty"`
}

// IconParams are the params of KindIcon: the window and the edge in
// pixels its icon is wanted at.
type IconParams struct {
	Window WindowID `json:"window"`
	Size   int      `json:"size"`
}

// CreateOutputParams are the params of KindCreateOutput. Name "" leaves
// the name to lys-wm and Scale 0 the scale to its output rules.
type CreateOutputParams struct {
	Name  string  `json:"name,omitempty"`
	Mode  Mode    `json:"mode"`
	Scale float64 `json:"scale,omitempty"`
}

// FreeOutputName is the name lys-wm gives a virtual output that asks for
// none: VIRT- and the lowest number that is not taken.
func FreeOutputName(taken func(name string) bool) string {
	for n := 1; ; n++ {
		if name := "VIRT-" + strconv.Itoa(n); !taken(name) {
			return name
		}
	}
}

// CreatedOutput is the result of KindCreateOutput.
type CreatedOutput struct {
	Name string `json:"name"`
}

// SetOutputParams are the params of KindSetOutput: the output, and what of it
// changes. A Mode without a refresh rate is the fastest of its size, Scale 0
// and Transform "" change nothing.
type SetOutputParams struct {
	Name      string    `json:"name"`
	Enabled   *bool     `json:"enabled,omitempty"`
	Mode      *Mode     `json:"mode,omitempty"`
	Scale     float64   `json:"scale,omitempty"`
	Transform Transform `json:"transform,omitempty"`
}

// RemoveOutputParams name the virtual output KindRemoveOutput removes.
type RemoveOutputParams struct {
	Name string `json:"name"`
}

// UpgradeParams are the params of KindUpgrade: the path of the lys-wm to
// hand the session to, and whether the new one shows that it took over.
type UpgradeParams struct {
	Binary string `json:"binary"`
	Notice bool   `json:"notice,omitempty"`
}

// UpgradeResult is the result of KindUpgrade: the process that runs the
// session, the binary it runs, and how many clients and windows it took
// over. Unchanged is an upgrade to the binary that already runs, Refused
// why the session was not handed over, "" when it was.
type UpgradeResult struct {
	PID       int    `json:"pid"`
	Binary    string `json:"binary"`
	Clients   int    `json:"clients"`
	Windows   int    `json:"windows"`
	Unchanged bool   `json:"unchanged,omitempty"`
	Refused   string `json:"refused,omitempty"`
}
